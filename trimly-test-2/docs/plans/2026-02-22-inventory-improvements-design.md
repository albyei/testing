# Design Document: Inventory Feature Improvements

**Date:** 2026-02-22
**Project:** Trimly Inventory System
**Status:** Approved

---

## Overview

This document describes the design for comprehensive improvements to the Trimly inventory system, including low stock alerts, stock transfers between branches, reporting features, expiry tracking, and inventory audit functionality.

## Goals

1. **Low Stock Alerts** - In-app notifications when stock drops below configurable threshold
2. **Stock Transfers** - Transaction-integrated transfers between branches
3. **Reports** - Inventory valuation, low stock summary, movement history with date filtering
4. **Expiry Tracking** - Track expiry dates with alerts for products nearing expiration
5. **Inventory Count/Audit** - Periodic physical inventory count with variance tracking

---

## Database Models

### New Models

#### 1. Notification
```go
type Notification struct {
    gorm.Model
    TenantID  uint      `gorm:"not null;index"`
    UserID    *uint     `gorm:"index"` // nil for broadcast/all staff
    Type      string    `gorm:"type:varchar;not null"` // "low_stock", "expiry", "audit_variance"
    Title     string    `gorm:"type:varchar;not null"`
    Message   string    `gorm:"type:text"`
    IsRead    bool      `gorm:"default:false"`
    ReadAt    *time.Time
    Metadata  string    `gorm:"type:text"` // JSON for related IDs (product_id, branch_id, etc.)
}
```

#### 2. InventoryCount
```go
type InventoryCount struct {
    gorm.Model
    TenantID     uint      `gorm:"not null;index"`
    BranchID     uint      `gorm:"not null;index"`
    CountDate    time.Time `gorm:"type:date;not null"`
    Status       string    `gorm:"type:varchar;default:'pending'"` // pending, completed
    CountedBy    *uint     `gorm:"index"` // User who performed the count
    ApprovedBy   *uint     `gorm:"index"` // User who approved/rejected
    ApprovedAt   *time.Time
    Notes        string    `gorm:"type:text"`
}
```

#### 3. InventoryCountDetail
```go
type InventoryCountDetail struct {
    gorm.Model
    InventoryCountID uint    `gorm:"not null;index"`
    ProductID        uint    `gorm:"not null"`
    ExpectedStock    int     `gorm:"not null"`
    ActualStock      int     `gorm:"not null"`
    Variance         int     `gorm:"not null"` // Actual - Expected
    Note             string  `gorm:"type:text"`
    
}
```

#### 4. TenantInventorySetting
```go
type TenantInventorySetting struct {
    gorm.Model
    TenantID          uint   `gorm:"uniqueIndex;not null"`
    MinStockThreshold int    `gorm:"default:5"`
    ExpiryAlertDays   int    `gorm:"default:7"` // Days before expiry to alert
}
```

### Model Changes

#### Extend Inventory Model
- Add configurable global threshold support via TenantInventorySetting

#### Extend StockMovement Model
- Add `SourceBranchID *uint` for transfers
- Add `DestBranchID *uint` for transfers

---

## Architecture

### Layer Structure

```
Controllers Layer
├── InventoryController (extended)
│   ├── CreateCount
│   ├── ApproveCount
│   └── TransferStock
├── NotificationController (new)
│   ├── List
│   └── MarkRead
└── ReportController (new)
    ├── GetValuation
    ├── GetLowStock
    └── GetMovements
         ↓
Services Layer
├── InventoryService (extended)
│   ├── TransferStock
│   ├── PerformCount
│   └── ApproveCount
├── NotificationService (new)
│   ├── CreateAlert
│   ├── SendAlerts
│   └── GetUnread
└── ReportService (new)
    ├── GetValuation
    ├── GetLowStock
    └── GetMovements
         ↓
Models Layer
├── Product, Inventory, StockMovement
├── Notification
├── InventoryCount, InventoryCountDetail
└── TenantInventorySetting
```

---

## API Endpoints

### Notification Endpoints

```
GET    /api/notifications               - List all user notifications
GET    /api/notifications/unread-count  - Get unread notification count
PUT    /api/notifications/:id/read      - Mark notification as read
PUT    /api/notifications/read-all      - Mark all notifications as read
```

### Report Endpoints

```
GET    /api/reports/inventory/valuation      - Inventory valuation by branch
GET    /api/reports/inventory/low-stock       - Products below minimum stock
GET    /api/reports/inventory/expiring        - Products expiring soon
GET    /api/reports/stock-movements           - Stock movements with date filter
```

### Inventory Count Endpoints

```
POST   /api/inventory/transfer               - Transfer stock between branches
POST   /api/inventory/counts                 - Create inventory count
PUT    /api/inventory/counts/:id/details     - Update count details
PUT    /api/inventory/counts/:id/approve     - Approve count (adjust stock)
GET    /api/inventory/counts                 - List inventory counts
GET    /api/inventory/counts/:id             - Get count details
```

---

## Data Flow

### Low Stock Alert Flow

1. `InventoryService.ApplyStockMovement()` updates stock
2. Check if `Stock < MinStockThreshold`
3. If true, call `NotificationService.CreateLowStockAlert()`
4. Check for duplicate notification in last 24 hours
5. Create `Notification` record for branch staff
6. Return success

### Stock Transfer Flow

1. User calls `POST /api/inventory/transfer`
2. Validate: branches differ, sufficient stock, both branches belong to tenant
3. Begin transaction
4. Call `ApplyStockMovement()` for source branch (type: "out")
5. Call `ApplyStockMovement()` for dest branch (type: "in")
6. Both movements record `SourceBranchID` and `DestBranchID`
7. Commit transaction
8. Return success

### Inventory Count Flow

**Create Count:**
1. User calls `POST /api/inventory/counts`
2. Snapshot current stock from Inventory table
3. Create `InventoryCount` record (status: "pending")
4. Create `InventoryCountDetail` records for all products
5. Return details for user to input actual stock

**Approve Count:**
1. User calls `PUT /api/inventory/counts/:id/approve`
2. Validate status is "pending"
3. Begin transaction
4. Loop through all details:
   - Calculate variance = Actual - Expected
   - Call `ApplyStockMovement()` with type "adjustment"
   - If variance != 0 and > threshold, create audit alert
5. Update `InventoryCount` status to "completed"
6. Commit transaction
7. Return success

### Expiry Alert Flow (Scheduled Job)

1. Cron job runs daily at 08:00
2. Query `Inventory` where `ExpiryDate BETWEEN NOW() AND NOW() + ExpiryAlertDays`
3. For each product:
   - Check if unread expiry notification exists
   - If not, create `Notification` record
   - Set recipient to branch staff

---

## Error Handling

### Validation Rules

**Stock Transfer:**
- SourceBranchID != DestBranchID
- Stock at source >= Quantity
- Both branches belong to same tenant
- Product exists at source branch

**Inventory Count:**
- Count status must be "pending" for updates/approval
- User must have permission to approve
- Count must exist and belong to tenant

### Error Codes

| Code | Description |
|------|-------------|
| STOCK_INSUFFICIENT | Not enough stock at source branch |
| BRANCH_SAME | Source and destination branches must differ |
| COUNT_ALREADY_PROCESSED | Count has already been approved/rejected |
| PERMISSION_DENIED | User lacks permission for this action |

---

## Concurrency & Data Integrity

### Row-Level Locking

All stock operations use row-level locking via:
```go
tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(...)
```

### Transfer Stock Dual Lock

When transferring, lock both source and destination inventories before updates.

### Inventory Count Optimistic Lock

Use `updated_at` field to prevent concurrent updates to inventory counts.

---

## Notification Deduplication

**Low Stock Alerts:**
- Check for existing notification for same product within last 24 hours
- Only create if no existing notification found

**Expiry Alerts:**
- Check for existing unread notification for same product
- Only create if no unread notification found

---

## Implementation Phases

### Phase 1: Foundation
- Create new models (Notification, InventoryCount, InventoryCountDetail, TenantInventorySetting)
- Implement NotificationService and NotificationController
- Run migrations

### Phase 2: Core Inventory Features
- Implement TransferStock in InventoryService
- Implement InventoryCountService
- Extend InventoryController with count and transfer endpoints

### Phase 3: Reports
- Implement ReportService
- Implement ReportController
- Add valuation, low stock, expiry, and movement reports

### Phase 4: Integration
- Integrate low stock alerts into ApplyStockMovement
- Add expiry check cron job
- Integrate audit variance alerts
- End-to-end testing

---

## Testing Strategy

### Unit Tests
- Transfer stock success/failure scenarios
- Inventory count approve with variance
- Notification deduplication logic
- Report calculations

### Integration Tests
- E2E stock transfer API flow
- E2E inventory count API flow
- Notification creation after stock drop

### Coverage Areas
- Concurrency handling (dual lock, optimistic lock)
- Error cases validation
- Data integrity (transactions rollback)

---

## Success Criteria

1. Stock can be transferred between branches with proper tracking
2. Low stock alerts are created when stock drops below threshold (with deduplication)
3. Inventory counts can be created, updated, and approved with variance tracking
4. All reports return accurate data with proper filtering
5. Expiry alerts are generated daily for products expiring within configured days
6. All operations handle concurrency safely
