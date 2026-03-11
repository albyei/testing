# Trimly Inventory Improvements - Postman Collection

This Postman collection contains all the new API endpoints for testing the inventory improvements.

## Setup

1. Import the collection into Postman:
   - Open Postman
   - Click "Import"
   - Select `trimly_inventory_improvements.json`

2. Update variables:
   - `baseUrl`: Change to your API URL (default: `http://localhost:8080/api/v1`)
   - `token`: Add your JWT token after logging in

## Request Order

### 1. Authentication First
```
1. Auth - Login
   → Copy the token from response
   → Update the `token` variable in Postman
```

### 2. Setup Test Data
```
2. Products - List
   → Note the product_id to use (default: 1)

3. Inventories - List
   → Verify current stock levels
```

### 3. Test Stock Movements (Manual)
```
4. Stock Movements - Manual Stock In
   → Creates stock in inventory

5. Stock Movements - Manual Stock Out
   → Reduces stock from inventory

6. Stock Movements - Stock Adjustment
   → Adjusts stock (positive/negative)
```

### 4. Test Stock Transfers
```
7. Inventory - Transfer Stock
   → Transfers stock between branches
   → Should create 2 stock movements (in + out)
   → SourceBranchID and DestBranchID should be set

8. Inventory - Transfer Stock (Error: Same Branch)
   → Should return error: "branch asal dan tujuan harus berbeda"

9. Inventory - Transfer Stock (Error: Insufficient Stock)
   → Should return error: "stock tidak mencukupi"
```

### 5. Test Inventory Counts (Stock Opname)
```
10. Inventory Count - Create Stock Opname
    → Creates new count with pending status
    → Response includes all details with expected stock

11. Inventory Count - Get Count Details
    → Verify count status and details

12. Inventory Count - Update Count Detail
    → Update actual stock for specific products
    → Variance is automatically calculated

13. Inventory Count - Approve Count
    → Creates stock adjustments for variances
    → Updates count status to "completed"
    → Creates audit variance alerts for large variances

14. Inventory Count - Approve Count (Error: Already Processed)
    → Should return error if count already completed
```

### 6. Test Notifications
```
15. Notifications - List
    → Returns all notifications for current user
    → Filter: ?page=1&limit=10&unread_only=true

16. Notifications - Get Unread Count
    → Returns count of unread notifications

17. Notifications - Mark as Read
    → Marks specific notification as read

18. Notifications - Mark All as Read
    → Marks all notifications as read
```

### 7. Test Reports
```
19. Reports - Inventory Valuation
    → Returns inventory value by branch
    → Filter: ?branch_id=1

20. Reports - Inventory Valuation (All Branches)
    → Returns valuation for all branches

21. Reports - Low Stock
    → Returns products below minimum stock threshold
    → Filter: ?branch_id=1

22. Reports - Low Stock (All Branches)
    → Returns all low stock items

23. Reports - Expiring Products
    → Returns products expiring within X days (default 7)
    → Filter: ?days=14&branch_id=1

24. Reports - Stock Movements
    → Returns stock movement history
    → Filter: ?branch_id=1&product_id=1&type=out&start_date=2026-01-01&end_date=2026-02-28
    → Pagination: ?page=1&limit=20
```

## Response Formats

### Success Response
```json
{
  "data": [...],
  "total": 100,
  "page": 1,
  "limit": 10
}
```

### Error Response
```json
{
  "error": "Error message",
  "detail": "Optional technical detail"
}
```

## Notes

- All endpoints require authentication (Bearer token)
- Use `/api/v1` prefix for all requests
- Date format for filters: `YYYY-MM-DD`
- IDs should be valid integers
- Stock transfers: source_branch_id and dest_branch_id must be different
- Stock counts: status "pending" is required for updates/approval

## Cron Job

The expiry check job runs daily at 08:00 AM to:
- Query inventories with expiry dates within configured days (default 7)
- Check for existing unread expiry notifications
- Create new notifications for branch staff
