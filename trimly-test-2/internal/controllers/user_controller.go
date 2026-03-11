package controllers

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/services"
	"trimly/internal/utils"
	"trimly/pkg/storage"

	"github.com/gin-gonic/gin"
)

var (
	ErrEmailTaken      = errors.New("email sudah digunakan oleh user lain")
	ErrMaxUsersReached = errors.New("kuota user maksimal untuk paket Anda sudah tercapai")
	ErrInvalidPhoto    = errors.New("file foto tidak valid (hanya jpg/png, max 5MB)")
	ErrUserNotFound    = errors.New("user tidak ditemukan")
)

type UserController struct {
	storage          storage.StorageService
	usageTrackingSvc *services.UsageTrackingService
	securitySvc      *services.SecurityService
}

func NewUserController(
	usageTrackingSvc *services.UsageTrackingService,
	securitySvc *services.SecurityService,
) *UserController {
	return &UserController{
		storage:          storage.NewStorageService(),
		usageTrackingSvc: usageTrackingSvc,
		securitySvc:      securitySvc,
	}
}

// uploadPhoto sekarang hanya mengembalikan objectName (URL digenerate nanti)
func (ctrl *UserController) uploadPhoto(c *gin.Context, tenantID uint) (string, error) {
	file, err := c.FormFile("photo")
	if err == http.ErrMissingFile {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	if file.Size > 5<<20 {
		return "", ErrInvalidPhoto
	}

	ext := strings.ToLower(filepath.Ext(file.Filename))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
		return "", ErrInvalidPhoto
	}

	randomPart := uuid.New().String()

	objectName := fmt.Sprintf("tenant_%d/users/photos/photo_%s%s",
		tenantID, randomPart, ext)

	err = ctrl.storage.UploadFileWithoutPresign(c.Request.Context(), file, objectName)
	if err != nil {
		return "", fmt.Errorf("gagal upload ke storage: %w", err)
	}

	log.Printf("DEBUG: Foto berhasil diupload → objectName: %s", objectName)
	return objectName, nil
}

// CREATE user (support multipart/form-data)
func (ctrl *UserController) Create(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

	// Cek kuota user dari subscription
	if err := utils.CheckMaxUsers(claims); err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}

	var req dto.CreateUserRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	db := middleware.GetDB(c)
	tx := db.Begin()

	// Security: Handle panic and rollback on failure
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			log.Printf("Panic terjadi, melakukan rollback: %v", r)
		}
	}()

	// Validasi branch & role
	var branch models.Branch
	if err := tx.Where("id = ? AND tenant_id = ?", req.BranchID, claims.TenantID).First(&branch).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cabang tidak ditemukan atau bukan milik tenant Anda"})
		return
	}

	var role models.Role
	if err := tx.Where("id = ? AND tenant_id = ?", req.RoleID, claims.TenantID).First(&role).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Role tidak ditemukan atau bukan milik tenant Anda"})
		return
	}

	// Cek email unik di tenant ini
	var count int64
	tx.Model(&models.User{}).Where("email = ? AND tenant_id = ?", req.Email, claims.TenantID).Count(&count)
	if count > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": ErrEmailTaken.Error()})
		return
	}

	hashed, err := utils.HashPassword(req.Password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal hash password"})
		return
	}

	// Convert BranchID from uint to *uint for the model
	var branchIDPtr *uint
	if req.BranchID != 0 {
		branchIDPtr = &req.BranchID
	}

	user := models.User{
		TenantID: claims.TenantID,
		BranchID: branchIDPtr, // Pointer to allow nil when branch_id is 0
		RoleID:   req.RoleID,
		Name:     req.Name,
		Email:    req.Email,
		Password: hashed,
		Status:   models.StatusActive,
	}

	// Upload foto jika ada (pakai userID sementara = 0)
	objectName, err := ctrl.uploadPhoto(c, claims.TenantID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if objectName != "" {
		user.PhotoObjectName = objectName
	}

	// Simpan user ke database
	if err := tx.Create(&user).Error; err != nil {
		// Cleanup foto jika sudah diupload tapi DB gagal
		if user.PhotoObjectName != "" {
			_ = ctrl.storage.DeleteBranchLogo(c.Request.Context(), user.PhotoObjectName)
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat user: " + err.Error()})
		return
	}

	// Commit transaksi
	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal commit transaksi"})
		return
	}

	// Reload user lengkap dengan relasi untuk response
	var createdUser models.User
	if err := db.Preload("Role").Preload("Branch").First(&createdUser, user.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memuat data user lengkap"})
		return
	}

	// Track staff creation if role is Staff or Barber
	if ctrl.usageTrackingSvc != nil && (role.Name == "Staff" || role.Name == "Barber") {
		if err := ctrl.usageTrackingSvc.TrackStaffCreated(c.Request.Context(), claims.TenantID); err != nil {
			// Log warning but don't fail the request
			log.Printf("Warning: failed to track staff creation for tenant %d: %v", claims.TenantID, err)
		}
	}

	// Kirim response dengan presigned URL (dihandle di DTO)
	c.JSON(http.StatusCreated, dto.ToUserResponse(createdUser, ctrl.storage))
}

// LIST users
func (ctrl *UserController) List(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10"))
	if limit < 1 || limit > 100 {
		limit = 10
	}
	offset := (page - 1) * limit

	status := c.Query("status")
	search := c.Query("search")
	branchID, _ := strconv.ParseUint(c.Query("branch_id"), 10, 32)
	roleID, _ := strconv.ParseUint(c.Query("role_id"), 10, 32)

	db := middleware.GetDB(c)
	query := db.Where("tenant_id = ? AND status != ?", claims.TenantID, models.StatusDeleted)

	if status != "" {
		query = query.Where("status = ?", status)
	}
	if search != "" {
		query = query.Where("name ILIKE ? OR email ILIKE ?", "%"+search+"%", "%"+search+"%")
	}
	if branchID > 0 {
		query = query.Where("branch_id = ?", branchID)
	}
	if roleID > 0 {
		query = query.Where("role_id = ?", roleID)
	}

	var users []models.User
	var total int64

	query.Model(&models.User{}).Count(&total)
	query.Preload("Role").Preload("Branch").Offset(offset).Limit(limit).Find(&users)

	resp := make([]dto.UserResponse, len(users))
	for i, u := range users {
		resp[i] = dto.ToUserResponse(u, ctrl.storage)
	}

	c.JSON(http.StatusOK, dto.UserListResponse{
		Data:  resp,
		Total: total,
		Page:  page,
		Limit: limit,
	})
}

// Get single user (dengan pengecekan permission)
func (ctrl *UserController) Get(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	idStr := c.Param("id")

	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID user tidak valid"})
		return
	}
	targetID := uint(id)

	// Jika mencoba melihat profile sendiri → boleh tanpa cek owner
	if targetID == claims.UserID {
		var user models.User
		db := middleware.GetDB(c)
		if err := db.Where("id = ? AND tenant_id = ?", targetID, claims.TenantID).
			Preload("Role").Preload("Branch").First(&user).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": ErrUserNotFound.Error()})
			return
		}
		c.JSON(http.StatusOK, dto.ToUserResponse(user, ctrl.storage))
		return
	}

	// Jika bukan self → cek apakah user saat ini adalah Owner atau punya permission
	var currentUser models.User
	db := middleware.GetDB(c)
	if err := db.Where("id = ? AND tenant_id = ?", claims.UserID, claims.TenantID).
		Preload("Role").First(&currentUser).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal memverifikasi hak akses"})
		return
	}

	// Cek role "Owner" atau permission "manage_users" / "view_users"
	isAllowed := currentUser.Role.Name == "Owner"
	if !isAllowed {
		// Jika pakai permission many-to-many, cek di sini
		for _, perm := range currentUser.Role.Permissions {
			if perm.Code == "manage_users" || perm.Code == "view_users" {
				isAllowed = true
				break
			}
		}
	}

	if !isAllowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "Anda tidak memiliki izin untuk melihat profile user lain"})
		return
	}

	// Cek apakah target user ada dan di tenant yang sama
	var targetUser models.User
	if err := db.Where("id = ? AND tenant_id = ?", targetID, claims.TenantID).
		Preload("Role").Preload("Branch").First(&targetUser).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": ErrUserNotFound.Error()})
		return
	}

	c.JSON(http.StatusOK, dto.ToUserResponse(targetUser, ctrl.storage))
}

func (ctrl *UserController) GetProfile(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)

	var user models.User
	db := middleware.GetDB(c)
	if err := db.Where("id = ? AND tenant_id = ?", claims.UserID, claims.TenantID).
		Preload("Role").Preload("Branch").First(&user).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Profile tidak ditemukan"})
		return
	}

	c.JSON(http.StatusOK, dto.ToUserResponse(user, ctrl.storage))
}

// UPDATE user
func (ctrl *UserController) Update(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 32)

	var req dto.UpdateUserRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	db := middleware.GetDB(c)
	tx := db.Begin()

	// Security: Handle panic and rollback on failure
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			log.Printf("Panic terjadi, melakukan rollback: %v", r)
		}
	}()

	var user models.User
	if err := tx.Where("id = ? AND tenant_id = ?", uint(id), claims.TenantID).First(&user).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": ErrUserNotFound.Error()})
		return
	}

	updates := map[string]interface{}{}
	updated := false

	if req.Name != "" {
		updates["name"] = req.Name
		updated = true
	}
	if req.Email != "" {
		var count int64
		tx.Model(&models.User{}).Where("email = ? AND id != ? AND tenant_id = ?", req.Email, user.ID, claims.TenantID).Count(&count)
		if count > 0 {
			c.JSON(http.StatusConflict, gin.H{"error": ErrEmailTaken.Error()})
			return
		}
		updates["email"] = req.Email
		updated = true
	}
	if req.Password != "" {
		hashed, err := utils.HashPassword(req.Password)
		if err != nil {
			tx.Rollback()
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal hash password"})
			return
		}
		updates["password"] = hashed
		updated = true
	}
	if req.BranchID != nil {
		updates["branch_id"] = *req.BranchID
		updated = true
	}
	if req.RoleID != 0 {
		updates["role_id"] = req.RoleID
		updated = true
	}
	if req.Status != "" {
		updates["status"] = req.Status
		updated = true
	}

	// Handle foto baru
	oldObjectName := user.PhotoObjectName
	newObjectName, err := ctrl.uploadPhoto(c, claims.TenantID)
	if err != nil && err != http.ErrMissingFile {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if newObjectName != "" {
		// Hapus foto lama jika ada
		if oldObjectName != "" {
			_ = ctrl.storage.DeleteBranchLogo(c.Request.Context(), oldObjectName)
		}
		updates["photo_object_name"] = newObjectName
		updated = true
	}

	if !updated {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Tidak ada field yang diubah"})
		return
	}

	tx.Model(&user).Updates(updates)
	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal commit transaksi"})
		return
	}

	db.Preload("Role").Preload("Branch").First(&user, user.ID)
	c.JSON(http.StatusOK, dto.ToUserResponse(user, ctrl.storage))
}

// DELETE user (soft delete via GORM + cleanup foto)
func (ctrl *UserController) Delete(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 32)

	db := middleware.GetDB(c)
	tx := db.Begin()

	// Security: Handle panic and rollback on failure
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			log.Printf("Panic terjadi, melakukan rollback: %v", r)
		}
	}()

	var user models.User
	if err := tx.Where("id = ? AND tenant_id = ?", uint(id), claims.TenantID).Preload("Role").First(&user).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": ErrUserNotFound.Error()})
		return
	}

	// Store role name before deletion for tracking
	var roleName string
	if user.Role != nil {
		roleName = user.Role.Name
	}

	// Cek transaksi aktif (contoh pencegahan)
	var txCount int64
	tx.Model(&models.TransactionBarber{}).Where("user_id = ?", user.ID).Count(&txCount)
	if txCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "User memiliki transaksi aktif, tidak bisa dihapus"})
		return
	}

	// Soft delete via GORM → ini akan set deleted_at
	if err := tx.Delete(&user).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal soft delete user"})
		return
	}

	// Cleanup foto dengan error handling
	if user.PhotoObjectName != "" {
		if err := ctrl.storage.DeleteBranchLogo(c.Request.Context(), user.PhotoObjectName); err != nil {
			log.Printf("Warning: gagal menghapus foto: %v", err)
		}
	}

	if err := tx.Commit().Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal commit transaksi"})
		return
	}

	// Track staff deletion if role was Staff or Barber
	if ctrl.usageTrackingSvc != nil && (roleName == "Staff" || roleName == "Barber") {
		if err := ctrl.usageTrackingSvc.TrackStaffDeleted(c.Request.Context(), claims.TenantID); err != nil {
			// Log warning but don't fail the request
			log.Printf("Warning: failed to track staff deletion for tenant %d: %v", claims.TenantID, err)
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "User berhasil dihapus (soft delete)"})
}
