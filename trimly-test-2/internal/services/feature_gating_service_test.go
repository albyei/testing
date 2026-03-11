package services_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"trimly/internal/services"
	"trimly/pkg/cache"
)

// MockRedisRepo is a mock implementation of RedisRepository for testing
type MockRedisRepo struct {
	data map[string]string
	hashData map[string]map[string]string
	sortedSetData map[string][]string
}

func NewMockRedisRepo() *MockRedisRepo {
	return &MockRedisRepo{
		data:         make(map[string]string),
		hashData:     make(map[string]map[string]string),
		sortedSetData: make(map[string][]string),
	}
}

func (m *MockRedisRepo) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error {
	switch v := value.(type) {
	case string:
		m.data[key] = v
	case []byte:
		m.data[key] = string(v)
	default:
		m.data[key] = fmt.Sprintf("%v", v)
	}
	return nil
}

func (m *MockRedisRepo) Get(ctx context.Context, key string) (string, error) {
	val, ok := m.data[key]
	if !ok {
		return "", cache.ErrKeyNotFound
	}
	return val, nil
}

func (m *MockRedisRepo) Delete(ctx context.Context, keys ...string) error {
	for _, key := range keys {
		delete(m.data, key)
		delete(m.hashData, key)
	}
	return nil
}

func (m *MockRedisRepo) Exists(ctx context.Context, keys ...string) (int64, error) {
	count := int64(0)
	for _, key := range keys {
		if _, ok := m.data[key]; ok {
			count++
		}
	}
	return count, nil
}

func (m *MockRedisRepo) HSet(ctx context.Context, key, field string, value interface{}) error {
	if m.hashData[key] == nil {
		m.hashData[key] = make(map[string]string)
	}
	switch v := value.(type) {
	case string:
		m.hashData[key][field] = v
	case []byte:
		m.hashData[key][field] = string(v)
	case int, int64:
		m.hashData[key][field] = fmt.Sprintf("%d", v)
	case float64:
		m.hashData[key][field] = fmt.Sprintf("%f", v)
	default:
		m.hashData[key][field] = fmt.Sprintf("%v", v)
	}
	return nil
}

func (m *MockRedisRepo) HGet(ctx context.Context, key, field string) (string, error) {
	if hash, ok := m.hashData[key]; ok {
		if val, ok := hash[field]; ok {
			return val, nil
		}
	}
	return "", cache.ErrKeyNotFound
}

func (m *MockRedisRepo) HGetAll(ctx context.Context, key string) (map[string]string, error) {
	if hash, ok := m.hashData[key]; ok {
		return hash, nil
	}
	return nil, cache.ErrKeyNotFound
}

func (m *MockRedisRepo) HDel(ctx context.Context, key string, fields ...string) error {
	if hash, ok := m.hashData[key]; ok {
		for _, field := range fields {
			delete(hash, field)
		}
	}
	return nil
}

func (m *MockRedisRepo) HIncrBy(ctx context.Context, key, field string, incr int64) (int64, error) {
	if m.hashData[key] == nil {
		m.hashData[key] = make(map[string]string)
	}
	// Get current value or default to 0
	currentStr := m.hashData[key][field]
	current := int64(0)
	if currentStr != "" {
		var err error
		current, err = strconv.ParseInt(currentStr, 10, 64)
		if err != nil {
			current = 0
		}
	}
	// Increment and store new value
	newValue := current + incr
	m.hashData[key][field] = fmt.Sprintf("%d", newValue)
	return newValue, nil
}

func (m *MockRedisRepo) ZAdd(ctx context.Context, key string, score float64, member interface{}) error {
	m.sortedSetData[key] = append(m.sortedSetData[key], member.(string))
	return nil
}

func (m *MockRedisRepo) ZRemRangeByScore(ctx context.Context, key, min, max string) error {
	return nil
}

func (m *MockRedisRepo) ZRangeByScore(ctx context.Context, key, min, max string) ([]string, error) {
	return m.sortedSetData[key], nil
}

func (m *MockRedisRepo) ZCard(ctx context.Context, key string) (int64, error) {
	return int64(len(m.sortedSetData[key])), nil
}

func (m *MockRedisRepo) ZRem(ctx context.Context, key string, members ...interface{}) error {
	return nil
}

func (m *MockRedisRepo) Expire(ctx context.Context, key string, expiration time.Duration) error {
	return nil
}

func (m *MockRedisRepo) TTL(ctx context.Context, key string) (time.Duration, error) {
	return time.Hour, nil
}

func (m *MockRedisRepo) Ping(ctx context.Context) error {
	return nil
}

func (m *MockRedisRepo) Close() error {
	return nil
}

// TestFeatureGatingService_HasFeatureAccess tests the HasFeatureAccess method
func TestFeatureGatingService_HasFeatureAccess(t *testing.T) {
	mockRepo := NewMockRedisRepo()

	tests := []struct {
		name           string
		feature        services.Feature
		expectedError   bool
		expectedAccess  bool
	}{
		{
			name:           "Feature not available",
			feature:        services.FeatureAdvancedReports,
			expectedError:   true,
			expectedAccess:  false,
		},
		{
			name:           "Queue management available",
			feature:        services.FeatureQueueManagement,
			expectedError:   false,
			expectedAccess:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := services.NewFeatureGatingService(nil, mockRepo)

			hasAccess, err := svc.HasFeatureAccess(context.Background(), 1, tt.feature)

			if tt.expectedError {
				assert.Error(t, err)
				assert.False(t, hasAccess)
			} else {
				assert.NoError(t, err)
				assert.True(t, hasAccess)
			}
		})
	}
}

// TestFeatureGatingService_CanCreateBranch tests the CanCreateBranch method
func TestFeatureGatingService_CanCreateBranch(t *testing.T) {
	tests := []struct {
		name           string
		maxBranches    int
		currentCount    int
		expectedCanCreate bool
	}{
		{
			name:           "Unlimited branches",
			maxBranches:    0,
			currentCount:    0,
			expectedCanCreate: true,
		},
		{
			name:           "Under limit",
			maxBranches:    10,
			currentCount:    5,
			expectedCanCreate: true,
		},
		{
			name:           "At limit",
			maxBranches:    10,
			currentCount:    10,
			expectedCanCreate: false,
		},
		{
			name:           "Over limit",
			maxBranches:    5,
			currentCount:    5,
			expectedCanCreate: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := NewMockRedisRepo()
			svc := services.NewFeatureGatingService(nil, mockRepo)

			// Set up mock data
			tenantID := uint(1)

			// Set tenant limits in cache
			limits := services.TenantLimits{
				MaxBranches: tt.maxBranches,
				MaxStaff:    3,
				Features:    []services.Feature{services.FeatureQueueManagement},
			}
			limitsJSON, _ := json.Marshal(limits)
			cacheKeyLimits := fmt.Sprintf("tenant_limits:%d", tenantID)
			mockRepo.Set(context.Background(), cacheKeyLimits, limitsJSON, 5*time.Minute)

			// Set current count in mock
			if tt.maxBranches > 0 {
				cacheKey := "tenant_usage:1"
				mockRepo.HSet(context.Background(), cacheKey, "branch_count", tt.currentCount)
			}

			canCreate, err := svc.CanCreateBranch(context.Background(), tenantID)

			if tt.expectedCanCreate {
				assert.NoError(t, err)
				assert.True(t, canCreate)
			} else {
				assert.Error(t, err)
				assert.False(t, canCreate)
			}
		})
	}
}

// TestFeatureGatingService_CanCreateStaff tests the CanCreateStaff method
func TestFeatureGatingService_CanCreateStaff(t *testing.T) {
	tests := []struct {
		name           string
		maxStaff       int
		currentCount    int
		expectedCanCreate bool
	}{
		{
			name:           "Unlimited staff",
			maxStaff:       0,
			currentCount:    0,
			expectedCanCreate: true,
		},
		{
			name:           "Under limit",
			maxStaff:       20,
			currentCount:    15,
			expectedCanCreate: true,
		},
		{
			name:           "At limit",
			maxStaff:       20,
			currentCount:    20,
			expectedCanCreate: false,
		},
		{
			name:           "Over limit",
			maxStaff:       10,
			currentCount:    10,
			expectedCanCreate: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := NewMockRedisRepo()
			svc := services.NewFeatureGatingService(nil, mockRepo)

			// Set up mock data
			tenantID := uint(1)

			// Set tenant limits in cache
			limits := services.TenantLimits{
				MaxBranches: 1,
				MaxStaff:    tt.maxStaff,
				Features:    []services.Feature{services.FeatureQueueManagement},
			}
			limitsJSON, _ := json.Marshal(limits)
			cacheKeyLimits := fmt.Sprintf("tenant_limits:%d", tenantID)
			mockRepo.Set(context.Background(), cacheKeyLimits, limitsJSON, 5*time.Minute)

			// Set current count in mock
			if tt.maxStaff > 0 {
				cacheKey := "tenant_usage:1"
				mockRepo.HSet(context.Background(), cacheKey, "staff_count", tt.currentCount)
			}

			canCreate, err := svc.CanCreateStaff(context.Background(), tenantID)

			if tt.expectedCanCreate {
				assert.NoError(t, err)
				assert.True(t, canCreate)
			} else {
				assert.Error(t, err)
				assert.False(t, canCreate)
			}
		})
	}
}

// TestFeatureGatingService_GetTenantLimits tests the GetTenantLimits method
func TestFeatureGatingService_GetTenantLimits(t *testing.T) {
	mockRepo := NewMockRedisRepo()

	svc := services.NewFeatureGatingService(nil, mockRepo)
	tenantID := uint(1)

	// Test with no cached data
	limits, err := svc.GetTenantLimits(context.Background(), tenantID)

	require.NoError(t, err)
	require.NotNil(t, limits)

	// Verify default limits are returned
	assert.Equal(t, 1, limits.MaxBranches)
	assert.Equal(t, 3, limits.MaxStaff)
	assert.Contains(t, limits.Features, services.FeatureQueueManagement)
}

// TestFeatureGatingService_RefreshTenantLimits tests the RefreshTenantLimits method
func TestFeatureGatingService_RefreshTenantLimits(t *testing.T) {
	mockRepo := NewMockRedisRepo()

	svc := services.NewFeatureGatingService(nil, mockRepo)
	tenantID := uint(1)

	// First, cache some limits
	_, err := svc.GetTenantLimits(context.Background(), tenantID)
	require.NoError(t, err)

	// Verify limits were cached
	cacheKey := "tenant_limits:1"
	cached, err := mockRepo.Get(context.Background(), cacheKey)
	require.NoError(t, err)
	assert.NotEmpty(t, cached)

	// Now refresh
	err = svc.RefreshTenantLimits(context.Background(), tenantID)
	assert.NoError(t, err)

	// Verify cache was deleted
	_, err = mockRepo.Get(context.Background(), cacheKey)
	assert.Error(t, err)
}

// TestFeatureGatingService_WithDB tests the WithDB method
func TestFeatureGatingService_WithDB(t *testing.T) {
	mockRepo := NewMockRedisRepo()

	svc := services.NewFeatureGatingService(nil, mockRepo)

	// Test WithDB returns a new instance
	newSvc := svc.WithDB(nil)
	assert.NotNil(t, newSvc)
	assert.NotSame(t, svc, newSvc)
}

// TestFeatureGatingService_GetDB tests the GetDB method
func TestFeatureGatingService_GetDB(t *testing.T) {
	mockRepo := NewMockRedisRepo()

	svc := services.NewFeatureGatingService(nil, mockRepo)

	// Test GetDB returns the database
	db := svc.GetDB()
	assert.Nil(t, db) // Since we passed nil to NewFeatureGatingService
}
