# Configuration

This document describes the configuration options available for the Trimly application.

## Environment Variables

The application uses environment variables for configuration. Below are all available options:

### Database Configuration

| Environment Variable | Default | Description |
|---------------------|---------|-------------|
| DB_HOST | localhost | PostgreSQL host address |
| DB_PORT | 5432 | PostgreSQL port |
| DB_USER | postgres | PostgreSQL username |
| DB_PASSWORD | | PostgreSQL password (empty for trust authentication) |
| DB_NAME | trimly | Database name |
| DB_SSLMODE | disable | PostgreSQL SSL mode |

### Redis Configuration

Redis is used for caching, rate limiting, and security features.

| Environment Variable | Default | Description |
|---------------------|---------|-------------|
| REDIS_ADDR | localhost:6379 | Redis server address |
| REDIS_PASSWORD | | Redis password (empty for no auth) |
| REDIS_DB | 0 | Redis database number |

**Redis Features:**
- Feature gating limits caching (5-minute TTL)
- Usage tracking for branches and staff (24-hour TTL)
- Rate limiting (1-minute and 1-hour windows)
- Account lockout tracking (15-minute lockout duration)

### Security Configuration

Security features protect the application from brute-force attacks and abuse.

| Environment Variable | Default | Description |
|---------------------|---------|-------------|
| RATE_LIMIT_PER_MINUTE | 100 | Max requests per minute per token |
| RATE_LIMIT_PER_HOUR | 1000 | Max requests per hour per token |
| MAX_FAILED_ATTEMPTS | 5 | Failed login attempts before lockout |
| LOCKOUT_DURATION | 15m | Account lockout duration (Go duration format) |

**Security Features:**
- Rate limiting per authenticated user (token-based)
- Rate limiting per IP address for public endpoints
- Account lockout after failed login attempts
- Automatic unlock after lockout duration expires
- Failed login tracking for audit purposes

### JWT Configuration

| Environment Variable | Default | Description |
|---------------------|---------|-------------|
| JWT_SECRET | | Secret key for JWT signing (required) |
| JWT_ACCESS_TOKEN_EXPIRY | 24h | Access token expiry duration |
| JWT_REFRESH_TOKEN_EXPIRY | 168h (7 days) | Refresh token expiry duration |

### Server Configuration

| Environment Variable | Default | Description |
|---------------------|---------|-------------|
| SERVER_PORT | 8080 | Server port |
| SERVER_MODE | release | Server mode (debug, release, test) |
| ALLOWED_ORIGINS | * | CORS allowed origins |

## Configuration Examples

### Development Environment

```bash
# Database
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=password
DB_NAME=trimly_dev

# Redis
REDIS_ADDR=localhost:6379
REDIS_DB=0

# Security
RATE_LIMIT_PER_MINUTE=100
RATE_LIMIT_PER_HOUR=1000
MAX_FAILED_ATTEMPTS=5
LOCKOUT_DURATION=15m

# JWT
JWT_SECRET=your-secret-key-change-in-production
JWT_ACCESS_TOKEN_EXPIRY=24h
JWT_REFRESH_TOKEN_EXPIRY=168h

# Server
SERVER_PORT=8080
SERVER_MODE=debug
```

### Production Environment

```bash
# Database
DB_HOST=your-production-db-host.com
DB_PORT=5432
DB_USER=trimly_user
DB_PASSWORD=strong-production-password
DB_NAME=trimly_prod

# Redis (use separate Redis instance)
REDIS_ADDR=your-production-redis-host.com:6379
REDIS_PASSWORD=your-redis-password
REDIS_DB=0

# Security (stricter for production)
RATE_LIMIT_PER_MINUTE=60
RATE_LIMIT_PER_HOUR=1000
MAX_FAILED_ATTEMPTS=5
LOCKOUT_DURATION=30m

# JWT (use strong secret)
JWT_SECRET=very-long-random-secret-key-min-32-chars
JWT_ACCESS_TOKEN_EXPIRY=1h
JWT_REFRESH_TOKEN_EXPIRY=168h

# Server
SERVER_PORT=8080
SERVER_MODE=release
ALLOWED_ORIGINS=https://yourdomain.com
```

## Feature Gating Configuration

Feature gating limits are configured per subscription plan in the database via the `plan_features` table.

### Plan Features

The following feature keys are supported:

| Feature Key | Description | Limit Type |
|--------------|--------------|------------|
| `branches` | Maximum number of branches | integer (number) or "unlimited" |
| `staff` | Maximum number of staff members | integer (number) or "unlimited" |
| `analytics` | Analytics and reports | boolean ("true" or "false") |
| `booking` | Online booking system | boolean ("true" or "false") |
| `inventory` | Inventory management | boolean ("true" or "false") |
| `loyalty` | Loyalty program | boolean ("true" or "false") |

### Default Limits (when no subscription)

When a tenant has no active subscription, the following default limits apply:

| Resource | Limit |
|-----------|-------|
| Max Branches | 1 |
| Max Staff | 3 |
| Features | Queue Management only |

### Example Plan Features

**Basic Plan:**
```json
{
  "branches": "3",
  "staff": "10",
  "analytics": "true",
  "booking": "true",
  "inventory": "false",
  "loyalty": "false"
}
```

**Premium Plan:**
```json
{
  "branches": "10",
  "staff": "50",
  "analytics": "true",
  "booking": "true",
  "inventory": "true",
  "loyalty": "true"
}
```

**Enterprise Plan:**
```json
{
  "branches": "unlimited",
  "staff": "unlimited",
  "analytics": "true",
  "booking": "true",
  "inventory": "true",
  "loyalty": "true"
}
```

## Cache Configuration

Redis caching strategy:

| Cache Type | Key Pattern | TTL |
|-------------|--------------|-----|
| Tenant Limits | `tenant_limits:{tenant_id}` | 5 minutes |
| Tenant Usage | `tenant_usage:{tenant_id}` | 24 hours |
| Rate Limit | `rate_limit:{identifier}` | 1 hour (cleanup) |
| Failed Login | `failed_login:{email}` | 30 minutes |
| Account Lockout | `account_lockout:{email}` | Lockout duration |

## Performance Tuning

### Connection Pooling

The application uses connection pooling for both PostgreSQL and Redis:

**PostgreSQL:**
- Max open connections: 25
- Max idle connections: 10
- Connection lifetime: 5 minutes

**Redis:**
- Max open connections: 10
- Min idle connections: 1
- Connection timeout: 5 seconds

### Database Indexes

The following indexes are created for performance:

1. `idx_branches_tenant_status` - Branch count queries
2. `idx_users_tenant_status` - Staff count queries
3. `idx_users_role_id` - Role joins
4. `idx_transactions_tenant_branch_date` - Transaction reports
5. `idx_bookings_tenant_status_date` - Booking reports
6. `idx_tenant_subscriptions_tenant_status` - Subscription validation
7. `idx_queues_branch_position` - Queue management
8. `idx_loyalty_transactions_customer_created` - Loyalty history
9. `idx_commissions_staff_created` - Commission calculations
10. `idx_payment_gateways_reference` - Payment status checks
11. `idx_notifications_user_read` - Notification delivery

See `migrations/005_performance_indexes.sql` for complete index definitions.

## Monitoring and Observability

### Health Checks

The application exposes health check endpoints:

- `GET /health` - Basic health check
- `GET /health/db` - Database connection check
- `GET /health/redis` - Redis connection check

### Logging

The application uses structured logging with the following levels:

- `ERROR` - Errors and exceptions
- `WARN` - Warnings (e.g., cache misses)
- `INFO` - Important events (e.g., user actions)
- `DEBUG` - Detailed debugging information (development only)

### Metrics

Key metrics to monitor:

| Metric | Description | Threshold |
|---------|-------------|------------|
| Rate limit exceeded | Number of requests rejected due to rate limiting | < 1% of requests |
| Account lockouts | Number of accounts locked | Monitor spikes |
| Cache hit rate | Redis cache effectiveness | > 80% |
| DB query time | Average query duration | < 100ms |
| Login success rate | Successful vs failed logins | Monitor baseline |

## Security Best Practices

1. **Use strong JWT secrets** in production
2. **Change default passwords** for all services
3. **Use TLS** in production
4. **Enable HTTPS only** in production
5. **Rotate secrets** periodically
6. **Monitor rate limits** for abuse
7. **Review failed login logs** regularly
8. **Keep dependencies** up to date
9. **Use environment-specific** configs
10. **Never commit** secrets to version control

## Troubleshooting

### Redis Connection Issues

If the application fails to connect to Redis:

1. Check Redis is running: `redis-cli ping`
2. Verify address and port in REDIS_ADDR
3. Check firewall rules
4. Verify password if set
5. Check Redis logs for errors

### Database Connection Issues

If the application fails to connect to PostgreSQL:

1. Check database is running: `pg_isready`
2. Verify connection parameters (host, port, user, password)
3. Check database exists: `SELECT 1 FROM pg_database WHERE datname = 'trimly'`
4. Check user permissions
5. Review PostgreSQL logs

### Rate Limit Too Aggressive

If legitimate users are being rate limited:

1. Increase `RATE_LIMIT_PER_MINUTE`
2. Consider user-based tiering
3. Review lockout duration
4. Monitor actual request patterns

### Feature Gating Issues

If feature checks are failing incorrectly:

1. Verify plan features in `plan_features` table
2. Check tenant has active subscription
3. Refresh cached limits via admin endpoint
4. Review feature constants in code

## Additional Resources

- [PostgreSQL Configuration](https://www.postgresql.org/docs/current/runtime-config.html)
- [Redis Configuration](https://redis.io/topics/config)
- [Gin Framework Configuration](https://gin-gonic.com/docs/examples/config)
- [Go Environment Variables](https://pkg.go.dev/os)
