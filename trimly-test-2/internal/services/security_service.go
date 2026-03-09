package services

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"trimly/pkg/cache"
)

var (
	ErrRateLimitExceeded = errors.New("rate limit exceeded")
	ErrAccountLocked    = errors.New("account locked")
)

// SecurityConfig holds security service configuration
type SecurityConfig struct {
	RateLimitPerMinute int
	RateLimitPerHour   int
	MaxFailedAttempts  int
	LockoutDuration    time.Duration
}

// RateLimitInfo provides information about rate limiting status
type RateLimitInfo struct {
	Identifier string
	Limit      int
	Remaining  int
	Snapshot   int
	ResetAt    time.Time
}

// LockoutInfo provides information about account lockout status
type LockoutInfo struct {
	Email           string
	FailedAttempts  int
	IsLocked        bool
	LockedUntil     time.Time
	MaxAttempts     int
	LockoutDuration time.Duration
}

// SecurityService handles rate limiting and account lockout
type SecurityService {
	redis   cache.RedisRepository
	config  SecurityConfig
}

// NewSecurityService creates a new SecurityService instance
func NewSecurityService(redis cache.RedisRepository) *SecurityService {
	return &SecurityService{
		redis: redis,
		config: SecurityConfig{
			RateLimitPerMinute: 100,
			RateLimitPerHour:   1000,
			MaxFailedAttempts:  5,
			LockoutDuration:    15 * time.Minute,
		},
	}
}

// GetConfig returns the current security configuration
func (s *SecurityService) GetConfig() SecurityConfig {
	return s.config
}

// CheckRateLimit checks if the identifier has exceeded the rate limit
// Returns (allowed, rateLimitInfo, error)
// If allowed is false, the caller should reject the request
func (s *SecurityService) CheckRateLimit(ctx context.Context, identifier string, limit int, window time.Duration) (bool, *RateLimitInfo, error) {
	now := time.Now()
	windowStart := now.Add(-window)

	// Clean up old entries outside the window
	key := fmt.Sprintf("rate_limit:%s", identifier)
	minScore := fmt.Sprintf("%d", windowStart.UnixMilli())
	maxScore := fmt.Sprintf("%d", now.UnixMilli())

	if err := s.redis.ZRemRangeByScore(ctx, key, "0", minScore); err != nil {
		// Fail open on Redis errors - allow request to continue
		return true, nil, nil
	}

	// Count current requests in the window
	count, err := s.redis.ZCard(ctx, key)
	if err != nil {
		// Fail open on Redis errors
		return true, nil, nil
	}

	// Check if over limit
	if count >= int64(limit) {
		info := &RateLimitInfo{
			Identifier: identifier,
			Limit:      limit,
			Remaining:  0,
			Snapshot:   int(count),
			ResetAt:    windowStart.Add(window),
		}
		return false, info, nil
	}

	// Calculate remaining (account for current request)
	remaining := limit - int(count) - 1
	if remaining < 0 {
		remaining = 0
	}

	info := &RateLimitInfo{
		Identifier: identifier,
		Limit:      limit,
		Remaining:  remaining,
		Snapshot:   int(count) + 1,
		ResetAt:    windowStart.Add(window),
	}

	return true, info, nil
}

// RecordRequest records a request for rate limiting purposes
func (s *SecurityService) RecordRequest(ctx context.Context, identifier string) error {
	now := time.Now()
	key := fmt.Sprintf("rate_limit:%s", identifier)

	// Use timestamp as both score and member for tracking
	timestamp := now.UnixMilli()
	if err := s.redis.ZAdd(ctx, key, float64(timestamp), strconv.FormatInt(timestamp, 10)); err != nil {
		// Fail silently on Redis errors
		return nil
	}

	// Set expiry to prevent memory leaks (1 hour should be sufficient)
	if err := s.redis.Expire(ctx, key, time.Hour); err != nil {
		// Fail silently on Redis errors
		return nil
	}

	return nil
}

// GetRateLimitInfo returns current rate limiting information for an identifier
func (s *SecurityService) GetRateLimitInfo(ctx context.Context, identifier string) (*RateLimitInfo, error) {
	now := time.Now()
	key := fmt.Sprintf("rate_limit:%s", identifier)

	// Count current entries
	count, err := s.redis.ZCard(ctx, key)
	if err != nil {
		// Fail open on Redis errors
		return &RateLimitInfo{
			Identifier: identifier,
			Limit:      s.config.RateLimitPerMinute,
			Remaining:  s.config.RateLimitPerMinute,
			Snapshot:   0,
			ResetAt:    now.Add(time.Minute),
		}, nil
	}

	// For minute limit, use 1 minute window
	remaining := s.config.RateLimitPerMinute - int(count)
	if remaining < 0 {
		remaining = 0
	}

	info := &RateLimitInfo{
		Identifier: identifier,
		Limit:      s.config.RateLimitPerMinute,
		Remaining:  remaining,
		Snapshot:   int(count),
		ResetAt:    now.Add(time.Minute),
	}

	return info, nil
}

// RecordFailedLogin records a failed login attempt and checks if account should be locked
// Returns (shouldAllow, lockoutInfo, error)
// If shouldAllow is false, the account is locked
func (s *SecurityService) RecordFailedLogin(ctx context.Context, email string) (bool, *LockoutInfo, error) {
	failedKey := fmt.Sprintf("failed_login:%s", email)
	lockoutKey := fmt.Sprintf("account_lockout:%s", email)

	// Increment failed attempts
	attempts, err := s.redis.HIncrBy(ctx, failedKey, "attempts", 1)
	if err != nil {
		// Fail open on Redis errors - allow login attempt
		return true, nil, nil
	}

	// Set expiry on first attempt (30 minutes)
	if attempts == 1 {
		if err := s.redis.Expire(ctx, failedKey, 30*time.Minute); err != nil {
			// Fail silently on Redis errors
		}
	}

	// Check if max attempts reached
	if attempts >= int64(s.config.MaxFailedAttempts) {
		// Set lockout
		lockedUntil := time.Now().Add(s.config.LockoutDuration)

		// Store lockout info
		if err := s.redis.HSet(ctx, lockoutKey, "locked_until", lockedUntil.Unix()); err != nil {
			// Fail open - allow login attempt
			return true, nil, nil
		}
		if err := s.redis.HSet(ctx, lockoutKey, "attempts", attempts); err != nil {
			// Fail open - allow login attempt
			return true, nil, nil
		}
		if err := s.redis.Expire(ctx, lockoutKey, s.config.LockoutDuration); err != nil {
			// Fail silently on Redis errors
		}

		info := &LockoutInfo{
			Email:           email,
			FailedAttempts:  int(attempts),
			IsLocked:        true,
			LockedUntil:     lockedUntil,
			MaxAttempts:     s.config.MaxFailedAttempts,
			LockoutDuration: s.config.LockoutDuration,
		}
		return false, info, nil
	}

	// Not locked yet
	info := &LockoutInfo{
		Email:           email,
		FailedAttempts:  int(attempts),
		IsLocked:        false,
		LockedUntil:     time.Time{},
		MaxAttempts:     s.config.MaxFailedAttempts,
		LockoutDuration: s.config.LockoutDuration,
	}
	return true, info, nil
}

// RecordSuccessfulLogin clears failed login attempts and removes lockout
func (s *SecurityService) RecordSuccessfulLogin(ctx context.Context, email string) error {
	failedKey := fmt.Sprintf("failed_login:%s", email)
	lockoutKey := fmt.Sprintf("account_lockout:%s", email)

	// Delete both keys
	if err := s.redis.Delete(ctx, failedKey, lockoutKey); err != nil {
		// Fail silently on Redis errors
		return nil
	}

	return nil
}

// IsAccountLocked checks if an account is currently locked
// Returns (isLocked, lockoutInfo, error)
func (s *SecurityService) IsAccountLocked(ctx context.Context, email string) (bool, *LockoutInfo, error) {
	lockoutKey := fmt.Sprintf("account_lockout:%s", email)

	// Get lockout info
	lockoutData, err := s.redis.HGetAll(ctx, lockoutKey)
	if err != nil {
		// Fail open on Redis errors - not locked
		return false, nil, nil
	}

	// No lockout data found
	if len(lockoutData) == 0 {
		return false, nil, nil
	}

	// Parse lockout info
	lockedUntilStr, ok := lockoutData["locked_until"]
	if !ok {
		// Malformed data - treat as not locked
		s.redis.Delete(ctx, lockoutKey)
		return false, nil, nil
	}

	lockedUntil, err := strconv.ParseInt(lockedUntilStr, 10, 64)
	if err != nil {
		// Malformed data - treat as not locked
		s.redis.Delete(ctx, lockoutKey)
		return false, nil, nil
	}

	lockedUntilTime := time.Unix(lockedUntil, 0)

	// Check if lockout has expired
	if time.Now().After(lockedUntilTime) {
		// Lockout expired - remove it
		s.redis.Delete(ctx, lockoutKey)
		return false, nil, nil
	}

	// Account is locked
	attempts := s.config.MaxFailedAttempts
	if attemptsStr, ok := lockoutData["attempts"]; ok {
		if parsed, err := strconv.Atoi(attemptsStr); err == nil {
			attempts = parsed
		}
	}

	info := &LockoutInfo{
		Email:           email,
		FailedAttempts:  attempts,
		IsLocked:        true,
		LockedUntil:     lockedUntilTime,
		MaxAttempts:     s.config.MaxFailedAttempts,
		LockoutDuration: s.config.LockoutDuration,
	}
	return true, info, nil
}

// ResetFailedLoginAttempts manually resets failed login attempts for an account
func (s *SecurityService) ResetFailedLoginAttempts(ctx context.Context, email string) error {
	failedKey := fmt.Sprintf("failed_login:%s", email)
	lockoutKey := fmt.Sprintf("account_lockout:%s", email)

	// Delete both keys
	if err := s.redis.Delete(ctx, failedKey, lockoutKey); err != nil {
		// Fail silently on Redis errors
		return nil
	}

	return nil
}

// GetLockoutInfo returns lockout information for an account
func (s *SecurityService) GetLockoutInfo(ctx context.Context, email string) (*LockoutInfo, error) {
	failedKey := fmt.Sprintf("failed_login:%s", email)
	lockoutKey := fmt.Sprintf("account_lockout:%s", email)

	// Check for active lockout first
	isLocked, lockoutInfo, err := s.IsAccountLocked(ctx, email)
	if err != nil {
		return nil, err
	}

	if isLocked {
		return lockoutInfo, nil
	}

	// No active lockout, check failed attempts
	failedData, err := s.redis.HGetAll(ctx, failedKey)
	if err != nil {
		// Fail open on Redis errors
		return &LockoutInfo{
			Email:           email,
			FailedAttempts:  0,
			IsLocked:        false,
			LockedUntil:     time.Time{},
			MaxAttempts:     s.config.MaxFailedAttempts,
			LockoutDuration: s.config.LockoutDuration,
		}, nil
	}

	// Parse failed attempts
	attempts := 0
	if attemptsStr, ok := failedData["attempts"]; ok {
		if parsed, err := strconv.Atoi(attemptsStr); err == nil {
			attempts = parsed
		}
	}

	info := &LockoutInfo{
		Email:           email,
		FailedAttempts:  attempts,
		IsLocked:        false,
		LockedUntil:     time.Time{},
		MaxAttempts:     s.config.MaxFailedAttempts,
		LockoutDuration: s.config.LockoutDuration,
	}
	return info, nil
}
