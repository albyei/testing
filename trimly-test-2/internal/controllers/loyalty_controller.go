package controllers

import (
	"strconv"
	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/services"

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
	customerIDStr := c.Query("customer_id")
	if customerIDStr == "" {
		c.JSON(400, gin.H{"error": "customer_id is required"})
		return
	}

	customerID, err := strconv.ParseUint(customerIDStr, 10, 32)
	if err != nil {
		c.JSON(400, gin.H{"error": "Invalid customer_id"})
		return
	}

	balance, err := ctrl.loyaltyService.
		WithDB(middleware.GetDB(c)).
		GetBalance(uint(customerID))

	if err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{"data": balance})
}

// GetHistory returns loyalty points transaction history
func (ctrl *LoyaltyController) GetHistory(c *gin.Context) {
	customerIDStr := c.Query("customer_id")
	if customerIDStr == "" {
		c.JSON(400, gin.H{"error": "customer_id is required"})
		return
	}

	customerID, err := strconv.ParseUint(customerIDStr, 10, 32)
	if err != nil {
		c.JSON(400, gin.H{"error": "Invalid customer_id"})
		return
	}

	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "10")
	page, _ := strconv.Atoi(pageStr)
	limit, _ := strconv.Atoi(limitStr)

	history, total, err := ctrl.loyaltyService.
		WithDB(middleware.GetDB(c)).
		GetHistory(uint(customerID), page, limit)

	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{
		"data":  history,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// RedeemPoints redeems loyalty points
func (ctrl *LoyaltyController) RedeemPoints(c *gin.Context) {
	var req dto.RedeemPointsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

	err := ctrl.loyaltyService.
		WithDB(middleware.GetDB(c)).
		RedeemPoints(req.CustomerID, req.Points, claims.UserID, "REDEEM", "Points redeemed by staff")

	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{"message": "Points redeemed successfully"})
}
