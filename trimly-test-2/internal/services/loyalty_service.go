package services

import (
	"errors"
	"time"
	"trimly/internal/dto"
	"trimly/internal/models"

	"gorm.io/gorm"
)

type LoyaltyService struct {
    db *gorm.DB
}

func NewLoyaltyService(db *gorm.DB) *LoyaltyService {
    return &LoyaltyService{db: db}
}

func (s *LoyaltyService) GetDB() *gorm.DB {
    return s.db
}

func (s *LoyaltyService) WithDB(db *gorm.DB) *LoyaltyService {
    return &LoyaltyService{db: db}
}

// Tier thresholds (points needed)
const (
    TierSilver   = 0
    TierGold     = 1000
    TierPlatinum = 5000
)

// Points earn rate: 1 point per 1000 IDR
const PointsEarnRate = 1000

// GetTier returns loyalty tier based on balance
func (s *LoyaltyService) GetTier(balance int) string {
    if balance >= TierPlatinum {
        return "Platinum"
    } else if balance >= TierGold {
        return "Gold"
    }
    return "Silver"
}

// GetBalance returns current loyalty points balance for customer
func (s *LoyaltyService) GetBalance(tenantID, customerID uint) (*dto.LoyaltyBalanceResponse, error) {
    var customer models.Customer
    if err := s.db.Where("id = ? AND tenant_id = ?", customerID, tenantID).First(&customer).Error; err != nil {
        return nil, errors.New("customer not found")
    }

    // Get latest balance from latest transaction
    var latestTrans models.LoyaltyTransaction
    if err := s.db.Where("customer_id = ?", customerID).
        Order("created_at DESC").
        First(&latestTrans).Error; err != nil {
        // No transaction yet, balance is 0
        return &dto.LoyaltyBalanceResponse{
            CustomerID:   customerID,
            CustomerName: customer.Name,
            Balance:      0,
            Tier:         s.GetTier(0),
        }, nil
    }

    return &dto.LoyaltyBalanceResponse{
        CustomerID:   customerID,
        CustomerName: customer.Name,
        Balance:      latestTrans.Balance,
        Tier:         s.GetTier(latestTrans.Balance),
    }, nil
}

// EarnPoints adds points to customer loyalty balance
func (s *LoyaltyService) EarnPoints(tenantID, customerID uint, points int, userID uint, reference string, note string) error {
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var customer models.Customer
	if err := tx.Where("id = ? AND tenant_id = ?", customerID, tenantID).First(&customer).Error; err != nil {
		tx.Rollback()
		return errors.New("customer not found")
	}

	// Get current balance
	var balance int
	var latestTrans models.LoyaltyTransaction
	if err := tx.Where("customer_id = ?", customerID).
		Order("created_at DESC").
		First(&latestTrans).Error; err == nil {
		balance = latestTrans.Balance
	}

	newBalance := balance + points

	trans := models.LoyaltyTransaction{
		TenantID:   customer.TenantID,
		CustomerID: customerID,
		UserID:     userID,
		Type:       models.LoyaltyTypeEarn,
		Points:     points,
		Balance:    newBalance,
		Reference:  reference,
		Note:       note,
	}

	if err := tx.Create(&trans).Error; err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	return nil
}


// EarnPointsFromTransaction calculates and earns points from transaction
func (s *LoyaltyService) EarnPointsFromTransaction(transaction *models.Transaction, customerID uint) error {
    if customerID == 0 {
        return nil // No customer to earn points
    }

    // Calculate points: 1 point per PointsEarnRate amount
    points := int(transaction.Total / PointsEarnRate)
    if points == 0 {
        return nil // Minimum 1000 IDR to earn points
    }

    return s.EarnPoints(transaction.TenantID, customerID, points, 0, "TX-"+transaction.InvoiceNumber, "Points earned from transaction "+transaction.InvoiceNumber)
}

// GetHistory returns loyalty points transaction history for customer
func (s *LoyaltyService) GetHistory(customerID uint, page, limit int) ([]dto.LoyaltyTransactionResponse, int64, error) {
    var transactions []models.LoyaltyTransaction
    var total int64

    query := s.db.Model(&models.LoyaltyTransaction{}).Where("customer_id = ?", customerID)

    // Count total
    if err := query.Count(&total).Error; err != nil {
        return nil, 0, err
    }

    // Pagination
    offset := (page - 1) * limit
    if err := query.Order("created_at DESC").Limit(limit).Offset(offset).Find(&transactions).Error; err != nil {
        return nil, 0, err
    }

    // Map to response
    response := make([]dto.LoyaltyTransactionResponse, len(transactions))
    for i, t := range transactions {
        response[i] = dto.LoyaltyTransactionResponse{
            ID:        t.ID,
            Type:      t.Type,
            Points:    t.Points,
            Balance:   t.Balance,
            Reference: t.Reference,
            Note:       t.Note,
            CreatedAt: t.CreatedAt.Format("2006-01-02 15:04:05"),
        }
    }

    return response, total, nil
}

// RedeemPoints redeems loyalty points from customer balance
func (s *LoyaltyService) RedeemPoints(tenantID, customerID uint, points int, userID uint, reference string, note string) error {
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var customer models.Customer
	if err := tx.Where("id = ? AND tenant_id = ?", customerID, tenantID).First(&customer).Error; err != nil {
		tx.Rollback()
		return errors.New("customer not found")
	}

	// Get current balance
	var balance int
	var latestTrans models.LoyaltyTransaction
	if err := tx.Where("customer_id = ?", customerID).
		Order("created_at DESC").
		First(&latestTrans).Error; err == nil {
		balance = latestTrans.Balance
	}

	// Check if customer has enough points
	if balance < points {
		tx.Rollback()
		return errors.New("insufficient loyalty points balance")
	}

	newBalance := balance - points

	trans := models.LoyaltyTransaction{
		TenantID:   customer.TenantID,
		CustomerID: customerID,
		UserID:     userID,
		Type:       models.LoyaltyTypeRedeem,
		Points:     -points, // Negative for redemption
		Balance:    newBalance,
		Reference:  reference,
		Note:       note,
	}

	if err := tx.Create(&trans).Error; err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	return nil
}

// ===== TIER BENEFITS =====

// TierBenefits represents benefits for each tier
type TierBenefits struct {
	Tier           string  `json:"tier"`
	PointsRequired  int     `json:"points_required"`
	DiscountPercent float64 `json:"discount_percent"`
	BirthdayReward int     `json:"birthday_reward"`
	FreeServices   int     `json:"free_services"` // Number of free services per year
	PriorityBooking bool    `json:"priority_booking"` // Can book without deposit
}

// GetTierBenefits returns benefits for a specific tier
func (s *LoyaltyService) GetTierBenefits(tier string) *TierBenefits {
	benefits := map[string]TierBenefits{
		"Silver": {
			Tier:           "Silver",
			PointsRequired:  TierSilver,
			DiscountPercent: 0,
			BirthdayReward:  500,
			FreeServices:   0,
			PriorityBooking: false,
		},
		"Gold": {
			Tier:           "Gold",
			PointsRequired:  TierGold,
			DiscountPercent: 5,
			BirthdayReward:  1000,
			FreeServices:   1,
			PriorityBooking: false,
		},
		"Platinum": {
			Tier:           "Platinum",
			PointsRequired:  TierPlatinum,
			DiscountPercent: 10,
			BirthdayReward:  2000,
			FreeServices:   3,
			PriorityBooking: true,
		},
	}

	if b, ok := benefits[tier]; ok {
		return &b
	}
	// Return a copy of the Silver tier benefits as default
	silver := benefits["Silver"]
	return &silver
}

// GetAllTierBenefits returns benefits for all tiers
func (s *LoyaltyService) GetAllTierBenefits() []TierBenefits {
	return []TierBenefits{
		*s.GetTierBenefits("Silver"),
		*s.GetTierBenefits("Gold"),
		*s.GetTierBenefits("Platinum"),
	}
}

// GetTierDiscount returns the discount percentage for a customer based on their tier
func (s *LoyaltyService) GetTierDiscount(tenantID, customerID uint) (float64, error) {
	var customer models.Customer
	if err := s.db.Where("id = ? AND tenant_id = ?", customerID, tenantID).First(&customer).Error; err != nil {
		return 0, errors.New("customer not found")
	}

	balance, err := s.GetCustomerBalance(customerID)
	if err != nil {
		return 0, err
	}

	benefits := s.GetTierBenefits(s.GetTier(balance))
	return benefits.DiscountPercent, nil
}

// ApplyTierDiscount applies tier-based discount to a price
func (s *LoyaltyService) ApplyTierDiscount(tenantID, customerID uint, originalPrice float64) (float64, float64, error) {
	if customerID == 0 {
		return originalPrice, 0, nil
	}

	discountPercent, err := s.GetTierDiscount(tenantID, customerID)
	if err != nil {
		return originalPrice, 0, nil
	}

	discountAmount := originalPrice * (discountPercent / 100)
	finalPrice := originalPrice - discountAmount

	return finalPrice, discountAmount, nil
}

// GetCustomerBalance returns the current balance for a customer
func (s *LoyaltyService) GetCustomerBalance(customerID uint) (int, error) {
	var latestTrans models.LoyaltyTransaction
	if err := s.db.Where("customer_id = ?", customerID).
		Order("created_at DESC").
		First(&latestTrans).Error; err != nil {
		return 0, nil
	}
	return latestTrans.Balance, nil
}

// CheckCanBookWithoutDeposit checks if customer can book without deposit based on tier
func (s *LoyaltyService) CheckCanBookWithoutDeposit(tenantID, customerID uint) (bool, error) {
	var customer models.Customer
	if err := s.db.Where("id = ? AND tenant_id = ?", customerID, tenantID).First(&customer).Error; err != nil {
		return false, errors.New("customer not found")
	}

	balance, err := s.GetCustomerBalance(customerID)
	if err != nil {
		return false, nil
	}

	benefits := s.GetTierBenefits(s.GetTier(balance))
	return benefits.PriorityBooking, nil
}

// ProcessBirthdayReward processes birthday reward points for a customer
func (s *LoyaltyService) ProcessBirthdayReward(tenantID, customerID, processedBy uint) error {
	var customer models.Customer
	if err := s.db.Where("id = ? AND tenant_id = ?", customerID, tenantID).First(&customer).Error; err != nil {
		return errors.New("customer not found")
	}

	balance, err := s.GetCustomerBalance(customerID)
	if err != nil {
		return err
	}

	benefits := s.GetTierBenefits(s.GetTier(balance))

	now := time.Now()
	yearStart := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC)

	var recentBirthdayReward models.LoyaltyTransaction
	if err := s.db.Where("customer_id = ? AND type = ? AND created_at >= ?",
		customerID, models.LoyaltyTypeEarn, yearStart).First(&recentBirthdayReward).Error; err == nil {
		return errors.New("birthday reward already given this year")
	}

	return s.EarnPoints(tenantID, customerID, benefits.BirthdayReward, processedBy, "birthday_reward", "Birthday reward points")
}

// AdjustLoyaltyPoints adjusts loyalty points (for refunds, adjustments, etc.)
func (s *LoyaltyService) AdjustLoyaltyPoints(tenantID, customerID uint, points int, transType, reference, note string, userID uint) error {
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var customer models.Customer
	if err := tx.Where("id = ? AND tenant_id = ?", customerID, tenantID).First(&customer).Error; err != nil {
		tx.Rollback()
		return errors.New("customer not found")
	}

	var balance int
	var latestTrans models.LoyaltyTransaction
	if err := tx.Where("customer_id = ?", customerID).
		Order("created_at DESC").
		First(&latestTrans).Error; err == nil {
		balance = latestTrans.Balance
	}

	newBalance := balance + points

	trans := models.LoyaltyTransaction{
		TenantID:   customer.TenantID,
		CustomerID: customerID,
		UserID:     userID,
		Type:       transType,
		Points:     points,
		Balance:    newBalance,
		Reference:  reference,
		Note:       note,
	}

	if err := tx.Create(&trans).Error; err != nil {
		tx.Rollback()
		return err
	}

	customer.Status = s.GetTier(newBalance)
	if err := tx.Save(&customer).Error; err != nil {
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	return nil
}
