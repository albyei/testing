# Feature Gating & Security API

This document describes the API endpoints related to feature gating, rate limiting, and security features.

## Table of Contents

- [Rate Limiting](#rate-limiting)
- [Account Lockout](#account-lockout)
- [Feature Gating](#feature-gating)
- [Admin Endpoints](#admin-endpoints)

---

## Rate Limiting

All authenticated endpoints are rate-limited based on the user's access token. Public endpoints use IP-based rate limiting.

### Rate Limit Configuration

| Configuration | Default | Description |
|--------------|---------|-------------|
| Per Minute | 100 requests | Max requests per minute per token/IP |
| Per Hour | 1000 requests | Max requests per hour per token/IP |

### Response Headers

Rate limit information is returned in the following response headers:

| Header | Description |
|--------|-------------|
| `X-RateLimit-Limit` | The limit for the current window |
| `X-RateLimit-Remaining` | Remaining requests in the current window |
| `X-RateLimit-Reset` | When the current window resets (RFC3339) |

### Rate Limit Exceeded Response

**Status Code:** `429 Too Many Requests`

```json
{
  "error": "rate_limit_exceeded",
  "message": "Too many requests. Please try again later",
  "details": {
    "reset_at": "2026-03-11T14:35:00Z",
    "seconds_remaining": 45
  }
}
```

---

## Account Lockout

After 5 failed login attempts, accounts are automatically locked for 15 minutes.

### Account Locked Response

**Status Code:** `423 Locked`

```json
{
  "error": "account_locked",
  "message": "Account temporarily locked due to multiple failed login attempts",
  "details": {
    "locked_until": "2026-03-11T15:30:00Z",
    "minutes_remaining": 12
  }
}
```

### Login Responses

| Scenario | Status Code | Response |
|----------|--------------|----------|
| Successful login | `200 OK` | Returns access and refresh tokens |
| Invalid credentials | `401 Unauthorized` | Returns error message |
| Account locked | `423 Locked` | Returns lockout details |
| User inactive | `403 Forbidden` | Returns inactive status |
| Subscription expired | `403 Forbidden` | Returns expiration message |

---

## Feature Gating

Feature gating protects revenue by limiting resources based on subscription plan.

### Branch Creation Limit

When reaching the branch limit for your subscription plan:

**Status Code:** `403 Forbidden`

```json
{
  "error": "limit_reached",
  "message": "You have reached the maximum number of branches for your plan",
  "details": {
    "current": 10,
    "limit": 10,
    "upgrade_link": "/plans/upgrade"
  }
}
```

### Staff Creation Limit

When reaching the staff limit for your subscription plan:

**Status Code:** `403 Forbidden`

```json
{
  "error": "limit_reached",
  "message": "You have reached the maximum number of staff for your plan",
  "details": {
    "current": 20,
    "limit": 20,
    "upgrade_link": "/plans/upgrade"
  }
}
```

### Premium Feature Access

When accessing a feature not included in your plan:

**Status Code:** `403 Forbidden`

```json
{
  "error": "feature_not_available",
  "message": "Your subscription plan does not include this feature",
  "details": {
    "feature": "advanced_reports",
    "required_plan": "premium",
    "current_plan": "basic"
  }
}
```

### Supported Features

| Feature Key | Description |
|--------------|-------------|
| `advanced_reports` | Advanced analytics and reporting |
| `inventory_transfer` | Inventory transfer between branches |
| `multi_currency` | Multi-currency support |
| `loyalty_program` | Customer loyalty program |
| `queue_management` | Queue management system |

---

## Admin Endpoints

Admin endpoints require proper permissions (`view_settings`, `manage_settings`, `view_reports`).

### Usage Management

#### Get Tenant Usage

Retrieve usage information for a specific tenant.

**Endpoint:** `GET /api/v1/admin/tenants/:id/usage`

**Permission:** `view_reports`

**Parameters:**
- `id` (path) - Tenant ID

**Response:** `200 OK`

```json
{
  "data": {
    "tenant_id": 1,
    "usage": {
      "branch_count": 5,
      "staff_count": 15,
      "last_updated": "2026-03-11 14:30:00"
    },
    "limits": {
      "max_branches": 10,
      "max_staff": 20,
      "features": ["queue_management", "loyalty_program"],
      "plan_id": 2,
      "expires_at": "2026-04-11 00:00:00"
    },
    "utilization": {
      "branches_percent": 50.0,
      "staff_percent": 75.0,
      "branches_over_limit": false,
      "staff_over_limit": false
    },
    "over_limit": false
  }
}
```

#### Refresh Tenant Limits

Force refresh of cached tenant limits.

**Endpoint:** `POST /api/v1/admin/tenants/:id/limits/refresh`

**Permission:** `manage_settings`

**Parameters:**
- `id` (path) - Tenant ID

**Response:** `200 OK`

```json
{
  "message": "limits_refreshed",
  "data": {
    "tenant_id": 1
  }
}
```

#### Sync Tenant Usage

Force sync of usage data from database to Redis cache.

**Endpoint:** `POST /api/v1/admin/tenants/:id/usage/sync`

**Permission:** `manage_settings`

**Parameters:**
- `id` (path) - Tenant ID

**Response:** `200 OK`

```json
{
  "message": "usage_synced",
  "data": {
    "tenant_id": 1,
    "usage": {
      "branch_count": 5,
      "staff_count": 15,
      "last_updated": "2026-03-11 14:30:00"
    }
  }
}
```

#### Get All Tenants Usage Summary

Retrieve usage summary for all tenants (super admin only).

**Endpoint:** `GET /api/v1/admin/tenants/usage/summary`

**Permission:** `view_reports`

**Query Parameters:**
- `page` (optional) - Page number (default: 1)
- `limit` (optional) - Items per page (default: 20)

**Response:** `200 OK`

```json
{
  "data": {
    "tenants": [
      {
        "tenant_id": 1,
        "branch_count": 5,
        "staff_count": 15,
        "over_limit": false
      }
    ],
    "pagination": {
      "page": 1,
      "limit": 20,
      "offset": 0
    }
  }
}
```

### Security Management

#### Get Rate Limits Configuration

Retrieve current rate limit configuration.

**Endpoint:** `GET /api/v1/admin/security/rate-limits`

**Permission:** `view_settings`

**Response:** `200 OK`

```json
{
  "data": {
    "rate_limit_per_minute": 100,
    "rate_limit_per_hour": 1000,
    "max_failed_attempts": 5,
    "lockout_duration": "15m0s"
  }
}
```

#### Get Locked Accounts

Retrieve list of currently locked accounts.

**Endpoint:** `GET /api/v1/admin/security/locked-accounts`

**Permission:** `view_settings`

**Query Parameters:**
- `email` (optional) - Filter by specific email

**Response:** `200 OK`

```json
{
  "data": [
    {
      "email": "user@example.com",
      "failed_attempts": 5,
      "is_locked": true,
      "locked_until": "2026-03-11T15:30:00Z",
      "max_attempts": 5,
      "lockout_duration": "15m0s"
    }
  ]
}
```

#### Unlock Account

Manually unlock an account by clearing failed login attempts.

**Endpoint:** `POST /api/v1/admin/security/accounts/unlock`

**Permission:** `manage_settings`

**Request Body:**

```json
{
  "email": "user@example.com"
}
```

**Response:** `200 OK`

```json
{
  "message": "account_unlocked",
  "data": {
    "email": "user@example.com"
  }
}
```

#### Get Account Lockout Information

Get detailed lockout information for a specific account.

**Endpoint:** `GET /api/v1/admin/security/accounts/:email/lockout`

**Permission:** `view_settings`

**Parameters:**
- `email` (path) - Account email

**Response:** `200 OK`

```json
{
  "data": {
    "email": "user@example.com",
    "failed_attempts": 3,
    "is_locked": false,
    "locked_until": "0001-01-01T00:00:00Z",
    "max_attempts": 5,
    "lockout_duration": "15m0s",
    "time_until_unlock": 0
  }
}
```

#### Get Rate Limit Information

Get current rate limit status for a specific identifier.

**Endpoint:** `GET /api/v1/admin/security/rate-limit/:identifier`

**Permission:** `view_settings`

**Parameters:**
- `identifier` (path) - User ID or token identifier

**Response:** `200 OK`

```json
{
  "data": {
    "identifier": "user123",
    "limit": 100,
    "remaining": 75,
    "snapshot": 25,
    "reset_at": "2026-03-11T14:35:00Z",
    "reset_in_seconds": 150
  }
}
```

#### Get Security Statistics

Retrieve aggregated security statistics for a time range.

**Endpoint:** `GET /api/v1/admin/security/stats`

**Permission:** `view_settings`

**Query Parameters:**
- `start` (optional) - Start time in RFC3339 format
- `end` (optional) - End time in RFC3339 format

**Response:** `200 OK`

```json
{
  "data": {
    "time_range": {
      "start": "2026-02-09T00:00:00Z",
      "end": "2026-03-11T00:00:00Z"
    },
    "total_attempts": 1250,
    "successful_logins": 1200,
    "failed_logins": 50,
    "unique_emails": 15,
    "locked_accounts": 3,
    "top_failed_emails": [
      {
        "email": "suspicious@example.com",
        "attempts": 10
      }
    ]
  }
}
```

---

## Error Codes

| Error Code | Description |
|------------|-------------|
| `rate_limit_exceeded` | Too many requests in the time window |
| `account_locked` | Account is temporarily locked |
| `limit_reached` | Resource limit has been reached |
| `feature_not_available` | Feature not included in current plan |
| `unauthorized` | Authentication required |
| `forbidden` | Insufficient permissions |
| `invalid_request` | Invalid request parameters |

---

## Rate Limiting Best Practices

### For API Consumers

1. **Respect rate limit headers** - Check `X-RateLimit-Remaining` before making requests
2. **Implement exponential backoff** - Wait longer between retries after rate limit errors
3. **Cache responses** - Avoid repeated requests for the same data
4. **Use webhooks** - For real-time updates instead of polling
5. **Monitor usage** - Track your own API usage to prevent limits

### Example Rate Limit Handling

```javascript
function makeRequest(url) {
  return fetch(url).then(response => {
    const remaining = response.headers.get('X-RateLimit-Remaining');
    const resetAt = response.headers.get('X-RateLimit-Reset');

    if (response.status === 429) {
      const seconds = Math.ceil((new Date(resetAt) - new Date()) / 1000);
      console.log(`Rate limited. Retry in ${seconds} seconds`);
      return new Promise(resolve => setTimeout(resolve, seconds * 1000));
    }

    return response;
  });
}
```

---

## Security Best Practices for API Consumers

1. **Never expose tokens** in URLs or logs
2. **Use HTTPS only** in production
3. **Implement proper error handling** for rate limits
4. **Validate and sanitize all inputs**
5. **Store tokens securely** (e.g., httpOnly cookies)
6. **Implement token refresh** before expiration
7. **Handle lockout gracefully** with clear user messaging
8. **Monitor for abnormal responses** indicating security issues

---

## Testing the APIs

### Testing Rate Limiting

```bash
# Make requests until rate limited
for i in {1..150}; do
  curl -H "Authorization: Bearer YOUR_TOKEN" \
       https://api.example.com/api/v1/me
  echo "Request $i: Status code from response"
done
```

### Testing Account Lockout

```bash
# Attempt 5 failed logins to trigger lockout
for i in {1..5}; do
  curl -X POST \
       -H "Content-Type: application/json" \
       -d '{"email":"test@example.com","password":"wrong"}' \
       https://api.example.com/api/auth/login
  echo "Failed attempt $i"
done

# Attempt 6th login - should return 423 Locked
curl -X POST \
     -H "Content-Type: application/json" \
     -d '{"email":"test@example.com","password":"any"}' \
     https://api.example.com/api/auth/login
```

### Testing Feature Gating

```bash
# Try to create a branch when at limit
curl -X POST \
     -H "Authorization: Bearer YOUR_TOKEN" \
     -H "Content-Type: application/json" \
     -d '{"name":"Test Branch"}' \
     https://api.example.com/api/v1/branches

# Expected: 403 with limit_reached error
```

---

## Postman Collection

A Postman collection with all feature gating and security endpoints is available at:
[docs/postman/Feature-Gating-Security.postman_collection.json](../postman/Feature-Gating-Security.postman_collection.json)

This collection includes:
- Authentication endpoints (login with lockout testing)
- Admin usage endpoints
- Admin security endpoints
- Example requests and responses
- Environment variables for easy configuration

---

## Additional Resources

- [Configuration Documentation](../configuration.md)
- [API Main Documentation](../api/)
- [Error Handling Guide](../error-handling.md)
- [Security Best Practices](https://owasp.org/www-project-secure-coding-practices/)
