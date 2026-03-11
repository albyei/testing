package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"trimly/internal/models"
	"trimly/pkg/cache"

	"gorm.io/gorm"
)

var (
	ErrSyncFailed = errors.New("failed to sync usage from database")
)

// TenantUsage represents the current usage statistics for a tenant
type TenantUsage struct {
	BranchCount int       `json:"branch_count"`
	StaffCount  int       `json:"staff_count"`
	LastUpdated time.Time `json:"last_updated"`
}

// UsageTrackingService handles tracking of tenant resource usage
type UsageTrackingService struct {
	db    *gorm.DB
	redis cache.RedisRepository
}

// NewUsageTrackingService creates a new UsageTrackingService instance
func NewUsageTrackingService(db *gorm.DB, redis cache.RedisRepository) *UsageTrackingService {
	return &UsageTrackingService{
		db:    db,
		redis: redis,
	}
}

// GetDB returns the database instance
func (s *UsageTrackingService) GetDB() *gorm.DB {
	return s.db
}

// WithDB returns a new service instance with the specified database
func (s *UsageTrackingService) WithDB(db *gorm.DB) *UsageTrackingService {
	return &UsageTrackingService{
		db:    db,
		redis: s.redis,
	}
}

// TrackBranchCreated increments the branch count for a tenant
func (s *UsageTrackingService) TrackBranchCreated(ctx context.Context, tenantID uint) error {
	cacheKey := fmt.Sprintf("tenant_usage:%d", tenantID)

	// Get current count from Redis
	currentCount, err := s.getCountFromHash(ctx, cacheKey, "branch_count")
	if err != nil && !errors.Is(err, cache.ErrKeyNotFound) {
		// Log error but continue - fail open
		return nil
	}

	// Increment count
	newCount := currentCount + 1

	// Marshal to JSON and HSet
	countJSON, _ := json.Marshal(newCount)
	if err := s.redis.HSet(ctx, cacheKey, "branch_count", countJSON); err != nil {
		// Log error but continue - fail open
		return nil
	}

	// Update last_updated
	now := time.Now()
	lastUpdatedJSON, _ := json.Marshal(now)
	_ = s.redis.HSet(ctx, cacheKey, "last_updated", lastUpdatedJSON)

	// Set 24-hour TTL
	_ = s.redis.Expire(ctx, cacheKey, 24*time.Hour)

	return nil
}

// TrackBranchDeleted decrements the branch count for a tenant
func (s *UsageTrackingService) TrackBranchDeleted(ctx context.Context, tenantID uint) error {
	cacheKey := fmt.Sprintf("tenant_usage:%d", tenantID)

	// Get current count from Redis
	currentCount, err := s.getCountFromHash(ctx, cacheKey, "branch_count")
	if err != nil {
		// Fallback to sync from DB on cache miss/error
		usage, syncErr := s.SyncUsageFromDB(ctx, tenantID)
		if syncErr != nil {
			// Log sync error but continue - fail open
			return nil
		}

		// Decrement from synced usage
		newCount := usage.BranchCount - 1
		if newCount < 0 {
			newCount = 0
		}

		// Update cache
		countJSON, _ := json.Marshal(newCount)
		lastUpdatedJSON, _ := json.Marshal(time.Now())
		_ = s.redis.HSet(ctx, cacheKey, "branch_count", countJSON)
		_ = s.redis.HSet(ctx, cacheKey, "last_updated", lastUpdatedJSON)
		_ = s.redis.HSet(ctx, cacheKey, "staff_count", usage.StaffCount)
		_ = s.redis.Expire(ctx, cacheKey, 24*time.Hour)

		return nil
	}

	// Decrement count
	newCount := currentCount - 1
	if newCount < 0 {
		newCount = 0
	}

	// Update with HSet
	countJSON, _ := json.Marshal(newCount)
	if err := s.redis.HSet(ctx, cacheKey, "branch_count", countJSON); err != nil {
		// Log error but continue - fail open
		return nil
	}

	// Update last_updated
	now := time.Now()
	lastUpdatedJSON, _ := json.Marshal(now)
	_ = s.redis.HSet(ctx, cacheKey, "last_updated", lastUpdatedJSON)

	return nil
}

// TrackStaffCreated increments the staff count for a tenant
func (s *UsageTrackingService) TrackStaffCreated(ctx context.Context, tenantID uint) error {
	cacheKey := fmt.Sprintf("tenant_usage:%d", tenantID)

	// Get current count from Redis
	currentCount, err := s.getCountFromHash(ctx, cacheKey, "staff_count")
	if err != nil && !errors.Is(err, cache.ErrKeyNotFound) {
		// Log error but continue - fail open
		return nil
	}

	// Increment count
	newCount := currentCount + 1

	// Marshal to JSON and HSet
	countJSON, _ := json.Marshal(newCount)
	if err := s.redis.HSet(ctx, cacheKey, "staff_count", countJSON); err != nil {
		// Log error but continue - fail open
		return nil
	}

	// Update last_updated
	now := time.Now()
	lastUpdatedJSON, _ := json.Marshal(now)
	_ = s.redis.HSet(ctx, cacheKey, "last_updated", lastUpdatedJSON)

	// Set 24-hour TTL
	_ = s.redis.Expire(ctx, cacheKey, 24*time.Hour)

	return nil
}

// TrackStaffDeleted decrements the staff count for a tenant
func (s *UsageTrackingService) TrackStaffDeleted(ctx context.Context, tenantID uint) error {
	cacheKey := fmt.Sprintf("tenant_usage:%d", tenantID)

	// Get current count from Redis
	currentCount, err := s.getCountFromHash(ctx, cacheKey, "staff_count")
	if err != nil {
		// Fallback to sync from DB on cache miss/error
		usage, syncErr := s.SyncUsageFromDB(ctx, tenantID)
		if syncErr != nil {
			// Log sync error but continue - fail open
			return nil
		}

		// Decrement from synced usage
		newCount := usage.StaffCount - 1
		if newCount < 0 {
			newCount = 0
		}

		// Update cache
		countJSON, _ := json.Marshal(newCount)
		lastUpdatedJSON, _ := json.Marshal(time.Now())
		_ = s.redis.HSet(ctx, cacheKey, "staff_count", countJSON)
		_ = s.redis.HSet(ctx, cacheKey, "last_updated", lastUpdatedJSON)
		_ = s.redis.HSet(ctx, cacheKey, "branch_count", usage.BranchCount)
		_ = s.redis.Expire(ctx, cacheKey, 24*time.Hour)

		return nil
	}

	// Decrement count
	newCount := currentCount - 1
	if newCount < 0 {
		newCount = 0
	}

	// Update with HSet
	countJSON, _ := json.Marshal(newCount)
	if err := s.redis.HSet(ctx, cacheKey, "staff_count", countJSON); err != nil {
		// Log error but continue - fail open
		return nil
	}

	// Update last_updated
	now := time.Now()
	lastUpdatedJSON, _ := json.Marshal(now)
	_ = s.redis.HSet(ctx, cacheKey, "last_updated", lastUpdatedJSON)

	return nil
}

// GetCurrentUsage retrieves the current usage for a tenant
func (s *UsageTrackingService) GetCurrentUsage(ctx context.Context, tenantID uint) (*TenantUsage, error) {
	cacheKey := fmt.Sprintf("tenant_usage:%d", tenantID)

	// HGetAll to get all fields
	fields, err := s.redis.HGetAll(ctx, cacheKey)
	if err != nil {
		// Fallback to sync from DB on cache error
		return s.SyncUsageFromDB(ctx, tenantID)
	}

	// Check if cache is empty (key doesn't exist)
	if len(fields) == 0 {
		// Fallback to sync from DB on cache miss
		return s.SyncUsageFromDB(ctx, tenantID)
	}

	// Unmarshal branch_count and staff_count from JSON
	usage := &TenantUsage{}

	if branchCountStr, ok := fields["branch_count"]; ok && branchCountStr != "" {
		var branchCount int
		if err := json.Unmarshal([]byte(branchCountStr), &branchCount); err == nil {
			usage.BranchCount = branchCount
		}
	}

	if staffCountStr, ok := fields["staff_count"]; ok && staffCountStr != "" {
		var staffCount int
		if err := json.Unmarshal([]byte(staffCountStr), &staffCount); err == nil {
			usage.StaffCount = staffCount
		}
	}

	// Parse last_updated
	if lastUpdatedStr, ok := fields["last_updated"]; ok && lastUpdatedStr != "" {
		var lastUpdated time.Time
		if err := json.Unmarshal([]byte(lastUpdatedStr), &lastUpdated); err == nil {
			usage.LastUpdated = lastUpdated
		}
	}

	return usage, nil
}

// SyncUsageFromDB synchronizes usage data from the database
func (s *UsageTrackingService) SyncUsageFromDB(ctx context.Context, tenantID uint) (*TenantUsage, error) {
	usage := &TenantUsage{
		LastUpdated: time.Now(),
	}

	// Count branches: SELECT COUNT(*) FROM branches WHERE tenant_id = ? AND status = 'active'
	var branchCount int64
	if err := s.db.WithContext(ctx).
		Model(&models.Branch{}).
		Where("tenant_id = ? AND status = ?", tenantID, models.StatusActive).
		Count(&branchCount).Error; err != nil {
		return nil, fmt.Errorf("%w: failed to count branches: %v", ErrSyncFailed, err)
	}
	usage.BranchCount = int(branchCount)

	// Count staff: SELECT COUNT(*) FROM users u JOIN roles r ON u.role_id = r.id
	// WHERE u.tenant_id = ? AND u.status = 'active' AND r.name IN ('barber', 'staff')
	var staffCount int64
	if err := s.db.WithContext(ctx).
		Model(&models.User{}).
		Joins("JOIN roles ON users.role_id = roles.id").
		Where("users.tenant_id = ? AND users.status = ?", tenantID, models.StatusActive).
		Where("roles.name IN ?", []string{"barber", "staff"}).
		Count(&staffCount).Error; err != nil {
		return nil, fmt.Errorf("%w: failed to count staff: %v", ErrSyncFailed, err)
	}
	usage.StaffCount = int(staffCount)

	// Update Redis cache with HSet
	cacheKey := fmt.Sprintf("tenant_usage:%d", tenantID)

	branchCountJSON, _ := json.Marshal(usage.BranchCount)
	staffCountJSON, _ := json.Marshal(usage.StaffCount)
	lastUpdatedJSON, _ := json.Marshal(usage.LastUpdated)

	if err := s.redis.HSet(ctx, cacheKey, "branch_count", branchCountJSON); err != nil {
		// Log error but don't fail - cache update failures are not critical
	}
	if err := s.redis.HSet(ctx, cacheKey, "staff_count", staffCountJSON); err != nil {
		// Log error but don't fail - cache update failures are not critical
	}
	if err := s.redis.HSet(ctx, cacheKey, "last_updated", lastUpdatedJSON); err != nil {
		// Log error but don't fail - cache update failures are not critical
	}

	// Set 24-hour TTL
	_ = s.redis.Expire(ctx, cacheKey, 24*time.Hour)

	return usage, nil
}

// getCountFromHash is a helper to get a count value from a Redis hash field
func (s *UsageTrackingService) getCountFromHash(ctx context.Context, key, field string) (int, error) {
	val, err := s.redis.HGet(ctx, key, field)
	if err != nil {
		return 0, err
	}

	var count int
	if err := json.Unmarshal([]byte(val), &count); err != nil {
		return 0, fmt.Errorf("failed to unmarshal count: %w", err)
	}

	return count, nil
}
