package models

import (
	"errors"
	"trimly/internal/common"

	"gorm.io/gorm"
)

type Cart struct {
	gorm.Model
	TenantID   uint   `gorm:"not null;index" json:"tenant_id"`
	BranchID   uint   `gorm:"not null;index" json:"branch_id"`
	UserID     *uint  `gorm:"index" json:"user_id"`       // nil for customer cart
	CustomerID *uint  `gorm:"index" json:"customer_id"` // nil for staff cart
	Status     string `gorm:"type:varchar;default:'active'" json:"status"` // active, completed, abandoned

	// Relasi
	Items []CartItem `gorm:"foreignKey:CartID" json:"items,omitempty"`
}

type CartItem struct {
	gorm.Model
	CartID    uint    `gorm:"not null;index" json:"cart_id"`
	ItemType   string  `gorm:"type:varchar;not null" json:"item_type"` // "service", "product"
	ItemID     uint    `gorm:"not null" json:"item_id"`
	Quantity   int     `gorm:"not null;default:1" json:"quantity"`
	Price      float64 `gorm:"type:decimal;not null" json:"price"`
	HPP        float64 `gorm:"type:decimal" json:"hpp"`           // Harga Pokok Penjualan
	Discount   float64 `gorm:"type:decimal;default:0" json:"discount"`
	Subtotal   float64 `gorm:"type:decimal" json:"subtotal"` // (Price - Discount) * Quantity

	Cart *Cart `gorm:"foreignKey:CartID" json:"cart,omitempty"`
}

// Hooks untuk tenant isolation
func (c *Cart) BeforeCreate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (c.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

func (c *Cart) BeforeUpdate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (c.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

func (ci *CartItem) BeforeCreate(tx *gorm.DB) error {
	// Calculate subtotal
	ci.Subtotal = (ci.Price - ci.Discount) * float64(ci.Quantity)
	return nil
}

func (ci *CartItem) BeforeUpdate(tx *gorm.DB) error {
	// Recalculate subtotal on update
	ci.Subtotal = (ci.Price - ci.Discount) * float64(ci.Quantity)
	return nil
}
