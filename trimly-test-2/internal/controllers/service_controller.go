// internal/controllers/service_controller.go
package controllers

import (
	"log"
	"net/http"
	"strconv"

	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/utils"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ServiceController struct{}

// CreateService → POST /api/v1/services
func (ctrl *ServiceController) CreateService(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.CreateServiceRequest
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		utils.RespondValidationError(c, err)
		return
	}

	// Buat session baru untuk hindari kontaminasi dari query sebelumnya
	createDB := db.Session(&gorm.Session{NewDB: true})

	service := &models.Service{
		TenantID:        claims.TenantID,
		BranchID:        req.BranchID,
		Name:            req.Name,
		Description:     req.Description,
		Price:           req.Price,
		DurationMinutes: req.DurationMinutes,
		Status:          models.StatusActive,
	}

	if req.Status != "" {
		service.Status = req.Status
	}

	log.Printf("Creating service: %+v", service)

	// Insert dengan omit associations + session clean
	if err := createDB.Omit(clause.Associations).Create(service).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  "Gagal membuat layanan",
			"detail": err.Error(),
		})
		return
	}

	// Service sekarang sudah punya ID, created_at, updated_at yang terisi otomatis
	c.JSON(http.StatusCreated, gin.H{
		"message": "Layanan berhasil dibuat",
		"data":    service,
	})
}
// ListServices → GET /api/v1/services
func (ctrl *ServiceController) ListServices(c *gin.Context) {
	db := middleware.GetDB(c)
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

	// Query user dengan session terpisah
	userSession := db.Session(&gorm.Session{NewDB: true})
	var user models.User
	if err := userSession.Preload("Role").Where("id = ?", claims.UserID).First(&user).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memuat informasi pengguna"})
		return
	}

	// Session clean untuk services
	serviceDB := db.Session(&gorm.Session{NewDB: true})

	var services []models.Service

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	search := c.Query("search")
	branchID := c.Query("branch_id")
	status := c.DefaultQuery("status", models.StatusActive)

	query := serviceDB.Table("services").
		Where("tenant_id = ? AND status = ?", claims.TenantID, status)

	if search != "" {
		query = query.Where("name ILIKE ? OR description ILIKE ?", "%"+search+"%", "%"+search+"%")
	}
	if branchID != "" {
		query = query.Where("branch_id = ?", branchID)
	}

	if user.Role.Name != "Owner" && user.BranchID != nil {
		query = query.Where("branch_id = ?", user.BranchID)
	}

	var total int64
	query.Count(&total)

	err := query.
		Omit(clause.Associations).
		Order("name ASC").
		Limit(limit).
		Offset((page-1)*limit).
		Find(&services).Error

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  "Gagal mengambil daftar layanan",
			"detail": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Berhasil",
		"data":    services,
		"meta": gin.H{
			"total": total,
			"page":  page,
			"limit": limit,
		},
	})
}

// GetService → GET /api/v1/services/:id
func (ctrl *ServiceController) GetService(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID layanan tidak valid"})
		return
	}

	var service models.Service
	if err := db.Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", id, claims.TenantID).First(&service).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Layanan tidak ditemukan atau tidak memiliki akses"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Kesalahan database"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": service,
	})
}

// UpdateService → PATCH /api/v1/services/:id
func (ctrl *ServiceController) UpdateService(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID layanan tidak valid"})
		return
	}

	var req dto.UpdateServiceRequest
	if err := c.ShouldBindBodyWith(&req, binding.JSON); err != nil {
		utils.RespondValidationError(c, err)
		return
	}

	// Buat session baru untuk hindari kontaminasi dari middleware
	updateDB := db.Session(&gorm.Session{NewDB: true})

	var service models.Service
	if err := updateDB.Table("services").
		Where("id = ? AND tenant_id = ?", id, claims.TenantID).
		First(&service).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Layanan tidak ditemukan atau tidak memiliki akses"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Kesalahan database"})
		return
	}

	// Update field
	if req.Name != nil {
		service.Name = *req.Name
	}
	if req.Description != nil {
		service.Description = *req.Description
	}
	if req.Price != nil {
		service.Price = *req.Price
	}
	if req.DurationMinutes != nil {
		service.DurationMinutes = *req.DurationMinutes
	}
	if req.Status != nil {
		service.Status = *req.Status
	}

	// Save dengan session yang sama
	if err := updateDB.Save(&service).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memperbarui layanan"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Layanan berhasil diperbarui",
		"data":    service,
	})
}

// DeleteService → DELETE /api/v1/services/:id
func (ctrl *ServiceController) DeleteService(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID layanan tidak valid"})
		return
	}

	// Buat session baru agar tidak terkontaminasi dari middleware
	deleteDB := db.Session(&gorm.Session{NewDB: true})

	result := deleteDB.Table("services").
		Where("id = ? AND tenant_id = ?", id, claims.TenantID).
		Delete(&models.Service{})

	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menghapus layanan", "detail": result.Error.Error()})
		return
	}

	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Layanan tidak ditemukan atau tidak memiliki akses"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Layanan berhasil dihapus",
	})
}