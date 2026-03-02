package services

import (
	"errors"
	"fmt"
	"time"
	"trimly/internal/dto"
	"trimly/internal/models"
	"trimly/pkg/midtrans"

	"gorm.io/gorm"
)

type PaymentGatewayService struct {
	db     *gorm.DB
	client *midtrans.Client
}

func NewPaymentGatewayService(db *gorm.DB) *PaymentGatewayService {
	return &PaymentGatewayService{
		db:     db,
		client: midtrans.NewClient(midtrans.GetConfig()),
	}
}

func (s *PaymentGatewayService) GetDB() *gorm.DB {
	return s.db
}

func (s *PaymentGatewayService) WithDB(db *gorm.DB) *PaymentGatewayService {
	return &PaymentGatewayService{db: db, client: s.client}
}

// CreateDepositPayment creates a deposit payment for booking
func (s *PaymentGatewayService) CreateDepositPayment(bookingID uint, customer *models.Customer, amount float64) (*dto.PaymentGatewayResponse, error) {
	// Generate order ID
	orderID := fmt.Sprintf("BK-DEP-%d-%d", bookingID, time.Now().Unix())

	// Create Midtrans payment request
	req := &midtrans.PaymentRequest{
		PaymentType: "gopay", // Or other payment types like "qris"
		TransactionID: orderID,
		GrossAmount:   amount,
		OrderID:       orderID,
		CustomerDetails: midtrans.CustomerDetails{
			FirstName: customer.Name,
			Email:     customer.Email,
			Phone:     customer.Phone,
		},
		ItemDetails: []midtrans.ItemDetail{
			{
				ID:    fmt.Sprintf("%d", bookingID),
				Price:  amount,
				Qty:    1,
				Name:   "Booking Deposit",
			},
		},
	}

	// Call Midtrans API
	response, err := s.client.CreatePayment(req)
	if err != nil {
		return nil, err
	}

	if response.StatusCode != "201" {
		return nil, errors.New("failed to create payment: " + response.StatusMessage)
	}

	// Save payment record (placeholder - will be linked to transaction after booking is confirmed)
	payment := &models.Payment{
		TransactionID:   bookingID, // Will be updated when transaction is created
		PaymentMethodID: 1,           // Midtrans payment method
		Amount:          amount,
	}

	s.db.Create(payment)

	return &dto.PaymentGatewayResponse{
		PaymentURL: response.RedirectURL,
		Token:       response.Token,
		OrderID:     orderID,
		ExpiryTime:  time.Now().Add(24 * time.Hour).Format(time.RFC3339),
	}, nil
}

// HandleWebhook handles payment notification from Midtrans
func (s *PaymentGatewayService) HandleWebhook(notification *midtrans.WebhookNotification) error {
	// Validate signature
	if !s.client.ValidateWebhookSignature(notification, notification.TransactionID) {
		return errors.New("invalid webhook signature")
	}

	// Update payment status
	var payment models.Payment
	if err := s.db.Where("transaction_id = ?", notification.TransactionID).First(&payment).Error; err != nil {
		return errors.New("payment not found")
	}

	// Update based on status
	// If payment successful, confirm booking
	if notification.Status == "settlement" || notification.Status == "capture" {
		// TODO: Confirm booking if this is a booking deposit
		// This would involve updating the booking status to "confirmed"
	}

	return nil
}

// CheckPaymentStatus checks payment status from Midtrans
func (s *PaymentGatewayService) CheckPaymentStatus(orderID string) (*models.Payment, error) {
	// Call Midtrans status API
	statusResp, err := s.client.CheckPaymentStatus(orderID)
	if err != nil {
		return nil, err
	}

	// Find payment by order ID
	var payment models.Payment
	if err := s.db.Where("transaction_id = ?", orderID).First(&payment).Error; err != nil {
		return nil, errors.New("payment not found")
	}

	// Update payment based on status (simplified)
	// TODO: Add proper status tracking field to Payment model
	_ = statusResp.TransactionStatus

	return &payment, nil
}

// ProcessRefund processes refund for payment
func (s *PaymentGatewayService) ProcessRefund(transactionID uint, amount float64) error {
	// TODO: Implement refund logic
	// This requires calling Midtrans refund API
	return errors.New("not implemented")
}
