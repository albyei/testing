package controllers

import (
	"errors"
	"net/http"
	"strconv"
	"trimly/internal/dto"
	"trimly/internal/models"
	"trimly/internal/utils"
	"trimly/pkg/database"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type SuperAdminController struct{}

func NewSuperAdminController() *SuperAdminController {
	return &SuperAdminController{}
}

// GetPublicPlans returns active subscription plans for public access (during registration)
func (ctrl *SuperAdminController) GetPublicPlans(c *gin.Context) {
	var plans []models.SubscriptionPlan
	if err := database.DB.Where("status = ?", "active").Find(&plans).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch plans"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": plans,
	})
}

// ValidatePlanForRegistration validates a subscription plan for tenant registration
func (ctrl *SuperAdminController) ValidatePlanForRegistration(planID uint) (*models.SubscriptionPlan, error) {
	var plan models.SubscriptionPlan
	if err := database.DB.Where("id = ?", planID).First(&plan).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("subscription plan not found")
		}
		return nil, err
	}

	if plan.Status != "active" {
		return nil, errors.New("subscription plan is not active")
	}

	return &plan, nil
}

// CreateSubscriptionPlan creates a new subscription plan (SUPER_ADMIN only)
func (ctrl *SuperAdminController) CreateSubscriptionPlan(c *gin.Context) {
	var req dto.CreateSubscriptionPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	plan := models.SubscriptionPlan{
		Name:         req.Name,
		Description:  req.Description,
		PriceMonthly: req.PriceMonthly,
		PriceYearly:  req.PriceYearly,
		Status:       req.Status,
	}

	if err := database.DB.Create(&plan).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create subscription plan"})
		return
	}

	// Create features if provided
	for _, featureReq := range req.Features {
		feature := models.PlanFeature{
			PlanID:     plan.ID,
			FeatureKey:  featureReq.FeatureKey,
			DisplayName: featureReq.DisplayName,
			LimitValue:  featureReq.LimitValue,
			LimitType:   featureReq.LimitType,
		}
		database.DB.Create(&feature)
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Subscription plan created successfully",
		"data":    plan,
	})
}

// GetSubscriptionPlans returns all subscription plans (SUPER_ADMIN only)
func (ctrl *SuperAdminController) GetSubscriptionPlans(c *gin.Context) {
	var plans []models.SubscriptionPlan
	if err := database.DB.Find(&plans).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch plans"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": plans,
	})
}

// GetSubscriptionPlan returns a specific subscription plan (SUPER_ADMIN only)
func (ctrl *SuperAdminController) GetSubscriptionPlan(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid plan ID"})
		return
	}

	var plan models.SubscriptionPlan
	if err := database.DB.Preload("Features").First(&plan, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Subscription plan not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": plan,
	})
}

// UpdateSubscriptionPlan updates a subscription plan (SUPER_ADMIN only)
func (ctrl *SuperAdminController) UpdateSubscriptionPlan(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid plan ID"})
		return
	}

	var req dto.UpdateSubscriptionPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var plan models.SubscriptionPlan
	if err := database.DB.First(&plan, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Subscription plan not found"})
		return
	}

	// Update fields
	if req.Name != nil {
		plan.Name = *req.Name
	}
	if req.Description != nil {
		plan.Description = *req.Description
	}
	if req.PriceMonthly != nil {
		plan.PriceMonthly = *req.PriceMonthly
	}
	if req.PriceYearly != nil {
		plan.PriceYearly = *req.PriceYearly
	}
	if req.Status != nil {
		plan.Status = *req.Status
	}

	if err := database.DB.Save(&plan).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update subscription plan"})
		return
	}

	// Update features if provided
	if req.Features != nil {
		// Delete existing features
		database.DB.Where("plan_id = ?", plan.ID).Delete(&models.PlanFeature{})

		// Create new features
		for _, featureReq := range *req.Features {
			var featureKey, displayName, limitValue, limitType string
			if featureReq.ID != nil {
				// For existing features, use their current values
				var existing models.PlanFeature
				database.DB.First(&existing, *featureReq.ID)
				featureKey = existing.FeatureKey
				displayName = existing.DisplayName
				limitValue = existing.LimitValue
				limitType = existing.LimitType
			} else {
				// For new features, use request values
				if featureReq.FeatureKey != nil {
					featureKey = *featureReq.FeatureKey
				}
				if featureReq.DisplayName != nil {
					displayName = *featureReq.DisplayName
				}
				if featureReq.LimitValue != nil {
					limitValue = *featureReq.LimitValue
				}
				if featureReq.LimitType != nil {
					limitType = *featureReq.LimitType
				}
			}

			feature := models.PlanFeature{
				PlanID:     plan.ID,
				FeatureKey:  featureKey,
				DisplayName: displayName,
				LimitValue:  limitValue,
				LimitType:   limitType,
			}
			database.DB.Create(&feature)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Subscription plan updated successfully",
		"data":    plan,
	})
}

// UpdatePlanStatus updates the status of a subscription plan (SUPER_ADMIN only)
func (ctrl *SuperAdminController) UpdatePlanStatus(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid plan ID"})
		return
	}

	var req dto.UpdatePlanStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	result := database.DB.Model(&models.SubscriptionPlan{}).
		Where("id = ?", uint(id)).
		Update("status", req.Status)

	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update plan status"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Subscription plan status updated successfully",
	})
}

// DeleteSubscriptionPlan deletes a subscription plan (SUPER_ADMIN only)
func (ctrl *SuperAdminController) DeleteSubscriptionPlan(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid plan ID"})
		return
	}

	// Check if plan is in use
	var subscriptionCount int64
	database.DB.Model(&models.TenantSubscription{}).
		Where("plan_id = ? AND end_date >= ?", uint(id), utils.NowTime()).
		Count(&subscriptionCount)

	if subscriptionCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot delete plan with active subscriptions"})
		return
	}

	result := database.DB.Delete(&models.SubscriptionPlan{}, uint(id))

	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete subscription plan"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Subscription plan deleted successfully",
	})
}
