package controllers

import (
	"context"
	"net/http"
	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/services"
	"trimly/internal/utils"

	"github.com/gin-gonic/gin"

	"log"
	"strconv"
)

type TransactionController struct {
    TransactionService *services.TransactionService   // ← FIELD INI WAJIB ADA
}
func NewTransactionController(transactionService *services.TransactionService) *TransactionController {
    return &TransactionController{TransactionService: transactionService}
}

func (ctrl *TransactionController) Create(c *gin.Context) {
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

    branchIDStr := c.Query("branch_id")
    if branchIDStr == "" {
        c.JSON(http.StatusBadRequest, gin.H{"error": "branch_id diperlukan sebagai query parameter"})
        return
    }

    branchID, err := strconv.ParseUint(branchIDStr, 10, 32)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "branch_id tidak valid (harus angka)"})
        return
    }

    var req dto.CreateTransactionRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        log.Printf("[Transaction Create] BINDING ERROR: %v", err) // tambah log untuk debug
        utils.RespondValidationError(c, err)
        return
    }
    ctx := context.WithValue(
    context.Background(),
    common.ClaimsContextKey,
    claims,
)


    // Panggil service dengan branchID
    transaction, err := ctrl.TransactionService.CreateTransaction(
        ctx,
        claims.TenantID,
        uint(branchID),
        req,
        claims.UserID,         
    )
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
        return
    }

    c.JSON(http.StatusCreated, gin.H{
        "message": "Transaksi berhasil dibuat",
        "data":    transaction,
    })
}

// GetList returns transactions with filters and pagination
func (ctrl *TransactionController) GetList(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	// Query parameters
	branchIDStr := c.Query("branch_id")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	status := c.Query("status")
	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "10")

	page, _ := strconv.Atoi(pageStr)
	limit, _ := strconv.Atoi(limitStr)
	offset := (page - 1) * limit

	var transactions []models.Transaction
	var total int64

	query := db.Model(&models.Transaction{}).
		Where("tenant_id = ?", claims.TenantID)

	// Apply filters
	if branchIDStr != "" {
		branchID, _ := strconv.ParseUint(branchIDStr, 10, 32)
		query = query.Where("branch_id = ?", uint(branchID))
	}
	if startDate != "" {
		query = query.Where("created_at >= ?", startDate)
	}
	if endDate != "" {
		query = query.Where("created_at <= ?", endDate)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}

	// Count total
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Get transactions with relations
	if err := query.
		Preload("Items").
		Preload("Barbers").
		Preload("Payments").
		Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&transactions).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  transactions,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// GetByID returns transaction details by ID
func (ctrl *TransactionController) GetByID(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid transaction ID"})
		return
	}

	var transaction models.Transaction
	if err := db.
		Where("id = ? AND tenant_id = ?", uint(id), claims.TenantID).
		Preload("Items").
		Preload("Items.Service").
		Preload("Items.Product").
		Preload("Barbers").
		Preload("Barbers.User").
		Preload("Payments").
		First(&transaction).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Transaction not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": transaction})
}

// GenerateReceipt generates receipt for transaction
func (ctrl *TransactionController) GenerateReceipt(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid transaction ID"})
		return
	}

	receipt, err := ctrl.TransactionService.GenerateReceipt(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": receipt})
}

// ===== REFUND & VOID =====

// VoidTransaction voids a transaction and restores inventory
func (ctrl *TransactionController) VoidTransaction(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	transactionIDStr := c.Param("id")
	transactionID, _ := strconv.ParseUint(transactionIDStr, 10, 32)

	var req dto.VoidRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	transactionService := ctrl.TransactionService.WithDB(db)
	if err := transactionService.VoidTransaction(claims.TenantID, uint(transactionID), claims.UserID, req.Reason); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Transaction voided successfully"})
}

// RefundTransaction processes a refund for a transaction
func (ctrl *TransactionController) RefundTransaction(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	transactionIDStr := c.Param("id")
	transactionID, _ := strconv.ParseUint(transactionIDStr, 10, 32)

	var req dto.RefundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	transactionService := ctrl.TransactionService.WithDB(db)
	if err := transactionService.RefundTransaction(claims.TenantID, uint(transactionID), claims.UserID, req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Refund processed successfully"})
}
