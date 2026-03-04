package controllers

import (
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
