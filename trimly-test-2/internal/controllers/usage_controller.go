package controllers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"trimly/internal/services"
)

// UsageController handles admin endpoints for usage management
type UsageController struct {
	featureGatingSvc  *services.FeatureGatingService
	usageTrackingSvc *services.UsageTrackingService
}

// NewUsageController creates a new UsageController instance
func NewUsageController(
	featureGatingSvc *services.FeatureGatingService,
	usageTrackingSvc *services.UsageTrackingService,
) *UsageController {
	return &UsageController{
		featureGatingSvc:  featureGatingSvc,
		usageTrackingSvc: usageTrackingSvc,
	}
}

// GetTenantUsage returns usage information for a tenant
// GET /api/v1/admin/tenants/:id/usage
func (ctrl *UsageController) GetTenantUsage(c *gin.Context) {
	tenantIDStr := c.Param("id")
	tenantID, err := strconv.ParseUint(tenantIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "invalid_tenant_id",
			"message": "Tenant ID must be a valid integer",
		})
		return
	}

	usage, err := ctrl.usageTrackingSvc.GetCurrentUsage(c.Request.Context(), uint(tenantID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed_to_get_usage",
			"message": "Failed to retrieve usage data",
		})
		return
	}

	limits, err := ctrl.featureGatingSvc.GetTenantLimits(c.Request.Context(), uint(tenantID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed_to_get_limits",
			"message": "Failed to retrieve plan limits",
		})
		return
	}

	// Calculate if over limit for branches
	branchesOverLimit := false
	if limits.MaxBranches > 0 && usage.BranchCount > limits.MaxBranches {
		branchesOverLimit = true
	}

	// Calculate if over limit for staff
	staffOverLimit := false
	if limits.MaxStaff > 0 && usage.StaffCount > limits.MaxStaff {
		staffOverLimit = true
	}

	// Calculate usage percentages
	branchesPercent := 0.0
	if limits.MaxBranches > 0 {
		branchesPercent = float64(usage.BranchCount) / float64(limits.MaxBranches) * 100
	}

	staffPercent := 0.0
	if limits.MaxStaff > 0 {
		staffPercent = float64(usage.StaffCount) / float64(limits.MaxStaff) * 100
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"tenant_id": tenantID,
			"usage": gin.H{
				"branch_count":    usage.BranchCount,
				"staff_count":     usage.StaffCount,
				"last_updated":    usage.LastUpdated.Format("2006-01-02 15:04:05"),
			},
			"limits": gin.H{
				"max_branches": limits.MaxBranches,
				"max_staff":     limits.MaxStaff,
				"features":      limits.Features,
				"plan_id":       limits.PlanID,
				"expires_at":     limits.ExpiresAt.Format("2006-01-02 15:04:05"),
			},
			"utilization": gin.H{
				"branches_percent": branchesPercent,
				"staff_percent":    staffPercent,
				"branches_over_limit": branchesOverLimit,
				"staff_over_limit":    staffOverLimit,
			},
			"over_limit": branchesOverLimit || staffOverLimit,
		},
	})
}

// RefreshTenantLimits refreshes cached limits for a tenant
// POST /api/v1/admin/tenants/:id/limits/refresh
func (ctrl *UsageController) RefreshTenantLimits(c *gin.Context) {
	tenantIDStr := c.Param("id")
	tenantID, err := strconv.ParseUint(tenantIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "invalid_tenant_id",
			"message": "Tenant ID must be a valid integer",
		})
		return
	}

	if err := ctrl.featureGatingSvc.RefreshTenantLimits(c.Request.Context(), uint(tenantID)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed_to_refresh_limits",
			"message": "Failed to refresh cached limits",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "limits_refreshed",
		"data": gin.H{
			"tenant_id": tenantID,
		},
	})
}

// SyncTenantUsage forces a sync of usage data from database
// POST /api/v1/admin/tenants/:id/usage/sync
func (ctrl *UsageController) SyncTenantUsage(c *gin.Context) {
	tenantIDStr := c.Param("id")
	tenantID, err := strconv.ParseUint(tenantIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "invalid_tenant_id",
			"message": "Tenant ID must be a valid integer",
		})
		return
	}

	usage, err := ctrl.usageTrackingSvc.SyncUsageFromDB(c.Request.Context(), uint(tenantID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed_to_sync_usage",
			"message": "Failed to sync usage from database",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "usage_synced",
		"data": gin.H{
			"tenant_id":  tenantID,
			"usage": gin.H{
				"branch_count": usage.BranchCount,
				"staff_count":  usage.StaffCount,
				"last_updated": usage.LastUpdated.Format("2006-01-02 15:04:05"),
			},
		},
	})
}

// GetAllTenantsUsage returns usage summary for all tenants
// GET /api/v1/admin/tenants/usage/summary
func (ctrl *UsageController) GetAllTenantsUsage(c *gin.Context) {
	// Get pagination params
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset := (page - 1) * limit

	// For now, return a placeholder response
	// In a real implementation, this would query the database
	// for all tenants and their usage/limits
	// This endpoint is meant for super admin dashboard

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"tenants": []gin.H{},
			"pagination": gin.H{
				"page":  page,
				"limit": limit,
				"offset": offset,
			},
		},
		"message": "This endpoint requires database query implementation for all tenants",
	})
}
