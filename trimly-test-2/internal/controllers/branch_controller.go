package controllers

import (
	"fmt"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/services"
	"trimly/pkg/storage"

	"github.com/gin-gonic/gin"
)

type BranchController struct {
	storage          storage.StorageService
	featureGatingSvc *services.FeatureGatingService
	usageTrackingSvc *services.UsageTrackingService
}

func NewBranchController(
	featureGatingSvc *services.FeatureGatingService,
	usageTrackingSvc *services.UsageTrackingService,
) *BranchController {
	return &BranchController{
		storage:          storage.NewStorageService(),
		featureGatingSvc: featureGatingSvc,
		usageTrackingSvc: usageTrackingSvc,
	}
}

// validateBusinessHours adalah helper untuk validasi jam operasional
func validateBusinessHours(open, close string) error {
	if open == "" || close == "" {
		return nil
	}

	ot, err := time.Parse("15:04", open)
	if err != nil {
		return fmt.Errorf("format open_time salah, gunakan HH:MM (contoh: 09:00)")
	}

	ct, err := time.Parse("15:04", close)
	if err != nil {
		return fmt.Errorf("format close_time salah, gunakan HH:MM (contoh: 22:00)")
	}

	if ct.Before(ot) {
		return fmt.Errorf("close_time harus setelah open_time")
	}

	return nil
}

func (ctrl *BranchController) Create(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

	// Cek apakah request multipart atau json
	contentType := c.Request.Header.Get("Content-Type")
	var req dto.CreateBranchRequest

	if strings.Contains(contentType, "multipart/form-data") {
		// Handle form-data
		if err := c.ShouldBind(&req); err != nil { // ShouldBind untuk form
			c.JSON(http.StatusBadRequest, gin.H{"error": "Data form tidak valid: " + err.Error()})
			return
		}

		// Ambil file logo jika ada
		file, err := c.FormFile("logo")
		if err == nil && file != nil {
			// Proses upload logo seperti di UploadLogo
			// ... (kode upload ke MinIO, simpan object_name ke branch.LogoObjectName)
		}
	} else {
		// Handle JSON seperti sebelumnya
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	// Validasi jam operasional
	if err := validateBusinessHours(req.OpenTime, req.CloseTime); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	branch := models.Branch{
		TenantID:  claims.TenantID,
		Name:      req.Name,
		Address:   req.Address,
		Phone:     req.Phone,
		OpenTime:  req.OpenTime,
		CloseTime: req.CloseTime,
		Status:    models.StatusActive,
	}

	db := middleware.GetDB(c)
	if err := db.Create(&branch).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat cabang: " + err.Error()})
		return
	}

	// Track branch creation for usage statistics
	ctx := c.Request.Context()
	if ctrl.usageTrackingSvc != nil {
		if err := ctrl.usageTrackingSvc.TrackBranchCreated(ctx, claims.TenantID); err != nil {
			// Log warning but don't fail the request
			// TODO: Add proper logging
		}
	}

	c.JSON(http.StatusCreated, branch)
}

func (ctrl *BranchController) List(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit < 1 || limit > 100 {
		limit = 10
	}
	offset := (page - 1) * limit

	db := middleware.GetDB(c)
	var branches []models.Branch
	var total int64

	query := db.Model(&models.Branch{}).
		Where("tenant_id = ? AND status = ?", claims.TenantID, models.StatusActive)
	query.Count(&total)
	query.Offset(offset).Limit(limit).Find(&branches)

	c.JSON(http.StatusOK, dto.BranchListResponse{
		Data:  branches,
		Total: total,
		Page:  page,
		Limit: limit,
	})
}

func (ctrl *BranchController) Get(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID tidak valid"})
		return
	}

	var branch models.Branch
	db := middleware.GetDB(c)
	if err := db.Where("id = ? AND tenant_id = ?", uint(id), claims.TenantID).
		First(&branch).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Cabang tidak ditemukan"})
		return
	}

	// Jika ada logo, generate presigned URL segar
	if branch.LogoObjectName != "" {
		presigned, err := ctrl.storage.GetPresignedURL(c.Request.Context(), branch.LogoObjectName, 7*24*time.Hour)
		if err == nil {
			branch.LogoURL = presigned // sementara untuk response saja
		}
	}

	c.JSON(http.StatusOK, branch)
}

func (ctrl *BranchController) Update(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID cabang tidak valid"})
		return
	}

	db := middleware.GetDB(c)

	// Ambil data cabang yang akan diupdate
	var branch models.Branch
	if err := db.Where("id = ? AND tenant_id = ?", uint(id), claims.TenantID).
		First(&branch).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Cabang tidak ditemukan atau bukan milik Anda"})
		return
	}

	// Cek tipe content
	contentType := c.Request.Header.Get("Content-Type")
	isFormData := strings.Contains(contentType, "multipart/form-data")

	var req dto.UpdateBranchRequest
	var logoFile *multipart.FileHeader
	var newLogoObjectName string
	var logoUpdated bool

	if isFormData {
		// Handle multipart/form-data
		if err := c.ShouldBind(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Data form tidak valid: " + err.Error()})
			return
		}

		// Ambil file logo jika ada
		logoFile, err = c.FormFile("logo")
		if err == nil && logoFile != nil {
			// Validasi file
			if logoFile.Size > 5<<20 { // max 5MB
				c.JSON(http.StatusBadRequest, gin.H{"error": "File logo terlalu besar (maks 5MB)"})
				return
			}
			ext := strings.ToLower(filepath.Ext(logoFile.Filename))
			if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Hanya format jpg/png yang diizinkan"})
				return
			}

			// Generate nama object baru
			newLogoObjectName = fmt.Sprintf("tenant_%d/branches/%d/logo_%d%s",
				claims.TenantID, branch.ID, time.Now().UnixNano(), ext)

			// Upload file
			_, uploadErr := ctrl.storage.UploadFile(c.Request.Context(), logoFile, newLogoObjectName)
			if uploadErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengunggah logo baru: " + uploadErr.Error()})
				return
			}

			logoUpdated = true
		}
	} else {
		// Handle JSON (fallback)
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	// Validasi jam operasional jika ada perubahan
	if req.OpenTime != "" || req.CloseTime != "" {
		if err := validateBusinessHours(req.OpenTime, req.CloseTime); err != nil {
			// Rollback upload jika gagal validasi
			if logoUpdated {
				_ = ctrl.storage.DeleteBranchLogo(c.Request.Context(), newLogoObjectName)
			}
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	// Bangun query UPDATE secara dinamis
	query := `UPDATE branches SET updated_at = NOW()`
	args := []interface{}{}

	// Tambahkan field teks yang diisi
	if req.Name != "" {
		query += ", name = ?"
		args = append(args, req.Name)
	}
	if req.Address != "" {
		query += ", address = ?"
		args = append(args, req.Address)
	}
	if req.Phone != "" {
		query += ", phone = ?"
		args = append(args, req.Phone)
	}
	if req.OpenTime != "" {
		query += ", open_time = ?"
		args = append(args, req.OpenTime)
	}
	if req.CloseTime != "" {
		query += ", close_time = ?"
		args = append(args, req.CloseTime)
	}
	if req.Status != "" {
		query += ", status = ?"
		args = append(args, req.Status)
	}

	// Jika ada logo baru
	if logoUpdated {
		query += ", logo_object_name = ?"
		args = append(args, newLogoObjectName)
	}

	// Kondisi WHERE
	query += ` WHERE id = ? AND tenant_id = ? AND deleted_at IS NULL`
	args = append(args, uint(id), claims.TenantID)

	// Eksekusi query
	if err := db.Exec(query, args...).Error; err != nil {
		// Rollback upload logo jika gagal
		if logoUpdated {
			_ = ctrl.storage.DeleteBranchLogo(c.Request.Context(), newLogoObjectName)
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memperbarui cabang: " + err.Error()})
		return
	}

	// Hapus logo lama jika berhasil update logo baru
	if logoUpdated && branch.LogoObjectName != "" && branch.LogoObjectName != newLogoObjectName {
		_ = ctrl.storage.DeleteBranchLogo(c.Request.Context(), branch.LogoObjectName)
	}

	// Reload data terbaru untuk response
	db.Where("id = ? AND tenant_id = ?", uint(id), claims.TenantID).First(&branch)

	// Jika ada logo, generate presigned URL segar untuk response
	if branch.LogoObjectName != "" {
		presigned, _ := ctrl.storage.GetPresignedURL(c.Request.Context(), branch.LogoObjectName, 7*24*time.Hour)
		branch.LogoURL = presigned // transient field
	}

	c.JSON(http.StatusOK, branch)
}

func (ctrl *BranchController) Delete(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID tidak valid"})
		return
	}

	db := middleware.GetDB(c)
	result := db.Where("id = ? AND tenant_id = ?", uint(id), claims.TenantID).
		Delete(&models.Branch{})

	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menghapus cabang"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Cabang tidak ditemukan"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Cabang berhasil dihapus (soft delete)"})
}

func (ctrl *BranchController) UploadLogo(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	idStr := c.Param("id")
	branchID, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID cabang tidak valid"})
		return
	}

	file, err := c.FormFile("logo")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "File logo wajib diunggah: " + err.Error()})
		return
	}

	// Validasi ukuran & tipe
	if file.Size > 5<<20 { // 5MB
		c.JSON(http.StatusBadRequest, gin.H{"error": "File terlalu besar (maks 5MB)"})
		return
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Hanya format jpg/png yang diizinkan"})
		return
	}

	db := middleware.GetDB(c)
	var branch models.Branch
	if err := db.Where("id = ? AND tenant_id = ?", uint(branchID), claims.TenantID).
		First(&branch).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Cabang tidak ditemukan atau bukan milik Anda"})
		return
	}

	// Buat nama object unik
	objectName := fmt.Sprintf("tenant_%d/branches/%d/logo_%d%s",
		claims.TenantID, branch.ID, time.Now().UnixNano(), ext)

	// Upload ke storage
	_, err = ctrl.storage.UploadFile(c.Request.Context(), file, objectName) // kita abaikan presigned di sini
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengunggah logo: " + err.Error()})
		return
	}

	oldObjectName := branch.LogoObjectName

	err = db.Exec(`
    UPDATE branches 
    SET logo_object_name = $1, 
        updated_at = NOW()
    WHERE id = $2 
      AND tenant_id = $3 
      AND deleted_at IS NULL
`, objectName, branch.ID, claims.TenantID).Error

	if err != nil {
		// Rollback upload
		_ = ctrl.storage.DeleteBranchLogo(c.Request.Context(), objectName)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Gagal menyimpan informasi logo: " + err.Error(),
		})
		return
	}

	// Optional: refresh struct branch kalau kamu butuh nilainya setelah update
	db.First(&branch, branch.ID)

	// Refresh branch dari DB untuk pastikan update sukses (opsional, tapi aman)
	db.First(&branch)

	// Hapus logo lama jika ada
	if oldObjectName != "" && oldObjectName != objectName {
		_ = ctrl.storage.DeleteBranchLogo(c.Request.Context(), oldObjectName)
	}

	// Generate presigned URL segar untuk response
	presignedURL, _ := ctrl.storage.GetPresignedURL(c.Request.Context(), objectName, 7*24*time.Hour)

	c.JSON(http.StatusOK, gin.H{
		"message":     "Logo berhasil diunggah",
		"logo_url":    presignedURL, // sementara untuk frontend
		"object_name": objectName,   // opsional, bisa dihapus nanti
		"branch_id":   branch.ID,
	})
}

func (ctrl *BranchController) UploadPhotos(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	idStr := c.Param("id")
	branchID, err := strconv.ParseUint(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID cabang tidak valid"})
		return
	}

	db := middleware.GetDB(c)
	var branch models.Branch
	if err := db.Where("id = ? AND tenant_id = ?", uint(branchID), claims.TenantID).First(&branch).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Cabang tidak ditemukan"})
		return
	}

	// Ambil semua file dengan key "photos[]" atau "photos"
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Gagal membaca form: " + err.Error()})
		return
	}

	files := form.File["photos"]
	if len(files) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Tidak ada file foto yang diunggah"})
		return
	}

	var uploadedPhotos []models.BranchPhoto

	for i, file := range files {
		// Validasi file (size, type, dll.)
		if file.Size > 5<<20 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "File " + file.Filename + " terlalu besar"})
			return
		}
		ext := strings.ToLower(filepath.Ext(file.Filename))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "File " + file.Filename + " harus jpg/png"})
			return
		}

		objectName := fmt.Sprintf("tenant_%d/branches/%d/photos/photo_%d%s",
			claims.TenantID, branch.ID, time.Now().UnixNano(), ext)

		_, uploadErr := ctrl.storage.UploadFile(c.Request.Context(), file, objectName)
		if uploadErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal upload " + file.Filename})
			return
		}

		photo := models.BranchPhoto{
			BranchID:     branch.ID,
			ObjectName:   objectName,
			DisplayOrder: i,
			Caption:      file.Filename, // default caption = nama file, bisa diubah nanti
		}

		if err := db.Create(&photo).Error; err != nil {
			// rollback upload kalau gagal simpan ke DB
			_ = ctrl.storage.DeleteBranchLogo(c.Request.Context(), objectName) // atau method delete foto
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menyimpan metadata foto"})
			return
		}

		uploadedPhotos = append(uploadedPhotos, photo)
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":        "Foto berhasil diunggah",
		"uploaded_count": len(uploadedPhotos),
		"photos":         uploadedPhotos,
	})
}
