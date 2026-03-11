package controllers

import (
	"fmt"
	"net/http"
	"strconv"
	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/services"
	"trimly/internal/utils"

	"github.com/gin-gonic/gin"
)

type LoyaltyController struct {
	loyaltyService *services.LoyaltyService
}

func NewLoyaltyController(loyaltyService *services.LoyaltyService) *LoyaltyController {
	return &LoyaltyController{
		loyaltyService: loyaltyService,
	}
}

// GetBalance returns customer loyalty points balance
func (ctrl *LoyaltyController) GetBalance(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	customerIDStr := c.Query("customer_id")
	if customerIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "customer_id is required"})
		return
	}

	customerID, err := strconv.ParseUint(customerIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid customer_id"})
		return
	}

	// Verify customer belongs to the user's tenant
	var customer models.Customer
	if err := db.Where("id = ? AND tenant_id = ?", uint(customerID), claims.TenantID).First(&customer).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Customer not found"})
		return
	}

	balance, err := ctrl.loyaltyService.
		WithDB(db).
		GetBalance(claims.TenantID, uint(customerID))

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get loyalty balance"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": balance})
}

// GetHistory returns loyalty points transaction history
func (ctrl *LoyaltyController) GetHistory(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	customerIDStr := c.Query("customer_id")
	if customerIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "customer_id is required"})
		return
	}

	customerID, err := strconv.ParseUint(customerIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid customer_id"})
		return
	}

	// Verify customer belongs to the user's tenant
	var customer models.Customer
	if err := db.Where("id = ? AND tenant_id = ?", uint(customerID), claims.TenantID).First(&customer).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Customer not found"})
		return
	}

	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "10")

	page, err := strconv.Atoi(pageStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid page parameter"})
		return
	}

	limit, err := strconv.Atoi(limitStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid limit parameter"})
		return
	}

	// Validate limit is between 1-100, default to 10 if outside range
	if limit < 1 || limit > 100 {
		limit = 10
	}

	history, total, err := ctrl.loyaltyService.
		WithDB(db).
		GetHistory(uint(customerID), page, limit)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get loyalty history"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  history,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// RedeemPoints redeems loyalty points
func (ctrl *LoyaltyController) RedeemPoints(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.RedeemPointsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.RespondValidationError(c, err)
		return
	}

	// Verify customer belongs to the user's tenant
	var customer models.Customer
	if err := db.Where("id = ? AND tenant_id = ?", req.CustomerID, claims.TenantID).First(&customer).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Customer not found"})
		return
	}

	err := ctrl.loyaltyService.
		WithDB(db).
		RedeemPoints(claims.TenantID, req.CustomerID, req.Points, claims.UserID, "REDEEM", "Points redeemed by staff")

	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Points redeemed successfully"})
}

// ===== TIER BENEFITS =====

// GetAllTierBenefits returns benefits for all loyalty tiers
func (ctrl *LoyaltyController) GetAllTierBenefits(c *gin.Context) {
	loyaltyService := ctrl.loyaltyService

	benefits := loyaltyService.GetAllTierBenefits()

	c.JSON(http.StatusOK, gin.H{"data": benefits})
}

// GetTierDiscount returns discount percentage for a customer
func (ctrl *LoyaltyController) GetTierDiscount(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	customerIDStr := c.Query("customer_id")
	if customerIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "customer_id is required"})
		return
	}

	customerID, err := strconv.ParseUint(customerIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid customer_id"})
		return
	}

	loyaltyService := ctrl.loyaltyService.WithDB(db)
	discountPercent, err := loyaltyService.GetTierDiscount(claims.TenantID, uint(customerID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"discount_percent": discountPercent,
		"message": fmt.Sprintf("Customer gets %.0f%% discount", discountPercent),
	})
}

// ProcessBirthdayReward processes birthday reward points for a customer
func (ctrl *LoyaltyController) ProcessBirthdayReward(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	customerIDStr := c.Param("customer_id")
	customerID, _ := strconv.ParseUint(customerIDStr, 10, 32)

	loyaltyService := ctrl.loyaltyService.WithDB(db)
	if err := loyaltyService.ProcessBirthdayReward(claims.TenantID, uint(customerID), claims.UserID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Birthday reward processed successfully"})
}

// CheckCanBookWithoutDeposit checks if customer can book without deposit
func (ctrl *LoyaltyController) CheckCanBookWithoutDeposit(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	customerIDStr := c.Query("customer_id")
	if customerIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "customer_id is required"})
		return
	}

	customerID, err := strconv.ParseUint(customerIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid customer_id"})
		return
	}

	loyaltyService := ctrl.loyaltyService.WithDB(db)
	canBookWithoutDeposit, err := loyaltyService.CheckCanBookWithoutDeposit(claims.TenantID, uint(customerID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"can_book_without_deposit": canBookWithoutDeposit,
	})
}
