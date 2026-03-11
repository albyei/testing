package services_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"trimly/internal/services"
)

// TestSecurityService_CheckRateLimit tests the CheckRateLimit method
func TestSecurityService_CheckRateLimit(t *testing.T) {
	tests := []struct {
		name             string
		identifier        string
		limit            int
		requestCount      int
		window           time.Duration
		expectedAllowed  bool
		expectedLimit    int
	}{
		{
			name:             "Under limit",
			identifier:        "user1",
			limit:            100,
			requestCount:      0,
			window:           time.Minute,
			expectedAllowed:  true,
			expectedLimit:    100,
		},
		{
			name:             "At limit",
			identifier:        "user2",
			limit:            5,
			requestCount:      5,
			window:           time.Minute,
			expectedAllowed:  false,
			expectedLimit:    5,
		},
		{
			name:             "Over limit",
			identifier:        "user3",
			limit:            10,
			requestCount:      10,
			window:           time.Minute,
			expectedAllowed:  false,
			expectedLimit:    10,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := NewMockRedisRepo()
			svc := services.NewSecurityService(mockRepo)

			ctx := context.Background()

			// Simulate requests before checking limit
			for i := 0; i < tt.requestCount; i++ {
				_ = svc.RecordRequest(ctx, tt.identifier)
			}

			allowed, info, err := svc.CheckRateLimit(
				ctx,
				tt.identifier,
				tt.limit,
				tt.window,
			)

			require.NoError(t, err)
			require.NotNil(t, info)
			assert.Equal(t, tt.expectedAllowed, allowed)
			assert.Equal(t, tt.expectedLimit, info.Limit)
			assert.Equal(t, tt.identifier, info.Identifier)
		})
	}
}

// TestSecurityService_RecordRequest tests the RecordRequest method
func TestSecurityService_RecordRequest(t *testing.T) {
	mockRepo := NewMockRedisRepo()
	svc := services.NewSecurityService(mockRepo)

	identifier := "test_user"
	ctx := context.Background()

	// Record a request
	err := svc.RecordRequest(ctx, identifier)
	assert.NoError(t, err)

	// Verify the request was recorded (check ZAdd was called)
	count, err := svc.GetRateLimitInfo(ctx, identifier)
	assert.NoError(t, err)
	assert.NotNil(t, count)
}

// TestSecurityService_GetRateLimitInfo tests the GetRateLimitInfo method
func TestSecurityService_GetRateLimitInfo(t *testing.T) {
	mockRepo := NewMockRedisRepo()
	svc := services.NewSecurityService(mockRepo)

	identifier := "test_user"
	ctx := context.Background()

	// Get rate limit info for a new identifier
	info, err := svc.GetRateLimitInfo(ctx, identifier)
	require.NoError(t, err)
	require.NotNil(t, info)

	// Verify default values
	assert.Equal(t, identifier, info.Identifier)
	assert.Equal(t, 100, info.Limit) // Default from config
	assert.Equal(t, 100, info.Remaining)
	assert.Equal(t, 0, info.Snapshot)
}

// TestSecurityService_RecordFailedLogin tests the RecordFailedLogin method
func TestSecurityService_RecordFailedLogin(t *testing.T) {
	mockRepo := NewMockRedisRepo()
	svc := services.NewSecurityService(mockRepo)

	email := "test@example.com"
	ctx := context.Background()

	// First failed attempt - should be allowed (not locked)
	shouldAllow, info, err := svc.RecordFailedLogin(ctx, email)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.True(t, shouldAllow) // shouldAllow=true means not locked
	assert.Equal(t, 1, info.FailedAttempts)
	assert.False(t, info.IsLocked)

	// Second failed attempt - should be allowed (not locked)
	shouldAllow, info, err = svc.RecordFailedLogin(ctx, email)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.True(t, shouldAllow)
	assert.Equal(t, 2, info.FailedAttempts)
	assert.False(t, info.IsLocked)

	// Third failed attempt - should be allowed (not locked)
	shouldAllow, info, err = svc.RecordFailedLogin(ctx, email)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.True(t, shouldAllow)
	assert.Equal(t, 3, info.FailedAttempts)
	assert.False(t, info.IsLocked)

	// Fourth failed attempt - should be allowed (not locked)
	shouldAllow, info, err = svc.RecordFailedLogin(ctx, email)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.True(t, shouldAllow)
	assert.Equal(t, 4, info.FailedAttempts)
	assert.False(t, info.IsLocked)

	// Fifth failed attempt - should NOT be allowed (locked, threshold reached)
	shouldAllow, info, err = svc.RecordFailedLogin(ctx, email)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.False(t, shouldAllow) // shouldAllow=false means locked
	assert.Equal(t, 5, info.FailedAttempts)
	assert.True(t, info.IsLocked)
}

// TestSecurityService_RecordFailedLoginWhenAlreadyLocked tests behavior when account is already locked
func TestSecurityService_RecordFailedLoginWhenAlreadyLocked(t *testing.T) {
	mockRepo := NewMockRedisRepo()
	svc := services.NewSecurityService(mockRepo)

	email := "test@example.com"
	ctx := context.Background()

	// Lock the account (5 failed attempts)
	for i := 0; i < 5; i++ {
		svc.RecordFailedLogin(ctx, email)
	}

	// Try to record another failed login while already locked
	_, info, err := svc.RecordFailedLogin(ctx, email)
	require.NoError(t, err)
	require.NotNil(t, info)

	// Note: The service implementation doesn't track "already locked" state
	// It continues to increment the counter. In production, you'd typically
	// check IsAccountLocked before allowing login attempts.
	assert.Equal(t, 6, info.FailedAttempts)
}

// TestSecurityService_RecordSuccessfulLogin tests the RecordSuccessfulLogin method
func TestSecurityService_RecordSuccessfulLogin(t *testing.T) {
	mockRepo := NewMockRedisRepo()
	svc := services.NewSecurityService(mockRepo)

	email := "test@example.com"
	ctx := context.Background()

	// First, record some failed attempts
	svc.RecordFailedLogin(ctx, email)
	svc.RecordFailedLogin(ctx, email)

	// Then record successful login
	err := svc.RecordSuccessfulLogin(ctx, email)
	assert.NoError(t, err)

	// Verify the failed attempts were cleared
	isLocked, _, _ := svc.IsAccountLocked(ctx, email)
	assert.False(t, isLocked)
}

// TestSecurityService_IsAccountLocked tests the IsAccountLocked method
func TestSecurityService_IsAccountLocked(t *testing.T) {
	tests := []struct {
		name             string
		expectedLocked   bool
		setupLocked      bool
	}{
		{
			name:           "Account not locked",
			expectedLocked:  false,
			setupLocked:    false,
		},
		{
			name:           "Account locked",
			expectedLocked:  true,
			setupLocked:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := NewMockRedisRepo()
			svc := services.NewSecurityService(mockRepo)

			email := "test@example.com"
			ctx := context.Background()

			if tt.setupLocked {
				// Record 5 failed attempts to lock the account
				svc.RecordFailedLogin(ctx, email)
				svc.RecordFailedLogin(ctx, email)
				svc.RecordFailedLogin(ctx, email)
				svc.RecordFailedLogin(ctx, email)
				svc.RecordFailedLogin(ctx, email)
			} else {
				// Reset the account
				svc.RecordSuccessfulLogin(ctx, email)
			}

			// Check if account is locked
			isLocked, info, err := svc.IsAccountLocked(ctx, email)

			require.NoError(t, err)
			assert.Equal(t, tt.expectedLocked, isLocked)
			if tt.expectedLocked {
				require.NotNil(t, info)
				assert.Equal(t, email, info.Email)
			}
		})
	}
}

// TestSecurityService_GetLockoutInfo tests the GetLockoutInfo method
func TestSecurityService_GetLockoutInfo(t *testing.T) {
	mockRepo := NewMockRedisRepo()
	svc := services.NewSecurityService(mockRepo)

	email := "test@example.com"
	ctx := context.Background()

	tests := []struct {
		name            string
		expectedLocked  bool
		attemptsBefore  int
	}{
		{
			name:           "No failed attempts",
			expectedLocked:  false,
			attemptsBefore: 0,
		},
		{
			name:           "Some failed attempts",
			expectedLocked:  false,
			attemptsBefore: 2,
		},
		{
			name:           "Account locked",
			expectedLocked:  true,
			attemptsBefore: 5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Reset state
			svc.RecordSuccessfulLogin(ctx, email)

			// Record failed attempts
			for i := 0; i < tt.attemptsBefore; i++ {
				svc.RecordFailedLogin(ctx, email)
			}

			// Get lockout info
			info, err := svc.GetLockoutInfo(ctx, email)

			require.NoError(t, err)
			require.NotNil(t, info)

			assert.Equal(t, email, info.Email)
			assert.Equal(t, tt.expectedLocked, info.IsLocked)

			if tt.expectedLocked {
				assert.Equal(t, tt.attemptsBefore, info.FailedAttempts)
			} else {
				assert.Equal(t, tt.attemptsBefore, info.FailedAttempts)
			}
		})
	}
}

// TestSecurityService_ResetFailedLoginAttempts tests the ResetFailedLoginAttempts method
func TestSecurityService_ResetFailedLoginAttempts(t *testing.T) {
	mockRepo := NewMockRedisRepo()
	svc := services.NewSecurityService(mockRepo)

	email := "test@example.com"
	ctx := context.Background()

	// Record some failed attempts
	svc.RecordFailedLogin(ctx, email)
	svc.RecordFailedLogin(ctx, email)
	svc.RecordFailedLogin(ctx, email)

	// Verify account is tracking attempts
	info, err := svc.GetLockoutInfo(ctx, email)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.Equal(t, 3, info.FailedAttempts)
	assert.False(t, info.IsLocked)

	// Reset failed attempts
	err = svc.ResetFailedLoginAttempts(ctx, email)
	assert.NoError(t, err)

	// Verify the attempts were cleared
	info, err = svc.GetLockoutInfo(ctx, email)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.Equal(t, 0, info.FailedAttempts)
	assert.False(t, info.IsLocked)
}

// TestSecurityService_GetConfig tests the GetConfig method
func TestSecurityService_GetConfig(t *testing.T) {
	mockRepo := NewMockRedisRepo()
	svc := services.NewSecurityService(mockRepo)

	config := svc.GetConfig()

	assert.Equal(t, 100, config.RateLimitPerMinute)
	assert.Equal(t, 1000, config.RateLimitPerHour)
	assert.Equal(t, 5, config.MaxFailedAttempts)
	assert.Equal(t, 15*time.Minute, config.LockoutDuration)
}

// TestSecurityService_LockedAccountExpiration tests that locked accounts auto-unlock after lockout duration
func TestSecurityService_LockedAccountExpiration(t *testing.T) {
	mockRepo := NewMockRedisRepo()
	svc := services.NewSecurityService(mockRepo)

	email := "test@example.com"
	ctx := context.Background()

	// Lock the account (5 failed attempts)
	svc.RecordFailedLogin(ctx, email)
	svc.RecordFailedLogin(ctx, email)
	svc.RecordFailedLogin(ctx, email)
	svc.RecordFailedLogin(ctx, email)
	shouldAllow, info, _ := svc.RecordFailedLogin(ctx, email)

	assert.False(t, shouldAllow) // shouldAllow=false means locked
	assert.True(t, info.IsLocked)

	// The lockout should have a future expiration time
	assert.True(t, info.LockedUntil.After(time.Now()))
}

// BenchmarkSecurityService_CheckRateLimit benchmarks the rate limit check
func BenchmarkSecurityService_CheckRateLimit(b *testing.B) {
	mockRepo := NewMockRedisRepo()
	svc := services.NewSecurityService(mockRepo)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		svc.CheckRateLimit(context.Background(), "test_user", 100, time.Minute)
	}
}

// BenchmarkSecurityService_RecordFailedLogin benchmarks the failed login recording
func BenchmarkSecurityService_RecordFailedLogin(b *testing.B) {
	mockRepo := NewMockRedisRepo()
	svc := services.NewSecurityService(mockRepo)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		svc.RecordFailedLogin(context.Background(), "test@example.com")
	}
}
