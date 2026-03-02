package midtrans

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

type MidtransClient struct {
	config *Config
	client *http.Client
}

func NewMidtransClient(config *Config) *MidtransClient {
	return &MidtransClient{
		config: config,
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

type CreatePaymentRequest struct {
	TransactionDetails TransactionDetails `json:"transaction_details"`
	CustomerDetails   CustomerDetails   `json:"customer_details"`
	ItemDetails       []ItemDetail     `json:"item_details"`
}

type TransactionDetails struct {
	OrderID     string  `json:"order_id"`
	GrossAmount float64 `json:"gross_amount"`
}

type CustomerDetails struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
}

type ItemDetail struct {
	ID       string  `json:"id"`
	Price    float64 `json:"price"`
	Quantity int     `json:"quantity"`
	Name     string `json:"name"`
}

type PaymentResponse struct {
	Token         string `json:"token"`
	RedirectURL   string `json:"redirect_url"`
	TransactionID string `json:"transaction_id"`
}

type PaymentStatus struct {
	TransactionID string  `json:"transaction_id"`
	Status        string  `json:"status"`
	Amount        float64 `json:"amount"`
}

func (c *MidtransClient) CreatePayment(req CreatePaymentRequest) (*PaymentResponse, error) {
	if err := c.config.Validate(); err != nil {
		return nil, err
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequest("POST", c.config.Midtrans.APIURL+"/transactions", bytes.NewBuffer(body))
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Basic "+c.config.Midtrans.ServerKey)

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, errors.New("failed to create payment")
	}

	var result PaymentResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *MidtransClient) CheckStatus(transactionID string) (*PaymentStatus, error) {
	httpReq, err := http.NewRequest("GET", c.config.Midtrans.APIURL+"/transactions/"+transactionID, nil)
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Authorization", "Basic "+c.config.Midtrans.ServerKey)

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, errors.New("failed to check payment status: " + string(body))
	}

	var result PaymentStatus
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *MidtransClient) ProcessRefund(transactionID string) error {
	httpReq, err := http.NewRequest("POST", c.config.Midtrans.APIURL+"/transactions/"+transactionID+"/refund", nil)
	if err != nil {
		return err
	}

	httpReq.Header.Set("Authorization", "Basic "+c.config.Midtrans.ServerKey)

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return errors.New("failed to process refund")
	}

	return nil
}
