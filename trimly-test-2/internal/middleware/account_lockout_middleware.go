package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"trimly/internal/common"
	"trimly/internal/services"
)

// AccountLockoutMiddleware handles account lockout at HTTP layer
type AccountLockoutMiddleware struct {
	service *services.SecurityService
}

// NewAccountLockoutMiddleware creates a new AccountLockoutMiddleware instance
func NewAccountLockoutMiddleware(service *services.SecurityService) *AccountLockoutMiddleware {
	return &AccountLockoutMiddleware{
		service: service,
	}
}

// CheckLockout checks if account is locked before processing login
// Only applies to login endpoint
func (m *AccountLockoutMiddleware) CheckLockout() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Only apply to login endpoint
		if c.Request.URL.Path != "/api/auth/login" && c.Request.URL.Path != "/api/platform/login" {
			c.Next()
			return
		}

		// Get email from request body
		var req struct {
			Email string `json:"email" binding:"required,email"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			// Let validation handle it
			c.Next()
			return
		}

		// Check if account is locked
		isLocked, info, err := m.service.IsAccountLocked(c.Request.Context(), req.Email)
		if err != nil && err == services.ErrAccountLocked {
			// Account is locked
			c.JSON(http.StatusLocked, gin.H{
				"error": "account_locked",
				"message": "Account temporarily locked due to multiple failed login attempts",
				"details": gin.H{
					"locked_until":      info.LockedUntil.Format(time.RFC3339),
					"minutes_remaining": int(time.Until(info.LockedUntil).Minutes()),
				},
			})
			c.Abort()
			return
		}

		if isLocked {
			c.JSON(http.StatusLocked, gin.H{
				"error": "account_locked",
				"message": "Account temporarily locked due to multiple failed login attempts",
				"details": gin.H{
					"locked_until":      info.LockedUntil.Format(time.RFC3339),
					"minutes_remaining": int(time.Until(info.LockedUntil).Minutes()),
				},
			})
			c.Abort()
			return
		}

		// Store email in context for AuthController to use
		c.Set("login_email", req.Email)
		c.Next()
	}
}

// CheckAndRecordLogin attempts combines lockout check with failed login tracking
// This is used by the AuthController to track both successful and failed logins
func (m *AccountLockoutMiddleware) CheckAndRecordLogin() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Only apply to login endpoints
		if c.Request.URL.Path != "/api/auth/login" && c.Request.URL.Path != "/api/platform/login" {
			c.Next()
			return
		}

		// Get email from request body
		var req struct {
			Email    string `json:"email" binding:"required,email"`
			Password string `json:"password" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			// Let validation handle it
			c.Next()
			return
		}

		// Check if account is locked
		isLocked, info, err := m.service.IsAccountLocked(c.Request.Context(), req.Email)
		if err != nil && err == services.ErrAccountLocked {
			c.JSON(http.StatusLocked, gin.H{
				"error": "account_locked",
				"message": "Account temporarily locked due to multiple failed login attempts",
				"details": gin.H{
					"locked_until":      info.LockedUntil.Format(time.RFC3339),
					"minutes_remaining": int(time.Until(info.LockedUntil).Minutes()),
				},
			})
			c.Abort()
			return
		}

		if isLocked {
			c.JSON(http.StatusLocked, gin.H{
				"error": "account_locked",
				"message": "Account temporarily locked due to multiple failed login attempts",
				"details": gin.H{
					"locked_until":      info.LockedUntil.Format(time.RFC3339),
					"minutes_remaining": int(time.Until(info.LockedUntil).Minutes()),
				},
			})
			c.Abort()
			return
		}

		// Store email and password in context for AuthController
		c.Set("login_email", req.Email)
		c.Set("login_password", req.Password)

		// Proceed to authentication
		c.Next()

		// After authentication, check if it was successful
		// Get the response status
		status := c.Writer.Status()

		// If authentication failed (401), record the failed login
		if status == http.StatusUnauthorized {
			locked, lockoutInfo, _ := m.service.RecordFailedLogin(c.Request.Context(), req.Email)
			if locked {
				// Account was just locked
				c.JSON(http.StatusLocked, gin.H{
					"error": "account_locked",
					"message": "Account temporarily locked due to multiple failed login attempts",
					"details": gin.H{
						"locked_until":      lockoutInfo.LockedUntil.Format(time.RFC3339),
						"minutes_remaining": int(time.Until(lockoutInfo.LockedUntil).Minutes()),
					},
				})
				return
			}
		}

		// If authentication succeeded (200), record the successful login
		if status == http.StatusOK {
			// Get claims from context to verify this was a successful login
			if claims, exists := c.Get(CurrentUserKey); exists {
				if userClaims, ok := claims.(*common.Claims); ok {
					// Record successful login - we need the email
					// The email was stored in context as "login_email"
					if email, exists := c.Get("login_email"); exists {
						m.service.RecordSuccessfulLogin(c.Request.Context(), email.(string))
					}
				}
			}
		}
	}
}
