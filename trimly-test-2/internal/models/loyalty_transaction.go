package models

import (
    "errors"
    "trimly/internal/common"
    "gorm.io/gorm"
)

// Transaction type constants
const (
    LoyaltyTypeEarn       = "earn"
    LoyaltyTypeRedeem     = "redeem"
    LoyaltyTypeExpiry     = "expiry"
    LoyaltyTypeAdjustment = "adjustment"
)

type LoyaltyTransaction struct {
    gorm.Model
    TenantID   uint   `gorm:"not null;index" json:"tenant_id"`
    CustomerID uint   `gorm:"not null;index" json:"customer_id"`
    UserID     uint   `gorm:"not null;index" json:"user_id"` // Staff who processed
    Type       string `gorm:"type:varchar;not null" json:"type"` // "earn", "redeem", "expiry", "adjustment"
    Points     int    `gorm:"not null" json:"points"` // Positive for earn, negative for redeem
    Balance    int    `gorm:"not null" json:"balance"` // Balance after transaction
    Reference  string `gorm:"type:varchar" json:"reference"` // Transaction ID, etc.
    Note       string `gorm:"type:text" json:"note"`

    // Relationships
    Customer *Customer `gorm:"foreignKey:CustomerID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"customer,omitempty"`
}

// Hooks for tenant isolation
func (l *LoyaltyTransaction) BeforeCreate(tx *gorm.DB) error {
    claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
    if !ok || (l.TenantID != claims.TenantID && !claims.IsPlatform) {
        return errors.New("tenant ID mismatch or missing claims")
    }
    return nil
}

func (l *LoyaltyTransaction) BeforeUpdate(tx *gorm.DB) error {
    claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
    if !ok || (l.TenantID != claims.TenantID && !claims.IsPlatform) {
        return errors.New("tenant ID mismatch or missing claims")
    }
    return nil
}
