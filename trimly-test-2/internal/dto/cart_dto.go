package dto

type CartResponse struct {
	ID         uint              `json:"id"`
	BranchID   uint              `json:"branch_id"`
	UserID     *uint             `json:"user_id"`
	CustomerID *uint             `json:"customer_id"`
	Status     string            `json:"status"`
	Items      []CartItemResponse `json:"items"`
	Subtotal   float64           `json:"subtotal"`
	Tax        float64           `json:"tax"`
	ServiceCharge float64         `json:"service_charge"`
	Total      float64           `json:"total"`
}

type CartItemResponse struct {
	ID       uint    `json:"id"`
	ItemType string  `json:"item_type"`
	ItemID   uint    `json:"item_id"`
	Quantity int     `json:"quantity"`
	Price    float64 `json:"price"`
	HPP      float64 `json:"hpp"`
	Discount float64 `json:"discount"`
	Subtotal float64 `json:"subtotal"`
	// Product/Service details populated separately
	ItemName     string  `json:"item_name,omitempty"`
	ItemDuration  int     `json:"item_duration,omitempty"` // For services (in minutes)
	SKU          string  `json:"sku,omitempty"`          // For products
}

type AddCartItemRequest struct {
	BranchID uint   `json:"branch_id" binding:"required"`
	ItemType string `json:"item_type" binding:"required,oneof=service product"`
	ItemID   uint   `json:"item_id" binding:"required"`
	Quantity int    `json:"quantity" binding:"required,min=1"`
	Discount float64 `json:"discount" binding:"min=0,max=100"`
}

type RemoveCartItemRequest struct {
	CartItemID uint `json:"cart_item_id" binding:"required"`
}

type UpdateCartItemRequest struct {
	CartItemID uint    `json:"cart_item_id" binding:"required"`
	Quantity   int     `json:"quantity" binding:"required,min=1"`
	Discount   float64 `json:"discount" binding:"min=0,max=100"`
}

type CheckoutRequest struct {
	CartID        uint   `json:"cart_id" binding:"required"`
	CustomerID    *uint  `json:"customer_id"`
	CustomerName  string `json:"customer_name" binding:"required"`
	PaymentMethod string `json:"payment_method" binding:"required,oneof=cash transfer qris"`
	Notes         string `json:"notes"`
}

type ReceiptResponse struct {
	TransactionID uint     `json:"transaction_id"`
	InvoiceNumber string   `json:"invoice_number"`
	CustomerName string   `json:"customer_name"`
	Items       []string `json:"items"`
	Subtotal    float64  `json:"subtotal"`
	Tax         float64  `json:"tax"`
	ServiceCharge float64  `json:"service_charge"`
	Total       float64  `json:"total"`
	Payment     string   `json:"payment"`
	DateTime    string   `json:"date_time"`
}

type ClearCartRequest struct {
	CartID uint `json:"cart_id" binding:"required"`
}
