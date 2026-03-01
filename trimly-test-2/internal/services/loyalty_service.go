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
