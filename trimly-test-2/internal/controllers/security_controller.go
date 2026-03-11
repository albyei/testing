package controllers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"trimly/internal/services"
)

// SecurityController handles admin endpoints for security monitoring
type SecurityController struct {
	securitySvc *services.SecurityService
}

// NewSecurityController creates a new SecurityController instance
func NewSecurityController(securitySvc *services.SecurityService) *SecurityController {
	return &SecurityController{
		securitySvc: securitySvc,
	}
}

// GetRateLimits returns current rate limit configuration (admin only)
// GET /api/v1/admin/security/rate-limits
func (ctrl *SecurityController) GetRateLimits(c *gin.Context) {
	config := ctrl.securitySvc.GetConfig()

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"rate_limit_per_minute": config.RateLimitPerMinute,
			"rate_limit_per_hour":   config.RateLimitPerHour,
			"max_failed_attempts":   config.MaxFailedAttempts,
			"lockout_duration":       config.LockoutDuration.String(),
		},
	})
}

// GetLockedAccounts returns information about currently locked accounts
// GET /api/v1/admin/security/locked-accounts
func (ctrl *SecurityController) GetLockedAccounts(c *gin.Context) {
	// Get email query parameter (optional, for filtering)
	email := c.Query("email")

	if email != "" {
		// Get lockout info for specific email
		info, err := ctrl.securitySvc.GetLockoutInfo(c.Request.Context(), email)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "failed_to_get_lockout_info",
				"message": "Failed to retrieve lockout information",
			})
			return
		}

		// Only return if account is locked
		if info.IsLocked {
			c.JSON(http.StatusOK, gin.H{
				"data": []gin.H{
					{
						"email":           info.Email,
						"failed_attempts":  info.FailedAttempts,
						"is_locked":        info.IsLocked,
						"locked_until":     info.LockedUntil.Format("2006-01-02 15:04:05"),
						"max_attempts":     info.MaxAttempts,
						"lockout_duration": info.LockoutDuration.String(),
					},
				},
			})
			return
		}

		// Not locked
		c.JSON(http.StatusOK, gin.H{
			"data": []gin.H{},
			"message": "No locked accounts found for the specified email",
		})
		return
	}

	// Return empty list for now
	// In a real implementation, this would scan Redis for all locked accounts
	// or query the login_attempts table for recent failed attempts
	c.JSON(http.StatusOK, gin.H{
		"data": []gin.H{},
		"message": "Account lockout scanning requires Redis pattern matching implementation",
	})
}

// UnlockAccount manually unlocks an account by clearing failed login attempts
// POST /api/v1/admin/security/accounts/unlock
func (ctrl *SecurityController) UnlockAccount(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "invalid_request",
			"message": "Email is required and must be valid",
		})
		return
	}

	if err := ctrl.securitySvc.ResetFailedLoginAttempts(c.Request.Context(), req.Email); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed_to_unlock",
			"message": "Failed to unlock account",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "account_unlocked",
		"data": gin.H{
			"email": req.Email,
		},
	})
}

// GetAccountLockoutInfo returns detailed lockout information for an account
// GET /api/v1/admin/security/accounts/:email/lockout
func (ctrl *SecurityController) GetAccountLockoutInfo(c *gin.Context) {
	email := c.Param("email")

	if email == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "email_required",
			"message": "Email parameter is required",
		})
		return
	}

	info, err := ctrl.securitySvc.GetLockoutInfo(c.Request.Context(), email)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed_to_get_lockout_info",
			"message": "Failed to retrieve lockout information",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"email":            info.Email,
			"failed_attempts":  info.FailedAttempts,
			"is_locked":        info.IsLocked,
			"locked_until":     info.LockedUntil.Format("2006-01-02 15:04:05"),
			"max_attempts":     info.MaxAttempts,
			"lockout_duration": info.LockoutDuration.String(),
			"time_until_unlock": int(time.Until(info.LockedUntil).Minutes()),
		},
	})
}

// GetRateLimitInfo returns current rate limit status for an identifier
// GET /api/v1/admin/security/rate-limit/:identifier
func (ctrl *SecurityController) GetRateLimitInfo(c *gin.Context) {
	identifier := c.Param("identifier")

	if identifier == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "identifier_required",
			"message": "Identifier parameter is required",
		})
		return
	}

	info, err := ctrl.securitySvc.GetRateLimitInfo(c.Request.Context(), identifier)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "failed_to_get_rate_limit_info",
			"message": "Failed to retrieve rate limit information",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"identifier":  info.Identifier,
			"limit":      info.Limit,
			"remaining":  info.Remaining,
			"snapshot":   info.Snapshot,
			"reset_at":   info.ResetAt.Format("2006-01-02 15:04:05"),
			"reset_in_seconds": int(time.Until(info.ResetAt).Seconds()),
		},
	})
}

// GetSecurityStats returns aggregated security statistics
// GET /api/v1/admin/security/stats
func (ctrl *SecurityController) GetSecurityStats(c *gin.Context) {
	// Get time range parameters
	var startTime, endTime time.Time
	var err error

	if startStr := c.Query("start"); startStr != "" {
		startTime, err = time.Parse(time.RFC3339, startStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "invalid_start_time",
				"message": "Start time must be in RFC3339 format",
			})
			return
		}
	} else {
		startTime = time.Now().AddDate(0, 0, -30) // Default: 30 days ago
	}

	if endStr := c.Query("end"); endStr != "" {
		endTime, err = time.Parse(time.RFC3339, endStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "invalid_end_time",
				"message": "End time must be in RFC3339 format",
			})
			return
		}
	} else {
		endTime = time.Now() // Default: now
	}

	// For now, return a placeholder response
	// In a real implementation, this would query the login_attempts table
	// and aggregate statistics for the specified time range
	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"time_range": gin.H{
				"start": startTime.Format(time.RFC3339),
				"end":   endTime.Format(time.RFC3339),
			},
			"total_attempts":   0,
			"successful_logins": 0,
			"failed_logins":     0,
			"unique_emails":     0,
			"locked_accounts":   0,
			"top_failed_emails": []gin.H{},
		},
		"message": "Security statistics require database query implementation on login_attempts table",
	})
}
