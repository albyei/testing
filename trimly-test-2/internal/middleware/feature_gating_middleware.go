package middleware

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"trimly/internal/models"
	"trimly/internal/services"
)

// FeatureGatingMiddleware handles subscription-based feature access control at HTTP layer
type FeatureGatingMiddleware struct {
	service *services.FeatureGatingService
}

// NewFeatureGatingMiddleware creates a new FeatureGatingMiddleware instance
func NewFeatureGatingMiddleware(service *services.FeatureGatingService) *FeatureGatingMiddleware {
	return &FeatureGatingMiddleware{
		service: service,
	}
}

// RequireFeature returns a gin.HandlerFunc that checks if the tenant has access to a specific feature
func (m *FeatureGatingMiddleware) RequireFeature(feature services.Feature) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, exists := c.Get("tenant_id")
		if !exists {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "internal_server_error",
				"message": "Tenant ID not found in context",
			})
			c.Abort()
			return
		}

		tenantIDUint, ok := tenantID.(uint)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "internal_server_error",
				"message": "Invalid tenant ID type in context",
			})
			c.Abort()
			return
		}

		hasAccess, err := m.service.HasFeatureAccess(c.Request.Context(), tenantIDUint, feature)
		if err != nil {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "feature_not_available",
				"message": "Your subscription plan does not include this feature",
				"details": gin.H{
					"feature": string(feature),
				},
			})
			c.Abort()
			return
		}

		if !hasAccess {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "feature_not_available",
				"message": "Your subscription plan does not include this feature",
				"details": gin.H{
					"feature": string(feature),
				},
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// CheckBranchLimit returns a gin.HandlerFunc that checks if the tenant can create another branch
// Only applies to POST requests
func (m *FeatureGatingMiddleware) CheckBranchLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skip check for non-POST requests
		if c.Request.Method != http.MethodPost {
			c.Next()
			return
		}

		tenantID, exists := c.Get("tenant_id")
		if !exists {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "internal_server_error",
				"message": "Tenant ID not found in context",
			})
			c.Abort()
			return
		}

		tenantIDUint, ok := tenantID.(uint)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "internal_server_error",
				"message": "Invalid tenant ID type in context",
			})
			c.Abort()
			return
		}

		canCreate, err := m.service.CanCreateBranch(c.Request.Context(), tenantIDUint)
		if err != nil {
			// Check if the error is specifically due to limit being reached
			if err == services.ErrLimitReached {
				// Get current branch count and limit for error response
				currentCount, limit := m.getBranchCountAndLimit(c.Request.Context(), tenantIDUint)

				c.JSON(http.StatusForbidden, gin.H{
					"error": "limit_reached",
					"message": "You have reached the maximum number of branches for your plan",
					"details": gin.H{
						"current":     currentCount,
						"limit":       limit,
						"upgrade_link": "/plans/upgrade",
					},
				})
				c.Abort()
				return
			}

			// Other errors
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "internal_server_error",
				"message": "Failed to check branch limit",
			})
			c.Abort()
			return
		}

		if !canCreate {
			// Get current branch count and limit for error response
			currentCount, limit := m.getBranchCountAndLimit(c.Request.Context(), tenantIDUint)

			c.JSON(http.StatusForbidden, gin.H{
				"error": "limit_reached",
				"message": "You have reached the maximum number of branches for your plan",
				"details": gin.H{
					"current":     currentCount,
					"limit":       limit,
					"upgrade_link": "/plans/upgrade",
				},
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// CheckStaffLimit returns a gin.HandlerFunc that checks if the tenant can create another staff member
// Only applies to POST requests
func (m *FeatureGatingMiddleware) CheckStaffLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Skip check for non-POST requests
		if c.Request.Method != http.MethodPost {
			c.Next()
			return
		}

		tenantID, exists := c.Get("tenant_id")
		if !exists {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "internal_server_error",
				"message": "Tenant ID not found in context",
			})
			c.Abort()
			return
		}

		tenantIDUint, ok := tenantID.(uint)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "internal_server_error",
				"message": "Invalid tenant ID type in context",
			})
			c.Abort()
			return
		}

		canCreate, err := m.service.CanCreateStaff(c.Request.Context(), tenantIDUint)
		if err != nil {
			// Check if the error is specifically due to limit being reached
			if err == services.ErrLimitReached {
				// Get current staff count and limit for error response
				currentCount, limit := m.getStaffCountAndLimit(c.Request.Context(), tenantIDUint)

				c.JSON(http.StatusForbidden, gin.H{
					"error": "limit_reached",
					"message": "You have reached the maximum number of staff for your plan",
					"details": gin.H{
						"current":     currentCount,
						"limit":       limit,
						"upgrade_link": "/plans/upgrade",
					},
				})
				c.Abort()
				return
			}

			// Other errors
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "internal_server_error",
				"message": "Failed to check staff limit",
			})
			c.Abort()
			return
		}

		if !canCreate {
			// Get current staff count and limit for error response
			currentCount, limit := m.getStaffCountAndLimit(c.Request.Context(), tenantIDUint)

			c.JSON(http.StatusForbidden, gin.H{
				"error": "limit_reached",
				"message": "You have reached the maximum number of staff for your plan",
				"details": gin.H{
					"current":     currentCount,
					"limit":       limit,
					"upgrade_link": "/plans/upgrade",
				},
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// getBranchCountAndLimit retrieves the current branch count and the limit for a tenant
func (m *FeatureGatingMiddleware) getBranchCountAndLimit(ctx context.Context, tenantID uint) (int, int) {
	limits, err := m.service.GetTenantLimits(ctx, tenantID)
	if err != nil {
		return 0, 0
	}

	if limits.MaxBranches <= 0 {
		// Unlimited - return 0 limit
		return 0, 0
	}

	// Get database from service
	db := m.service.GetDB()

	// Count current branches for the tenant
	var count int64
	if err := db.WithContext(ctx).
		Model(&models.Branch{}).
		Where("tenant_id = ? AND status != ?", tenantID, "deleted").
		Count(&count).Error; err != nil {
		return 0, limits.MaxBranches
	}

	return int(count), limits.MaxBranches
}

// getStaffCountAndLimit retrieves the current staff count and the limit for a tenant
func (m *FeatureGatingMiddleware) getStaffCountAndLimit(ctx context.Context, tenantID uint) (int, int) {
	limits, err := m.service.GetTenantLimits(ctx, tenantID)
	if err != nil {
		return 0, 0
	}

	if limits.MaxStaff <= 0 {
		// Unlimited - return 0 limit
		return 0, 0
	}

	// Get database from service
	db := m.service.GetDB()

	// Count current staff (users with barber/staff roles) for the tenant
	var count int64
	if err := db.WithContext(ctx).
		Model(&models.User{}).
		Where("tenant_id = ? AND status != ?", tenantID, "deleted").
		Where("role_id IN (SELECT id FROM roles WHERE name IN (?))", []string{"barber", "staff"}).
		Count(&count).Error; err != nil {
		return 0, limits.MaxStaff
	}

	return int(count), limits.MaxStaff
}
