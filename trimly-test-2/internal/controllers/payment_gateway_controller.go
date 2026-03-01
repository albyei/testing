package controllers

import (
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/models"
	"trimly/internal/services"
	"trimly/pkg/midtrans"

	"github.com/gin-gonic/gin"
)

type PaymentGatewayController struct {
	paymentService *services.PaymentGatewayService
}

func NewPaymentGatewayController(paymentService *services.PaymentGatewayService) *PaymentGatewayController {
	return &PaymentGatewayController{
		paymentService: paymentService,
	}
}

// CreateDepositPayment creates deposit payment for booking
func (ctrl *PaymentGatewayController) CreateDepositPayment(c *gin.Context) {
	var req dto.CreateDepositPaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	db := middleware.GetDB(c)

	// Get booking and customer
	var booking models.Booking
	if err := db.Preload("Customer").First(&booking, req.BookingID).Error; err != nil {
		c.JSON(404, gin.H{"error": "booking not found"})
		return
	}

	// Set deposit amount (e.g., 20% of service price)
	// Get service to get price
	var service models.Service
	if err := db.First(&service, booking.ServiceID).Error; err != nil {
		c.JSON(404, gin.H{"error": "service not found"})
		return
	}

	depositAmount := service.Price * 0.2

	response, err := ctrl.paymentService.
		WithDB(db).
		CreateDepositPayment(req.BookingID, booking.Customer, depositAmount)

	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	c.JSON(201, gin.H{"data": response})
}

// HandleMidtransWebhook handles Midtrans webhook notification
func (ctrl *PaymentGatewayController) HandleMidtransWebhook(c *gin.Context) {
	var notif midtrans.WebhookNotification
	if err := c.ShouldBindJSON(&notif); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	db := middleware.GetDB(c)
	if err := ctrl.paymentService.WithDB(db).HandleWebhook(&notif); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{"message": "Webhook processed"})
}
