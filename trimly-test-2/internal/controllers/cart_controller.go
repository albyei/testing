package controllers

import (
	"net/http"
	"strconv"
	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/services"

	"github.com/gin-gonic/gin"
)

type CartController struct {
	transactionService *services.TransactionService
}

func NewCartController(transactionService *services.TransactionService) *CartController {
	return &CartController{
		transactionService: transactionService,
	}
}

// CreateCart creates a new cart
func (ctrl *CartController) CreateCart(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

	var req dto.CreateCartRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Get branch from claims
	var branch models.Branch
	if err := middleware.GetDB(c).First(&branch, req.BranchID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Branch not found"})
		return
	}

	// Create cart
	cart, err := ctrl.transactionService.CreateCart(claims.TenantID, req.BranchID, &claims.UserID, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": cart})
}

// AddItem adds item to cart
func (ctrl *CartController) AddItem(c *gin.Context) {
	var req dto.AddCartItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	item, err := ctrl.transactionService.AddToCart(req.CartID, req.ItemType, req.ItemID, req.Quantity, req.Price, 0, req.Discount)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": item})
}

// RemoveItem removes item from cart
func (ctrl *CartController) RemoveItem(c *gin.Context) {
	var req dto.RemoveCartItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err := ctrl.transactionService.RemoveFromCart(req.CartItemID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Item removed successfully"})
}

// GetCart returns cart with items
func (ctrl *CartController) GetCart(c *gin.Context) {
	cartIDStr := c.Param("id")
	cartID, err := strconv.ParseUint(cartIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid cart ID"})
		return
	}

	cart, err := ctrl.transactionService.GetCart(uint(cartID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": cart})
}

// Checkout processes cart checkout
func (ctrl *CartController) Checkout(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

	var req dto.CheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	transaction, err := ctrl.transactionService.CheckoutCart(req.CartID, req.CustomerID, req.CustomerName, req.PaymentMethod, req.Notes, claims.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": transaction})
}

// GenerateReceipt generates receipt for transaction
func (ctrl *CartController) GenerateReceipt(c *gin.Context) {
	transactionIDStr := c.Param("transactionId")
	transactionID, err := strconv.ParseUint(transactionIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid transaction ID"})
		return
	}

	receipt, err := ctrl.transactionService.GenerateReceipt(uint(transactionID))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": receipt})
}
