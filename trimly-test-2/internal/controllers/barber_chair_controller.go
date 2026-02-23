package controllers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type BarberChairController struct{}

// Create
func (ctrl *BarberChairController) Create(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	tenantID := claims.TenantID
	db := middleware.GetDB(c)

	var req dto.CreateBarberChairRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.RespondValidationError(c, err)
		return
	}

	// Validasi branch milik tenant
	var branch models.Branch
	if err := db.Where("id = ? AND tenant_id = ?", req.BranchID, tenantID).First(&branch).Error; err != nil {
		utils.RespondError(c, http.StatusBadRequest, "Branch not found or not owned by your tenant")
		return
	}

	// Cek unique chair_number per branch (bypass tenant scope)
	var existing int64
	db.Session(&gorm.Session{NewDB: true}).
		Model(&models.BarberChair{}).
		Where("tenant_id = ? AND branch_id = ? AND chair_number = ?", tenantID, req.BranchID, req.ChairNumber).
		Count(&existing)

	if existing > 0 {
		utils.RespondError(c, http.StatusBadRequest, "Chair number already exists in this branch")
		return
	}

	chair := models.BarberChair{
		TenantID:    tenantID,
		BranchID:    req.BranchID,
		ChairNumber: req.ChairNumber,
		Status:      models.StatusActive,
	}

	if err := db.Create(&chair).Error; err != nil {
		utils.RespondError(c, http.StatusInternalServerError, "Failed to create barber chair: "+err.Error())
		return
	}

	// Preload branch
	db.Preload("Branch", "tenant_id = ?", tenantID).First(&chair)
	c.JSON(http.StatusCreated, dto.ToBarberChairResponse(chair))
}

// List
func (ctrl *BarberChairController) List(c *gin.Context) {
	db := middleware.GetDB(c)
	tenantID := c.GetUint(middleware.TenantIDKey) // ini dari middleware, pastikan ada

	branchIDStr := c.Query("branch_id")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	offset := (page - 1) * limit

	// Selalu tambahkan filter tenant_id secara eksplisit
	query := db.Where("tenant_id = ?", tenantID).
		Offset(offset).
		Limit(limit)

	if branchIDStr != "" {
		branchID, err := strconv.ParseUint(branchIDStr, 10, 32)
		if err == nil {
			query = query.Where("branch_id = ?", branchID)
		}
	}

	var chairs []models.BarberChair
	if err := query.Find(&chairs).Error; err != nil {
		utils.RespondError(c, http.StatusInternalServerError, "Failed to fetch barber chairs: "+err.Error())
		return
	}

	// Preload Branch dengan bypass scope global (seperti saran sebelumnya)
	preloadDB := db.Session(&gorm.Session{NewDB: true})
	for i := range chairs {
		preloadDB.Model(&chairs[i]).
			Preload("Branch", "tenant_id = ?", tenantID).
			Association("Branch").
			Find(&chairs[i].Branch)
	}

	// Hitung total (juga filter tenant_id)
	var total int64
	db.Model(&models.BarberChair{}).
		Where("tenant_id = ?", tenantID).
		Count(&total)

	var responses []dto.BarberChairResponse
	for _, chair := range chairs {
		responses = append(responses, dto.ToBarberChairResponse(chair))
	}

	c.JSON(http.StatusOK, gin.H{
		"data":   responses,
		"page":   page,
		"limit":  limit,
		"total":  total,
	})
}

// GetByID
func (ctrl *BarberChairController) GetByID(c *gin.Context) {
	db := middleware.GetDB(c)
	tenantID := c.GetUint(middleware.TenantIDKey)
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		utils.RespondError(c, http.StatusBadRequest, "Invalid ID")
		return
	}

	var chair models.BarberChair
	if err := db.Where("id = ? AND tenant_id = ?", id, tenantID).
		Preload("Branch").
		First(&chair).Error; err != nil {

		if err == gorm.ErrRecordNotFound {
			utils.RespondError(c, http.StatusNotFound, "Barber chair not found or not owned by your tenant")
		} else {
			utils.RespondError(c, http.StatusInternalServerError, "Failed to fetch barber chair: "+err.Error())
		}
		return
	}

	c.JSON(http.StatusOK, dto.ToBarberChairResponse(chair))
}

// Update (menggunakan raw SQL untuk menghindari bug GORM PostgreSQL)
func (ctrl *BarberChairController) Update(c *gin.Context) {
	db := middleware.GetDB(c)
	tenantID := c.GetUint(middleware.TenantIDKey)
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		utils.RespondError(c, http.StatusBadRequest, "Invalid ID")
		return
	}

	var req dto.UpdateBarberChairRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.RespondValidationError(c, err)
		return
	}

	// Ambil data chair terlebih dahulu (untuk validasi unique)
	var chair models.BarberChair
	if err := db.Where("id = ?", id).First(&chair).Error; err != nil {
		utils.RespondError(c, http.StatusNotFound, "Barber chair not found or not owned by your tenant")
		return
	}

	updatedFields := map[string]interface{}{}
	if req.ChairNumber != nil && *req.ChairNumber != chair.ChairNumber {
		// Cek unique
		var count int64
		db.Session(&gorm.Session{NewDB: true}).
			Model(&models.BarberChair{}).
			Where("tenant_id = ? AND branch_id = ? AND chair_number = ? AND id != ?",
				chair.TenantID, chair.BranchID, *req.ChairNumber, id).
			Count(&count)

		if count > 0 {
			utils.RespondError(c, http.StatusBadRequest, "Chair number already exists in this branch")
			return
		}

		updatedFields["chair_number"] = *req.ChairNumber
	}

	if req.Status != "" && req.Status != chair.Status {
		updatedFields["status"] = req.Status
	}

	if len(updatedFields) == 0 {
		utils.RespondError(c, http.StatusBadRequest, "No changes provided")
		return
	}

	// Bangun SET clause dinamis untuk raw SQL
	setClauses := []string{}
	values := []interface{}{}
	for field, value := range updatedFields {
		setClauses = append(setClauses, fmt.Sprintf("%s = ?", field))
		values = append(values, value)
	}
	setClause := strings.Join(setClauses, ", ")

	// Raw SQL update
	sql := fmt.Sprintf(`
		UPDATE barber_chairs 
		SET %s, updated_at = NOW()
		WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL
	`, setClause)

	values = append(values, id, tenantID)

	if err := db.Exec(sql, values...).Error; err != nil {
		utils.RespondError(c, http.StatusInternalServerError, "Failed to update barber chair: "+err.Error())
		return
	}

	// Ambil data terbaru untuk response
	var updatedChair models.BarberChair
	db.Where("id = ?", id).Preload("Branch").First(&updatedChair)

	c.JSON(http.StatusOK, dto.ToBarberChairResponse(updatedChair))
}

// Delete (soft delete menggunakan raw SQL)
func (ctrl *BarberChairController) Delete(c *gin.Context) {
	db := middleware.GetDB(c)
	tenantID := c.GetUint(middleware.TenantIDKey)
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		utils.RespondError(c, http.StatusBadRequest, "Invalid ID")
		return
	}

	// Cek apakah ada
	var chair models.BarberChair
	if err := db.Where("id = ?", id).First(&chair).Error; err != nil {
		utils.RespondError(c, http.StatusNotFound, "Barber chair not found or not owned by your tenant")
		return
	}

	// Cek apakah sedang dipakai (bypass scope)
	var usage int64
	db.Session(&gorm.Session{NewDB: true}).
		Model(&models.TransactionBarber{}).
		Where("chair_id = ?", id).
		Count(&usage)

	if usage > 0 {
		utils.RespondError(c, http.StatusConflict, "Cannot delete chair in use by transactions")
		return
	}

	// Raw SQL soft delete
	sql := `
		UPDATE barber_chairs 
		SET deleted_at = NOW()
		WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL
	`

	if err := db.Exec(sql, id, tenantID).Error; err != nil {
		utils.RespondError(c, http.StatusInternalServerError, "Failed to delete barber chair: "+err.Error())
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Barber chair deleted successfully"})
}