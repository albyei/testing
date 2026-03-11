package services

import (
	"errors"
	"fmt"
	"trimly/internal/dto"
	"trimly/internal/models"
	"crypto/sha512"
	"encoding/hex"
	"trimly/pkg/midtrans"

	"gorm.io/gorm"
)

type PaymentGatewayService struct {
	db              *gorm.DB
	midtransClient  *midtrans.MidtransClient
}

func NewPaymentGatewayService(db *gorm.DB, midtransConfig *midtrans.Config) *PaymentGatewayService {
	return &PaymentGatewayService{
		db:              db,
		midtransClient:  midtrans.NewMidtransClient(midtransConfig),
	}
}

func (s *PaymentGatewayService) GetDB() *gorm.DB {
	return s.db
}

func (s *PaymentGatewayService) WithDB(db *gorm.DB) *PaymentGatewayService {
	return &PaymentGatewayService{db: db, midtransClient: s.midtransClient}
}

// CreateDepositPayment creates a deposit payment for booking
func (s *PaymentGatewayService) CreateDepositPayment(tenantID, bookingID uint, amount float64) (*dto.PaymentGatewayResponse, error) {
	// Get booking with customer details and validate tenant
	var booking models.Booking
	if err := s.db.Preload("Customer").Where("id = ? AND tenant_id = ?", bookingID, tenantID).First(&booking).Error; err != nil {
		return nil, errors.New("booking not found")
	}

	// Create payment request
	req := midtrans.CreatePaymentRequest{
		TransactionDetails: midtrans.TransactionDetails{
			OrderID:     fmt.Sprintf("DEPOSIT-%d-%d", booking.ID, booking.CreatedAt.Unix()),
			GrossAmount: amount,
		},
		CustomerDetails: midtrans.CustomerDetails{
			FirstName: booking.Customer.Name,
			Email:     booking.Customer.Email,
			Phone:     booking.Customer.Phone,
		},
	}

	resp, err := s.midtransClient.CreatePayment(req)
	if err != nil {
		return nil, err
	}

	// Save payment to database
	payment := models.Payment{
		BookingID:       &booking.ID,
		Amount:          amount,
		Status:          "pending",
		TransactionID:   resp.TransactionID,
		PaymentMethodID: 2, // Midtrans
	}
	if err := s.db.Create(&payment).Error; err != nil {
		return nil, err
	}

	return &dto.PaymentGatewayResponse{
		Token:        resp.Token,
		RedirectURL:  resp.RedirectURL,
		TransactionID: resp.TransactionID,
	}, nil
}

// HandlePaymentNotification handles payment notification from Midtrans
func (s *PaymentGatewayService) HandlePaymentNotification(tenantID uint, notification map[string]interface{}) error {
	transactionID, ok := notification["transaction_id"].(string)
	if !ok {
		return errors.New("transaction_id is required")
	}

	status, ok := notification["status"].(string)
	if !ok {
		return errors.New("status is required")
	}

	// Find payment by transaction ID
	var payment models.Payment
	if err := s.db.Where("transaction_id = ?", transactionID).First(&payment).Error; err != nil {
		return errors.New("payment not found")
	}

	// Validate payment belongs to tenant (for internal calls, not webhook)
	if tenantID != 0 && payment.BookingID != nil {
		var booking models.Booking
		if err := s.db.Select("tenant_id").First(&booking, *payment.BookingID).Error; err == nil {
			if booking.TenantID != tenantID {
				return errors.New("payment does not belong to this tenant")
			}
		}
	}

	// Update payment status
	newStatus := "pending"
	if status == "settlement" || status == "capture" {
		newStatus = "completed"
	} else if status == "deny" || status == "cancel" || status == "expire" {
		newStatus = "failed"
	}

	if err := s.db.Model(&payment).Update("status", newStatus).Error; err != nil {
		return err
	}

	// If payment completed, update booking status
	if newStatus == "completed" && payment.BookingID != nil {
		var booking models.Booking
		s.db.First(&booking, *payment.BookingID)
		booking.Status = "confirmed"
		s.db.Save(&booking)
	}

	return nil
}

// CheckPaymentStatus checks payment status
func (s *PaymentGatewayService) CheckPaymentStatus(orderID string) (*dto.PaymentStatus, error) {
	status, err := s.midtransClient.CheckStatus(orderID)
	if err != nil {
		return nil, err
	}

	return &dto.PaymentStatus{
		TransactionID: status.TransactionID,
		Status:        status.Status,
		Amount:        status.Amount,
	}, nil
}

// ProcessRefund processes refund
func (s *PaymentGatewayService) ProcessRefund(paymentID uint) error {
	var payment models.Payment
	if err := s.db.First(&payment, paymentID).Error; err != nil {
		return errors.New("payment not found")
	}

	if payment.TransactionID == "" {
		return errors.New("no transaction ID to refund")
	}

	err := s.midtransClient.ProcessRefund(payment.TransactionID)
	if err != nil {
		return err
	}

	payment.Status = "refunded"
	return s.db.Save(&payment).Error
}

// VerifyWebhookSignature verifies the signature from Midtrans webhook
func (s *PaymentGatewayService) VerifyWebhookSignature(notification map[string]interface{}, signatureKey string, receivedSignature string) bool {
	// Get the order ID and status code from notification
	orderID, ok := notification["order_id"].(string)
	if !ok {
		orderID, _ = notification["transaction_id"].(string)
	}

	statusCode, ok := notification["status_code"].(string)
	if !ok {
		statusCode = "200"
	}

	grossAmount, ok := notification["gross_amount"].(string)
	if !ok {
		grossAmount = "0"
	}

	// Build the signature string according to Midtrans documentation
	// Format: SHA512(order_id + status_code + gross_amount + SERVER_KEY)
	signatureString := fmt.Sprintf("%s%s%s%s", orderID, statusCode, grossAmount, signatureKey)

	// Calculate SHA512 hash
	hash := sha512.Sum512([]byte(signatureString))
	calculatedSignature := hex.EncodeToString(hash[:])

	// Compare with received signature
	return calculatedSignature == receivedSignature
}

// HandlePaymentNotificationWithVerification handles payment notification with signature verification
func (s *PaymentGatewayService) HandlePaymentNotificationWithVerification(tenantID uint, notification map[string]interface{}, signatureKey string, receivedSignature string) error {
	// Verify signature first
	if !s.VerifyWebhookSignature(notification, signatureKey, receivedSignature) {
		return errors.New("invalid signature: webhook signature verification failed")
	}

	// If signature is valid, process the notification
	return s.HandlePaymentNotification(tenantID, notification)
}
