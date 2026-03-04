package services

import (
	"errors"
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
