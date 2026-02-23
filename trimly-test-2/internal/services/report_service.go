package services

import (
	"time"
	"trimly/internal/dto"
	"trimly/internal/models"

	"gorm.io/gorm"
)

type ReportService struct {
	db *gorm.DB
}

func NewReportService(db *gorm.DB) *ReportService {
	return &ReportService{db: db}
}

func (s *ReportService) GetDB() *gorm.DB {
	return s.db
}

func (s *ReportService) WithDB(db *gorm.DB) *ReportService {
	return &ReportService{db: db}
}

// GetInventoryValuation returns inventory valuation by branch
func (s *ReportService) GetInventoryValuation(tenantID, branchID uint) ([]dto.InventoryValuationResponse, error) {
	var results []dto.InventoryValuationResponse

	query := s.db.Table("inventories i").
		Select(`
            i.branch_id as branch_id,
            b.name as branch_name,
            COUNT(i.id) as total_items,
            SUM(i.stock * i.hpp) as total_value
        `).
		Joins("JOIN branches b ON i.branch_id = b.id").
		Where("i.tenant_id = ? AND b.tenant_id = ?", tenantID, tenantID).
		Group("i.branch_id, b.name")

	if branchID > 0 {
		query = query.Where("i.branch_id = ?", branchID)
	}

	if err := query.Scan(&results).Error; err != nil {
		return nil, err
	}

	// Get products detail for each branch
	for i := range results {
		var products []dto.ProductValuation
		s.db.Table("inventories i").
			Select(`
                i.product_id as product_id,
                p.name as product_name,
                p.sku as sku,
                i.stock,
                i.hpp,
                i.stock * i.hpp as value
            `).
			Joins("JOIN products p ON i.product_id = p.id").
			Where("i.tenant_id = ? AND i.branch_id = ?", tenantID, results[i].BranchID).
			Scan(&products)

		results[i].Products = products
	}

	return results, nil
}

// GetLowStock returns products below minimum stock threshold
func (s *ReportService) GetLowStock(tenantID, branchID uint) ([]dto.LowStockResponse, error) {
	var results []dto.LowStockResponse

	query := s.db.Table("inventories i").
		Select(`
            i.id,
            i.branch_id,
            b.name as branch_name,
            i.product_id,
            p.name as product_name,
            p.sku as sku,
            i.stock as current_stock,
            i.min_stock_threshold,
            i.min_stock_threshold - i.stock as variance
        `).
		Joins("JOIN branches b ON i.branch_id = b.id").
		Joins("JOIN products p ON i.product_id = p.id").
		Where("i.tenant_id = ? AND i.stock < i.min_stock_threshold", tenantID).
		Where("b.tenant_id = ?", tenantID)

	if branchID > 0 {
		query = query.Where("i.branch_id = ?", branchID)
	}

	if err := query.Scan(&results).Error; err != nil {
		return nil, err
	}

	return results, nil
}

// GetExpiringProducts returns products expiring within X days
func (s *ReportService) GetExpiringProducts(tenantID, branchID uint, days int) ([]dto.ExpiryResponse, error) {
	var results []dto.ExpiryResponse

	expiryDate := time.Now().AddDate(0, 0, days)

	query := s.db.Table("inventories i").
		Select(`
            i.id,
            i.branch_id,
            b.name as branch_name,
            i.product_id,
            p.name as product_name,
            p.sku as sku,
            i.stock,
            i.expiry_date,
            DATE_PART('day', i.expiry_date - NOW()) as days_to_expiry
        `).
		Joins("JOIN branches b ON i.branch_id = b.id").
		Joins("JOIN products p ON i.product_id = p.id").
		Where("i.tenant_id = ? AND i.expiry_date IS NOT NULL AND i.expiry_date <= ?", tenantID, expiryDate).
		Where("b.tenant_id = ?", tenantID)

	if branchID > 0 {
		query = query.Where("i.branch_id = ?", branchID)
	}

	if err := query.Scan(&results).Error; err != nil {
		return nil, err
	}

	return results, nil
}

// GetStockMovements returns stock movement history with filters
func (s *ReportService) GetStockMovements(tenantID, branchID, productID uint, movementType, startDate, endDate string, page, limit int) ([]models.StockMovement, int64, error) {
	var movements []models.StockMovement
	var total int64

	query := s.db.Model(&models.StockMovement{}).
		Where("tenant_id = ?", tenantID)

	if branchID > 0 {
		query = query.Where("branch_id = ?", branchID)
	}
	if productID > 0 {
		query = query.Where("product_id = ?", productID)
	}
	if movementType != "" {
		query = query.Where("type = ?", movementType)
	}
	if startDate != "" {
		query = query.Where("created_at >= ?", startDate)
	}
	if endDate != "" {
		query = query.Where("created_at <= ?", endDate)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	if err := query.Order("created_at DESC").Limit(limit).Offset(offset).Find(&movements).Error; err != nil {
		return nil, 0, err
	}

	return movements, total, nil
}
