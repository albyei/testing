package controllers

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/services"
	"trimly/internal/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type StockMovementController struct {
	inventoryService *services.InventoryService
}

func NewStockMovementController(inventoryService *services.InventoryService) *StockMovementController {
	return &StockMovementController{
		inventoryService: inventoryService,
	}
}

func (ctrl *StockMovementController) Create(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.CreateStockMovementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("[StockMovement Create] Bind error: %v", err)
		utils.RespondValidationError(c, err)
		return
	}

	hpp := 0.0
	if req.HPP != nil {
		hpp = *req.HPP
	}

	// Begin transaction for atomic stock movement
	tx := db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			log.Printf("[StockMovement Create] Panic recovered: %v", r)
		}
	}()

	// Apply stock movement using the injected service
	err := ctrl.inventoryService.ApplyStockMovement(
		tx,
		claims.TenantID,
		req.BranchID,
		req.ProductID,
		req.Quantity,
		hpp,
		req.Type,
		req.Note,
		req.ReferenceType,
		req.ReferenceID,
		nil, // sourceBranchID - nil for manual movements
		nil, // destBranchID - nil for manual movements
	)

	if err != nil {
		if err := tx.Rollback().Error; err != nil && !errors.Is(err, gorm.ErrInvalidTransaction) {
			log.Printf("[StockMovement Create] Rollback error: %v", err)
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Commit transaction on success
	if err := tx.Commit().Error; err != nil {
		log.Printf("[StockMovement Create] Commit error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit stock movement"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Stock updated successfully"})
}

func (ctrl *StockMovementController) List(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c).Session(&gorm.Session{NewDB: true}) // Reset session to clear preload/order

	productIDStr := c.Query("product_id")
	branchIDStr := c.Query("branch_id")
	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "10")

	// Validate and parse pagination parameters
	page, err := strconv.Atoi(pageStr)
	if err != nil || page <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid page number"})
		return
	}

	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid limit number"})
		return
	}

	offset := (page - 1) * limit

	var movements []models.StockMovement
	var total int64

	query := db.Model(&models.StockMovement{}).
		Where("tenant_id = ?", claims.TenantID)

	if productIDStr != "" {
		productID, err := strconv.ParseUint(productIDStr, 10, 32)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid product_id parameter"})
			return
		}
		query = query.Where("product_id = ?", productID)
	}
	if branchIDStr != "" {
		branchID, err := strconv.ParseUint(branchIDStr, 10, 32)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid branch_id parameter"})
			return
		}
		query = query.Where("branch_id = ?", branchID)
	}

	if err := query.Count(&total).Error; err != nil { // Split Count and Find to isolate
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to count total movements"})
		return
	}

	if err := query.Limit(limit).Offset(offset).Order("created_at desc").Find(&movements).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to retrieve stock movements", "details": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  movements,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}
