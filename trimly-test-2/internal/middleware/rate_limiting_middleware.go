package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"trimly/internal/common"
	"trimly/internal/services"
)

// RateLimitingMiddleware handles rate limiting at HTTP layer
type RateLimitingMiddleware struct {
	service *services.SecurityService
}

// NewRateLimitingMiddleware creates a new RateLimitingMiddleware instance
func NewRateLimitingMiddleware(service *services.SecurityService) *RateLimitingMiddleware {
	return &RateLimitingMiddleware{
		service: service,
	}
}

// ByToken limits requests per access token
func (m *RateLimitingMiddleware) ByToken() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Try to get token from context (auth middleware sets claims)
		claims, exists := c.Get(CurrentUserKey)
		if !exists {
			// No auth, skip rate limiting for public endpoints
			c.Next()
			return
		}

		// Use user ID as identifier for rate limiting
		userClaims, ok := claims.(*common.Claims)
		if !ok {
			c.Next()
			return
		}

		identifier := strconv.Itoa(int(userClaims.UserID))

		// Check minute limit
		config := m.service.GetConfig()
		allowed, info, err := m.service.CheckRateLimit(
			c.Request.Context(),
			identifier,
			config.RateLimitPerMinute,
			1*time.Minute,
		)

		if err != nil && err == services.ErrRateLimitExceeded {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error": "rate_limit_exceeded",
				"message": "Too many requests. Please try again later",
				"details": gin.H{
					"reset_at":          info.ResetAt.Format(time.RFC3339),
					"seconds_remaining": int(time.Until(info.ResetAt).Seconds()),
				},
			})
			c.Abort()
			return
		}

		if !allowed {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error": "rate_limit_exceeded",
				"message": "Too many requests. Please try again later",
				"details": gin.H{
					"reset_at":          info.ResetAt.Format(time.RFC3339),
					"seconds_remaining": int(time.Until(info.ResetAt).Seconds()),
				},
			})
			c.Abort()
			return
		}

		// Record this request
		m.service.RecordRequest(c.Request.Context(), identifier)

		// Set rate limit headers
		c.Header("X-RateLimit-Limit", strconv.Itoa(info.Limit))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(info.Remaining))
		c.Header("X-RateLimit-Reset", info.ResetAt.Format(time.RFC3339))

		c.Next()
	}
}

// ByIP limits requests per IP address (for public endpoints)
func (m *RateLimitingMiddleware) ByIP() gin.HandlerFunc {
	return func(c *gin.Context) {
		identifier := c.ClientIP()

		// Stricter limit for IP-based (no auth)
		config := m.service.GetConfig()
		allowed, info, err := m.service.CheckRateLimit(
			c.Request.Context(),
			identifier,
			config.RateLimitPerMinute/2, // Half the rate for unauthenticated requests
			1*time.Minute,
		)

		if err != nil && err == services.ErrRateLimitExceeded {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error": "rate_limit_exceeded",
				"message": "Too many requests. Please try again later",
				"details": gin.H{
					"reset_at":          info.ResetAt.Format(time.RFC3339),
					"seconds_remaining": int(time.Until(info.ResetAt).Seconds()),
				},
			})
			c.Abort()
			return
		}

		if !allowed {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error": "rate_limit_exceeded",
				"message": "Too many requests. Please try again later",
				"details": gin.H{
					"reset_at":          info.ResetAt.Format(time.RFC3339),
					"seconds_remaining": int(time.Until(info.ResetAt).Seconds()),
				},
			})
			c.Abort()
			return
		}

		// Record this request
		m.service.RecordRequest(c.Request.Context(), identifier)

		c.Next()
	}
}
