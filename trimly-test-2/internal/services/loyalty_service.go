package services

import (
    "errors"
    "time"
    "trimly/internal/common"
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
func (s *LoyaltyService) GetBalance(customerID uint) (*dto.LoyaltyBalanceResponse, error) {
    var customer models.Customer
    if err := s.db.First(&customer, customerID).Error; err != nil {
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
func (s *LoyaltyService) EarnPoints(customerID uint, points int, userID uint, reference string, note string) error {
    var customer models.Customer
    if err := s.db.First(&customer, customerID).Error; err != nil {
        return errors.New("customer not found")
    }

    // Get current balance
    var balance int
    var latestTrans models.LoyaltyTransaction
    if err := s.db.Where("customer_id = ?", customerID).
        Order("created_at DESC").
        First(&latestTrans).Error; err == nil {
        balance = latestTrans.Balance
    }

    newBalance := balance + points

    // Create loyalty transaction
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

    return s.db.Create(&trans).Error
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

    return s.EarnPoints(customerID, points, 0, "TX-"+transaction.InvoiceNumber, "Points earned from transaction "+transaction.InvoiceNumber)
}
