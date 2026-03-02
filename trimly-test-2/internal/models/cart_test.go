package models

import (
	"context"
	"testing"

	"trimly/internal/common"

	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	_ "modernc.org/sqlite"
)

// setupCartTestDB creates an in-memory SQLite database for cart testing
func setupCartTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	assert.NoError(t, err)

	// Auto-migrate cart-related models
	err = db.AutoMigrate(
		&Cart{},
		&CartItem{},
	)
	assert.NoError(t, err)

	return db
}

// TestCart_BeforeCreate_WithValidClaims tests that Cart creation succeeds with valid claims
func TestCart_BeforeCreate_WithValidClaims(t *testing.T) {
	db := setupCartTestDB(t)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Create cart with valid tenant ID
	cart := &Cart{
		TenantID:   1,
		BranchID:   1,
		UserID:     nil,
		CustomerID: nil,
		Status:     "active",
	}

	// Create DB with context containing claims
	result := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart)
	assert.NoError(t, result.Error)
	assert.NotZero(t, cart.ID)
}

// TestCart_BeforeCreate_WithPlatformClaims tests that platform users can create carts
func TestCart_BeforeCreate_WithPlatformClaims(t *testing.T) {
	db := setupCartTestDB(t)

	// Create platform claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "platform@trimly.com",
		TenantID:   0,
		IsPlatform: true,
	}

	// Create cart with different tenant ID (allowed for platform)
	cart := &Cart{
		TenantID:   2,
		BranchID:   1,
		UserID:     nil,
		CustomerID: nil,
		Status:     "active",
	}

	// Create DB with context containing platform claims
	result := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart)
	assert.NoError(t, result.Error)
	assert.NotZero(t, cart.ID)
}

// TestCart_BeforeCreate_TenantMismatch tests that tenant ID mismatch fails
func TestCart_BeforeCreate_TenantMismatch(t *testing.T) {
	db := setupCartTestDB(t)

	// Create claims for tenant 1
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Create cart with different tenant ID (should fail)
	cart := &Cart{
		TenantID:   999, // Different tenant
		BranchID:   1,
		UserID:     nil,
		CustomerID: nil,
		Status:     "active",
	}

	// Create DB with context containing claims
	result := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart)
	assert.Error(t, result.Error)
	assert.Contains(t, result.Error.Error(), "tenant ID mismatch")
}

// TestCart_BeforeCreate_MissingClaims tests that missing claims fail
func TestCart_BeforeCreate_MissingClaims(t *testing.T) {
	db := setupCartTestDB(t)

	// Create cart without claims
	cart := &Cart{
		TenantID:   1,
		BranchID:   1,
		UserID:     nil,
		CustomerID: nil,
		Status:     "active",
	}

	// Create without context (no claims)
	result := db.Create(cart)
	assert.Error(t, result.Error)
	assert.Contains(t, result.Error.Error(), "tenant ID mismatch or missing claims")
}

// TestCart_BeforeUpdate_TenantMismatch tests that update with tenant mismatch fails
func TestCart_BeforeUpdate_TenantMismatch(t *testing.T) {
	db := setupCartTestDB(t)

	// Create claims for tenant 1
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Create cart
	cart := &Cart{
		TenantID:   1,
		BranchID:   1,
		UserID:     nil,
		CustomerID: nil,
		Status:     "active",
	}

	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)

	// Try to update with different tenant ID in the cart
	cart.TenantID = 999
	result := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Save(cart)
	assert.Error(t, result.Error)
	assert.Contains(t, result.Error.Error(), "tenant ID mismatch")
}

// TestCart_CustomerCart tests creating a customer cart (nil UserID)
func TestCart_CustomerCart(t *testing.T) {
	db := setupCartTestDB(t)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	customerID := uint(123)

	// Create customer cart (nil UserID, set CustomerID)
	cart := &Cart{
		TenantID:   1,
		BranchID:   1,
		UserID:     nil, // nil for customer cart
		CustomerID: &customerID,
		Status:     "active",
	}

	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)
	assert.Nil(t, cart.UserID)
	assert.NotNil(t, cart.CustomerID)
	assert.Equal(t, uint(123), *cart.CustomerID)
}

// TestCart_StaffCart tests creating a staff cart (nil CustomerID)
func TestCart_StaffCart(t *testing.T) {
	db := setupCartTestDB(t)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "staff@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	userID := uint(456)

	// Create staff cart (nil CustomerID, set UserID)
	cart := &Cart{
		TenantID:   1,
		BranchID:   1,
		UserID:     &userID,
		CustomerID: nil, // nil for staff cart
		Status:     "active",
	}

	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)
	assert.NotNil(t, cart.UserID)
	assert.Nil(t, cart.CustomerID)
	assert.Equal(t, uint(456), *cart.UserID)
}

// TestCart_StatusDefault tests that status defaults to 'active'
func TestCart_StatusDefault(t *testing.T) {
	db := setupCartTestDB(t)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Create cart without specifying status
	cart := &Cart{
		TenantID: 1,
		BranchID: 1,
	}

	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)
	assert.Equal(t, "active", cart.Status)
}

// TestCartItem_BeforeCreate_SubtotalCalculation tests that subtotal is calculated correctly
func TestCartItem_BeforeCreate_SubtotalCalculation(t *testing.T) {
	db := setupCartTestDB(t)

	// Create cart first
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	cart := &Cart{
		TenantID: 1,
		BranchID: 1,
	}
	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)

	// Create cart item
	item := &CartItem{
		CartID:    cart.ID,
		ItemType:  ItemProduct,
		ItemID:    1,
		Quantity:  3,
		Price:     100.0,
		HPP:       50.0,
		Discount:  10.0,
		Subtotal:  0, // Will be calculated by hook
	}

	err = db.Create(item).Error
	assert.NoError(t, err)

	// Verify subtotal calculation: (100 - 10) * 3 = 270
	expectedSubtotal := (100.0 - 10.0) * float64(3)
	assert.Equal(t, expectedSubtotal, item.Subtotal)
}

// TestCartItem_BeforeCreate_ZeroDiscount tests subtotal calculation with zero discount
func TestCartItem_BeforeCreate_ZeroDiscount(t *testing.T) {
	db := setupCartTestDB(t)

	// Create cart first
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	cart := &Cart{
		TenantID: 1,
		BranchID: 1,
	}
	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)

	// Create cart item with zero discount
	item := &CartItem{
		CartID:    cart.ID,
		ItemType:  ItemService,
		ItemID:    1,
		Quantity:  2,
		Price:     75.0,
		HPP:       30.0,
		Discount:  0.0,
		Subtotal:  0,
	}

	err = db.Create(item).Error
	assert.NoError(t, err)

	// Verify subtotal calculation: (75 - 0) * 2 = 150
	expectedSubtotal := 75.0 * float64(2)
	assert.Equal(t, expectedSubtotal, item.Subtotal)
}

// TestCartItem_BeforeUpdate_SubtotalRecalculation tests that subtotal is recalculated on update
func TestCartItem_BeforeUpdate_SubtotalRecalculation(t *testing.T) {
	db := setupCartTestDB(t)

	// Create cart first
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	cart := &Cart{
		TenantID: 1,
		BranchID: 1,
	}
	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)

	// Create cart item
	item := &CartItem{
		CartID:    cart.ID,
		ItemType:  ItemProduct,
		ItemID:    1,
		Quantity:  2,
		Price:     100.0,
		HPP:       50.0,
		Discount:  10.0,
	}
	err = db.Create(item).Error
	assert.NoError(t, err)

	// Update item quantity
	item.Quantity = 5
	err = db.Save(item).Error
	assert.NoError(t, err)

	// Verify subtotal is recalculated: (100 - 10) * 5 = 450
	expectedSubtotal := (100.0 - 10.0) * float64(5)
	assert.Equal(t, expectedSubtotal, item.Subtotal)
}

// TestCartItem_ServiceItemType tests creating a service cart item
func TestCartItem_ServiceItemType(t *testing.T) {
	db := setupCartTestDB(t)

	// Create cart first
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	cart := &Cart{
		TenantID: 1,
		BranchID: 1,
	}
	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)

	// Create service item
	item := &CartItem{
		CartID:   cart.ID,
		ItemType: ItemService,
		ItemID:   1,
		Quantity: 1,
		Price:    150.0,
		HPP:      60.0,
	}

	err = db.Create(item).Error
	assert.NoError(t, err)
	assert.Equal(t, ItemService, item.ItemType)
	assert.Equal(t, uint(1), item.ItemID)
}

// TestCartItem_ProductItemType tests creating a product cart item
func TestCartItem_ProductItemType(t *testing.T) {
	db := setupCartTestDB(t)

	// Create cart first
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	cart := &Cart{
		TenantID: 1,
		BranchID: 1,
	}
	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)

	// Create product item
	item := &CartItem{
		CartID:   cart.ID,
		ItemType: ItemProduct,
		ItemID:   2,
		Quantity: 2,
		Price:    50.0,
		HPP:      25.0,
	}

	err = db.Create(item).Error
	assert.NoError(t, err)
	assert.Equal(t, ItemProduct, item.ItemType)
	assert.Equal(t, uint(2), item.ItemID)
}

// TestCart_CartItemsRelationship tests the relationship between Cart and CartItems
func TestCart_CartItemsRelationship(t *testing.T) {
	db := setupCartTestDB(t)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Create cart
	cart := &Cart{
		TenantID: 1,
		BranchID: 1,
	}
	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)

	// Create multiple cart items
	items := []CartItem{
		{
			CartID:   cart.ID,
			ItemType: ItemService,
			ItemID:   1,
			Quantity: 1,
			Price:    100.0,
			HPP:      50.0,
		},
		{
			CartID:   cart.ID,
			ItemType: ItemProduct,
			ItemID:   1,
			Quantity: 2,
			Price:    50.0,
			HPP:      25.0,
		},
	}

	for i := range items {
		err = db.Create(&items[i]).Error
		assert.NoError(t, err)
	}

	// Load cart with items
	var loadedCart Cart
	err = db.Preload("Items").First(&loadedCart, cart.ID).Error
	assert.NoError(t, err)
	assert.Len(t, loadedCart.Items, 2)
	assert.Equal(t, ItemService, loadedCart.Items[0].ItemType)
	assert.Equal(t, ItemProduct, loadedCart.Items[1].ItemType)
}

// TestCart_CompletedStatus tests setting cart status to completed
func TestCart_CompletedStatus(t *testing.T) {
	db := setupCartTestDB(t)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Create cart
	cart := &Cart{
		TenantID: 1,
		BranchID: 1,
		Status:   "completed",
	}
	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)
	assert.Equal(t, "completed", cart.Status)
}

// TestCart_AbandonedStatus tests setting cart status to abandoned
func TestCart_AbandonedStatus(t *testing.T) {
	db := setupCartTestDB(t)

	// Create claims
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	// Create cart
	cart := &Cart{
		TenantID: 1,
		BranchID: 1,
		Status:   "abandoned",
	}
	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)
	assert.Equal(t, "abandoned", cart.Status)
}

// TestCartItem_QuantityDefault tests that quantity defaults to 1
func TestCartItem_QuantityDefault(t *testing.T) {
	db := setupCartTestDB(t)

	// Create cart first
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	cart := &Cart{
		TenantID: 1,
		BranchID: 1,
	}
	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)

	// Create cart item without quantity
	item := &CartItem{
		CartID:   cart.ID,
		ItemType: ItemService,
		ItemID:   1,
		Price:    100.0,
		HPP:      50.0,
	}

	err = db.Create(item).Error
	assert.NoError(t, err)
	assert.Equal(t, 1, item.Quantity)
}

// TestCartItem_DiscountDefault tests that discount defaults to 0
func TestCartItem_DiscountDefault(t *testing.T) {
	db := setupCartTestDB(t)

	// Create cart first
	claims := &common.Claims{
		UserID:     1,
		Email:      "test@example.com",
		TenantID:   1,
		IsPlatform: false,
	}

	cart := &Cart{
		TenantID: 1,
		BranchID: 1,
	}
	err := db.WithContext(context.WithValue(context.Background(), "claims", claims)).Create(cart).Error
	assert.NoError(t, err)

	// Create cart item without discount
	item := &CartItem{
		CartID:   cart.ID,
		ItemType: ItemProduct,
		ItemID:   1,
		Quantity: 2,
		Price:    100.0,
		HPP:      50.0,
	}

	err = db.Create(item).Error
	assert.NoError(t, err)
	assert.Equal(t, 0.0, item.Discount)
}
