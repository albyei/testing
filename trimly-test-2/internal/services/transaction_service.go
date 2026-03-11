package services

import (
	"context"
	"errors"
	"fmt"
	"time"
	"trimly/internal/dto"
	"trimly/internal/models"

	"gorm.io/gorm"
)

type TransactionService struct {
	db *gorm.DB
}

func NewTransactionService(db *gorm.DB) *TransactionService {
	return &TransactionService{db: db}
}

func (s *TransactionService) GetDB() *gorm.DB {
	return s.db
}

func (s *TransactionService) WithDB(db *gorm.DB) *TransactionService {
	return &TransactionService{db: db}
}

func (s *TransactionService) CreateTransaction(
	ctx context.Context,
	tenantID, branchID uint,
	req dto.CreateTransactionRequest,
	userID uint,
) (*models.Transaction, error) {
	// Get DB from context if available, else use service db
	var db *gorm.DB
	if tx, ok := ctx.Value("db").(*gorm.DB); ok {
		db = tx
	} else {
		db = s.db.Begin()
		defer func() {
			if r := recover(); r != nil {
				db.Rollback()
			}
		}()
	}

	// Validate branch ownership
	var branch models.Branch
	if err := db.Where("id = ? AND tenant_id = ?", branchID, tenantID).First(&branch).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("cabang tidak ditemukan")
		}
		return nil, fmt.Errorf("gagal memvalidasi cabang: %w", err)
	}

	// Validate payment method
	var paymentMethod models.PaymentMethod
	if err := db.Where("id = ? AND tenant_id = ?", req.PaymentMethodID, tenantID).
		First(&paymentMethod).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("metode pembayaran tidak ditemukan")
		}
		return nil, fmt.Errorf("gagal memvalidasi metode pembayaran: %w", err)
	}

	// Calculate totals
	subtotal := 0.0

	// Validate items and calculate totals
	for _, item := range req.Items {
		if item.ItemType == "service" {
			var service models.Service
			if err := db.Where("id = ? AND tenant_id = ?", item.ItemID, tenantID).
				First(&service).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil, errors.New("layanan tidak ditemukan")
				}
				return nil, fmt.Errorf("gagal memvalidasi layanan: %w", err)
			}
			subtotal += float64(item.Qty) * service.Price
		} else if item.ItemType == "product" {
			var product models.Product
			if err := db.Where("id = ? AND tenant_id = ?", item.ItemID, tenantID).
				First(&product).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil, errors.New("produk tidak ditemukan")
				}
				return nil, fmt.Errorf("gagal memvalidasi produk: %w", err)
			}
			subtotal += float64(item.Qty) * product.SellingPrice

			// Check and deduct inventory stock
			var inventory models.Inventory
			if err := db.Where("tenant_id = ? AND branch_id = ? AND product_id = ?",
				tenantID, branchID, product.ID).First(&inventory).Error; err != nil {
				return nil, errors.New("produk tidak tersedia di cabang ini")
			}
			if inventory.Stock < item.Qty {
				return nil, fmt.Errorf("stok produk %s tidak mencukupi (tersedia: %d, diminta: %d)",
					product.Name, inventory.Stock, item.Qty)
			}
			// Deduct stock
			inventory.Stock -= item.Qty
			if err := db.Save(&inventory).Error; err != nil {
				return nil, fmt.Errorf("gagal mengupdate stok: %w", err)
			}
		} else {
			return nil, errors.New("tipe item harus 'service' atau 'product'")
		}
	}

	// Validate barbers
	for _, barber := range req.Barbers {
		// Check barber exists and belongs to tenant
		var user models.User
		if err := db.Where("id = ? AND tenant_id = ?", barber.UserID, tenantID).
			First(&user).Error; err != nil {
			return nil, errors.New("barber tidak ditemukan")
		}
		// Check chair exists and belongs to branch
		var chair models.BarberChair
		if err := db.Where("id = ? AND branch_id = ?", barber.ChairID, branchID).
			First(&chair).Error; err != nil {
			return nil, errors.New("kursi tidak ditemukan di cabang ini")
		}
	}

	// Calculate total
	total := subtotal + req.Tax + req.ServiceCharge

	// Validate payment amount matches total
	if req.PaymentAmount < total {
		return nil, fmt.Errorf("jumlah pembayaran kurang (total: %.2f, pembayaran: %.2f)", total, req.PaymentAmount)
	}

	// Generate invoice number
	invoiceNumber := fmt.Sprintf("INV-%d-%d", tenantID, userID)

	// Create transaction
	transaction := models.Transaction{
		TenantID:      tenantID,
		BranchID:      branchID,
		InvoiceNumber: invoiceNumber,
		CustomerName:  req.CustomerName,
		Subtotal:      subtotal,
		Tax:           req.Tax,
		ServiceCharge: req.ServiceCharge,
		Total:         total,
		Status:        "completed",
	}

	if err := db.Create(&transaction).Error; err != nil {
		return nil, fmt.Errorf("gagal membuat transaksi: %w", err)
	}

	// Create transaction items
	for _, item := range req.Items {
		var price float64
		if item.ItemType == "service" {
			var service models.Service
			db.First(&service, item.ItemID)
			price = service.Price
		} else {
			var product models.Product
			db.First(&product, item.ItemID)
			price = product.SellingPrice
		}

		txItem := models.TransactionItem{
			TransactionID: transaction.ID,
			ItemType:      item.ItemType,
			ItemID:        item.ItemID,
			Price:         price,
			Qty:           item.Qty,
			Cost:          price, // Use price as cost for profit calculation (simplified)
		}
		if err := db.Create(&txItem).Error; err != nil {
			return nil, fmt.Errorf("gagal membuat item transaksi: %w", err)
		}
	}

	// Create transaction barbers
	for _, barber := range req.Barbers {
		txBarber := models.TransactionBarber{
			TransactionID: transaction.ID,
			UserID:        barber.UserID,
			ChairID:       barber.ChairID,
			Role:          barber.Role,
		}
		if err := db.Create(&txBarber).Error; err != nil {
			return nil, fmt.Errorf("gagal membuat barber transaksi: %w", err)
		}
	}

	// Create payment (Payment model doesn't have TenantID or Status fields)
	payment := models.Payment{
		TransactionID:   fmt.Sprintf("%d", transaction.ID),
		PaymentMethodID: req.PaymentMethodID,
		Amount:          req.PaymentAmount,
	}
	if err := db.Create(&payment).Error; err != nil {
		return nil, fmt.Errorf("gagal membuat pembayaran: %w", err)
	}

	// Commit transaction if we started it
	if _, ok := ctx.Value("db").(*gorm.DB); !ok {
		if err := db.Commit().Error; err != nil {
			return nil, fmt.Errorf("gagal commit transaksi: %w", err)
		}
	}

	// Reload with relations
	db.Preload("Items").Preload("Barbers").Preload("Payments").First(&transaction, transaction.ID)

	return &transaction, nil
}

// ===== CART METHODS =====

// CreateCart creates a new cart
func (s *TransactionService) CreateCart(tenantID, branchID uint, userID, customerID *uint) (*models.Cart, error) {
	cartService := NewCartService(s.db)
	return cartService.GetOrCreateCart(tenantID, branchID, userID, customerID)
}

// AddToCart adds item to cart
func (s *TransactionService) AddToCart(cartID uint, itemType string, itemID uint, quantity int, price, hpp, discount float64) (*models.CartItem, error) {
	cartService := NewCartService(s.db)
	cart, err := cartService.GetCartWithItems(cartID)
	if err != nil {
		return nil, err
	}
	return cartService.AddItem(cart, itemType, itemID, quantity, price, hpp, discount)
}

// RemoveFromCart removes item from cart
func (s *TransactionService) RemoveFromCart(cartItemID uint) error {
	cartService := NewCartService(s.db)
	return cartService.RemoveItem(cartItemID)
}

// UpdateCartItem updates cart item
func (s *TransactionService) UpdateCartItem(cartItemID uint, quantity int, discount float64) (*models.CartItem, error) {
	cartService := NewCartService(s.db)
	return cartService.UpdateItem(cartItemID, quantity, discount)
}

// GetCart returns cart with items and totals
func (s *TransactionService) GetCart(cartID uint) (*dto.CartResponse, error) {
	cartService := NewCartService(s.db)
	cart, err := cartService.GetCartWithItems(cartID)
	if err != nil {
		return nil, err
	}

	// Default tax rate: 10%, service charge: 5%
	taxRate := 0.10
	serviceChargeRate := 0.05

	subtotal, tax, _, total := cartService.CalculateTotals(cart, taxRate, serviceChargeRate)

	// Map items to response with names
	items := make([]dto.CartItemResponse, len(cart.Items))
	for i, item := range cart.Items {
		items[i] = dto.CartItemResponse{
			ID:       item.ID,
			ItemType: item.ItemType,
			ItemID:   item.ItemID,
			Quantity: item.Quantity,
			Price:    item.Price,
			Discount: item.Discount,
			Subtotal: item.Subtotal,
		}

		// Fetch item name
		if item.ItemType == "service" {
			var service models.Service
			s.db.First(&service, item.ItemID)
			items[i].ItemName = service.Name
		} else if item.ItemType == "product" {
			var product models.Product
			s.db.First(&product, item.ItemID)
			items[i].ItemName = product.Name
		}
	}

	return &dto.CartResponse{
		ID:         cart.ID,
		BranchID:   cart.BranchID,
		UserID:     cart.UserID,
		CustomerID: cart.CustomerID,
		Status:     cart.Status,
		Items:      items,
		Subtotal:   subtotal,
		Tax:        tax,
		Total:      total,
	}, nil
}

// CheckoutCart processes cart checkout and creates transaction
func (s *TransactionService) CheckoutCart(cartID uint, customerID *uint, customerName, paymentMethod, notes string, userID uint) (*models.Transaction, error) {
	// Create transaction first
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// Use transaction context for cart operations
	cartService := NewCartService(s.db).WithDB(tx)
	cart, err := cartService.GetCartWithItems(cartID)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	if cart.Status != "active" {
		tx.Rollback()
		return nil, errors.New("cart is not active")
	}

	// Calculate totals
	taxRate := 0.10
	serviceChargeRate := 0.05
	subtotal, tax, serviceCharge, total := cartService.CalculateTotals(cart, taxRate, serviceChargeRate)

	// Generate invoice number
	invoiceNumber := s.generateInvoiceNumber(cart.TenantID, cart.BranchID)

	transaction := models.Transaction{
		TenantID:      cart.TenantID,
		BranchID:      cart.BranchID,
		InvoiceNumber:  invoiceNumber,
		CustomerName:  customerName,
		Subtotal:      subtotal,
		Tax:           tax,
		ServiceCharge: serviceCharge,
		Total:         total,
		Status:        "completed",
	}

	if err := tx.Create(&transaction).Error; err != nil {
		tx.Rollback()
		return nil, err
	}

	// Create transaction items from cart items
	for _, cartItem := range cart.Items {
		transItem := models.TransactionItem{
			TransactionID: transaction.ID,
			ItemType:      cartItem.ItemType,
			ItemID:        cartItem.ItemID,
			Price:         cartItem.Price,
			Qty:           cartItem.Quantity,
			Cost:          cartItem.HPP * float64(cartItem.Quantity),
		}
		if err := tx.Create(&transItem).Error; err != nil {
			tx.Rollback()
			return nil, err
		}

		// Update inventory for products
		if cartItem.ItemType == "product" {
			var inventory models.Inventory
			if err := tx.Where("tenant_id = ? AND branch_id = ? AND product_id = ?",
				cart.TenantID, cart.BranchID, cartItem.ItemID).
				First(&inventory).Error; err == nil {
				inventory.Stock -= cartItem.Quantity
				tx.Save(&inventory)
			}
		}
	}

	// Create payment record
	payment := models.Payment{
		TransactionID:  fmt.Sprintf("%d", transaction.ID),
		PaymentMethodID: 1, // Default payment method
		Amount:         total,
	}
	if err := tx.Create(&payment).Error; err != nil {
		tx.Rollback()
		return nil, err
	}

	// Clear cart items
	if err := cartService.ClearCart(cartID); err != nil {
		tx.Rollback()
		return nil, err
	}

	// Mark cart as completed
	if err := cartService.MarkCartCompleted(cartID); err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	// Earn loyalty points for customer
	if customerID != nil {
		loyaltyService := NewLoyaltyService(s.db)
		_ = loyaltyService.EarnPointsFromTransaction(&transaction, *customerID)
	}

	// Reload with relations
	tx.Preload("Items").Preload("Payments").First(&transaction, transaction.ID)

	return &transaction, nil
}

// generateInvoiceNumber generates unique invoice number
func (s *TransactionService) generateInvoiceNumber(tenantID, branchID uint) string {
	now := time.Now()
	prefix := fmt.Sprintf("TRX-%d%d", tenantID, branchID)
	timestamp := now.Format("200601021504")
	return fmt.Sprintf("%s-%s", prefix, timestamp)
}

// GenerateReceipt generates receipt for transaction
func (s *TransactionService) GenerateReceipt(transactionID uint) (*dto.ReceiptResponse, error) {
	var transaction models.Transaction
	if err := s.db.Preload("Items").First(&transaction, transactionID).Error; err != nil {
		return nil, errors.New("transaction not found")
	}

	items := make([]string, len(transaction.Items))
	for i, item := range transaction.Items {
		subtotal := float64(item.Qty) * item.Price
		var itemName string
		if item.ItemType == "service" {
			var service models.Service
			if err := s.db.First(&service, item.ItemID).Error; err == nil {
				itemName = service.Name
			} else {
				itemName = "Service"
			}
		} else if item.ItemType == "product" {
			var product models.Product
			if err := s.db.First(&product, item.ItemID).Error; err == nil {
				itemName = product.Name
			} else {
				itemName = "Product"
			}
		} else {
			itemName = "Unknown"
		}
		items[i] = fmt.Sprintf("%s x%d - Rp%.2f",
			itemName, item.Qty, subtotal)
	}

	return &dto.ReceiptResponse{
		TransactionID: transaction.ID,
		InvoiceNumber: transaction.InvoiceNumber,
		CustomerName:  transaction.CustomerName,
		Items:        items,
		Subtotal:     transaction.Subtotal,
		Tax:          transaction.Tax,
		ServiceCharge: transaction.ServiceCharge,
		Total:        transaction.Total,
		Payment:      "Paid",
		DateTime:     transaction.CreatedAt.Format("2006-01-02 15:04:05"),
	}, nil
}

// ===== REFUND & VOID METHODS =====

// VoidTransaction voids a transaction and restores inventory
func (s *TransactionService) VoidTransaction(tenantID, transactionID, userID uint, reason string) error {
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// Get transaction
	var transaction models.Transaction
	if err := tx.Where("id = ? AND tenant_id = ?", transactionID, tenantID).Preload("Items").First(&transaction).Error; err != nil {
		tx.Rollback()
		return errors.New("transaction not found")
	}

	// Check if transaction can be voided
	if transaction.Status != "completed" {
		tx.Rollback()
		return errors.New("only completed transactions can be voided")
	}

	// Restore inventory for product items
	for _, item := range transaction.Items {
		if item.ItemType == models.ItemProduct {
			var inventory models.Inventory
			if err := tx.Where("tenant_id = ? AND branch_id = ? AND product_id = ?",
				tenantID, transaction.BranchID, item.ItemID).First(&inventory).Error; err != nil {
				continue // Skip if inventory not found
			}
			// Restore stock
			inventory.Stock += item.Qty
			if err := tx.Save(&inventory).Error; err != nil {
				tx.Rollback()
				return fmt.Errorf("failed to restore inventory: %w", err)
			}

			// Record stock movement
			stockMovement := models.StockMovement{
				TenantID:      tenantID,
				BranchID:      transaction.BranchID,
				ProductID:     item.ItemID,
				Type:          models.StockIn,
				Qty:           item.Qty,
				ReferenceType:  "transaction_void",
				ReferenceID:    transactionID,
				Note:          fmt.Sprintf("Voided transaction %s - Reason: %s", transaction.InvoiceNumber, reason),
			}
			if err := tx.Create(&stockMovement).Error; err != nil {
				// Non-critical error, continue
			}
		}
	}

	// Update transaction status
	transaction.Status = "voided"
	if err := tx.Save(&transaction).Error; err != nil {
		tx.Rollback()
		return err
	}

	// Update payment status
	for _, payment := range transaction.Payments {
		payment.Status = "voided"
		if err := tx.Save(&payment).Error; err != nil {
			// Non-critical error, continue
		}
	}

	// Note: Transaction model doesn't have CustomerID field, so loyalty points deduction is not handled here
	// Loyalty points would be deducted when a loyalty transaction is created separately

	if err := tx.Commit().Error; err != nil {
		return err
	}

	return nil
}

// RefundTransaction processes a refund for a transaction
func (s *TransactionService) RefundTransaction(tenantID, transactionID, userID uint, req dto.RefundRequest) error {
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	// Get transaction
	var transaction models.Transaction
	if err := tx.Where("id = ? AND tenant_id = ?", transactionID, tenantID).Preload("Items").First(&transaction).Error; err != nil {
		tx.Rollback()
		return errors.New("transaction not found")
	}

	// Check if transaction can be refunded
	if transaction.Status != "completed" {
		tx.Rollback()
		return errors.New("only completed transactions can be refunded")
	}

	// Validate refund amount
	if req.Amount <= 0 {
		tx.Rollback()
		return errors.New("refund amount must be greater than 0")
	}
	if req.Amount > transaction.Total {
		tx.Rollback()
		return errors.New("refund amount cannot exceed transaction total")
	}

	// Restore inventory for product items (if full refund)
	if req.Amount == transaction.Total {
		for _, item := range transaction.Items {
			if item.ItemType == models.ItemProduct {
				var inventory models.Inventory
				if err := tx.Where("tenant_id = ? AND branch_id = ? AND product_id = ?",
					tenantID, transaction.BranchID, item.ItemID).First(&inventory).Error; err != nil {
					continue
				}
				// Restore stock
				inventory.Stock += item.Qty
				if err := tx.Save(&inventory).Error; err != nil {
					tx.Rollback()
					return fmt.Errorf("failed to restore inventory: %w", err)
				}

				// Record stock movement
				stockMovement := models.StockMovement{
					TenantID:      tenantID,
					BranchID:      transaction.BranchID,
					ProductID:     item.ItemID,
					Type:          models.StockIn,
					Qty:           item.Qty,
					ReferenceType:  "refund",
					ReferenceID:    transactionID,
					Note:          fmt.Sprintf("Refunded transaction %s - Reason: %s", transaction.InvoiceNumber, req.Reason),
				}
				if err := tx.Create(&stockMovement).Error; err != nil {
					// Non-critical error, continue
				}
			}
		}
	}

	// Update transaction status to refunded (if full refund)
	if req.Amount == transaction.Total {
		transaction.Status = "refunded"
	} else {
		transaction.Status = "partial_refunded"
	}

	if err := tx.Save(&transaction).Error; err != nil {
		tx.Rollback()
		return err
	}

	// Process payment refund through payment gateway if applicable
	for _, payment := range transaction.Payments {
		if payment.TransactionID != "" {
			_ = NewPaymentGatewayService(tx, nil)
			// Note: This would need actual refund processing through Midtrans
			// For now, just update status
			payment.Status = "refunded"
			if err := tx.Save(&payment).Error; err != nil {
				// Non-critical error, continue
			}
		}
	}

	// Note: Transaction model doesn't have CustomerID field, so loyalty points deduction is not handled here
	// Loyalty points would be deducted when a loyalty transaction is created separately

	// Create refund record (simplified - would need a proper Refund model)
	// For now, just commit the transaction
	if err := tx.Commit().Error; err != nil {
		return err
	}

	return nil
}
