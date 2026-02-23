# Controllers Recovery Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Fix all controllers, implement missing methods, create ReportService, and align with SaaS multi-tenant architecture.

**Architecture:** Clean layered architecture with proper dependency injection - controllers use services, services use models, all queries filtered by tenant_id for multi-tenant isolation.

**Tech Stack:** Go 1.25.4, Gin framework, GORM ORM, PostgreSQL database

---

## Overview

This plan fixes the Trimly controllers layer by:
1. Fixing existing controllers with bugs
2. Implementing missing controller methods
3. Creating new ReportService
4. Updating routes.go for proper dependency injection

---

### Task 1: Fix StockMovementController Service Initialization

**Files:**
- Modify: `internal/controllers/stock_movement_controller.go:20-23`

**Step 1: Update StockMovementController struct and factory**

```go
type StockMovementController struct {
    inventoryService *services.InventoryService
}

func NewStockMovementController(inventoryService *services.InventoryService) *StockMovementController {
    return &StockMovementController{
        inventoryService: inventoryService,
    }
}
```

**Step 2: Update Create method to use injected service**

```go
func (ctrl *StockMovementController) Create(c *gin.Context) {
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
    db := middleware.GetDB(c)

    var req dto.CreateStockMovementRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        log.Printf("[StockMovement Create] Bind error: %v", err)
        utils.RespondValidationError(c, err)
        return
    }

    hpp := 0.0
    if req.HPP != nil {
        hpp = *req.HPP
    }

    // Begin transaction for atomic stock movement
    tx := db.Begin()
    defer func() {
        if r := recover(); r != nil {
            tx.Rollback()
        }
    }()

    err := ctrl.inventoryService.ApplyStockMovement(
        tx,
        claims.TenantID,
        req.BranchID,
        req.ProductID,
        req.Quantity,
        hpp,
        req.Type,
        req.Note,
        "manual",
        0,
        nil,
        nil,
    )

    if err != nil {
        tx.Rollback()
        c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
        return
    }

    tx.Commit()
    c.JSON(http.StatusCreated, gin.H{"message": "Stock updated"})
}
```

**Step 3: Commit**

```bash
git add internal/controllers/stock_movement_controller.go
git commit -m "fix: update StockMovementController with proper DI"
```

---

### Task 2: Fix NotificationController Factory Function

**Files:**
- Modify: `internal/controllers/notification_controller.go:17-31`

**Step 1: Update NewNotificationController factory**

```go
func NewNotificationController(notificationService *services.NotificationService) *NotificationController {
    return &NotificationController{
        notificationService: notificationService,
    }
}
```

**Step 2: Commit**

```bash
git add internal/controllers/notification_controller.go
git commit -m "fix: update NotificationController factory function"
```

---

### Task 3: Update routes.go for Proper Dependency Injection

**Files:**
- Modify: `internal/routes/routes.go:12-34`

**Step 1: Update service initialization and controller wiring**

```go
func SetupRoutes(r *gin.Engine) {
    // Initialize services
    notificationService := services.NewNotificationService(nil) // DB from middleware
    reportService := services.NewReportService(nil)
    inventoryService := services.NewInventoryService(notificationService)
    inventoryCountService := services.NewInventoryCountService(inventoryService, notificationService)

    // Initialize controllers
    authCtrl := &controllers.AuthController{}
    branchCtrl := controllers.NewBranchController()
    userCtrl := controllers.NewUserController()
    barberChairCtrl := &controllers.BarberChairController{}
    serviceCtrl := &controllers.ServiceController{}
    productCtrl := &controllers.ProductController()
    inventoryCtrl := controllers.NewInventoryController(
        notificationService,
        inventoryService,
        inventoryCountService,
    )
    notificationCtrl := controllers.NewNotificationController(notificationService)
    stockMovementCtrl := controllers.NewStockMovementController(inventoryService)
    paymentCtrl := &controllers.PaymentController{}
    reportCtrl := controllers.NewReportController(reportService)
    shiftCtrl := controllers.NewShiftController()
    staffShiftCtrl := controllers.NewStaffShiftController()
    roleCtrl := controllers.NewRoleController()
    transactionCtrl := controllers.TransactionController{
        TransactionService: services.NewTransactionService(),
    }
    superAdminCtrl := controllers.NewSuperAdminController()
```

**Step 2: Commit**

```bash
git add internal/routes/routes.go
git commit -m "fix: update routes with proper dependency injection"
```

---

### Task 4: Create ReportService

**Files:**
- Create: `internal/services/report_service.go`

**Step 1: Create ReportService file with basic structure**

```go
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
```

**Step 2: Commit**

```bash
git add internal/services/report_service.go
git commit -m "feat: create ReportService structure"
```

---

### Task 5: Implement GetInventoryValuation in ReportService

**Files:**
- Modify: `internal/services/report_service.go`

**Step 1: Add GetInventoryValuation method**

```go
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
```

**Step 2: Commit**

```bash
git add internal/services/report_service.go
git commit -m "feat: add GetInventoryValuation to ReportService"
```

---

### Task 6: Implement GetLowStock in ReportService

**Files:**
- Modify: `internal/services/report_service.go`

**Step 1: Add GetLowStock method**

```go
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
```

**Step 2: Commit**

```bash
git add internal/services/report_service.go
git commit -m "feat: add GetLowStock to ReportService"
```

---

### Task 7: Implement GetExpiringProducts in ReportService

**Files:**
- Modify: `internal/services/report_service.go`

**Step 1: Add GetExpiringProducts method**

```go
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
```

**Step 2: Commit**

```bash
git add internal/services/report_service.go
git commit -m "feat: add GetExpiringProducts to ReportService"
```

---

### Task 8: Implement GetStockMovements in ReportService

**Files:**
- Modify: `internal/services/report_service.go`

**Step 1: Add GetStockMovements method**

```go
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
```

**Step 2: Commit**

```bash
git add internal/services/report_service.go
git commit -m "feat: add GetStockMovements to ReportService"
```

---

### Task 9: Create NewReportController Factory

**Files:**
- Modify: `internal/controllers/report_controller.go:6-10`

**Step 1: Update ReportController struct and factory**

```go
type ReportController struct {
    reportService *services.ReportService
}

func NewReportController(reportService *services.ReportService) *ReportController {
    return &ReportController{
        reportService: reportService,
    }
}
```

**Step 2: Commit**

```bash
git add internal/controllers/report_controller.go
git commit -m "feat: add NewReportController factory function"
```

---

### Task 10: Implement InventoryValuation in ReportController

**Files:**
- Modify: `internal/controllers/report_controller.go`

**Step 1: Add InventoryValuation method**

```go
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
```

**Step 2: Commit**

```bash
git add internal/controllers/report_controller.go
git commit -m "feat: add InventoryValuation method"
```

---

### Task 11: Implement LowStock in ReportController

**Files:**
- Modify: `internal/controllers/report_controller.go`

**Step 1: Add LowStock method**

```go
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
```

**Step 2: Commit**

```bash
git add internal/controllers/report_controller.go
git commit -m "feat: add LowStock method"
```

---

### Task 12: Implement Expiring in ReportController

**Files:**
- Modify: `internal/controllers/report_controller.go`

**Step 1: Add Expiring method**

```go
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
```

**Step 2: Commit**

```bash
git add internal/controllers/report_controller.go
git commit -m "feat: add Expiring method"
```

---

### Task 13: Implement StockMovements in ReportController

**Files:**
- Modify: `internal/controllers/report_controller.go`

**Step 1: Add StockMovements method**

```go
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
```

**Step 2: Commit**

```bash
git add internal/controllers/report_controller.go
git commit -m "feat: add StockMovements method"
```

---

### Task 14: Create NewInventoryController Factory

**Files:**
- Modify: `internal/controllers/inventory_controller.go:15-19`

**Step 1: Update InventoryController struct and add factory**

```go
type InventoryController struct {
    notificationService *services.NotificationService
    inventoryService    *services.InventoryService
    inventoryCountService *services.InventoryCountService
}

func NewInventoryController(
    notificationService *services.NotificationService,
    inventoryService *services.InventoryService,
    inventoryCountService *services.InventoryCountService,
) *InventoryController {
    return &InventoryController{
        notificationService: notificationService,
        inventoryService:    inventoryService,
        inventoryCountService: inventoryCountService,
    }
}
```

**Step 2: Commit**

```bash
git add internal/controllers/inventory_controller.go
git commit -m "feat: add NewInventoryController factory function"
```

---

### Task 15: Implement TransferStock in InventoryController

**Files:**
- Modify: `internal/controllers/inventory_controller.go`

**Step 1: Add TransferStock method**

```go
// TransferStock transfers stock from one branch to another
func (ctrl *InventoryController) TransferStock(c *gin.Context) {
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
    db := middleware.GetDB(c)

    var req dto.StockTransferRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        utils.RespondValidationError(c, err)
        return
    }

    // Begin transaction
    tx := db.Begin()
    defer func() {
        if r := recover(); r != nil {
            tx.Rollback()
        }
    }()

    // Transfer stock using service
    err := ctrl.inventoryService.TransferStock(
        tx,
        claims.TenantID,
        req.SourceBranchID,
        req.DestBranchID,
        req.ProductID,
        req.Quantity,
        req.Note,
    )

    if err != nil {
        tx.Rollback()
        c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
        return
    }

    tx.Commit()
    c.JSON(http.StatusCreated, gin.H{"message": "Stock berhasil ditransfer"})
}
```

**Step 2: Commit**

```bash
git add internal/controllers/inventory_controller.go
git commit -m "feat: add TransferStock method"
```

---

### Task 16: Implement CreateCount in InventoryController

**Files:**
- Modify: `internal/controllers/inventory_controller.go`

**Step 1: Add CreateCount method**

```go
// CreateCount creates a new inventory count (stock opname)
func (ctrl *InventoryController) CreateCount(c *gin.Context) {
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
    db := middleware.GetDB(c)

    var req dto.CreateInventoryCountRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        utils.RespondValidationError(c, err)
        return
    }

    // Create count using service
    count, details, err := ctrl.inventoryCountService.
        WithDB(db).
        CreateCount(db, claims.TenantID, req.BranchID, req.Notes, &claims.UserID)

    if err != nil {
        c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat stock opname"})
        return
    }

    // Build response
    var detailResponses []dto.InventoryCountDetailResponse
    for _, d := range details {
        detailResponses = append(detailResponses, dto.InventoryCountDetailResponse{
            ID:             d.ID,
            InventoryCountID: d.InventoryCountID,
            ProductID:      d.ProductID,
            ExpectedStock:   d.ExpectedStock,
            ActualStock:     d.ActualStock,
            Variance:        d.Variance,
            Note:            d.Note,
        })
    }

    response := dto.InventoryCountResponse{
        ID:         count.ID,
        BranchID:   count.BranchID,
        CountDate:  count.CountDate.Format("2006-01-02"),
        Status:     count.Status,
        CountedBy:  count.CountedBy,
        ApprovedBy: count.ApprovedBy,
        ApprovedAt: func() *string {
            if count.ApprovedAt != nil {
                s := count.ApprovedAt.Format("2006-01-02 15:04:05")
                return &s
            }
            return nil
        }(),
        Notes:      count.Notes,
        CreatedAt:  count.CreatedAt.Format("2006-01-02 15:04:05"),
        Details:    detailResponses,
    }

    c.JSON(http.StatusCreated, response)
}
```

**Step 2: Commit**

```bash
git add internal/controllers/inventory_controller.go
git commit -m "feat: add CreateCount method"
```

---

### Task 17: Implement ListCounts in InventoryController

**Files:**
- Modify: `internal/controllers/inventory_controller.go`

**Step 1: Add ListCounts method**

```go
// ListCounts returns inventory counts with filters
func (ctrl *InventoryController) ListCounts(c *gin.Context) {
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
    db := middleware.GetDB(c)

    branchIDStr := c.Query("branch_id")
    status := c.Query("status")
    pageStr := c.DefaultQuery("page", "1")
    limitStr := c.DefaultQuery("limit", "10")

    page, _ := strconv.Atoi(pageStr)
    limit, _ := strconv.Atoi(limitStr)

    var branchID *uint
    if branchIDStr != "" {
        id, _ := strconv.ParseUint(branchIDStr, 10, 32)
        bid := uint(id)
        branchID = &bid
    }

    counts, total, err := ctrl.inventoryCountService.
        WithDB(db).
        ListCounts(db, claims.TenantID, branchID, status, page, limit)

    if err != nil {
        c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengambil daftar stock opname"})
        return
    }

    c.JSON(http.StatusOK, gin.H{
        "data":  counts,
        "total": total,
        "page":  page,
        "limit": limit,
    })
}
```

**Step 2: Commit**

```bash
git add internal/controllers/inventory_controller.go
git commit -m "feat: add ListCounts method"
```

---

### Task 18: Implement GetCount in InventoryController

**Files:**
- Modify: `internal/controllers/inventory_controller.go`

**Step 1: Add GetCount method**

```go
// GetCount returns inventory count details
func (ctrl *InventoryController) GetCount(c *gin.Context) {
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
    db := middleware.GetDB(c)

    idStr := c.Param("id")
    id, err := strconv.ParseUint(idStr, 10, 32)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "ID stock opname tidak valid"})
        return
    }

    count, details, err := ctrl.inventoryCountService.
        WithDB(db).
        GetCount(db, claims.TenantID, uint(id))

    if err != nil {
        c.JSON(http.StatusNotFound, gin.H{"error": "Stock opname tidak ditemukan"})
        return
    }

    // Get product names for details
    var productIDs []uint
    for _, d := range details {
        productIDs = append(productIDs, d.ProductID)
    }

    var products []models.Product
    db.Where("id IN ?", productIDs).Find(&products)
    productMap := make(map[uint]models.Product)
    for _, p := range products {
        productMap[p.ID] = p
    }

    // Build response
    var detailResponses []dto.InventoryCountDetailResponse
    for _, d := range details {
        detailResponses = append(detailResponses, dto.InventoryCountDetailResponse{
            ID:             d.ID,
            InventoryCountID: d.InventoryCountID,
            ProductID:      d.ProductID,
            ProductName:    productMap[d.ProductID].Name,
            ExpectedStock:   d.ExpectedStock,
            ActualStock:     d.ActualStock,
            Variance:        d.Variance,
            Note:            d.Note,
        })
    }

    response := dto.InventoryCountResponse{
        ID:         count.ID,
        BranchID:   count.BranchID,
        CountDate:  count.CountDate.Format("2006-01-02"),
        Status:     count.Status,
        CountedBy:  count.CountedBy,
        ApprovedBy: count.ApprovedBy,
        ApprovedAt: func() *string {
            if count.ApprovedAt != nil {
                s := count.ApprovedAt.Format("2006-01-02 15:04:05")
                return &s
            }
            return nil
        }(),
        Notes:      count.Notes,
        CreatedAt:  count.CreatedAt.Format("2006-01-02 15:04:05"),
        Details:    detailResponses,
    }

    c.JSON(http.StatusOK, response)
}
```

**Step 2: Commit**

```bash
git add internal/controllers/inventory_controller.go
git commit -m "feat: add GetCount method"
```

---

### Task 19: Implement UpdateCountDetails in InventoryController

**Files:**
- Modify: `internal/controllers/inventory_controller.go`

**Step 1: Add UpdateCountDetails method**

```go
// UpdateCountDetails updates actual stock for specific products in a count
func (ctrl *InventoryController) UpdateCountDetails(c *gin.Context) {
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
    db := middleware.GetDB(c)

    idStr := c.Param("id")
    id, err := strconv.ParseUint(idStr, 10, 32)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "ID stock opname tidak valid"})
        return
    }

    var req dto.UpdateCountDetailsRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        utils.RespondValidationError(c, err)
        return
    }

    // Update each detail
    for _, detailReq := range req.Details {
        err := ctrl.inventoryCountService.
            WithDB(db).
            UpdateDetail(db, claims.TenantID, uint(id), detailReq.ProductID, detailReq.ActualStock, detailReq.Note)
        if err != nil {
            c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
            return
        }
    }

    c.JSON(http.StatusOK, gin.H{"message": "Detail stock opname berhasil diperbarui"})
}
```

**Step 2: Create UpdateCountDetailsRequest DTO**

Create file: `internal/dto/inventory_count_dto.go`

Add this struct:
```go
type UpdateCountDetailsRequest struct {
    Details []InventoryCountDetailRequest `json:"details" binding:"required"`
}
```

**Step 3: Commit**

```bash
git add internal/controllers/inventory_controller.go internal/dto/inventory_count_dto.go
git commit -m "feat: add UpdateCountDetails method"
```

---

### Task 20: Implement ApproveCount in InventoryController

**Files:**
- Modify: `internal/controllers/inventory_controller.go`

**Step 1: Add ApproveCount method**

```go
// ApproveCount approves an inventory count and adjusts stock
func (ctrl *InventoryController) ApproveCount(c *gin.Context) {
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
    db := middleware.GetDB(c)

    idStr := c.Param("id")
    id, err := strconv.ParseUint(idStr, 10, 32)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "ID stock opname tidak valid"})
        return
    }

    err = ctrl.inventoryCountService.
        WithDB(db).
        ApproveCount(db, claims.TenantID, uint(id), claims.UserID)

    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
        return
    }

    c.JSON(http.StatusOK, gin.H{"message": "Stock opname berhasil diapprove"})
}
```

**Step 2: Commit**

```bash
git add internal/controllers/inventory_controller.go
git commit -m "feat: add ApproveCount method"
```

---

### Task 21: Verify Compilation

**Files:**
- Build: All Go files

**Step 1: Run go build**

```bash
cd /c/Users/MOLKET012/trimly-test-2
go build ./...
```

**Expected:** No compilation errors

**Step 2: If there are errors, fix them and commit**

```bash
git add .
git commit -m "fix: compilation errors"
```

---

### Task 22: Test with Postman Collection

**Files:**
- Test: `docs/postman/trimly_inventory_improvements.json`

**Step 1: Run the application**

```bash
cd /c/Users/MOLKET012/trimly-test-2
go run cmd/api/main.go
```

**Step 2: Import and run Postman collection**

1. Open Postman
2. Import `docs/postman/trimly_inventory_improvements.json`
3. Update variables:
   - `baseUrl`: `http://localhost:8080/api/v1`
   - `token`: Your JWT token from login

**Step 3: Test each endpoint in order**

Follow the request order in `docs/postman/README.md`:
1. Auth - Login
2. Products - List
3. Inventories - List
4. Stock Movements - Manual Stock In
5. Stock Movements - Manual Stock Out
6. Stock Movements - Stock Adjustment
7. Inventory - Transfer Stock
8. Inventory - Transfer Stock (Error: Same Branch)
9. Inventory - Transfer Stock (Error: Insufficient Stock)
10. Inventory Count - Create Stock Opname
11. Inventory Count - Get Count Details
12. Inventory Count - Update Count Detail
13. Inventory Count - Approve Count
14. Inventory Count - Approve Count (Error: Already Processed)
15. Notifications - List
16. Notifications - Get Unread Count
17. Notifications - Mark as Read
18. Notifications - Mark All as Read
19. Reports - Inventory Valuation
20. Reports - Inventory Valuation (All Branches)
21. Reports - Low Stock
22. Reports - Low Stock (All Branches)
23. Reports - Expiring Products
24. Reports - Stock Movements

**Step 4: Fix any failing tests**

For each failing endpoint:
1. Check the error message
2. Fix the issue in the controller/service
3. Commit the fix
4. Re-test

---

## Completion Checklist

- [ ] StockMovementController fixed with proper DI
- [ ] NotificationController factory fixed
- [ ] routes.go updated with proper DI
- [ ] ReportService created with all methods
- [ ] ReportController complete with all methods
- [ ] InventoryController complete with all methods
- [ ] All code compiles without errors
- [ ] All Postman collection endpoints work
- [ ] No compilation errors
- [ ] All changes committed to git

---

## References

- Design Document: `docs/plans/2026-02-23-controllers-recovery-design.md`
- Postman Collection: `docs/postman/trimly_inventory_improvements.json`
- Models: `internal/models/models.go`
- DTOs: `internal/dto/`
- Existing Services: `internal/services/`
