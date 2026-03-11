package controllers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/models"
	"trimly/internal/services"
	"trimly/internal/utils"
	"trimly/pkg/database"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type AuthController struct {
	securitySvc *services.SecurityService
}

// NewAuthController creates a new AuthController instance
func NewAuthController(securitySvc *services.SecurityService) *AuthController {
	return &AuthController{
		securitySvc: securitySvc,
	}
}

// GetPublicPlans ...
func (ctrl *AuthController) GetPublicPlans(c *gin.Context) {
	// Use SuperAdminController's GetPublicPlans for consistency
	// This is a simple redirect - the main implementation is in super_admin_controller.go
	superAdminCtrl := NewSuperAdminController()
	superAdminCtrl.GetPublicPlans(c)
}

// RegisterTenant ...
func (ctrl *AuthController) RegisterTenant(c *gin.Context) {
	var req dto.RegisterTenantRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Validasi plan using SuperAdminController (internal call bypasses SUPER_ADMIN check)
	superAdminCtrl := NewSuperAdminController()
	plan, err := superAdminCtrl.ValidatePlanForRegistration(req.SubscriptionPlanID)
	if err != nil {
		if err.Error() == "subscription plan not found" {
			c.JSON(404, gin.H{"error": "Subscription plan not found"})
		} else if err.Error() == "subscription plan is not active" {
			c.JSON(400, gin.H{"error": "Selected subscription plan is not active"})
		} else {
			c.JSON(400, gin.H{"error": err.Error()})
		}
		return
	}

	tx := database.DB.Begin()

	// Buat Tenant
	tenant := models.Tenant{
		Name:               req.Name,
		BrandName:          req.BrandName,
		SubscriptionPlanID: req.SubscriptionPlanID,
		Status:             "active",
	}
	if err := tx.Create(&tenant).Error; err != nil {
		tx.Rollback()
		c.JSON(500, gin.H{"error": "Failed to create tenant"})
		return
	}

	// Buat Subscription
	subscription := models.TenantSubscription{
		TenantID:  tenant.ID,
		PlanID:    plan.ID,
		StartDate: utils.NowTime(),
		Status:    "active",
	}
	// Default to monthly billing cycle (can be customized in future)
	subscription.EndDate = utils.NowTime().AddDate(0, 1, 0)
	if err := tx.Create(&subscription).Error; err != nil {
		tx.Rollback()
		c.JSON(500, gin.H{"error": "Failed to create subscription"})
		return
	}

	// Buat Role Owner
	ownerRole := models.Role{
		TenantID: tenant.ID,
		Name:     "Owner",
	}
	if err := tx.FirstOrCreate(&ownerRole, models.Role{TenantID: tenant.ID, Name: "Owner"}).Error; err != nil {
		tx.Rollback()
		c.JSON(500, gin.H{"error": "Failed to create default role"})
		return
	}

	// Buat User Admin
	hashedPassword, err := utils.HashPassword(req.AdminPassword)
	if err != nil {
		tx.Rollback()
		c.JSON(500, gin.H{"error": "Failed to hash password"})
		return
	}
	adminUser := models.User{
		TenantID: tenant.ID,
		BranchID: nil, // No branch assigned during registration
		Name:     req.AdminName,
		Email:    req.AdminEmail,
		Password: hashedPassword,
		RoleID:   ownerRole.ID,
		Status:   "active",
	}

	// INJECT CONTEXT: Create temporary claims for the new tenant owner
	// This satisfies the User.BeforeCreate hook which checks for tenant isolation
	tempClaims := &common.Claims{
		TenantID:   tenant.ID,
		RoleName:   "Owner",
		IsPlatform: false,
	}
	// Create context with claims
	ctxWithClaims := context.WithValue(c.Request.Context(), "claims", tempClaims)

	// Use txn with polluted context
	if err := tx.WithContext(ctxWithClaims).Create(&adminUser).Error; err != nil {
		tx.Rollback()
		c.JSON(500, gin.H{"error": "Failed to create admin user: " + err.Error()})
		return
	}

	tx.Commit()

	// Refresh data tenant
	var createdTenant models.Tenant
	database.DB.Preload("SubscriptionPlan").First(&createdTenant, tenant.ID)

	accessToken, err := utils.GenerateAccessToken(adminUser.ID, adminUser.Email, adminUser.TenantID, false)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to generate access token"})
		return
	}
	refreshToken, err := utils.GenerateRefreshToken(adminUser.ID)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to generate refresh token"})
		return
	}

	c.JSON(201, gin.H{
		"message": "Tenant registered successfully",
		"data": gin.H{
			"tenant":        createdTenant,
			"access_token":  accessToken,
			"refresh_token": refreshToken,
			"user": gin.H{
				"id":    adminUser.ID,
				"name":  adminUser.Name,
				"email": adminUser.Email,
				"role":  "Owner",
			},
		},
	})
}

// LoginUser ...
func (ctrl *AuthController) LoginUser(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	var user models.User
	if err := database.DB.Preload("Role").Preload("Tenant").Where("email = ?", req.Email).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Record failed login attempt
			if ctrl.securitySvc != nil {
				locked, lockoutInfo, _ := ctrl.securitySvc.RecordFailedLogin(c.Request.Context(), req.Email)
				if locked {
					c.JSON(http.StatusLocked, gin.H{
						"error": "account_locked",
						"message": "Account temporarily locked due to multiple failed login attempts",
						"details": gin.H{
							"locked_until":      lockoutInfo.LockedUntil.Format("2006-01-02 15:04:05"),
							"minutes_remaining": int(lockoutInfo.LockedUntil.Sub(utils.NowTime()).Minutes()),
						},
					})
					return
				}
			}
			c.JSON(401, gin.H{"error": "Invalid credentials"})
		} else {
			c.JSON(500, gin.H{"error": "Database error"})
		}
		return
	}

	if !utils.CheckPasswordHash(req.Password, user.Password) {
		// Record failed login attempt
		if ctrl.securitySvc != nil {
			locked, lockoutInfo, _ := ctrl.securitySvc.RecordFailedLogin(c.Request.Context(), req.Email)
			if locked {
				c.JSON(http.StatusLocked, gin.H{
					"error": "account_locked",
					"message": "Account temporarily locked due to multiple failed login attempts",
					"details": gin.H{
						"locked_until":      lockoutInfo.LockedUntil.Format("2006-01-02 15:04:05"),
						"minutes_remaining": int(lockoutInfo.LockedUntil.Sub(utils.NowTime()).Minutes()),
					},
				})
				return
			}
		}
		c.JSON(401, gin.H{"error": "Invalid credentials"})
		return
	}

	if user.Status != "active" {
		c.JSON(403, gin.H{"error": "User account is inactive"})
		return
	}

	if user.Tenant.Status != "active" {
		c.JSON(403, gin.H{"error": "Tenant account is suspended or inactive"})
		return
	}

	var activeSub models.TenantSubscription
	err := database.DB.Where("tenant_id = ? AND status = ? AND end_date >= ?", user.TenantID, "active", utils.NowTime()).
		Order("end_date desc").Limit(1).First(&activeSub).Error
	if err != nil {
		c.JSON(403, gin.H{"error": "Your subscription has expired. Please renew to continue."})
		return
	}

	// Record successful login (clears failed attempts)
	if ctrl.securitySvc != nil {
		ctrl.securitySvc.RecordSuccessfulLogin(c.Request.Context(), req.Email)
	}

	accessToken, err := utils.GenerateAccessToken(user.ID, user.Email, user.TenantID, false)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to generate access token"})
		return
	}
	refreshToken, err := utils.GenerateRefreshToken(user.ID)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to generate refresh token"})
		return
	}

	response := dto.LoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		User: dto.AuthUserResponse{
			ID:       user.ID,
			Name:     user.Name,
			Email:    user.Email,
			Role:     user.Role.Name,
			TenantID: user.TenantID,
		},
	}

	c.JSON(200, response)
}

// RefreshToken ...
func (ctrl *AuthController) RefreshToken(c *gin.Context) {
	var req dto.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "Invalid request body"})
		return
	}

	refreshToken := req.RefreshToken

	claims, err := utils.ValidateRefreshToken(refreshToken)
	if err != nil {
		c.JSON(401, gin.H{"error": "Invalid refresh token"})
		return
	}

	// Cek user masih valid (opsional)
	var user models.User
	if err := database.DB.First(&user, claims.UserID).Error; err != nil || user.Status != "active" {
		c.JSON(401, gin.H{"error": "User not found or inactive"})
		return
	}

	newAccessToken, err := utils.GenerateAccessToken(user.ID, user.Email, user.TenantID, false)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to generate new access token"})
		return
	}

	c.JSON(200, gin.H{
		"access_token": newAccessToken,
	})
}

// LoginPlatform ...
func (ctrl *AuthController) LoginPlatform(c *gin.Context) {
	var req dto.PlatformLoginRequest

	// Parse and validate request
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{
			"error":   "invalid JSON",
			"message": err.Error(),
		})
		return
	}

	// Manual validation
	if req.Email == "" {
		c.JSON(400, gin.H{"error": "email is required"})
		return
	}
	if req.Password == "" {
		c.JSON(400, gin.H{"error": "password is required"})
		return
	}

	// Trim whitespace
	req.Email = strings.TrimSpace(req.Email)
	req.Password = strings.TrimSpace(req.Password)

	var pUser models.PlatformUser
	if err := database.DB.Where("email = ?", req.Email).First(&pUser).Error; err != nil {
		// Record failed login attempt for platform users
		if ctrl.securitySvc != nil {
			locked, lockoutInfo, _ := ctrl.securitySvc.RecordFailedLogin(c.Request.Context(), req.Email)
			if locked {
				c.JSON(http.StatusLocked, gin.H{
					"error": "account_locked",
					"message": "Account temporarily locked due to multiple failed login attempts",
					"details": gin.H{
						"locked_until":      lockoutInfo.LockedUntil.Format("2006-01-02 15:04:05"),
						"minutes_remaining": int(lockoutInfo.LockedUntil.Sub(utils.NowTime()).Minutes()),
					},
				})
				return
			}
		}
		c.JSON(401, gin.H{"error": "Invalid credentials"})
		return
	}

	if !utils.CheckPasswordHash(req.Password, pUser.Password) {
		// Record failed login attempt for platform users
		if ctrl.securitySvc != nil {
			locked, lockoutInfo, _ := ctrl.securitySvc.RecordFailedLogin(c.Request.Context(), req.Email)
			if locked {
				c.JSON(http.StatusLocked, gin.H{
					"error": "account_locked",
					"message": "Account temporarily locked due to multiple failed login attempts",
					"details": gin.H{
						"locked_until":      lockoutInfo.LockedUntil.Format("2006-01-02 15:04:05"),
						"minutes_remaining": int(lockoutInfo.LockedUntil.Sub(utils.NowTime()).Minutes()),
					},
				})
				return
			}
		}
		c.JSON(401, gin.H{"error": "Invalid credentials"})
		return
	}

	if pUser.Status != "active" {
		c.JSON(403, gin.H{"error": "Platform user account is inactive"})
		return
	}

	// Record successful login for platform users
	if ctrl.securitySvc != nil {
		ctrl.securitySvc.RecordSuccessfulLogin(c.Request.Context(), req.Email)
	}

	accessToken, err := utils.GenerateAccessToken(pUser.ID, pUser.Email, 0, true)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to generate access token"})
		return
	}
	refreshToken, err := utils.GenerateRefreshToken(pUser.ID)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to generate refresh token"})
		return
	}

	c.JSON(200, gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"user": gin.H{
			"id":    pUser.ID,
			"name":  pUser.Name,
			"email": pUser.Email,
			"role":  pUser.Role,
		},
	})
}
