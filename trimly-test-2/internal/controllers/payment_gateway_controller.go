package controllers

import (
	"net/http"
	"strconv"

	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/services"

	"github.com/gin-gonic/gin"
)

type PaymentGatewayController struct {
	paymentGatewayService *services.PaymentGatewayService
}

func NewPaymentGatewayController(paymentGatewayService *services.PaymentGatewayService) *PaymentGatewayController {
	return &PaymentGatewayController{
		paymentGatewayService: paymentGatewayService,
	}
}

// CreateDepositPayment creates deposit payment for booking
func (ctrl *PaymentGatewayController) CreateDepositPayment(c *gin.Context) {
	var req dto.CreateDepositPaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	// Get booking to verify it exists and belongs to tenant
	var booking models.Booking
	if err := db.Where("id = ? AND tenant_id = ?", req.BookingID, claims.TenantID).First(&booking).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "booking not found"})
		return
	}

	// Set deposit amount (e.g., 20% of service price)
	var service models.Service
	if err := db.First(&service, booking.ServiceID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "service not found"})
		return
	}

	depositAmount := service.Price * 0.2

	resp, err := ctrl.paymentGatewayService.WithDB(db).
		CreateDepositPayment(claims.TenantID, req.BookingID, depositAmount)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

// HandleWebhook handles payment notification from Midtrans
func (ctrl *PaymentGatewayController) HandleWebhook(c *gin.Context) {
	var notification map[string]interface{}
	if err := c.ShouldBindJSON(&notification); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Webhooks are externally authenticated by Midtrans signature, so tenantID is 0
	err := ctrl.paymentGatewayService.WithDB(middleware.GetDB(c)).
		HandlePaymentNotification(0, notification)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Webhook processed"})
}

// CheckPaymentStatus checks payment status from Midtrans
func (ctrl *PaymentGatewayController) CheckPaymentStatus(c *gin.Context) {
	orderID := c.Query("order_id")
	if orderID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order_id is required"})
		return
	}

	db := middleware.GetDB(c)

	status, err := ctrl.paymentGatewayService.WithDB(db).
		CheckPaymentStatus(orderID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": status})
}

// ProcessRefund processes refund for a payment
func (ctrl *PaymentGatewayController) ProcessRefund(c *gin.Context) {
	paymentIDStr := c.Param("id")
	paymentID, err := strconv.ParseUint(paymentIDStr, 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid payment ID"})
		return
	}

	db := middleware.GetDB(c)

	if err := ctrl.paymentGatewayService.WithDB(db).
		ProcessRefund(uint(paymentID)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Refund processed successfully"})
}
