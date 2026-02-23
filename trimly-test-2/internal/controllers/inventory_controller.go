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

	"log"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type InventoryController struct {
	notificationService  *services.NotificationService
	inventoryService    *services.InventoryService
	inventoryCountService *services.InventoryCountService
}

func NewInventoryController(
	notificationService *services.NotificationService,
	inventoryService *services.InventoryService,
	inventoryCountService *services.InventoryCountService,
) *InventoryController {
	return &InventoryController{
		notificationService:  notificationService,
		inventoryService:    inventoryService,
		inventoryCountService: inventoryCountService,
	}
}

func (ctrl *InventoryController) List(c *gin.Context) {
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
    db := middleware.GetDB(c)

    branchIDStr := c.Query("branch_id")
    if branchIDStr != "" {
        branchID, err := strconv.ParseUint(branchIDStr, 10, 32)
        if err != nil {
            c.JSON(http.StatusBadRequest, gin.H{"error": "branch_id tidak valid"})
            return
        }
        var branch models.Branch
        if err := db.Where("id = ? AND tenant_id = ?", branchID, claims.TenantID).First(&branch).Error; err != nil {
            if err == gorm.ErrRecordNotFound {
                c.JSON(http.StatusForbidden, gin.H{"error": "Branch tidak ditemukan atau tidak punya akses"})
                return
            }
            c.JSON(http.StatusInternalServerError, gin.H{"error": "Kesalahan database"})
            return
        }
    }
    
    pageStr := c.DefaultQuery("page", "1")
    limitStr := c.DefaultQuery("limit", "10")

    page, _ := strconv.Atoi(pageStr)
    limit, _ := strconv.Atoi(limitStr)
    offset := (page - 1) * limit

    var inventories []models.Inventory
    var total int64

    // FIX UTAMA: Tambahkan Model di sini
    query := db.Model(&models.Inventory{}).  // ← WAJIB ADA
        Where("tenant_id = ?", claims.TenantID)

    if branchIDStr != "" {
        branchID, err := strconv.ParseUint(branchIDStr, 10, 32)
        if err != nil {
            c.JSON(http.StatusBadRequest, gin.H{"error": "branch_id tidak valid"})
            return
        }
        query = query.Where("branch_id = ?", branchID)
    }

    if err := query.Count(&total).Error; err != nil {
        log.Printf("[Inventory List] Count error: %v", err)
        c.JSON(http.StatusInternalServerError, gin.H{
            "error":  "Gagal menghitung total inventory",
            "detail": err.Error(),
        })
        return
    }

    if err := query.Limit(limit).Offset(offset).Order("updated_at desc").Find(&inventories).Error; err != nil {
        log.Printf("[Inventory List] Find error: %v", err)
        c.JSON(http.StatusInternalServerError, gin.H{
            "error":  "Gagal mengambil inventory",
            "detail": err.Error(),
        })
        return
    }

	// Gunakan DTO untuk response
	var responses []dto.InventoryResponse
	for _, inv := range inventories {
		responses = append(responses, dto.InventoryResponse{
			ID:        inv.ID,
			BranchID:  inv.BranchID,
			ProductID: inv.ProductID,
			Stock:     inv.Stock,
			HPP:       inv.HPP,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  responses,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// TransferStock transfers stock from one branch to another
func (ctrl *InventoryController) TransferStock(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.StockTransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.RespondValidationError(c, err)
		return
	}

	// Begin transaction
	tx := db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// Transfer stock using service
	err := ctrl.inventoryService.TransferStock(
		tx,
		claims.TenantID,
		req.SourceBranchID,
		req.DestBranchID,
		req.ProductID,
		req.Quantity,
		req.Note,
	)

	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	tx.Commit()
	c.JSON(http.StatusCreated, gin.H{"message": "Stock berhasil ditransfer"})
}

// CreateCount creates a new inventory count (stock opname)
func (ctrl *InventoryController) CreateCount(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.CreateInventoryCountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.RespondValidationError(c, err)
		return
	}

	// Create count using service
	count, details, err := ctrl.inventoryCountService.
		WithDB(db).
		CreateCount(db, claims.TenantID, req.BranchID, req.Notes, &claims.UserID)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat stock opname"})
		return
	}

	// Build response
	var detailResponses []dto.InventoryCountDetailResponse
	for _, d := range details {
		detailResponses = append(detailResponses, dto.InventoryCountDetailResponse{
			ID:             d.ID,
			InventoryCountID: d.InventoryCountID,
			ProductID:      d.ProductID,
			ExpectedStock:   d.ExpectedStock,
			ActualStock:     d.ActualStock,
			Variance:        d.Variance,
			Note:            d.Note,
		})
	}

	response := dto.InventoryCountResponse{
		ID:         count.ID,
		BranchID:   count.BranchID,
		CountDate:  count.CountDate.Format("2006-01-02"),
		Status:     count.Status,
		CountedBy:  count.CountedBy,
		ApprovedBy: count.ApprovedBy,
		ApprovedAt: func() *string {
			if count.ApprovedAt != nil {
				s := count.ApprovedAt.Format("2006-01-02 15:04:05")
				return &s
			}
			return nil
		}(),
		Notes:      count.Notes,
		CreatedAt:  count.CreatedAt.Format("2006-01-02 15:04:05"),
		Details:    detailResponses,
	}

	c.JSON(http.StatusCreated, response)
}

// ListCounts returns inventory counts with filters
func (ctrl *InventoryController) ListCounts(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	branchIDStr := c.Query("branch_id")
	status := c.Query("status")
	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "10")

	page, _ := strconv.Atoi(pageStr)
	limit, _ := strconv.Atoi(limitStr)

	var branchID *uint
	if branchIDStr != "" {
		id, _ := strconv.ParseUint(branchIDStr, 10, 32)
		bid := uint(id)
		branchID = &bid
	}

	counts, total, err := ctrl.inventoryCountService.
		WithDB(db).
		ListCounts(db, claims.TenantID, branchID, status, page, limit)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengambil daftar stock opname"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  counts,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// GetCount returns inventory count details
func (ctrl *InventoryController) GetCount(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID stock opname tidak valid"})
		return
	}

	count, details, err := ctrl.inventoryCountService.
		WithDB(db).
		GetCount(db, claims.TenantID, uint(id))

	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Stock opname tidak ditemukan"})
		return
	}

	// Get product names for details
	var productIDs []uint
	for _, d := range details {
		productIDs = append(productIDs, d.ProductID)
	}

	var products []models.Product
	db.Where("id IN ?", productIDs).Find(&products)
	productMap := make(map[uint]models.Product)
	for _, p := range products {
		productMap[p.ID] = p
	}

	// Build response
	var detailResponses []dto.InventoryCountDetailResponse
	for _, d := range details {
		detailResponses = append(detailResponses, dto.InventoryCountDetailResponse{
			ID:             d.ID,
			InventoryCountID: d.InventoryCountID,
			ProductID:      d.ProductID,
			ProductName:    productMap[d.ProductID].Name,
			ExpectedStock:   d.ExpectedStock,
			ActualStock:     d.ActualStock,
			Variance:        d.Variance,
			Note:            d.Note,
		})
	}

	response := dto.InventoryCountResponse{
		ID:         count.ID,
		BranchID:   count.BranchID,
		CountDate:  count.CountDate.Format("2006-01-02"),
		Status:     count.Status,
		CountedBy:  count.CountedBy,
		ApprovedBy: count.ApprovedBy,
		ApprovedAt: func() *string {
			if count.ApprovedAt != nil {
				s := count.ApprovedAt.Format("2006-01-02 15:04:05")
				return &s
			}
			return nil
		}(),
		Notes:      count.Notes,
		CreatedAt:  count.CreatedAt.Format("2006-01-02 15:04:05"),
		Details:    detailResponses,
	}

	c.JSON(http.StatusOK, response)
}

// UpdateCountDetails updates actual stock for specific products in a count
func (ctrl *InventoryController) UpdateCountDetails(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID stock opname tidak valid"})
		return
	}

	var req dto.UpdateCountDetailsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.RespondValidationError(c, err)
		return
	}

	// Update each detail
	for _, detailReq := range req.Details {
		err := ctrl.inventoryCountService.
			WithDB(db).
			UpdateDetail(db, claims.TenantID, uint(id), detailReq.ProductID, detailReq.ActualStock, detailReq.Note)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "Detail stock opname berhasil diperbarui"})
}

// ApproveCount approves an inventory count and adjusts stock
func (ctrl *InventoryController) ApproveCount(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID stock opname tidak valid"})
		return
	}

	err = ctrl.inventoryCountService.
		WithDB(db).
		ApproveCount(db, claims.TenantID, uint(id), claims.UserID)

	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Stock opname berhasil diapprove"})
}