package controllers

import (
	"net/http"
	"strconv"
	"trimly/internal/common"
	"trimly/internal/dto"
	"trimly/internal/middleware"
	"trimly/internal/services"

	"github.com/gin-gonic/gin"
)

type ReportController struct {
	reportService *services.ReportService
}

func NewReportController(reportService *services.ReportService) *ReportController {
	return &ReportController{
		reportService: reportService,
	}
}

// InventoryValuation returns inventory valuation by branch
func (ctrl *ReportController) InventoryValuation(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	branchIDStr := c.Query("branch_id")
	var branchID uint
	if branchIDStr != "" {
		id, _ := strconv.ParseUint(branchIDStr, 10, 32)
		branchID = uint(id)
	}

	valuations, err := ctrl.reportService.
		WithDB(db).
		GetInventoryValuation(claims.TenantID, branchID)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengambil data valuasi inventory"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": valuations,
	})
}

// LowStock returns products below minimum stock threshold
func (ctrl *ReportController) LowStock(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	branchIDStr := c.Query("branch_id")
	var branchID uint
	if branchIDStr != "" {
		id, _ := strconv.ParseUint(branchIDStr, 10, 32)
		branchID = uint(id)
	}

	lowStockItems, err := ctrl.reportService.
		WithDB(db).
		GetLowStock(claims.TenantID, branchID)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengambil data low stock"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": lowStockItems,
	})
}

// Expiring returns products expiring within X days
func (ctrl *ReportController) Expiring(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	branchIDStr := c.Query("branch_id")
	var branchID uint
	if branchIDStr != "" {
		id, _ := strconv.ParseUint(branchIDStr, 10, 32)
		branchID = uint(id)
	}

	daysStr := c.DefaultQuery("days", "7")
	days, _ := strconv.Atoi(daysStr)

	expiringProducts, err := ctrl.reportService.
		WithDB(db).
		GetExpiringProducts(claims.TenantID, branchID, days)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengambil data produk kadaluarsa"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": expiringProducts,
	})
}

// StockMovements returns stock movement history
func (ctrl *ReportController) StockMovements(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	branchIDStr := c.Query("branch_id")
	productIDStr := c.Query("product_id")
	movementType := c.Query("type")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	pageStr := c.DefaultQuery("page", "1")
	limitStr := c.DefaultQuery("limit", "10")

	page, _ := strconv.Atoi(pageStr)
	limit, _ := strconv.Atoi(limitStr)

	var branchID, productID uint
	if branchIDStr != "" {
		id, _ := strconv.ParseUint(branchIDStr, 10, 32)
		branchID = uint(id)
	}
	if productIDStr != "" {
		id, _ := strconv.ParseUint(productIDStr, 10, 32)
		productID = uint(id)
	}

	movements, total, err := ctrl.reportService.
		WithDB(db).
		GetStockMovements(claims.TenantID, branchID, productID, movementType, startDate, endDate, page, limit)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengambil history pergerakan stock"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  movements,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

func (ctrl *ReportController) SalesReport(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "Sales report coming soon"})
}
// ===== SALES & REVENUE REPORTS =====

// GetSalesReport returns sales report with breakdown
func (ctrl *ReportController) GetSalesReport(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.ReportRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	reportService := ctrl.reportService.WithDB(db)
	result, err := reportService.GetSalesReport(claims.TenantID, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// GetRevenueByBranch returns revenue breakdown by branch
func (ctrl *ReportController) GetRevenueByBranch(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.ReportRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	reportService := ctrl.reportService.WithDB(db)
	result, err := reportService.GetRevenueByBranch(claims.TenantID, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// GetRevenueByService returns revenue breakdown by service
func (ctrl *ReportController) GetRevenueByService(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.ReportRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	reportService := ctrl.reportService.WithDB(db)
	result, err := reportService.GetRevenueByService(claims.TenantID, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// GetRevenueByBarber returns revenue breakdown by barber
func (ctrl *ReportController) GetRevenueByBarber(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.ReportRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	reportService := ctrl.reportService.WithDB(db)
	result, err := reportService.GetRevenueByBarber(claims.TenantID, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// GetTopCustomers returns top customers report
func (ctrl *ReportController) GetTopCustomers(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.ReportRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	topNStr := c.DefaultQuery("top_n", "10")
	topN, _ := strconv.Atoi(topNStr)

	reportService := ctrl.reportService.WithDB(db)
	result, err := reportService.GetTopCustomers(claims.TenantID, &req, topN)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// GetNoShowReport returns no-show report
func (ctrl *ReportController) GetNoShowReport(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.ReportRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	reportService := ctrl.reportService.WithDB(db)
	result, err := reportService.GetNoShowReport(claims.TenantID, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}

// GetConversionRateReport returns conversion rate analytics
func (ctrl *ReportController) GetConversionRateReport(c *gin.Context) {
	claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
	db := middleware.GetDB(c)

	var req dto.ReportRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	reportService := ctrl.reportService.WithDB(db)
	result, err := reportService.GetConversionRateReport(claims.TenantID, &req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": result})
}
