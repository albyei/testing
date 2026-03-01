package controllers

import (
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
	db := middleware.GetDB(c)

	branchIDStr := c.Query("branch_id")
	branchID, _ := strconv.ParseUint(branchIDStr, 10, 32)

	customerIDStr := c.Query("customer_id")
	var customerID *uint
	if customerIDStr != "" {
		cid, _ := strconv.ParseUint(customerIDStr, 10, 32)
		cidUint := uint(cid)
		customerID = &cidUint
	}

	cart, err := ctrl.transactionService.
		WithDB(db).
		CreateCart(claims.TenantID, uint(branchID), &claims.UserID, customerID)

	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	c.JSON(201, gin.H{"data": cart})
}

// GetCart returns cart details
func (ctrl *CartController) GetCart(c *gin.Context) {
	cartIDStr := c.Param("id")
	cartID, _ := strconv.ParseUint(cartIDStr, 10, 32)

	db := middleware.GetDB(c)
	cart, err := ctrl.transactionService.WithDB(db).GetCart(uint(cartID))

	if err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{"data": cart})
}

// AddItem adds item to cart
func (ctrl *CartController) AddItem(c *gin.Context) {
	var req dto.AddCartItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	// Get price and HPP from service/product
	var price, hpp float64
	if req.ItemType == "service" {
		var service models.Service
		if err := db.Where("tenant_id = ? AND branch_id = ? AND id = ?",
			claims.TenantID, req.BranchID, req.ItemID).First(&service).Error; err != nil {
			c.JSON(404, gin.H{"error": "service not found"})
			return
		}
		price = service.Price
		hpp = 0 // Services have no HPP
	} else {
		var product models.Product
		if err := db.Where("tenant_id = ? AND id = ?",
			claims.TenantID, req.ItemID).First(&product).Error; err != nil {
			c.JSON(404, gin.H{"error": "product not found"})
			return
		}
		price = product.SellingPrice
		// Get HPP from inventory
		var inventory models.Inventory
		db.Where("tenant_id = ? AND branch_id = ? AND product_id = ?",
			claims.TenantID, req.BranchID, req.ItemID).First(&inventory)
		hpp = inventory.HPP
	}

	item, err := ctrl.transactionService.WithDB(db).AddToCart(
		req.CartID, req.ItemType, req.ItemID, req.Quantity, price, hpp, req.Discount)

	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	c.JSON(201, gin.H{"data": item})
}

// RemoveItem removes item from cart
func (ctrl *CartController) RemoveItem(c *gin.Context) {
	var req dto.RemoveCartItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	db := middleware.GetDB(c)
	if err := ctrl.transactionService.WithDB(db).RemoveFromCart(req.CartItemID); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{"message": "Item removed from cart"})
}

// UpdateItem updates cart item quantity and/or discount
func (ctrl *CartController) UpdateItem(c *gin.Context) {
	var req dto.UpdateCartItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	db := middleware.GetDB(c)
	item, err := ctrl.transactionService.WithDB(db).UpdateCartItem(req.CartItemID, req.Quantity, req.Discount)

	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{"data": item})
}

// Checkout processes cart checkout
func (ctrl *CartController) Checkout(c *gin.Context) {
	var req dto.CheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	transaction, err := ctrl.transactionService.WithDB(db).CheckoutCart(
		req.CartID, req.CustomerID, req.CustomerName, req.PaymentMethod, req.Notes, claims.UserID)

	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	c.JSON(201, gin.H{"data": transaction})
}

// GetReceipt returns receipt for transaction
func (ctrl *CartController) GetReceipt(c *gin.Context) {
	transactionIDStr := c.Param("id")
	transactionID, _ := strconv.ParseUint(transactionIDStr, 10, 32)

	db := middleware.GetDB(c)
	receipt, err := ctrl.transactionService.WithDB(db).GenerateReceipt(uint(transactionID))

	if err != nil {
		c.JSON(404, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{"data": receipt})
}
