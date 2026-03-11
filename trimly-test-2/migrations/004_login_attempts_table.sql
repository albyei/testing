-- Migration: Login Attempts Tracking Table
-- Description: Create login_attempts table for tracking authentication attempts and security monitoring
-- Version: 004
-- Date: 2026-03-11

-- ==========================================
-- STEP 1: Create login_attempts Table
-- ==========================================
-- This table tracks all login attempts (both successful and failed)
-- Used for security monitoring, account lockout tracking, and audit purposes

CREATE TABLE IF NOT EXISTS login_attempts (
    id BIGSERIAL PRIMARY KEY,
    email VARCHAR(255) NOT NULL,
    tenant_id BIGINT,
    user_id BIGINT,
    is_platform_user BOOLEAN DEFAULT FALSE,
    success BOOLEAN DEFAULT FALSE,
    ip_address INET,
    user_agent TEXT,
    failure_reason TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    -- Foreign key constraint to tenants
    CONSTRAINT fk_login_attempts_tenant FOREIGN KEY (tenant_id)
        REFERENCES tenants(id)
        ON DELETE SET NULL
        ON UPDATE CASCADE,

    -- Foreign key constraint to users
    CONSTRAINT fk_login_attempts_user FOREIGN KEY (user_id)
        REFERENCES users(id)
        ON DELETE SET NULL
        ON UPDATE CASCADE
);

-- ==========================================
-- STEP 2: Create Indexes for Performance
-- ==========================================
-- Index for email lookups (used by security service)
CREATE INDEX IF NOT EXISTS idx_login_attempts_email ON login_attempts(email);

-- Index for tenant lookups (for admin dashboards)
CREATE INDEX IF NOT EXISTS idx_login_attempts_tenant ON login_attempts(tenant_id);

-- Index for created_at (for time-based queries and cleanup)
CREATE INDEX IF NOT EXISTS idx_login_attempts_created_at ON login_attempts(created_at DESC);

-- Composite index for finding recent failed attempts by email
CREATE INDEX IF NOT EXISTS idx_login_attempts_email_created ON login_attempts(email, created_at DESC);

-- ==========================================
-- STEP 3: Create Function for Automatic Cleanup
-- ==========================================
-- Function to delete login attempts older than 90 days
CREATE OR REPLACE FUNCTION cleanup_old_login_attempts()
RETURNS void AS $$
BEGIN
    DELETE FROM login_attempts
    WHERE created_at < NOW() - INTERVAL '90 days';
END;
$$ LANGUAGE plpgsql;

-- ==========================================
-- STEP 4: Create Function for Failed Attempt Summary
-- ==========================================
-- Function to get recent failed login attempts count for an email
CREATE OR REPLACE FUNCTION get_recent_failed_attempts(
    p_email VARCHAR,
    p_minutes INT DEFAULT 30
) RETURNS BIGINT AS $$
BEGIN
    RETURN (
        SELECT COUNT(*)
        FROM login_attempts
        WHERE email = p_email
          AND success = FALSE
          AND created_at > NOW() - (p_minutes || ' minutes')::INTERVAL
    );
END;
$$ LANGUAGE plpgsql;

-- ==========================================
-- STEP 5: Create Function for Login Attempt Logging
-- ==========================================
-- Function to log a login attempt
CREATE OR REPLACE FUNCTION log_login_attempt(
    p_email VARCHAR,
    p_tenant_id BIGINT,
    p_user_id BIGINT,
    p_is_platform_user BOOLEAN,
    p_success BOOLEAN,
    p_ip_address INET DEFAULT NULL,
    p_user_agent TEXT DEFAULT NULL,
    p_failure_reason TEXT DEFAULT NULL
) RETURNS BIGINT AS $$
DECLARE
    v_attempt_id BIGINT;
BEGIN
    INSERT INTO login_attempts (
        email,
        tenant_id,
        user_id,
        is_platform_user,
        success,
        ip_address,
        user_agent,
        failure_reason
    ) VALUES (
        p_email,
        p_tenant_id,
        p_user_id,
        p_is_platform_user,
        p_success,
        p_ip_address,
        p_user_agent,
        p_failure_reason
    ) RETURNING id INTO v_attempt_id;

    RETURN v_attempt_id;
END;
$$ LANGUAGE plpgsql;

-- ==========================================
-- VERIFICATION QUERIES
-- ==========================================
-- Run these to verify migration:

-- 1. Check login_attempts table exists
-- SELECT COUNT(*) FROM login_attempts;

-- 2. Verify indexes are created
-- SELECT indexname FROM pg_indexes WHERE tablename = 'login_attempts';

-- 3. Test get_recent_failed_attempts function
-- SELECT get_recent_failed_attempts('test@example.com', 30);

-- 4. Test log_login_attempt function
-- SELECT log_login_attempt('test@example.com', 1, 1, FALSE, FALSE, '127.0.0.1', 'Test Agent', NULL);

-- 5. Check recent failed attempts
-- SELECT * FROM login_attempts WHERE email = 'test@example.com' AND success = FALSE ORDER BY created_at DESC LIMIT 10;

-- ==========================================
-- ROLLBACK SCRIPT (Keep for emergency)
-- ==========================================
-- If you need to rollback:

DROP TABLE IF EXISTS login_attempts;
DROP FUNCTION IF EXISTS cleanup_old_login_attempts();
DROP FUNCTION IF EXISTS get_recent_failed_attempts(VARCHAR, INT);
DROP FUNCTION IF EXISTS log_login_attempt(VARCHAR, BIGINT, BIGINT, BOOLEAN, BOOLEAN, INET, TEXT, TEXT);

-- ==========================================
-- END OF MIGRATION
-- ==========================================
