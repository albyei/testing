# Reports & Analytics Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development to implement this plan task-by-task.

**Goal:** Implement all Phase 1+2 tracks including Reports, HR/Payroll, and Core Enhancements with full testing and verification.

**Architecture:**
- 3 independent tracks (A: Reports, B: HR/Payroll, C: Enhancements)
- Service layer with `WithDB(db)` pattern
- Controller layer with `middleware.GetDB(c)` pattern
- Tenant isolation enforced via `claims.TenantID`
- RESTful API patterns

**Tech Stack:** Go 1.21+, Gin, GORM, MySQL

---

## Task N: Compile & Verify Codebase

**Files:**
- Compile: `go build ./...`

**Steps:**
1. Run `go build ./cmd/api` to verify code compiles
2. Fix any compilation errors
3. Verify imports are correct
4. Ensure all new DTOs are used

**Expected:** Successful build with no errors

---

## Task N: Setup Database & Test Connection

**Files:**
- `pkg/database/database.go`
- `models.go` - check new ScheduledJob/JobExecutionLog models

**Steps:**
1. Start database connection
2. Verify new models are recognized
3. Check if migrations exist for ScheduledJob, JobExecutionLog
4. Test basic connection

**Expected:** Database connects, models load correctly

---

## Task N: Test ReportService Methods

**Files:**
- `internal/services/report_service.go` - 7 new methods
- `internal/dto/report_dto.go` - 7 new DTOs
- `internal/controllers/report_controller.go` - 7 new endpoints

**Test File to Create:** `internal/services/report_service_test.go`

**Steps:**
1. Create `internal/services/report_service_test.go`
2. Add `TestGetSalesReport` - validates date parsing, calculates correctly
3. Add `TestGetRevenueByBranch` - groups by branch correctly
4. Add `TestGetRevenueByService` - groups by service
5. Add `TestGetRevenueByBarber` - groups by barber
6. Add `TestGetTopCustomers` - returns top N customers
7. Add `TestGetNoShowReport` - calculates no-show rate
8. Add `TestGetConversionRateReport` - calculates all rates
9. Run `go test -v ./internal/services/...`

**Expected:** All tests pass, code compiles

---

## Task N: Test CommissionService

**Files:**
- `internal/services/commission_service.go` - NEW FILE
- `internal/dto/commission_dto.go` - NEW FILE
- `internal/controllers/payroll_controller.go` - 18+ endpoints

**Test File to Create:** `internal/services/commission_service_test.go`

**Steps:**
1. Create `internal/services/commission_service_test.go`
2. Add `TestCreateCommissionScheme` - creates scheme with percentage type
3. Add `TestCreateCommissionSchemeFixed` - creates scheme with fixed type
4. Add `TestCalculateCommission` - calculates based on transactions
5. Add `TestCreateEmployeeCommission` - creates commission record
6. Add `TestApproveCommission` - approves commission
7. Add `TestListCommissions` - filters by status/staff/date
8. Add `TestDeleteCommissionScheme` - checks if in use
9. Add controller tests for commission endpoints
10. Run `go test -v ./...`

**Expected:** Commission calculations work correctly, CRUD operations pass

---

## Task N: Test PayrollService

**Files:**
- `internal/services/payroll_service.go` - NEW FILE
- `internal/dto/payroll_dto.go` - NEW FILE
- `internal/controllers/payroll_controller.go` - NEW FILE

**Test File to Create:** `internal/services/payroll_service_test.go`

**Steps:**
1. Create `internal/services/payroll_service_test.go`
2. Add `TestCalculatePayroll` - calculates all components
3. Payroll includes: base salary, overtime, commission, bonus, deductions, loans, reimbursements
4. Add `TestCreatePayroll` - creates payroll record
5. Add `TestApprovePayroll` - approves payroll
6. Add `TestPayPayroll` - marks as paid
7. Add `TestListPayrolls` - filters by status/staff
8. Add loan management tests
9. Add reimbursement management tests
10. Run `go test -v ./...`

**Expected:** Payroll calculations accurate, all CRUD operations work

---

## Task N: Test SchedulerService

**Files:**
- `internal/services/scheduler_service.go` - NEW FILE
- `internal/dto/scheduler_dto.go` - NEW FILE
- `internal/models/models.go` - Extended with ScheduledJob, JobExecutionLog

**Test File to Create:** `internal/services/scheduler_service_test.go`

**Steps:**
1. Create `internal/services/scheduler_service_test.go`
2. Add `TestCreateScheduledJob` - creates job with cron expr
3. Add `TestUpdateScheduledJob` - updates job settings
4. Add `TestTriggerJob` - manually triggers job execution
5. Add `TestListScheduledJobs` - lists all jobs
6. Add `TestListJobLogs` - shows execution history
7. Add `TestExecuteCheckExpiryProducts` - checks expiring products
8. Add `TestExecuteGenerateDailyReport` - generates daily report
9. Add `TestExecuteProcessCommission` - processes monthly commissions
10. Add `TestExecuteSendReminders` - sends booking reminders
11. Run `go test -v ./...`

**Expected:** Jobs execute correctly, notifications sent

---

## Task N: Test PaymentGateway Signature Verification

**Files:**
- `internal/services/payment_gateway_service.go` - Added signature verification

**Test File to Create:** `internal/services/payment_gateway_service_test.go`

**Steps:**
1. Create `internal/services/payment_gateway_service_test.go`
2. Add `TestVerifyWebhookSignature` - SHA512 calculation
3. Add test with valid signature (should pass)
4. Add test with invalid signature (should fail)
5. Add test with Midtrans test vector values
6. Add `TestHandlePaymentNotificationWithVerification` - validates before processing
7. Run `go test -v ./...`

**Expected:** Signature verification works correctly, invalid webhooks rejected

---

## Task N: Test Transaction Void & Refund

**Files:**
- `internal/services/transaction_service.go` - Added VoidTransaction, RefundTransaction
- `internal/dto/transaction_dto.go` - Added RefundRequest, VoidRequest

**Test File to Create:** `internal/services/transaction_service_test.go`

**Steps:**
1. Create `internal/services/transaction_service_test.go`
2. Add `TestVoidTransaction` - voids transaction, restores inventory
3. Add `TestRefundTransaction` - processes refund, restores inventory for full refund
4. Add test for partial refund (inventory unchanged)
5. Add `TestGetCustomerBalance` - helper method for loyalty points deduction
6. Add controller tests for void/refund endpoints
7. Run `go test -v ./...`

**Expected:** Void/refund operations work, inventory correctly restored

---

## Task N: Test Loyalty Tier Benefits

**Files:**
- `internal/services/loyalty_service.go` - Added tier benefits logic

**Test File to Create:** `internal/services/loyalty_service_test.go`

**Steps:**
1. Create `internal/services/loyalty_service_test.go`
2. Add `TestGetTierBenefits` - returns all tier benefits
3. Add `TestGetTierDiscount` - calculates discount correctly
4. Add `TestApplyTierDiscount` - applies discount to price
5. Add `TestGetCustomerBalance` - helper for verification
6. Add `TestProcessBirthdayReward` - gives birthday reward points
7. Add `TestCheckCanBookWithoutDeposit` - Platinum tier returns true
8. Add controller tests for tier benefit endpoints
9. Run `go test -v ./...`

**Expected:** Tier benefits applied correctly (Gold 5%, Platinum 10%)

---

## Task N: Test Booking Reschedule

**Files:**
- `internal/services/booking_service.go` - Added RescheduleBooking
- `internal/dto/booking_dto.go` - Added RescheduleBookingRequest

**Test File to Create:** `internal/services/booking_service_test.go`

**Steps:**
1. Create `internal/services/booking_service_test.go`
2. Add `TestRescheduleBooking` - reschedules booking, detects conflicts
3. Add test for barber change
4. Add `TestGetAvailableTimeSlotsForDate` - returns available slots
5. Add test for conflict detection
6. Add controller tests for reschedule endpoint
7. Add test for invalid datetime (past time)
8. Add test for same time (should fail)
9. Run `go test -v ./...`

**Expected:** Reschedule works, conflicts detected correctly

---

## Task N: Verify Route Registration

**Files:**
- `internal/routes/routes.go` - Added all new routes
- `internal/controllers/report_controller.go` - 7 new methods
- `internal/controllers/payroll_controller.go` - 18+ methods
- `internal/controllers/transaction_controller.go` - void/refund
- `internal/controllers/loyalty_controller.go` - tier benefits
- `internal/controllers/booking_controller.go` - reschedule

**Steps:**
1. Verify all report endpoints are registered
2. Verify all commission/payroll endpoints are registered
3. Verify scheduler job endpoints are stubbed
4. Verify transaction void/refund endpoints
5. Verify loyalty tier endpoints
6. Verify booking reschedule endpoints
7. Check for duplicate routes or conflicts
8. Run server and test each endpoint

**Expected:** All endpoints accessible, no 404s

---

## Task N: Integration Tests

**Files:**
- All new service files to test integration

**Test File to Create:** `internal/services/integration_test.go`

**Steps:**
1. Create integration test file
2. Add test for ReportService + CommissionService integration
3. Add test for PayrollService integration
4. Add test for SchedulerService integration
5. Add end-to-end booking reschedule flow test
6. Add end-to-end payment flow with signature verification test
7. Run `go test -v ./...`

**Expected:** Services work together correctly, data flow intact

---

## Task N: Fix Any Compilation/Import Issues

**Files:**
- All modified service/controller files

**Steps:**
1. Run `go mod tidy` to clean imports
2. Run `go build ./...` to check for errors
3. Fix any missing imports
4. Ensure all DTOs are imported
5. Re-run build to verify

**Expected:** Clean compilation, no errors

---

## Task N: Documentation Updates

**Files:**
- Update API docs with new endpoints
- Add examples for new report endpoints
- Add commission/payroll management docs

**Steps:**
1. Document 7 new report endpoints
2. Document 18+ payroll endpoints
3. Add request/response examples
4. Document tier benefit rules
5. Document scheduler job types

**Expected:** Complete API documentation

---

## Task N: Final Verification

**Steps:**
1. Run full test suite: `go test -v ./...`
2. Fix any failing tests
3. Manual testing of critical endpoints
4. Load data fixtures if needed
5. Verify tenant isolation works

**Expected:** All tests pass, ready for deployment

---

## Execution Order

Execute tasks sequentially:
1. Compile & Verify
2. Setup Database
3. Test ReportService
4. Test CommissionService
5. Test PayrollService
6. Test SchedulerService
7. Test Payment Signature Verification
8. Test Transaction Void/Refund
9. Test Loyalty Tier Benefits
10. Test Booking Reschedule
11. Verify Routes
12. Integration Tests
13. Fix Issues
14. Documentation
15. Final Verification

---

## Success Criteria

- All tests pass
- Code compiles without errors
- All new endpoints accessible
- Tenant isolation enforced
- Inventory restoration works for voids/refunds
- Signature verification rejects invalid webhooks
- Tier discounts applied correctly
- Booking reschedule detects conflicts
