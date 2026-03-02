package midtrans

import (
	"bytes"
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	config *Config
	client *http.Client
}

func NewClient(config *Config) *Client {
	return &Client{
		config: config,
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

type PaymentRequest struct {
	PaymentType   string          `json:"payment_type"`
	TransactionID string          `json:"transaction_id"`
	GrossAmount   float64         `json:"gross_amount"`
	OrderID       string          `json:"order_id"`
	CustomerDetails CustomerDetails `json:"customer_details"`
	ItemDetails   []ItemDetail    `json:"item_details"`
}

type CustomerDetails struct {
	FirstName string `json:"first_name"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
}

type ItemDetail struct {
	ID    string  `json:"id"`
	Price float64 `json:"price"`
	Qty   int     `json:"quantity"`
	Name  string  `json:"name"`
}

type PaymentResponse struct {
	StatusCode    string `json:"status_code"`
	StatusMessage string `json:"status_message"`
	RedirectURL   string `json:"redirect_url"`
	Token         string `json:"token"`
}

type WebhookNotification struct {
	TransactionID string  `json:"transaction_id"`
	Status       string  `json:"status"`
	PaymentType  string  `json:"payment_type"`
	GrossAmount  float64 `json:"gross_amount"`
	SignatureKey string  `json:"signature_key"`
}

type StatusResponse struct {
	StatusCode    string  `json:"status_code"`
	StatusMessage string  `json:"status_message"`
	TransactionStatus string `json:"transaction_status"`
	GrossAmount  float64 `json:"gross_amount"`
}

// CreatePayment creates a payment request
func (c *Client) CreatePayment(req *PaymentRequest) (*PaymentResponse, error) {
	url := fmt.Sprintf("%s/charge", c.config.Midtrans.APIURL)

	// Marshal request to JSON
	jsonData, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}

	httpReq.SetBasicAuth(c.config.Midtrans.ServerKey, "")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result PaymentResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// CheckPaymentStatus checks the status of a transaction
func (c *Client) CheckPaymentStatus(orderID string) (*StatusResponse, error) {
	url := fmt.Sprintf("%s/%s/status", c.config.Midtrans.APIURL, orderID)

	httpReq, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	httpReq.SetBasicAuth(c.config.Midtrans.ServerKey, "")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result StatusResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// ValidateWebhookSignature validates webhook notification signature
// Note: This is a simplified implementation. For production, implement proper SHA512 signature validation
func (c *Client) ValidateWebhookSignature(notif *WebhookNotification, orderID string) bool {
	// TODO: Implement proper SHA512 signature validation
	// Midtrans signature format: SHA512(order_id + status + gross_amount + server_key)
	signatureString := fmt.Sprintf("%s%s%.2f%s",
		orderID, notif.Status, notif.GrossAmount, c.config.Midtrans.ServerKey)
	hash := sha512.Sum512([]byte(signatureString))
	expectedSignature := fmt.Sprintf("%x", hash)

	return expectedSignature == notif.SignatureKey
}
