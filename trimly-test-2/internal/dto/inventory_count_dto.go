package dto

type CreateInventoryCountRequest struct {
	BranchID uint   `json:"branch_id" binding:"required"`
	Notes    string `json:"notes"`
}

type InventoryCountDetailRequest struct {
	ProductID   uint `json:"product_id" binding:"required"`
	ActualStock int  `json:"actual_stock" binding:"required"`
	Note        string `json:"note"`
}

type UpdateCountDetailsRequest struct {
	Details []InventoryCountDetailRequest `json:"details" binding:"required"`
}

type InventoryCountResponse struct {
	ID         uint                          `json:"id"`
	BranchID   uint                          `json:"branch_id"`
	CountDate  string                        `json:"count_date"`
	Status     string                        `json:"status"`
	CountedBy  *uint                         `json:"counted_by,omitempty"`
	ApprovedBy *uint                         `json:"approved_by,omitempty"`
	ApprovedAt *string                       `json:"approved_at,omitempty"`
	Notes      string                        `json:"notes"`
	CreatedAt  string                        `json:"created_at"`
	Details    []InventoryCountDetailResponse `json:"details"`
}

type InventoryCountDetailResponse struct {
	ID             uint   `json:"id"`
	InventoryCountID uint `json:"inventory_count_id"`
	ProductID      uint   `json:"product_id"`
	ProductName    string `json:"product_name,omitempty"`
	ExpectedStock  int    `json:"expected_stock"`
	ActualStock    int    `json:"actual_stock"`
	Variance       int    `json:"variance"`
	Note           string `json:"note"`
}
