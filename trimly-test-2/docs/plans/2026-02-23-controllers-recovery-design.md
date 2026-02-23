# Design Document: Controllers Recovery & Fix

**Date:** 2026-02-23
**Project:** Trimly SaaS Barbershop Management System
**Status:** Approved

---

## Overview

This document describes the design for recovering and fixing the controllers layer of the Trimly system. The main goal is to fix all controllers, implement missing methods, and align with the SaaS multi-tenant architecture defined in the PRD.

## Context

### Current State

- Git history only has 1 commit (design document)
- Remote repository is empty/inaccessible
- Existing code is an outdated backup
- Many controllers have missing methods or bugs

### Problem Summary

| Controller | Status | Issues |
|------------|--------|--------|
| `InventoryController` | ⚠️ Incomplete | Missing: TransferStock, CreateCount, GetCount, UpdateCountDetails, ApproveCount, NewInventoryController |
| `ReportController` | ⚠️ Placeholder | Only SalesReport stub, missing all report methods, missing factory |
| `StockMovementController` | ⚠️ Bug | Wrong service initialization, method signature mismatch |
| `NotificationController` | ✅ Complete | Error on line 25: `middleware.GetDB(nil)` |
| `ProductController` | ✅ Complete | - |
| `BranchController` | ✅ Complete | - |
| `ServiceController` | ✅ Complete | - |

### Services Status

| Service | Status |
|---------|--------|
| `InventoryService` | ✅ Complete |
| `NotificationService` | ✅ Complete |
| `InventoryCountService` | ✅ Complete |
| `ReportService` | ❌ Missing |

---

## Goals

1. **Fix All Controllers** - Implement missing methods and fix bugs
2. **Create ReportService** - Build new service for inventory reporting
3. **Align with SaaS Patterns** - Follow Go best practices for multi-tenant SaaS
4. **Proper Dependency Injection** - Use factory functions for controller initialization

---

## Architecture

### Layer Structure

```
Routes Layer (routes/routes.go)
├── SetupRoutes - Wire controllers with proper DI
└── API Endpoints
     ↓
Controllers Layer (internal/controllers/)
├── InventoryController (extended)
├── ReportController (rebuild)
├── StockMovementController (fixed)
├── NotificationController (fixed)
└── ... (other controllers)
     ↓
Services Layer (internal/services/)
├── InventoryService (ready)
├── NotificationService (ready)
├── InventoryCountService (ready)
└── ReportService (NEW)
     ↓
Models Layer (internal/models/)
├── All models already defined
```

---

## Controller Designs

### 1. InventoryController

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
) *InventoryController
```

**Methods to Implement:**

| Method | Endpoint | Description |
|--------|----------|-------------|
| `List` | `GET /api/v1/inventories` | ✅ Already exists |
| `TransferStock` | `POST /api/v1/inventory/transfer` | Transfer stock between branches with dual lock |
| `CreateCount` | `POST /api/v1/inventory/counts` | Create stock opname with current inventory snapshot |
| `ListCounts` | `GET /api/v1/inventory/counts` | List stock opnames with filters |
| `GetCount` | `GET /api/v1/inventory/counts/:id` | Get stock opname details |
| `UpdateCountDetails` | `PUT /api/v1/inventory/counts/:id/details` | Update actual stock for specific products |
| `ApproveCount` | `PUT /api/v1/inventory/counts/:id/approve` | Approve and apply stock adjustments |

**Key Validations:**
- TransferStock: source != dest, stock sufficient, both branches belong to tenant
- CreateCount: branch belongs to tenant
- UpdateCountDetails: status must be "pending"
- ApproveCount: status must be "pending"

---

### 2. ReportController (with ReportService)

```go
type ReportController struct {
    reportService *services.ReportService
}

func NewReportController(reportService *services.ReportService) *ReportController
```

**Methods to Implement:**

| Method | Endpoint | Description |
|--------|----------|-------------|
| `InventoryValuation` | `GET /api/v1/reports/inventory/valuation` | Total inventory value by branch |
| `LowStock` | `GET /api/v1/reports/inventory/low-stock` | Products below minimum stock |
| `Expiring` | `GET /api/v1/reports/inventory/expiring` | Products expiring within X days |
| `StockMovements` | `GET /api/v1/reports/stock-movements` | Stock movement history with date filter |
| `SalesReport` | `GET /api/v1/reports/sales` | ⚠️ Placeholder - extend later |

**Query Parameters:**
- `branch_id` (optional) - Filter by branch
- `days` (optional, default: 7) - Days to look ahead for expiry
- `start_date`, `end_date` (optional) - Date range filter
- `page`, `limit` - Pagination

---

### 3. ReportService (NEW)

```go
type ReportService struct {
    db *gorm.DB
}

func NewReportService(db *gorm.DB) *ReportService
func (s *ReportService) WithDB(db *gorm.DB) *ReportService
```

**Methods:**

```go
// GetInventoryValuation returns inventory valuation by branch
func (s *ReportService) GetInventoryValuation(tenantID, branchID uint) ([]dto.InventoryValuationResponse, error)

// GetLowStock returns products below minimum stock threshold
func (s *ReportService) GetLowStock(tenantID, branchID uint) ([]dto.LowStockResponse, error)

// GetExpiringProducts returns products expiring within X days
func (s *ReportService) GetExpiringProducts(tenantID, branchID uint, days int) ([]dto.ExpiryResponse, error)

// GetStockMovements returns stock movement history with filters
func (s *ReportService) GetStockMovements(tenantID, branchID, productID uint, movementType, startDate, endDate string, page, limit int) ([]models.StockMovement, int64, error)
```

**SQL Queries:**
- Valuation: JOIN Inventory, Product, Branch. GROUP BY branch_id, product_id
- Low Stock: JOIN Inventory, Product. WHERE stock < min_threshold
- Expiring: JOIN Inventory, Product. WHERE expiry_date BETWEEN NOW AND NOW + days
- Movements: Filter by tenant_id, branch_id, product_id, type, date range

---

### 4. StockMovementController Fix

**Current Issues:**
- Line 20: `var inventoryService = services.InventoryService{}` - Wrong initialization
- Service instance needs proper DI

**Fix:**

```go
type StockMovementController struct {
    inventoryService *services.InventoryService
}

func NewStockMovementController(inventoryService *services.InventoryService) *StockMovementController {
    return &StockMovementController{
        inventoryService: inventoryService,
    }
}

func (ctrl *StockMovementController) Create(c *gin.Context) {
    claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
    db := middleware.GetDB(c)

    var req dto.CreateStockMovementRequest
    if err := c.ShouldBindJSON(&req); err != nil {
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

---

### 5. NotificationController Fix

**Current Issue:**
- Line 25: `middleware.GetDB(nil)` - DB is nil

**Fix:**

```go
func NewNotificationController(notificationService *services.NotificationService) *NotificationController {
    return &NotificationController{
        notificationService: notificationService,
    }
}
// DB is obtained from middleware in each method, not in factory
```

---

## Dependency Injection Pattern

### Factory Functions

All controllers must have factory functions for proper dependency injection:

```go
// In routes.go
func SetupRoutes(r *gin.Engine) {
    // Initialize services
    notificationService := services.NewNotificationService(nil) // DB from middleware
    reportService := services.NewReportService(nil)
    inventoryService := services.NewInventoryService(notificationService)
    inventoryCountService := services.NewInventoryCountService(inventoryService, notificationService)

    // Initialize controllers with proper DI
    inventoryCtrl := controllers.NewInventoryController(
        notificationService,
        inventoryService,
        inventoryCountService,
    )
    reportCtrl := controllers.NewReportController(reportService)
    stockMovementCtrl := controllers.NewStockMovementController(inventoryService)
    notificationCtrl := controllers.NewNotificationController(notificationService)
    // ... other controllers
}
```

---

## Error Handling Pattern

### Success Response

```go
c.JSON(http.StatusOK, gin.H{
    "data":  responseData,
    "total": total,
    "page":  page,
    "limit": limit,
})
```

### Error Response

```go
c.JSON(http.StatusBadRequest, gin.H{
    "error": "Error message in Indonesian",
    "detail": "Optional technical detail for debugging",
})
```

### HTTP Status Codes

| Code | Usage |
|------|-------|
| 200 | Success with data |
| 201 | Created |
| 400 | Bad request / validation error |
| 403 | Forbidden / unauthorized |
| 404 | Not found |
| 500 | Internal server error |

---

## Transaction Handling Pattern

```go
func (ctrl *SomeController) SomeMethod(c *gin.Context) {
    db := middleware.GetDB(c)
    tx := db.Begin()
    defer func() {
        if r := recover(); r != nil {
            tx.Rollback()
        }
    }()

    // ... perform operations with tx ...

    if err != nil {
        tx.Rollback()
        c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
        return
    }

    tx.Commit()
    c.JSON(http.StatusOK, gin.H{"message": "Success"})
}
```

---

## Implementation Plan

### Phase 1: Fix Existing Controllers

1. Fix `StockMovementController` - service initialization and DB handling
2. Fix `NotificationController` - factory function
3. Update `routes.go` - proper DI wiring

### Phase 2: Implement InventoryController Methods

4. Add `NewInventoryController` factory
5. Implement `TransferStock`
6. Implement `CreateCount`
7. Implement `ListCounts`
8. Implement `GetCount`
9. Implement `UpdateCountDetails`
10. Implement `ApproveCount`

### Phase 3: Build ReportService & ReportController

11. Create `internal/services/report_service.go`
12. Implement `GetInventoryValuation`
13. Implement `GetLowStock`
14. Implement `GetExpiringProducts`
15. Implement `GetStockMovements`
16. Create `NewReportController` factory
17. Implement all ReportController methods

### Phase 4: Testing

18. Verify all endpoints compile
19. Test each endpoint with Postman collection
20. Fix any runtime errors

---

## Success Criteria

1. ✅ All controllers compile without errors
2. ✅ All routes in `routes.go` have corresponding controller methods
3. ✅ Dependency injection works properly via factory functions
4. ✅ All Postman collection endpoints work correctly
5. ✅ Transaction handling is proper for critical operations
6. ✅ Error responses follow consistent pattern

---

## Technical Notes

### Go Best Practices Applied

- **Dependency Injection**: Services injected via constructors
- **Interface Segregation**: Controllers use services, not direct DB
- **Error Handling**: Consistent error response pattern
- **Transaction Safety**: Proper begin/commit/rollback
- **Tenant Isolation**: All queries filtered by tenant_id
- **Validation**: Request validation using struct tags

### SaaS Multi-Tenant Patterns

- All queries include `WHERE tenant_id = ?`
- Context propagation for tenant info
- Branch ownership validation
- Role-based access control via middleware

---

## Next Steps

After this design is approved:
1. Invoke `writing-plans` skill to create detailed implementation plan
2. Begin implementation following the plan
3. Test with Postman collection
4. Verify all endpoints work correctly
