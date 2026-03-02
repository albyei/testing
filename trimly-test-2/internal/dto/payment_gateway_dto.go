package dto

type PaymentGatewayResponse struct {
	PaymentURL string `json:"payment_url"`
	Token      string `json:"token"`
	OrderID    string `json:"order_id"`
	ExpiryTime string `json:"expiry_time"`
}

type CreateDepositPaymentRequest struct {
	BookingID uint `json:"booking_id" binding:"required"`
}
