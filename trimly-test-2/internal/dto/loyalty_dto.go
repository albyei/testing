package dto

type LoyaltyBalanceResponse struct {
    CustomerID   uint   `json:"customer_id"`
    CustomerName string `json:"customer_name"`
    Balance      int    `json:"balance"`
    Tier         string `json:"tier"` // "Silver", "Gold", "Platinum"
}

type LoyaltyTransactionResponse struct {
    ID          uint   `json:"id"`
    Type        string `json:"type"`
    Points      int    `json:"points"`
    Balance     int    `json:"balance"`
    Reference   string `json:"reference"`
    Note        string `json:"note"`
    CreatedAt   string `json:"created_at"`
}

type RedeemPointsRequest struct {
    CustomerID uint `json:"customer_id" binding:"required"`
    Points     int  `json:"points" binding:"required,min=1"`
}

type EarnPointsRequest struct {
    CustomerID   uint   `json:"customer_id" binding:"required"`
    Points       int    `json:"points" binding:"required,min=1"`
    TransactionID uint   `json:"transaction_id"`
    Reference    string `json:"reference"`
    Note         string `json:"note"`
}
