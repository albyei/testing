-- Migration: Performance Indexes for Feature Gating & Security
-- Description: Create optimized indexes for counting branches/staff per tenant and analytics queries
-- Version: 005
-- Date: 2026-03-11

-- ==========================================
-- STEP 1: Branch Count Optimization
-- ==========================================
-- Fast query for counting active branches per tenant
-- Used by FeatureGatingService.CanCreateBranch() and UsageTrackingService.SyncUsageFromDB()

CREATE INDEX IF NOT EXISTS idx_branches_tenant_status ON branches(tenant_id, status)
WHERE status = 'active';

-- ==========================================
-- STEP 2: Staff Count Optimization
-- ==========================================
-- Fast query for counting active staff (barbers/staff) per tenant
-- Used by FeatureGatingService.CanCreateStaff() and UsageTrackingService.SyncUsageFromDB()
-- Note: This creates a covering index for the JOIN with roles table

-- First, create index on users for tenant filtering
CREATE INDEX IF NOT EXISTS idx_users_tenant_status ON users(tenant_id, status)
WHERE status = 'active';

-- Create index on users for role filtering
CREATE INDEX IF NOT EXISTS idx_users_role_id ON users(role_id);

-- Note: The JOIN with roles table is handled by the role_id index
-- The role_name filtering is done via the roles table

-- ==========================================
-- STEP 3: Transaction Reports Optimization
-- ==========================================
-- Fast query for sales/revenue reports grouped by branch
-- Used by ReportService.GetRevenueByBranch()

CREATE INDEX IF NOT EXISTS idx_transactions_tenant_branch_date
ON transactions(tenant_id, branch_id, created_at DESC);

-- ==========================================
-- STEP 4: Booking Reports Optimization
-- ==========================================
-- Fast query for booking reports (no-show, conversion rate)
-- Used by ReportService.GetNoShowReport() and ReportService.GetConversionRateReport()

CREATE INDEX IF NOT EXISTS idx_bookings_tenant_status_date
ON bookings(tenant_id, status, created_at DESC);

-- Fast query for booking availability checks
CREATE INDEX IF NOT EXISTS idx_bookings_branch_datetime_status
ON bookings(branch_id, date_time, status)
WHERE status IN ('confirmed', 'pending');

-- ==========================================
-- STEP 5: Tenant Subscription Optimization
-- ==========================================
-- Fast query for finding active subscriptions
-- Used by auth flow and subscription validation

CREATE INDEX IF NOT EXISTS idx_tenant_subscriptions_tenant_status
ON tenant_subscriptions(tenant_id, status, end_date DESC)
WHERE status = 'active';

-- ==========================================
-- STEP 6: Queue Management Optimization
-- ==========================================
-- Fast query for getting queue by branch
-- Used by QueueService.GetQueue()

CREATE INDEX IF NOT EXISTS idx_queues_branch_position
ON queues(branch_id, position)
WHERE status = 'waiting';

-- Fast query for finding user's queue position
CREATE INDEX IF NOT EXISTS idx_queues_user_id
ON queues(user_id, branch_id);

-- ==========================================
-- STEP 7: Loyalty Transaction Optimization
-- ==========================================
-- Fast query for loyalty history by customer
-- Used by LoyaltyService.GetHistory()

CREATE INDEX IF NOT EXISTS idx_loyalty_transactions_customer_created
ON loyalty_transactions(customer_id, created_at DESC);

-- ==========================================
-- STEP 8: Commission Calculation Optimization
-- ==========================================
-- Fast query for commission by staff and date range
-- Used by PayrollService.CalculateCommission()

CREATE INDEX IF NOT EXISTS idx_commissions_staff_created
ON commissions(staff_id, created_at DESC)
WHERE status = 'pending';

-- ==========================================
-- STEP 9: Payment Tracking Optimization
-- ==========================================
-- Fast query for payment status checks
-- Used by PaymentGatewayService.CheckPaymentStatus()

CREATE INDEX IF NOT EXISTS idx_payment_gateways_reference
ON payment_gateways(reference_id, status);

-- ==========================================
-- STEP 10: Notification Optimization
-- ==========================================
-- Fast query for user notifications
-- Used by NotificationService.List()

CREATE INDEX IF NOT EXISTS idx_notifications_user_read
ON notifications(user_id, is_read, created_at DESC);

-- ==========================================
-- VERIFICATION QUERIES
-- ==========================================
-- Run these to verify migration:

-- 1. Check all new indexes exist
-- SELECT indexname, tablename
-- FROM pg_indexes
-- WHERE indexname LIKE 'idx_%'
--   AND tablename IN ('branches', 'users', 'transactions', 'bookings',
--                    'tenant_subscriptions', 'queues', 'loyalty_transactions',
--                    'commissions', 'payment_gateways', 'notifications')
-- ORDER BY tablename, indexname;

-- 2. Test branch count query (EXPLAIN ANALYZE)
-- EXPLAIN ANALYZE SELECT COUNT(*)
-- FROM branches
-- WHERE tenant_id = 1 AND status = 'active';

-- 3. Test staff count query (EXPLAIN ANALYZE)
-- EXPLAIN ANALYZE SELECT COUNT(*)
-- FROM users u
-- JOIN roles r ON u.role_id = r.id
-- WHERE u.tenant_id = 1 AND u.status = 'active'
--   AND r.name IN ('barber', 'staff');

-- 4. Test transaction report query (EXPLAIN ANALYZE)
-- EXPLAIN ANALYZE SELECT branch_id, COUNT(*), SUM(amount)
-- FROM transactions
-- WHERE tenant_id = 1 AND created_at >= '2026-01-01'
-- GROUP BY branch_id;

-- 5. Test booking report query (EXPLAIN ANALYZE)
-- EXPLAIN ANALYZE SELECT status, COUNT(*)
-- FROM bookings
-- WHERE tenant_id = 1 AND created_at >= '2026-01-01'
-- GROUP BY status;

-- ==========================================
-- ROLLBACK SCRIPT (Keep for emergency)
-- ==========================================
-- If you need to rollback:

DROP INDEX IF EXISTS idx_branches_tenant_status;
DROP INDEX IF EXISTS idx_users_tenant_status;
DROP INDEX IF EXISTS idx_users_role_id;
DROP INDEX IF EXISTS idx_transactions_tenant_branch_date;
DROP INDEX IF EXISTS idx_bookings_tenant_status_date;
DROP INDEX IF EXISTS idx_bookings_branch_datetime_status;
DROP INDEX IF EXISTS idx_tenant_subscriptions_tenant_status;
DROP INDEX IF EXISTS idx_queues_branch_position;
DROP INDEX IF EXISTS idx_queues_user_id;
DROP INDEX IF EXISTS idx_loyalty_transactions_customer_created;
DROP INDEX IF EXISTS idx_commissions_staff_created;
DROP INDEX IF EXISTS idx_payment_gateways_reference;
DROP INDEX IF EXISTS idx_notifications_user_read;

-- ==========================================
-- END OF MIGRATION
-- ==========================================
