package dto

type PaymentGatewayResponse struct {
	Token         string `json:"token"`
	RedirectURL   string `json:"redirect_url"`
	TransactionID string `json:"transaction_id"`
}

type CreateDepositPaymentRequest struct {
	BookingID uint `json:"booking_id" binding:"required"`
}

type PaymentStatus struct {
	TransactionID string  `json:"transaction_id"`
	Status        string  `json:"status"`
	Amount        float64 `json:"amount"`
}
