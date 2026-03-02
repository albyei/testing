package models

import (
	"context"
	"testing"

	"trimly/internal/common"

	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// setupTestDB creates an in-memory SQLite database for testing
func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.NoError(t, err)

	// Auto-migrate all models
	err = db.AutoMigrate(
		&Customer{},
		&LoyaltyTransaction{},
	)
	assert.NoError(t, err)

	return db
}

// TestLoyaltyTransaction_Constants verifies that all loyalty type constants are defined
func TestLoyaltyTransaction_Constants(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{"LoyaltyTypeEarn", LoyaltyTypeEarn},
		{"LoyaltyTypeRedeem", LoyaltyTypeRedeem},
		{"LoyaltyTypeExpiry", LoyaltyTypeExpiry},
		{"LoyaltyTypeAdjustment", LoyaltyTypeAdjustment},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NotEmpty(t, tt.value, "Constant %s should not be empty", tt.name)
		})
	}
}

// TestLoyaltyTransaction_BeforeCreate_WithValidClaims tests that BeforeCreate succeeds with valid claims
func TestLoyaltyTransaction_BeforeCreate_WithValidClaims(t *testing.T) {
	db := setupTestDB(t)

	// Create a customer
	customer := Customer{
		TenantID:      1,
		Name:          "Test Customer",
		Email:         "test@example.com",
		LoyaltyPoints: 100,
	}
	err := db.Create(&customer).Error
	assert.NoError(t, err)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Create loyalty transaction with valid tenant ID
	tx := &LoyaltyTransaction{
		TenantID:   1,
		CustomerID: customer.ID,
		UserID:     1,
		Type:       LoyaltyTypeEarn,
		Points:     50,
		Balance:    150,
		Reference:  "TXN001",
		Note:       "Test transaction",
	}

	// Create DB with context containing claims
	result := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(tx)
	assert.NoError(t, result.Error)
	assert.NotZero(t, tx.ID)
}

// TestLoyaltyTransaction_BeforeCreate_WithPlatformClaims tests that platform users can create transactions
func TestLoyaltyTransaction_BeforeCreate_WithPlatformClaims(t *testing.T) {
	db := setupTestDB(t)

	// Create a customer
	customer := Customer{
		TenantID:      2,
		Name:          "Test Customer",
		Email:         "test2@example.com",
		LoyaltyPoints: 100,
	}
	err := db.Create(&customer).Error
	assert.NoError(t, err)

	// Create platform claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "platform@trimly.com",
		TenantID:   0,
		IsPlatform: true,
	}

	// Create loyalty transaction with different tenant ID (allowed for platform)
	tx := &LoyaltyTransaction{
		TenantID:   2,
		CustomerID: customer.ID,
		UserID:     1,
		Type:       LoyaltyTypeAdjustment,
		Points:     -10,
		Balance:    90,
		Reference:  "TXN002",
		Note:       "Platform adjustment",
	}

	// Create DB with context containing platform claims
	result := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(tx)
	assert.NoError(t, result.Error)
	assert.NotZero(t, tx.ID)
}

// TestLoyaltyTransaction_BeforeCreate_TenantMismatch tests that tenant ID mismatch fails
func TestLoyaltyTransaction_BeforeCreate_TenantMismatch(t *testing.T) {
	db := setupTestDB(t)

	// Create a customer
	customer := Customer{
		TenantID:      1,
		Name:          "Test Customer",
		Email:         "test@example.com",
		LoyaltyPoints: 100,
	}
	err := db.Create(&customer).Error
	assert.NoError(t, err)

	// Create claims for tenant 1
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Create loyalty transaction with different tenant ID (should fail)
	tx := &LoyaltyTransaction{
		TenantID:   999, // Different tenant
		CustomerID: customer.ID,
		UserID:     1,
		Type:       LoyaltyTypeEarn,
		Points:     50,
		Balance:    150,
		Reference:  "TXN003",
		Note:       "Test transaction",
	}

	// Create DB with context containing claims
	result := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(tx)
	assert.Error(t, result.Error)
	assert.Contains(t, result.Error.Error(), "tenant ID mismatch")
}

// TestLoyaltyTransaction_BeforeCreate_MissingClaims tests that missing claims fail
func TestLoyaltyTransaction_BeforeCreate_MissingClaims(t *testing.T) {
	db := setupTestDB(t)

	// Create a customer
	customer := Customer{
		TenantID:      1,
		Name:          "Test Customer",
		Email:         "test@example.com",
		LoyaltyPoints: 100,
	}
	err := db.Create(&customer).Error
	assert.NoError(t, err)

	// Create loyalty transaction without claims
	tx := &LoyaltyTransaction{
		TenantID:   1,
		CustomerID: customer.ID,
		UserID:     1,
		Type:       LoyaltyTypeEarn,
		Points:     50,
		Balance:    150,
		Reference:  "TXN004",
		Note:       "Test transaction",
	}

	// Create without context (no claims)
	result := db.Create(tx)
	assert.Error(t, result.Error)
	assert.Contains(t, result.Error.Error(), "tenant ID mismatch or missing claims")
}

// TestLoyaltyTransaction_BeforeUpdate_TenantMismatch tests that update with tenant mismatch fails
func TestLoyaltyTransaction_BeforeUpdate_TenantMismatch(t *testing.T) {
	db := setupTestDB(t)

	// Create a customer
	customer := Customer{
		TenantID:      1,
		Name:          "Test Customer",
		Email:         "test@example.com",
		LoyaltyPoints: 100,
	}
	err := db.Create(&customer).Error
	assert.NoError(t, err)

	// Create claims for tenant 1
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Create loyalty transaction
	tx := &LoyaltyTransaction{
		TenantID:   1,
		CustomerID: customer.ID,
		UserID:     1,
		Type:       LoyaltyTypeEarn,
		Points:     50,
		Balance:    150,
		Reference:  "TXN005",
		Note:       "Test transaction",
	}

	err = db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(tx).Error
	assert.NoError(t, err)

	// Try to update with different tenant ID in the transaction
	tx.TenantID = 999
	result := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Save(tx)
	assert.Error(t, result.Error)
	assert.Contains(t, result.Error.Error(), "tenant ID mismatch")
}

// TestLoyaltyTransaction_EarnPoints tests earning points scenario
func TestLoyaltyTransaction_EarnPoints(t *testing.T) {
	db := setupTestDB(t)

	// Create a customer
	customer := Customer{
		TenantID:      1,
		Name:          "Test Customer",
		Email:         "test@example.com",
		LoyaltyPoints: 100,
	}
	err := db.Create(&customer).Error
	assert.NoError(t, err)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Earn points
	tx := &LoyaltyTransaction{
		TenantID:   1,
		CustomerID: customer.ID,
		UserID:     1,
		Type:       LoyaltyTypeEarn,
		Points:     50,
		Balance:    150,
		Reference:  "TXN006",
		Note:       "Earned from service",
	}

	err = db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(tx).Error
	assert.NoError(t, err)
	assert.Greater(t, tx.Points, 0, "Earn points should be positive")
	assert.Equal(t, LoyaltyTypeEarn, tx.Type)
}

// TestLoyaltyTransaction_RedeemPoints tests redeeming points scenario
func TestLoyaltyTransaction_RedeemPoints(t *testing.T) {
	db := setupTestDB(t)

	// Create a customer
	customer := Customer{
		TenantID:      1,
		Name:          "Test Customer",
		Email:         "test@example.com",
		LoyaltyPoints: 100,
	}
	err := db.Create(&customer).Error
	assert.NoError(t, err)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Redeem points
	tx := &LoyaltyTransaction{
		TenantID:   1,
		CustomerID: customer.ID,
		UserID:     1,
		Type:       LoyaltyTypeRedeem,
		Points:     -30,
		Balance:    70,
		Reference:  "TXN007",
		Note:       "Redeemed for discount",
	}

	err = db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(tx).Error
	assert.NoError(t, err)
	assert.Less(t, tx.Points, 0, "Redeem points should be negative")
	assert.Equal(t, LoyaltyTypeRedeem, tx.Type)
}

// TestLoyaltyTransaction_ExpiryPoints tests points expiry scenario
func TestLoyaltyTransaction_ExpiryPoints(t *testing.T) {
	db := setupTestDB(t)

	// Create a customer
	customer := Customer{
		TenantID:      1,
		Name:          "Test Customer",
		Email:         "test@example.com",
		LoyaltyPoints: 100,
	}
	err := db.Create(&customer).Error
	assert.NoError(t, err)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Points expiry
	tx := &LoyaltyTransaction{
		TenantID:   1,
		CustomerID: customer.ID,
		UserID:     1,
		Type:       LoyaltyTypeExpiry,
		Points:     -20,
		Balance:    80,
		Reference:  "EXPIRY001",
		Note:       "Points expired after 1 year",
	}

	err = db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(tx).Error
	assert.NoError(t, err)
	assert.Less(t, tx.Points, 0, "Expiry points should be negative")
	assert.Equal(t, LoyaltyTypeExpiry, tx.Type)
}

// TestLoyaltyTransaction_AdjustmentPoints tests manual adjustment scenario
func TestLoyaltyTransaction_AdjustmentPoints(t *testing.T) {
	db := setupTestDB(t)

	// Create a customer
	customer := Customer{
		TenantID:      1,
		Name:          "Test Customer",
		Email:         "test@example.com",
		LoyaltyPoints: 100,
	}
	err := db.Create(&customer).Error
	assert.NoError(t, err)

	// Create platform claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "platform@trimly.com",
		TenantID:   0,
		IsPlatform: true,
	}

	// Manual adjustment (can be positive or negative)
	tx := &LoyaltyTransaction{
		TenantID:   1,
		CustomerID: customer.ID,
		UserID:     1,
		Type:       LoyaltyTypeAdjustment,
		Points:     25,
		Balance:    125,
		Reference:  "ADJ001",
		Note:       "Manual adjustment by support",
	}

	err = db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(tx).Error
	assert.NoError(t, err)
	assert.Equal(t, LoyaltyTypeAdjustment, tx.Type)
}

// TestLoyaltyTransaction_CustomerRelationship tests the relationship with Customer
func TestLoyaltyTransaction_CustomerRelationship(t *testing.T) {
	db := setupTestDB(t)

	// Create a customer
	customer := Customer{
		TenantID:      1,
		Name:          "Test Customer",
		Email:         "test@example.com",
		LoyaltyPoints: 100,
	}
	err := db.Create(&customer).Error
	assert.NoError(t, err)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Create loyalty transaction
	tx := &LoyaltyTransaction{
		TenantID:   1,
		CustomerID: customer.ID,
		UserID:     1,
		Type:       LoyaltyTypeEarn,
		Points:     50,
		Balance:    150,
		Reference:  "TXN008",
		Note:       "Test transaction",
	}

	err = db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(tx).Error
	assert.NoError(t, err)

	// Test relationship - load transaction with customer
	var loadedTx LoyaltyTransaction
	err = db.Preload("Customer").First(&loadedTx, tx.ID).Error
	assert.NoError(t, err)
	assert.NotNil(t, loadedTx.Customer)
	assert.Equal(t, customer.Name, loadedTx.Customer.Name)
}
