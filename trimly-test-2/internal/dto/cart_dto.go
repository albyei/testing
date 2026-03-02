package dto

type CartResponse struct {
	ID         uint               `json:"id"`
	BranchID   uint               `json:"branch_id"`
	UserID     *uint              `json:"user_id"`
	CustomerID *uint              `json:"customer_id"`
	Status     string             `json:"status"`
	Items      []CartItemResponse `json:"items"`
	Subtotal   float64            `json:"subtotal"`
	Tax        float64            `json:"tax"`
	Total      float64            `json:"total"`
}

type CartItemResponse struct {
	ID       uint    `json:"id"`
	ItemType string  `json:"item_type"`
	ItemID   uint    `json:"item_id"`
	Quantity int     `json:"quantity"`
	Price    float64 `json:"price"`
	Discount float64 `json:"discount"`
	Subtotal float64 `json:"subtotal"`
	// Product/Service details populated separately
	ItemName string `json:"item_name,omitempty"`
}

type CreateCartRequest struct {
	BranchID uint `json:"branch_id" binding:"required"`
}

type AddCartItemRequest struct {
	CartID   uint    `json:"cart_id" binding:"required"`
	ItemType string  `json:"item_type" binding:"required,oneof=service product"`
	ItemID   uint    `json:"item_id" binding:"required"`
	Quantity int     `json:"quantity" binding:"required,min=1"`
	Price    float64 `json:"price" binding:"required"`
	Discount float64 `json:"discount"`
}

type RemoveCartItemRequest struct {
	CartItemID uint `json:"cart_item_id" binding:"required"`
}

type CheckoutRequest struct {
	CartID        uint   `json:"cart_id" binding:"required"`
	CustomerID    *uint  `json:"customer_id"`
	CustomerName  string `json:"customer_name"`
	PaymentMethod string `json:"payment_method" binding:"required"`
	Notes         string `json:"notes"`
}

type ReceiptResponse struct {
	TransactionID uint     `json:"transaction_id"`
	InvoiceNumber string   `json:"invoice_number"`
	CustomerName  string   `json:"customer_name"`
	Items         []string `json:"items"`
	Subtotal      float64  `json:"subtotal"`
	Tax           float64  `json:"tax"`
	ServiceCharge float64  `json:"service_charge"`
	Total         float64  `json:"total"`
	Payment       string   `json:"payment"`
	DateTime      string   `json:"date_time"`
}
