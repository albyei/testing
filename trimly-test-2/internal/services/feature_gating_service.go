package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"trimly/internal/models"
	"trimly/pkg/cache"

	"gorm.io/gorm"
)

// Feature type constants
type Feature string

const (
	FeatureAdvancedReports   Feature = "advanced_reports"
	FeatureInventoryTransfer Feature = "inventory_transfer"
	FeatureMultiCurrency    Feature = "multi_currency"
	FeatureLoyaltyProgram   Feature = "loyalty_program"
	FeatureQueueManagement  Feature = "queue_management"
)

// Custom errors for feature gating
var (
	ErrFeatureNotAvailable = errors.New("feature not available for this tenant")
	ErrLimitReached        = errors.New("limit reached for this resource")
)

// TenantLimits represents the limits and features for a tenant
type TenantLimits struct {
	MaxBranches int       `json:"max_branches"`
	MaxStaff    int       `json:"max_staff"`
	Features    []Feature `json:"features"`
	PlanID      uint      `json:"plan_id"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// FeatureGatingService handles subscription-based feature access control
type FeatureGatingService struct {
	db    *gorm.DB
	redis cache.RedisRepository
}

// NewFeatureGatingService creates a new FeatureGatingService instance
func NewFeatureGatingService(db *gorm.DB, redis cache.RedisRepository) *FeatureGatingService {
	return &FeatureGatingService{
		db:    db,
		redis: redis,
	}
}

// GetDB returns the database instance
func (s *FeatureGatingService) GetDB() *gorm.DB {
	return s.db
}

// WithDB returns a new service instance with the specified database
func (s *FeatureGatingService) WithDB(db *gorm.DB) *FeatureGatingService {
	return &FeatureGatingService{
		db:    db,
		redis: s.redis,
	}
}

// HasFeatureAccess checks if a tenant has access to a specific feature
func (s *FeatureGatingService) HasFeatureAccess(ctx context.Context, tenantID uint, feature Feature) (bool, error) {
	limits, err := s.GetTenantLimits(ctx, tenantID)
	if err != nil {
		return false, err
	}

	// Check if plan has expired
	if !limits.ExpiresAt.IsZero() && time.Now().After(limits.ExpiresAt) {
		return false, ErrFeatureNotAvailable
	}

	// Check if feature is in the allowed features list
	for _, f := range limits.Features {
		if f == feature {
			return true, nil
		}
	}

	return false, ErrFeatureNotAvailable
}

// CanCreateBranch checks if a tenant can create another branch
func (s *FeatureGatingService) CanCreateBranch(ctx context.Context, tenantID uint) (bool, error) {
	limits, err := s.GetTenantLimits(ctx, tenantID)
	if err != nil {
		return false, err
	}

	// Check if plan has expired
	if !limits.ExpiresAt.IsZero() && time.Now().After(limits.ExpiresAt) {
		return false, ErrFeatureNotAvailable
	}

	// Unlimited branches
	if limits.MaxBranches <= 0 {
		return true, nil
	}

	// Check cached usage first
	cacheKey := fmt.Sprintf("tenant_usage:%d", tenantID)
	branchCountStr, err := s.redis.HGet(ctx, cacheKey, "branch_count")
	if err == nil {
		branchCount, _ := strconv.Atoi(branchCountStr)
		if branchCount >= limits.MaxBranches {
			return false, ErrLimitReached
		}
		return true, nil
	}

	// Fallback to DB query
	return s.canCreateBranchFromDB(ctx, tenantID, limits.MaxBranches)
}

// CanCreateStaff checks if a tenant can create another staff member
func (s *FeatureGatingService) CanCreateStaff(ctx context.Context, tenantID uint) (bool, error) {
	limits, err := s.GetTenantLimits(ctx, tenantID)
	if err != nil {
		return false, err
	}

	// Check if plan has expired
	if !limits.ExpiresAt.IsZero() && time.Now().After(limits.ExpiresAt) {
		return false, ErrFeatureNotAvailable
	}

	// Unlimited staff
	if limits.MaxStaff <= 0 {
		return true, nil
	}

	// Check cached usage first
	cacheKey := fmt.Sprintf("tenant_usage:%d", tenantID)
	staffCountStr, err := s.redis.HGet(ctx, cacheKey, "staff_count")
	if err == nil {
		staffCount, _ := strconv.Atoi(staffCountStr)
		if staffCount >= limits.MaxStaff {
			return false, ErrLimitReached
		}
		return true, nil
	}

	// Fallback to DB query
	return s.canCreateStaffFromDB(ctx, tenantID, limits.MaxStaff)
}

// GetTenantLimits retrieves the limits for a tenant (with caching)
func (s *FeatureGatingService) GetTenantLimits(ctx context.Context, tenantID uint) (*TenantLimits, error) {
	cacheKey := fmt.Sprintf("tenant_limits:%d", tenantID)

	// Try to get from cache first
	cachedLimits, err := s.redis.Get(ctx, cacheKey)
	if err == nil {
		var limits TenantLimits
		if err := json.Unmarshal([]byte(cachedLimits), &limits); err == nil {
			return &limits, nil
		}
	}

	// Cache miss or error, fetch from DB
	limits, err := s.fetchTenantLimitsFromDB(tenantID)
	if err != nil {
		return nil, err
	}

	// Cache the limits with 5-minute TTL
	limitsJSON, err := json.Marshal(limits)
	if err == nil {
		_ = s.redis.Set(ctx, cacheKey, limitsJSON, 5*time.Minute)
	}

	return limits, nil
}

// RefreshTenantLimits refreshes the cached limits for a tenant
func (s *FeatureGatingService) RefreshTenantLimits(ctx context.Context, tenantID uint) error {
	cacheKey := fmt.Sprintf("tenant_limits:%d", tenantID)

	// Delete the cached limits
	if err := s.redis.Delete(ctx, cacheKey); err != nil {
		// Log error but don't fail - cache deletion failures are not critical
		return fmt.Errorf("failed to delete cached limits: %w", err)
	}

	return nil
}

// canCreateBranchFromDB checks if a tenant can create a branch by querying the database
func (s *FeatureGatingService) canCreateBranchFromDB(ctx context.Context, tenantID uint, maxBranches int) (bool, error) {
	// TODO: Implement actual GORM query based on database schema
	// Query should count branches for the tenant and compare with maxBranches
	// Example query:
	/*
		var count int64
		if err := s.db.WithContext(ctx).
			Model(&models.Branch{}).
			Where("tenant_id = ? AND status != ?", tenantID, "deleted").
			Count(&count).Error; err != nil {
			return false, err
		}
		if count >= int64(maxBranches) {
			return false, ErrLimitReached
		}
	*/

	// Placeholder implementation - always return true
	return true, nil
}

// canCreateStaffFromDB checks if a tenant can create a staff member by querying the database
func (s *FeatureGatingService) canCreateStaffFromDB(ctx context.Context, tenantID uint, maxStaff int) (bool, error) {
	// TODO: Implement actual GORM query based on database schema
	// Query should count staff (users with barber/staff roles) for the tenant
	// Example query:
	/*
		var count int64
		if err := s.db.WithContext(ctx).
			Model(&models.User{}).
			Joins("JOIN roles ON users.role_id = roles.id").
			Where("users.tenant_id = ? AND users.status != ? AND (roles.name = ? OR roles.name = ?)",
				tenantID, "deleted", "barber", "staff").
			Count(&count).Error; err != nil {
			return false, err
		}
		if count >= int64(maxStaff) {
			return false, ErrLimitReached
		}
	*/

	// Placeholder implementation - always return true
	return true, nil
}

// fetchTenantLimitsFromDB fetches tenant limits from the database
func (s *FeatureGatingService) fetchTenantLimitsFromDB(tenantID uint) (*TenantLimits, error) {
	// TODO: Implement actual GORM query based on database schema
	// Query should:
	// 1. Get tenant's active subscription
	// 2. Get the subscription plan
	// 3. Parse plan features (max_branches, max_staff, feature flags)
	// 4. Determine expiration date from subscription
	// Example query:
	/*
		var tenant models.Tenant
		if err := s.db.
			Preload("SubscriptionPlan").
			Where("id = ?", tenantID).
			First(&tenant).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errors.New("tenant not found")
			}
			return nil, err
		}

		// Get active subscription
		var subscription models.TenantSubscription
		if err := s.db.
			Where("tenant_id = ? AND status = ?", tenantID, "active").
			Order("end_date DESC").
			First(&subscription).Error; err != nil {
			// No active subscription - return default free tier limits
			return &TenantLimits{
				MaxBranches: 1,
				MaxStaff:    3,
				Features:    []Feature{FeatureQueueManagement},
				PlanID:      0,
				ExpiresAt:   time.Time{},
			}, nil
		}

		// Parse plan features
		var features []Feature
		var maxBranches, maxStaff int

		for _, planFeature := range tenant.SubscriptionPlan.Features {
			switch planFeature.FeatureKey {
			case "branches":
				if planFeature.LimitValue == "unlimited" {
					maxBranches = 0
				} else if val, err := strconv.Atoi(planFeature.LimitValue); err == nil {
					maxBranches = val
				}
			case "staff":
				if planFeature.LimitValue == "unlimited" {
					maxStaff = 0
				} else if val, err := strconv.Atoi(planFeature.LimitValue); err == nil {
					maxStaff = val
				}
			case FeatureAdvancedReports:
				if planFeature.LimitValue == "true" {
					features = append(features, FeatureAdvancedReports)
				}
			case FeatureInventoryTransfer:
				if planFeature.LimitValue == "true" {
					features = append(features, FeatureInventoryTransfer)
				}
			case FeatureMultiCurrency:
				if planFeature.LimitValue == "true" {
					features = append(features, FeatureMultiCurrency)
				}
			case FeatureLoyaltyProgram:
				if planFeature.LimitValue == "true" {
					features = append(features, FeatureLoyaltyProgram)
				}
			case FeatureQueueManagement:
				if planFeature.LimitValue == "true" {
					features = append(features, FeatureQueueManagement)
				}
			}
		}

		return &TenantLimits{
			MaxBranches: maxBranches,
			MaxStaff:    maxStaff,
			Features:    features,
			PlanID:      subscription.PlanID,
			ExpiresAt:   subscription.EndDate,
		}, nil
	*/

	// Placeholder implementation - return default limits
	return &TenantLimits{
		MaxBranches: 1,
		MaxStaff:    3,
		Features:    []Feature{FeatureQueueManagement},
		PlanID:      0,
		ExpiresAt:   time.Time{},
	}, nil
}
