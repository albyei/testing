# Desain Implementasi: Feature Gating & Security Module
**Tanggal**: 2026-03-09
**Versi**: 1.0
**Approach**: Modular Service

---

## Ringkasan Eksekutif

Dokumen ini mendefinisikan desain lengkap untuk implementasi Feature Gating, Subscription Usage Tracking, Rate Limiting, dan Account Lockout untuk sistem Trimly. Implementasi ini menggunakan pendekatan Modular Service dengan 3 service terdedikasi yang terpisah dan middleware untuk enforcement.

**Skor Kesiapan Backend Saat Ini**: 75%
**Target Setelah Implementasi**: 95% (production ready)

---

## Arsitektur Overview

```
┌─────────────────────────────────────────────────────────────┐
│                      Trimly Backend                         │
│                                                             │
│  ┌─────────────────────────────────────────────────────────┐ │
│  │                    Middleware Layer                    │ │
│  │  ┌──────────────┐  ┌──────────────┐  ┌─────────────┐ │ │
│  │  │ Feature      │  │ Rate         │  │ Auth         │ │ │
│  │  │ Gating       │  │ Limiting     │  │ Lockout      │ │ │
│  │  │ Middleware   │  │ Middleware   │  │ Middleware   │ │ │
│  │  └──────────────┘  └──────────────┘  └─────────────┘ │ │
│  └─────────────────────────────────────────────────────────┘ │
│                          ▼                                  │
│  ┌─────────────────────────────────────────────────────────┐ │
│  │                 Services Layer                          │ │
│  │  ┌──────────────┐  ┌──────────────┐  ┌─────────────┐ │ │
│  │  │ Feature      │  │ Usage        │  │ Security    │ │ │
│  │  │ Gating       │  │ Tracking     │  │ Service     │ │ │
│  │  │ Service      │  │ Service      │  │             │ │ │
│  │  └──────────────┘  └──────────────┘  └─────────────┘ │ │
│  └─────────────────────────────────────────────────────────┘ │
│                          ▼                                  │
│  ┌─────────────────────────────────────────────────────────┐ │
│  │                Storage Layer                            │ │
│  │  ┌──────────────┐         ┌──────────────┐            │ │
│  │  │   Redis      │         │ PostgreSQL    │            │ │
│  │  │ (Rate, Cache)│         │ (Master Data)│            │ │
│  │  └──────────────┘         └──────────────┘            │ │
│  └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
```

### Komponen Baru yang Akan Dibuat

| File | Deskripsi |
|------|-----------|
| `internal/services/feature_gating_service.go` | Logic validasi akses fitur berdasarkan subscription plan |
| `internal/services/usage_tracking_service.go` | Logic tracking dan enforcement usage (branches, staff) |
| `internal/services/security_service.go` | Logic rate limiting, account lockout, login tracking |
| `internal/middleware/feature_gating_middleware.go` | Middleware untuk validasi fitur sebelum endpoint diakses |
| `internal/middleware/rate_limiting_middleware.go` | Middleware untuk rate limiting berdasarkan token/IP |
| `internal/middleware/account_lockout_middleware.go` | Middleware untuk cek status lockout akun |
| `internal/repositories/redis_repository.go` | Repository untuk operasi Redis terkait security |

---

## Modul 1: Feature Gating

### Tanggung Jawab
- Validasi akses fitur berdasarkan subscription plan tenant
- Cek batas jumlah branches dan staff
- Cek akses fitur premium

### Interface & Structs

```go
type FeatureGatingService interface {
    // Cek apakah tenant punya akses ke fitur tertentu
    HasFeatureAccess(tenantID uint, feature Feature) (bool, error)

    // Cek apakah tenant sudah mencapai batas branches
    CanCreateBranch(tenantID uint) (bool, error)

    // Cek apakah tenant sudah mencapai batas staff
    CanCreateStaff(tenantID uint) (bool, error)

    // Mendapatkan batas dari subscription plan tenant
    GetTenantLimits(tenantID uint) (*TenantLimits, error)

    // Refresh cache batas tenant (call saat subscription berubah)
    RefreshTenantLimits(tenantID uint) error
}

type Feature string

const (
    FeatureAdvancedReports Feature = "advanced_reports"
    FeatureInventoryTransfer Feature = "inventory_transfer"
    FeatureMultiCurrency Feature = "multi_currency"
    FeatureLoyaltyProgram Feature = "loyalty_program"
)

type TenantLimits struct {
    MaxBranches    int
    MaxStaff       int
    Features       []Feature
    PlanID         uint
    ExpiresAt      time.Time
}
```

### Caching Strategy
- Batas tenant disimpan di Redis dengan TTL 5 menit
- Key format: `tenant_limits:{tenant_id}`
- Auto-refresh saat subscription berubah (via event/hook)

---

## Modul 2: Usage Tracking

### Tanggung Jawab
- Tracking jumlah branches dan staff yang dimiliki tenant
- Real-time enforcement saat CRUD operation

### Interface & Structs

```go
type UsageTrackingService interface {
    // Track penambahan branch (dipanggil saat CreateBranch)
    TrackBranchCreated(tenantID uint) error

    // Track penghapusan branch (dipanggil saat DeleteBranch)
    TrackBranchDeleted(tenantID uint) error

    // Track penambahan staff (dipanggil saat CreateUser dengan role barber/staff)
    TrackStaffCreated(tenantID uint) error

    // Track penghapusan staff atau status inactive
    TrackStaffDeleted(tenantID uint) error

    // Mendapatkan usage saat ini
    GetCurrentUsage(tenantID uint) (*TenantUsage, error)

    // Re-sync usage dari database (untuk recovery/consistency)
    SyncUsageFromDB(tenantID uint) error
}

type TenantUsage struct {
    BranchCount    int
    StaffCount     int
    LastUpdated    time.Time
}
```

### Storage Strategy
- Usage disimpan di Redis untuk akses cepat
- Key format: `tenant_usage:{tenant_id}`
- Hash field: `branch_count`, `staff_count`, `last_updated`
- Sync dengan database secara periodik atau saat ada perubahan signifikan

### Integration Points
- `BranchService.CreateBranch()` → `TrackBranchCreated()`
- `BranchService.DeleteBranch()` → `TrackBranchDeleted()`
- `UserService.CreateUser()` → cek role, `TrackStaffCreated()` jika barber/staff
- `UserService.DeleteUser()` / `UpdateUserStatus()` → `TrackStaffDeleted()`

---

## Modul 3: Security (Rate Limiting + Account Lockout)

### Tanggung Jawab
- Rate limiting per token/IP untuk mencegah abuse
- Account lockout setelah percobaan login gagal berulang
- Login tracking untuk audit dan security

### Interface & Structs

```go
type SecurityService interface {
    // Rate Limiting
    CheckRateLimit(identifier string, limit int, window time.Duration) (bool, *RateLimitInfo, error)
    RecordRequest(identifier string) error

    // Account Lockout
    RecordFailedLogin(email string) (bool, *LockoutInfo, error)
    RecordSuccessfulLogin(email string) error
    IsAccountLocked(email string) (bool, *LockoutInfo, error)
    ResetFailedLoginAttempts(email string) error

    // Get Info
    GetRateLimitInfo(identifier string) (*RateLimitInfo, error)
    GetLockoutInfo(email string) (*LockoutInfo, error)
}

type RateLimitInfo struct {
    Identifier  string
    Limit       int
    Remaining   int
    ResetAt     time.Time
}

type LockoutInfo struct {
    Email           string
    FailedAttempts  int
    IsLocked        bool
    LockedUntil     time.Time
    MaxAttempts     int
    LockoutDuration time.Duration
}

type SecurityConfig struct {
    // Rate Limiting
    RateLimitPerMinute    int           // default: 100
    RateLimitPerHour      int           // default: 1000

    // Account Lockout
    MaxFailedAttempts     int           // default: 5
    LockoutDuration       time.Duration // default: 15 minutes
}
```

### Redis Storage
- Rate Limiting: `rate_limit:{identifier}` (sorted set dengan timestamp)
- Failed Login: `failed_login:{email}` (counter + expiry)
- Lockout: `account_lockout:{email}` (hash dengan info)

---

## Perubahan Database Schema

### Tabel Baru

**`login_attempts`** - Track failed login attempts untuk audit

```sql
CREATE TABLE login_attempts (
    id SERIAL PRIMARY KEY,
    email VARCHAR(255) NOT NULL,
    tenant_id INTEGER,
    success BOOLEAN DEFAULT FALSE,
    ip_address INET,
    user_agent TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_email (email),
    INDEX idx_created_at (created_at)
);
```

### Indeks Tambahan

```sql
-- Query cepat untuk counting branches per tenant
CREATE INDEX idx_branches_tenant_status ON branches(tenant_id, status);

-- Query cepat untuk counting staff per tenant
CREATE INDEX idx_users_tenant_role_status ON users(tenant_id, role_id, status);

-- Query cepat untuk reports analytics
CREATE INDEX idx_transactions_tenant_branch_date ON transactions(tenant_id, branch_id, created_at);
```

---

## Perubahan API

### Controllers yang Perlu Modifikasi

| Controller | Perubahan | Deskripsi |
|------------|-----------|-----------|
| `BranchController` | ✅ Modifikasi | Add `FeatureGatingService` dependency, cek `CanCreateBranch()` sebelum `CreateBranch()` |
| `UserController` | ✅ Modifikasi | Add `SecurityService` untuk lockout check di login, `FeatureGatingService` untuk staff creation |
| `AuthController` | ✅ Modifikasi | Integrate `SecurityService` untuk failed login tracking dan lockout check |
| `TransactionController` | ✅ Modifikasi | Add `FeatureGatingService.HasFeatureAccess(FeatureAdvancedReports)` untuk fitur premium |

### New Endpoints

```go
// Get tenant usage (untuk admin/owner)
GET /api/v1/tenants/:id/usage

// Refresh tenant limits cache (untuk subscription changes)
POST /api/v1/tenants/:id/limits/refresh

// Get security info (untuk admin)
GET /api/v1/admin/security/rate-limits
GET /api/v1/admin/security/locked-accounts
```

### Error Response Format

```json
// Feature Gating Error
{
    "error": "feature_not_available",
    "message": "Your subscription plan does not include this feature",
    "details": {
        "feature": "advanced_reports",
        "required_plan": "premium",
        "current_plan": "basic"
    }
}

// Limit Reached Error
{
    "error": "limit_reached",
    "message": "You have reached the maximum number of branches for your plan",
    "details": {
        "current": 10,
        "limit": 10,
        "upgrade_link": "/plans/upgrade"
    }
}

// Account Locked Error
{
    "error": "account_locked",
    "message": "Account temporarily locked due to multiple failed login attempts",
    "details": {
        "locked_until": "2026-03-09T15:30:00Z",
        "minutes_remaining": 12
    }
}

// Rate Limit Error
{
    "error": "rate_limit_exceeded",
    "message": "Too many requests. Please try again later",
    "details": {
        "reset_at": "2026-03-09T14:35:00Z",
        "seconds_remaining": 45
    }
}
```

---

## Error Handling

### Custom Error Types

```go
// Feature Gating Errors
var (
    ErrFeatureNotAvailable = errors.New("feature_not_available")
    ErrLimitReached       = errors.New("limit_reached")
)

// Security Errors
var (
    ErrRateLimitExceeded  = errors.New("rate_limit_exceeded")
    ErrAccountLocked      = errors.New("account_locked")
)

// Usage Tracking Errors
var (
    ErrSyncFailed         = errors.New("usage_sync_failed")
    ErrCacheUnavailable   = errors.New("cache_unavailable")
)
```

### Fallback Strategy

| Error Type | Fallback |
|------------|----------|
| `ErrCacheUnavailable` | Query database directly (slower but functional) |
| `ErrSyncFailed` | Background job for async retry |

### Monitoring & Alerting

| Metric | Alert Condition | Severity |
|--------|-----------------|----------|
| `rate_limit_exceeded_total` | > 100 per minute | Medium |
| `feature_access_denied_total` | > 50 per minute | Low (marketing opportunity) |
| `account_locked_total` | > 10 per minute | High (possible attack) |
| `cache_error_total` | > 5 per minute | Medium |
| `usage_sync_error_total` | > 1 per minute | Medium |

---

## Timeline Implementasi

### Minggu 1: Feature Gating + Usage Tracking

| Hari | Task | Deliverable |
|------|------|-------------|
| Day 1 | Setup Redis connection & repository | `redis_repository.go` |
| Day 2 | Implement `FeatureGatingService` core logic | `feature_gating_service.go` |
| Day 3 | Create `FeatureGatingMiddleware` | `feature_gating_middleware.go` |
| Day 4 | Implement `UsageTrackingService` & integrate | `usage_tracking_service.go` |
| Day 5 | Unit tests & integration tests | Test coverage ≥ 85% |

### Minggu 2: Security - Rate Limiting

| Hari | Task | Deliverable |
|------|------|-------------|
| Day 1 | Implement `SecurityService` rate limiting | Rate limit methods |
| Day 2 | Create `RateLimitingMiddleware` | `rate_limiting_middleware.go` |
| Day 3 | Apply to all routes, test various limits | Router configuration |
| Day 4 | Load testing & performance optimization | Load test results |
| Day 5 | Documentation & cleanup | Code comments, docs |

### Minggu 3: Security - Account Lockout

| Hari | Task | Deliverable |
|------|------|-------------|
| Day 1 | Implement failed login tracking & lockout logic | Lockout methods |
| Day 2 | Create `AccountLockoutMiddleware` | `account_lockout_middleware.go` |
| Day 3 | Integrate with AuthController | Modified auth flow |
| Day 4 | Unit & integration tests | Test coverage ≥ 90% |
| Day 5 | Admin endpoints for security monitoring | New admin endpoints |

### Minggu 4: Database, Testing & Polish

| Hari | Task | Deliverable |
|------|------|-------------|
| Day 1 | Create `login_attempts` table & indexes | Migration file |
| Day 2 | Add composite indexes for performance | Index migrations |
| Day 3 | End-to-end testing suite | E2E tests |
| Day 4 | Monitoring & alerting setup | Metrics configuration |
| Day 5 | Documentation, final review & deployment prep | API docs, deployment guide |

---

## Testing Strategy

### Unit Tests Coverage Target

| Service | Target |
|---------|--------|
| `FeatureGatingService` | 90% |
| `UsageTrackingService` | 85% |
| `SecurityService` | 90% |

### Integration Test Scenarios

| Scenario | Validation |
|----------|------------|
| Branch Creation Over Limit | HTTP 403 with error details |
| Staff Creation Over Limit | HTTP 403 with error details |
| Premium Feature Access Denied | HTTP 403 with upgrade message |
| Rate Limit Exceeded | HTTP 429 with reset time |
| Account Lockout Triggered | HTTP 423 with lockout info |
| Cache Failure | Request succeeds using DB fallback |

### Load Test Targets

| Metric | Target |
|--------|--------|
| Rate Limiting Performance | < 5ms latency (1000 req/sec) |
| Feature Check Performance | < 2ms latency (cached) |
| Usage Update Performance | < 3ms latency |
| Redis Connection Pool | Handle 100+ concurrent connections |

---

## Summary

| Komponen | Status Sebelum | Status Target | Usaha |
|----------|----------------|---------------|-------|
| Feature Gating | 0% | 100% | High |
| Usage Tracking | 40% | 100% | High |
| Rate Limiting | 0% | 100% | Medium |
| Account Lockout | 0% | 100% | Medium |
| Database Indexes | 70% | 100% | Low |
| Testing | 20% | 90% | Medium |

**Total Timeline**: 4 Minggu
**Risk Level**: Medium (Redis dependency)

---

**Dokumen ini disetujui untuk implementasi.**
