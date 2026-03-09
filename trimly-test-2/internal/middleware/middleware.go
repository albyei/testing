package middleware

import (
	"trimly/internal/common"
	"trimly/internal/models"
	"trimly/internal/utils"
	"trimly/pkg/database"

	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const CurrentUserKey = "currentUser"
const TenantIDKey = "tenantID"

func TenantScope(tenantID uint) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if db.Statement.Schema == nil {
			return db
		}
		// Check if tenant_id field exists in the model
		if _, ok := db.Statement.Schema.FieldsByDBName["tenant_id"]; ok {
			return db.Where("tenant_id = ?", tenantID)
		}
		return db
	}
}

func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString := c.GetHeader("Authorization")
		if tokenString == "" {
			c.JSON(401, gin.H{"error": "Authorization header required"})
			c.Abort()
			return
		}

		if len(tokenString) > 7 && tokenString[:7] == "Bearer " {
			tokenString = tokenString[7:]
		}

		claims, err := utils.ValidateToken(tokenString)
		if err != nil {
			c.JSON(401, gin.H{"error": "Invalid token"})
			c.Abort()
			return
		}
		ctx := context.WithValue(c.Request.Context(), "claims", claims)
		c.Request = c.Request.WithContext(ctx)

		// Validasi tenant access
		if !claims.IsPlatform && claims.TenantID > 0 {
			db := database.DB.Session(&gorm.Session{NewDB: true}).Scopes(TenantScope(claims.TenantID)) // Tambah reset session
			c.Set("db", db)
		} else {
			c.Set("db", database.DB.Session(&gorm.Session{NewDB: true})) // Reset
		}

		c.Set(CurrentUserKey, claims)
		c.Set(TenantIDKey, claims.TenantID)

		// Audit log sederhana (sync untuk hindari race, atau pakai channel jika perlu async)
		// Audit log (async untuk performa)
		go func(uid, tid uint, method, path, ip string) {
			defer func() {
				if r := recover(); r != nil {
					// silently recover from panic in logging
				}
			}()

			// Use background context for async operation
			database.DB.WithContext(context.Background()).Create(&models.AuditLog{
				UserID:   uid,
				TenantID: tid,
				Action:   method + " " + path,
				Details:  "Request from " + ip,
			})
		}(claims.UserID, claims.TenantID, c.Request.Method, c.Request.URL.Path, c.ClientIP())

		c.Next()
	}
}

func GetDB(c *gin.Context) *gorm.DB {
	if db, exists := c.Get("db"); exists {
		return db.(*gorm.DB).WithContext(c.Request.Context()) // Tambah WithContext
	}
	return database.DB.WithContext(c.Request.Context())
}

func GetRedis(c *gin.Context) interface{} {
	if redis, exists := c.Get("redis"); exists {
		return redis
	}
	return database.Redis
}

// middleware/permission.go
func PermissionMiddleware(requiredPerm string) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims := c.MustGet(CurrentUserKey).(*common.Claims)
		db := GetDB(c).Session(&gorm.Session{NewDB: true}) // Reset session di sini

		var user models.User
		if err := db.Where("id = ?", claims.UserID).Preload("Role.Permissions").First(&user).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal verifikasi permission", "details": err.Error()})
			c.Abort()
			return
		}

		hasPerm := false
		for _, p := range user.Role.Permissions {
			if p.Code == requiredPerm {
				hasPerm = true
				break
			}
		}

		if !hasPerm && user.Role.Name != "Owner" {
			c.JSON(http.StatusForbidden, gin.H{"error": "Izin ditolak"})
			c.Abort()
			return
		}

		c.Next()
	}
}
