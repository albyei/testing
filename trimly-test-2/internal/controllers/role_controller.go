package controllers

import (
	"net/http"
	"strconv"
	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/utils"

	"github.com/gin-gonic/gin"
)

type RoleController struct{}

// NewRoleController creates a new RoleController instance
func NewRoleController() *RoleController {
	return &RoleController{}
}

// List returns all roles for the current tenant
func (ctrl *RoleController) List(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var roles []models.Role
	if err := db.Where("tenant_id = ?", claims.TenantID).Find(&roles).Error; err != nil {
		utils.RespondError(c, http.StatusInternalServerError, "Gagal mengambil daftar role")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": roles,
	})
}

// GetByID returns a specific role by ID
func (ctrl *RoleController) GetByID(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID role tidak valid"})
		return
	}

	var role models.Role
	if err := db.Where("id = ? AND tenant_id = ?", uint(id), claims.TenantID).
		First(&role).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Role tidak ditemukan"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": role,
	})
}

// CreateRole creates a new role (Owner/Manager only)
func (ctrl *RoleController) CreateRole(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.CreateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.RespondValidationError(c, err)
		return
	}

	// Validate role name is not duplicated
	var existing models.Role
	if err := db.Where("tenant_id = ? AND name = ?", claims.TenantID, req.Name).
		First(&existing).Error; err == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Role dengan nama ini sudah ada"})
		return
	}

	// Convert permissions to Permission models if needed
	// For now, store as slice of strings (simplified)
	role := models.Role{
		TenantID:    claims.TenantID,
		Name:         req.Name,
		Permissions:  nil, // Permissions stored as strings for now
	}

	if err := db.Create(&role).Error; err != nil {
		utils.RespondError(c, http.StatusInternalServerError, "Gagal membuat role")
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Role berhasil dibuat",
		"data":    role,
	})
}

// UpdateRole updates an existing role (Owner/Manager only)
func (ctrl *RoleController) UpdateRole(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID role tidak valid"})
		return
	}

	var req dto.UpdateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.RespondValidationError(c, err)
		return
	}

	// Check role exists and belongs to tenant
	var role models.Role
	if err := db.Where("id = ? AND tenant_id = ?", uint(id), claims.TenantID).
		First(&role).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Role tidak ditemukan"})
		return
	}

	// Prevent modifying Owner role
	if role.Name == "Owner" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Tidak dapat mengubah role Owner"})
		return
	}

	// Update fields
	if req.Name != nil && *req.Name != "" {
		role.Name = *req.Name
	}
	// Permissions update skipped for now - stored as strings

	if err := db.Save(&role).Error; err != nil {
		utils.RespondError(c, http.StatusInternalServerError, "Gagal memperbarui role")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Role berhasil diperbarui",
		"data":    role,
	})
}

// DeleteRole deletes a role (Owner/Manager only)
func (ctrl *RoleController) DeleteRole(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID role tidak valid"})
		return
	}

	// Check role exists and belongs to tenant
	var role models.Role
	if err := db.Where("id = ? AND tenant_id = ?", uint(id), claims.TenantID).
		First(&role).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Role tidak ditemukan"})
		return
	}

	// Prevent deleting Owner role
	if role.Name == "Owner" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Tidak dapat menghapus role Owner"})
		return
	}

	// Check if role is in use
	var userCount int64
	db.Model(&models.User{}).Where("role_id = ?", role.ID).Count(&userCount)
	if userCount > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Role sedang digunakan oleh pengguna"})
		return
	}

	if err := db.Delete(&role).Error; err != nil {
		utils.RespondError(c, http.StatusInternalServerError, "Gagal menghapus role")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Role berhasil dihapus"})
}
