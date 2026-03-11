package services

import (
	"errors"
	"fmt"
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

// ===== SALES & REVENUE REPORTS =====

// GetSalesReport generates sales report with breakdown by period
func (s *ReportService) GetSalesReport(tenantID uint, req *dto.ReportRequest) (*dto.SalesReportResponse, error) {
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		return nil, errors.New("invalid start_date format, use YYYY-MM-DD")
	}

	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		return nil, errors.New("invalid end_date format, use YYYY-MM-DD")
	}

	if endDate.Before(startDate) {
		return nil, errors.New("end_date must be after start_date")
	}

	if req.BranchID != nil {
		var branch models.Branch
		if err := s.db.Where("id = ? AND tenant_id = ?", *req.BranchID, tenantID).First(&branch).Error; err != nil {
			return nil, errors.New("branch not found")
		}
	}

	query := s.db.Model(&models.Transaction{}).
		Where("tenant_id = ?", tenantID).
		Where("status = ?", "completed").
		Where("created_at >= ? AND created_at <= ?", startDate, endDate)

	if req.BranchID != nil {
		query = query.Where("branch_id = ?", *req.BranchID)
	}

	var totalSales float64
	var totalOrders int64

	query.Select("COALESCE(SUM(total), 0) as total_sales, COUNT(*) as total_orders").
		Scan(&struct {
			TotalSales  float64
			TotalOrders int64
		}{totalSales, totalOrders})

	averageOrder := 0.0
	if totalOrders > 0 {
		averageOrder = totalSales / float64(totalOrders)
	}

	var breakdown []dto.SalesBreakdown
	breakdown, err = s.getSalesBreakdown(tenantID, startDate, endDate, req.BranchID, req.GroupBy)
	if err != nil {
		return nil, err
	}

	return &dto.SalesReportResponse{
		Period:       fmt.Sprintf("%s to %s", req.StartDate, req.EndDate),
		TotalSales:   totalSales,
		TotalOrders:  totalOrders,
		AverageOrder: averageOrder,
		Breakdown:    breakdown,
	}, nil
}

// getSalesBreakdown generates sales breakdown by period
func (s *ReportService) getSalesBreakdown(tenantID uint, startDate, endDate time.Time, branchID *uint, groupBy string) ([]dto.SalesBreakdown, error) {
	var breakdown []dto.SalesBreakdown

	if groupBy == "" {
		groupBy = "daily"
	}

	query := s.db.Table("transactions").
		Select(`
            DATE(created_at) as date,
            COALESCE(SUM(total), 0) as sales,
            COUNT(*) as orders,
            COALESCE(SUM((SELECT COUNT(*) FROM transaction_items WHERE transaction_items.transaction_id = transactions.id)), 0) as items
        `).
		Where("tenant_id = ? AND status = ?", tenantID, "completed").
		Where("created_at >= ? AND created_at <= ?", startDate, endDate)

	if branchID != nil {
		query = query.Where("branch_id = ?", *branchID)
	}

	switch groupBy {
	case "daily":
		query = query.Group("DATE(created_at)").Order("date ASC")
	case "weekly":
		query = query.Group("YEARWEEK(created_at)").Order("YEARWEEK(created_at) ASC")
	case "monthly":
		query = query.Group("YEAR(created_at), MONTH(created_at)").Order("YEAR(created_at), MONTH(created_at)")
	case "yearly":
		query = query.Group("YEAR(created_at)").Order("YEAR(created_at)")
	}

	if err := query.Scan(&breakdown).Error; err != nil {
		return nil, err
	}

	for i := range breakdown {
		breakdown[i].Date = s.formatDateByGroup(breakdown[i].Date, groupBy)
	}

	return breakdown, nil
}

// formatDateByGroup formats date based on group_by type
func (s *ReportService) formatDateByGroup(dateStr, groupBy string) string {
	date, _ := time.Parse("2006-01-02", dateStr)

	switch groupBy {
	case "weekly":
		weekStart := date
		for weekStart.Weekday() != time.Monday {
			weekStart = weekStart.AddDate(0, 0, -1)
		}
		weekEnd := weekStart.AddDate(0, 0, 6)
		return fmt.Sprintf("Week %s - %s", weekStart.Format("02 Jan"), weekEnd.Format("02 Jan"))
	case "monthly":
		return date.Format("Jan 2006")
	case "yearly":
		return date.Format("2006")
	default:
		return date.Format("02 Jan 2006")
	}
}

// GetRevenueByBranch generates revenue breakdown by branch
func (s *ReportService) GetRevenueByBranch(tenantID uint, req *dto.ReportRequest) (*dto.RevenueReportResponse, error) {
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		return nil, errors.New("invalid start_date format")
	}

	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		return nil, errors.New("invalid end_date format")
	}

	type BranchRevenue struct {
		BranchID   uint    `json:"branch_id"`
		BranchName string  `json:"branch_name"`
		Revenue    float64 `json:"revenue"`
		Count      int64   `json:"count"`
	}

	var results []BranchRevenue
	err = s.db.Table("transactions").
		Select(`
            branches.id as branch_id,
            branches.name as branch_name,
            COALESCE(SUM(transactions.total), 0) as revenue,
            COUNT(*) as count
        `).
		Joins("LEFT JOIN branches ON branches.id = transactions.branch_id").
		Where("transactions.tenant_id = ?", tenantID).
		Where("transactions.status = ?", "completed").
		Where("transactions.created_at >= ? AND transactions.created_at <= ?", startDate, endDate).
		Group("branches.id").
		Order("revenue DESC").
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	totalRevenue := 0.0
	for _, r := range results {
		totalRevenue += r.Revenue
	}

	var breakdown []dto.RevenueBreakdown
	for _, r := range results {
		percentage := 0.0
		if totalRevenue > 0 {
			percentage = (r.Revenue / totalRevenue) * 100
		}
		breakdown = append(breakdown, dto.RevenueBreakdown{
			ID:         r.BranchID,
			Name:       r.BranchName,
			Revenue:    r.Revenue,
			Percentage: percentage,
			Count:      r.Count,
		})
	}

	return &dto.RevenueReportResponse{
		GroupBy:      "branch",
		TotalRevenue: totalRevenue,
		Breakdown:    breakdown,
	}, nil
}

// GetRevenueByService generates revenue breakdown by service
func (s *ReportService) GetRevenueByService(tenantID uint, req *dto.ReportRequest) (*dto.RevenueReportResponse, error) {
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		return nil, errors.New("invalid start_date format")
	}

	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		return nil, errors.New("invalid end_date format")
	}

	type ServiceRevenue struct {
		ServiceID   uint    `json:"service_id"`
		ServiceName string  `json:"service_name"`
		Revenue     float64 `json:"revenue"`
		Count       int64   `json:"count"`
	}

	var results []ServiceRevenue
	err = s.db.Table("transaction_items").
		Select(`
            services.id as service_id,
            services.name as service_name,
            COALESCE(SUM(transaction_items.subtotal), 0) as revenue,
            COUNT(*) as count
        `).
		Joins("LEFT JOIN services ON services.id = transaction_items.service_id").
		Joins("LEFT JOIN transactions ON transactions.id = transaction_items.transaction_id").
		Where("transactions.tenant_id = ?", tenantID).
		Where("transactions.status = ?", "completed").
		Where("transactions.created_at >= ? AND transactions.created_at <= ?", startDate, endDate).
		Where("transaction_items.service_id IS NOT NULL").
		Group("services.id").
		Order("revenue DESC").
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	totalRevenue := 0.0
	for _, r := range results {
		totalRevenue += r.Revenue
	}

	var breakdown []dto.RevenueBreakdown
	for _, r := range results {
		percentage := 0.0
		if totalRevenue > 0 {
			percentage = (r.Revenue / totalRevenue) * 100
		}
		breakdown = append(breakdown, dto.RevenueBreakdown{
			ID:         r.ServiceID,
			Name:       r.ServiceName,
			Revenue:    r.Revenue,
			Percentage: percentage,
			Count:      r.Count,
		})
	}

	return &dto.RevenueReportResponse{
		GroupBy:      "service",
		TotalRevenue: totalRevenue,
		Breakdown:    breakdown,
	}, nil
}

// GetRevenueByBarber generates revenue breakdown by barber
func (s *ReportService) GetRevenueByBarber(tenantID uint, req *dto.ReportRequest) (*dto.RevenueReportResponse, error) {
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		return nil, errors.New("invalid start_date format")
	}

	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		return nil, errors.New("invalid end_date format")
	}

	type BarberRevenue struct {
		BarberID   uint    `json:"barber_id"`
		BarberName string  `json:"barber_name"`
		Revenue    float64 `json:"revenue"`
		Count      int64   `json:"count"`
	}

	var results []BarberRevenue
	err = s.db.Table("transaction_barbers").
		Select(`
            users.id as barber_id,
            users.name as barber_name,
            COALESCE(SUM(transaction_barbers.commission_amount), 0) as revenue,
            COUNT(DISTINCT transaction_barbers.transaction_id) as count
        `).
		Joins("LEFT JOIN users ON users.id = transaction_barbers.user_id").
		Joins("LEFT JOIN transactions ON transactions.id = transaction_barbers.transaction_id").
		Where("transactions.tenant_id = ?", tenantID).
		Where("transactions.status = ?", "completed").
		Where("transactions.created_at >= ? AND transactions.created_at <= ?", startDate, endDate).
		Group("users.id").
		Order("revenue DESC").
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	totalRevenue := 0.0
	for _, r := range results {
		totalRevenue += r.Revenue
	}

	var breakdown []dto.RevenueBreakdown
	for _, r := range results {
		percentage := 0.0
		if totalRevenue > 0 {
			percentage = (r.Revenue / totalRevenue) * 100
		}
		breakdown = append(breakdown, dto.RevenueBreakdown{
			ID:         r.BarberID,
			Name:       r.BarberName,
			Revenue:    r.Revenue,
			Percentage: percentage,
			Count:      r.Count,
		})
	}

	return &dto.RevenueReportResponse{
		GroupBy:      "barber",
		TotalRevenue: totalRevenue,
		Breakdown:    breakdown,
	}, nil
}

// GetTopCustomers generates report of top spending customers
func (s *ReportService) GetTopCustomers(tenantID uint, req *dto.ReportRequest, topN int) (*dto.TopCustomersResponse, error) {
	if topN <= 0 || topN > 100 {
		topN = 10
	}

	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		return nil, errors.New("invalid start_date format")
	}

	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		return nil, errors.New("invalid end_date format")
	}

	type CustomerResult struct {
		CustomerID   uint    `json:"customer_id"`
		CustomerName string  `json:"customer_name"`
		Phone        string  `json:"phone"`
		TotalSpent   float64 `json:"total_spent"`
		VisitCount   int64   `json:"visit_count"`
	}

	var results []CustomerResult
	err = s.db.Table("transactions").
		Select(`
            COALESCE(customer_id, 0) as customer_id,
            COALESCE(customer_name, 'Walk-in') as customer_name,
            COALESCE(customer_phone, '') as phone,
            COALESCE(SUM(total), 0) as total_spent,
            COUNT(*) as visit_count
        `).
		Where("tenant_id = ?", tenantID).
		Where("status = ?", "completed").
		Where("created_at >= ? AND created_at <= ?", startDate, endDate).
		Group("COALESCE(customer_id, 0), customer_name, customer_phone").
		Order("total_spent DESC").
		Limit(topN).
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	var customers []dto.CustomerStat
	for _, r := range results {
		avgSpent := 0.0
		if r.VisitCount > 0 {
			avgSpent = r.TotalSpent / float64(r.VisitCount)
		}

		loyaltyTier := "None"
		if r.CustomerID > 0 {
			var customer models.Customer
			if err := s.db.Where("id = ?", r.CustomerID).First(&customer).Error; err == nil {
				loyaltyTier = customer.Status
			}
		}

		customers = append(customers, dto.CustomerStat{
			CustomerID:   r.CustomerID,
			CustomerName: r.CustomerName,
			Phone:        r.Phone,
			TotalSpent:   r.TotalSpent,
			VisitCount:   r.VisitCount,
			AvgSpent:     avgSpent,
			LoyaltyTier:  loyaltyTier,
		})
	}

	return &dto.TopCustomersResponse{
		Period:    fmt.Sprintf("%s to %s", req.StartDate, req.EndDate),
		TopN:      topN,
		Customers: customers,
	}, nil
}

// GetNoShowReport generates report of no-show bookings
func (s *ReportService) GetNoShowReport(tenantID uint, req *dto.ReportRequest) (*dto.NoShowReportResponse, error) {
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		return nil, errors.New("invalid start_date format")
	}

	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		return nil, errors.New("invalid end_date format")
	}

	var totalBookings int64
	s.db.Model(&models.Booking{}).
		Where("tenant_id = ?", tenantID).
		Where("date_time >= ? AND date_time <= ?", startDate, endDate).
		Count(&totalBookings)

	var noShows int64
	s.db.Model(&models.Booking{}).
		Where("tenant_id = ?", tenantID).
		Where("date_time >= ? AND date_time <= ?", startDate, endDate).
		Where("status = ?", "no-show").
		Count(&noShows)

	noShowRate := 0.0
	if totalBookings > 0 {
		noShowRate = (float64(noShows) / float64(totalBookings)) * 100
	}

	type NoShowDetailResult struct {
		BookingID     uint      `json:"booking_id"`
		CustomerName  string    `json:"customer_name"`
		ServiceName   string    `json:"service_name"`
		ScheduledTime time.Time `json:"scheduled_time"`
		BranchName    string    `json:"branch_name"`
	}

	var results []NoShowDetailResult
	err = s.db.Table("bookings").
		Select(`
            bookings.id as booking_id,
            COALESCE(customers.name, 'Walk-in') as customer_name,
            services.name as service_name,
            bookings.date_time as scheduled_time,
            branches.name as branch_name
        `).
		Joins("LEFT JOIN services ON services.id = bookings.service_id").
		Joins("LEFT JOIN customers ON customers.id = bookings.customer_id").
		Joins("LEFT JOIN branches ON branches.id = bookings.branch_id").
		Where("bookings.tenant_id = ?", tenantID).
		Where("bookings.date_time >= ? AND bookings.date_time <= ?", startDate, endDate).
		Where("bookings.status = ?", "no-show").
		Order("bookings.date_time DESC").
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	var details []dto.NoShowDetail
	for _, r := range results {
		details = append(details, dto.NoShowDetail{
			BookingID:     r.BookingID,
			CustomerName:  r.CustomerName,
			ServiceName:   r.ServiceName,
			ScheduledTime: r.ScheduledTime.Format("2006-01-02 15:04"),
			BranchName:    r.BranchName,
		})
	}

	return &dto.NoShowReportResponse{
		Period:        fmt.Sprintf("%s to %s", req.StartDate, req.EndDate),
		TotalBookings: totalBookings,
		NoShows:       noShows,
		NoShowRate:    noShowRate,
		Details:       details,
	}, nil
}

// GetConversionRateReport generates booking conversion analytics
func (s *ReportService) GetConversionRateReport(tenantID uint, req *dto.ReportRequest) (*dto.ConversionReportResponse, error) {
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		return nil, errors.New("invalid start_date format")
	}

	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		return nil, errors.New("invalid end_date format")
	}

	var totalBookings int64
	s.db.Model(&models.Booking{}).
		Where("tenant_id = ?", tenantID).
		Where("date_time >= ? AND date_time <= ?", startDate, endDate).
		Count(&totalBookings)

	var completed int64
	s.db.Model(&models.Booking{}).
		Where("tenant_id = ?", tenantID).
		Where("date_time >= ? AND date_time <= ?", startDate, endDate).
		Where("status = ?", "completed").
		Count(&completed)

	var cancelled int64
	s.db.Model(&models.Booking{}).
		Where("tenant_id = ?", tenantID).
		Where("date_time >= ? AND date_time <= ?", startDate, endDate).
		Where("status = ?", "cancelled").
		Count(&cancelled)

	var noShows int64
	s.db.Model(&models.Booking{}).
		Where("tenant_id = ?", tenantID).
		Where("date_time >= ? AND date_time <= ?", startDate, endDate).
		Where("status = ?", "no-show").
		Count(&noShows)

	conversionRate := 0.0
	if totalBookings > 0 {
		conversionRate = (float64(completed) / float64(totalBookings)) * 100
	}

	cancellationRate := 0.0
	if totalBookings > 0 {
		cancellationRate = (float64(cancelled) / float64(totalBookings)) * 100
	}

	noShowRate := 0.0
	if totalBookings > 0 {
		noShowRate = (float64(noShows) / float64(totalBookings)) * 100
	}

	return &dto.ConversionReportResponse{
		Period:           fmt.Sprintf("%s to %s", req.StartDate, req.EndDate),
		TotalBookings:    totalBookings,
		Completed:        completed,
		Cancelled:        cancelled,
		NoShows:          noShows,
		ConversionRate:   conversionRate,
		CancellationRate: cancellationRate,
		NoShowRate:       noShowRate,
	}, nil
}
