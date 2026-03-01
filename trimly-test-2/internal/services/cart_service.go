package services

import (
	"errors"
	"trimly/internal/models"

	"gorm.io/gorm"
)

type CartService struct {
	db *gorm.DB
}

func NewCartService(db *gorm.DB) *CartService {
	return &CartService{db: db}
}

func (s *CartService) GetDB() *gorm.DB {
	return s.db
}

func (s *CartService) WithDB(db *gorm.DB) *CartService {
	return &CartService{db: db}
}

// GetOrCreateCart gets existing cart or creates new one
func (s *CartService) GetOrCreateCart(tenantID, branchID uint, userID, customerID *uint) (*models.Cart, error) {
	var cart models.Cart
	var err error

	// Try to find existing active cart
	if userID != nil {
		err = s.db.Where("tenant_id = ? AND branch_id = ? AND user_id = ? AND status = ?",
			tenantID, branchID, *userID, "active").First(&cart).Error
	} else if customerID != nil {
		err = s.db.Where("tenant_id = ? AND branch_id = ? AND customer_id = ? AND status = ?",
			tenantID, branchID, *customerID, "active").First(&cart).Error
	} else {
		return nil, errors.New("either user_id or customer_id is required")
	}

	if err != nil {
		// Create new cart
		cart = models.Cart{
			TenantID:  tenantID,
			BranchID:  branchID,
			UserID:    userID,
			CustomerID: customerID,
			Status:    "active",
		}
		if err := s.db.Create(&cart).Error; err != nil {
			return nil, err
		}
	}

	return &cart, nil
}

// AddItem adds item to cart
func (s *CartService) AddItem(cart *models.Cart, itemType string, itemID uint, quantity int, price, hpp, discount float64) (*models.CartItem, error) {
	// Check if item already exists in cart
	var existingItem models.CartItem
	err := s.db.Where("cart_id = ? AND item_type = ? AND item_id = ?", cart.ID, itemType, itemID).First(&existingItem).Error

	if err == nil {
		// Update quantity
		existingItem.Quantity += quantity
		existingItem.Subtotal = (existingItem.Price - existingItem.Discount) * float64(existingItem.Quantity)
		s.db.Save(&existingItem)
		return &existingItem, nil
	}

	// Create new item
	item := models.CartItem{
		CartID:  cart.ID,
		ItemType: itemType,
		ItemID:   itemID,
		Quantity: quantity,
		Price:    price,
		HPP:      hpp,
		Discount: discount,
		Subtotal: (price - discount) * float64(quantity),
	}

	if err := s.db.Create(&item).Error; err != nil {
		return nil, err
	}

	return &item, nil
}

// UpdateItem updates cart item quantity and/or discount
func (s *CartService) UpdateItem(cartItemID uint, quantity int, discount float64) (*models.CartItem, error) {
	var item models.CartItem
	if err := s.db.First(&item, cartItemID).Error; err != nil {
		return nil, errors.New("cart item not found")
	}

	item.Quantity = quantity
	item.Discount = discount
	item.Subtotal = (item.Price - item.Discount) * float64(item.Quantity)

	if err := s.db.Save(&item).Error; err != nil {
		return nil, err
	}

	return &item, nil
}

// RemoveItem removes item from cart
func (s *CartService) RemoveItem(cartItemID uint) error {
	return s.db.Delete(&models.CartItem{}, cartItemID).Error
}

// GetCartWithItems returns cart with items
func (s *CartService) GetCartWithItems(cartID uint) (*models.Cart, error) {
	var cart models.Cart
	if err := s.db.Preload("Items").First(&cart, cartID).Error; err != nil {
		return nil, errors.New("cart not found")
	}
	return &cart, nil
}

// CalculateTotals calculates subtotal, tax, and total for cart
func (s *CartService) CalculateTotals(cart *models.Cart, taxRate, serviceChargeRate float64) (subtotal, tax, serviceCharge, total float64) {
	subtotal = 0
	for _, item := range cart.Items {
		subtotal += item.Subtotal
	}

	tax = subtotal * taxRate
	serviceCharge = subtotal * serviceChargeRate
	total = subtotal + tax + serviceCharge

	return
}

// ClearCart clears all items from cart
func (s *CartService) ClearCart(cartID uint) error {
	return s.db.Where("cart_id = ?", cartID).Delete(&models.CartItem{}).Error
}

// MarkCartCompleted marks cart as completed
func (s *CartService) MarkCartCompleted(cartID uint) error {
	return s.db.Model(&models.Cart{}).Where("id = ?", cartID).Update("status", "completed").Error
}
