package controllers

import (
	"net/http"
	"strconv"

	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/services"
	"trimly/internal/utils"

	"github.com/gin-gonic/gin"
)

type NotificationController struct {
	notificationService *services.NotificationService
}

func NewNotificationController(notificationService *services.NotificationService) *NotificationController {
	return &NotificationController{
		notificationService: notificationService,
	}
}

// List returns all notifications for the current user
func (ctrl *NotificationController) List(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "10")
	unreadOnlyStr := c.DefaultQuery("unread_only", "false")

	page, err := strconv.Atoi(pageStr)
	if err != nil {
		utils.RespondError(c, http.StatusBadRequest, "Parameter halaman tidak valid")
		return
	}

	limit, err := strconv.Atoi(limitStr)
	if err != nil {
		utils.RespondError(c, http.StatusBadRequest, "Parameter batas tidak valid")
		return
	}

	unreadOnly := unreadOnlyStr == "true"

	notifications, total, err := ctrl.notificationService.
		WithDB(db).
		ListNotifications(claims.TenantID, claims.UserID, page, limit, unreadOnly)

	if err != nil {
		utils.RespondError(c, http.StatusInternalServerError, "Gagal mengambil notifikasi")
		return
	}

	var responses []dto.NotificationResponse
	for _, notification := range notifications {
		responses = append(responses, dto.NotificationResponse{
			ID:        notification.ID,
			Type:      notification.Type,
			Title:     notification.Title,
			Message:   notification.Message,
			IsRead:    notification.IsRead,
			ReadAt:    notification.ReadAt,
			CreatedAt: notification.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  responses,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

// UnreadCount returns the count of unread notifications
func (ctrl *NotificationController) UnreadCount(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	count, err := ctrl.notificationService.
		WithDB(db).
		GetUnreadCount(claims.TenantID, claims.UserID)

	if err != nil {
		utils.RespondError(c, http.StatusInternalServerError, "Gagal menghitung notifikasi belum dibaca")
		return
	}

	c.JSON(http.StatusOK, dto.UnreadCountResponse{UnreadCount: int(count)})
}

// MarkAsRead marks a notification as read
func (ctrl *NotificationController) MarkAsRead(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		utils.RespondError(c, http.StatusBadRequest, "ID notifikasi tidak valid")
		return
	}

	err = ctrl.notificationService.
		WithDB(db).
		MarkAsRead(claims.TenantID, claims.UserID, uint(id))

	if err != nil {
		if err.Error() == "unauthorized: notification does not belong to user" {
			utils.RespondError(c, http.StatusForbidden, "Tidak punya izin untuk menandai notifikasi ini")
			return
		}
		utils.RespondError(c, http.StatusInternalServerError, "Gagal menandai notifikasi sebagai dibaca")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Notifikasi ditandai sebagai dibaca"})
}

// ReadAll marks all notifications as read for the current user
func (ctrl *NotificationController) ReadAll(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	err := ctrl.notificationService.
		WithDB(db).
		MarkAllAsRead(claims.TenantID, claims.UserID)

	if err != nil {
		utils.RespondError(c, http.StatusInternalServerError, "Gagal menandai semua notifikasi sebagai dibaca")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Semua notifikasi ditandai sebagai dibaca"})
}
