package models

import (
	"time"

	"errors"
	"trimly/internal/common"

	"gorm.io/gorm"
)

// --- CUSTOM TYPES & CONSTANTS (Untuk Type Safety) ---

// 1. Platform Roles (ganti alias jadi const string)
const (
	RoleSuperAdmin = "super admin"
	RoleFinance    = "finance"
	RoleSupport    = "support"
)

// 2. Tenant & Transaction Statuses (ganti alias jadi const string)
const (
	StatusActive    = "active"
	StatusInactive  = "inactive"
	StatusSuspended = "suspended"
	StatusCompleted = "completed"
	StatusCancelled = "cancelled"
	StatusDeleted   = "deleted"
	StatusArchived  = "archived"
)

// 3. Commission Types (ganti alias jadi const string)
const (
	CommissionPercentage = "percentage"
	CommissionFixed      = "fixed"
)

// 4. Stock Movement Types (ganti alias jadi const string)
const (
	StockIn         = "in"
	StockOut        = "out"
	StockAdjustment = "adjustment"
)

// 5. Payment Methods (ganti alias jadi const string)
const (
	PaymentCash     = "cash"
	PaymentTransfer = "transfer"
	PaymentQRIS     = "qris"
)

// 6. Cash Transaction Types (ganti alias jadi const string)
const (
	CashIncome     = "income"
	CashExpense    = "expense"
	CashTransfer   = "transfer"
	CashAdjustment = "adjustment"
)

// 7. Transaction Item Types (ganti alias jadi const string)
const (
	ItemService = "service"
	ItemProduct = "product"
)

type AuditLog struct {
	gorm.Model
	UserID   uint   `gorm:"index" json:"user_id"` // Tambah index
	Action   string `gorm:"index" json:"action"`  // Tambah index jika sering query
	Details  string `json:"details"`
	TenantID uint   `gorm:"index" json:"tenant_id"` // Tambah index
}

// --- PLATFORM LEVEL (Super Admin) ---

type PlatformUser struct {
	gorm.Model
	Name     string `gorm:"type:varchar;not null" json:"name"`
	Email    string `gorm:"type:varchar;uniqueIndex;not null" json:"email"`
	Password string `gorm:"type:varchar;not null" json:"-"`
	Role     string `gorm:"type:varchar;not null" json:"role"`           // sekarang string
	Status   string `gorm:"type:varchar;default:'active'" json:"status"` // sekarang string
}

// --- TENANT BILLING ---

type SubscriptionPlan struct {
	gorm.Model
	UUID         string  `gorm:"type:varchar;uniqueIndex;not null" json:"uuid"`
	Name         string  `gorm:"type:varchar;not null" json:"name"`
	Description  string  `gorm:"type:text" json:"description"`
	PriceMonthly float64 `gorm:"type:decimal;not null" json:"price_monthly"`
	PriceYearly  float64 `gorm:"type:decimal;not null" json:"price_yearly"`
	Status       string  `gorm:"type:varchar;default:'inactive'" json:"status"` // 'active' or 'inactive'

	// Relasi
	Features []PlanFeature `gorm:"foreignKey:PlanID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"features,omitempty"`
	Tenants  []Tenant      `gorm:"foreignKey:SubscriptionPlanID" json:"tenants,omitempty"`
}

type PlanFeature struct {
	gorm.Model
	PlanID      uint              `gorm:"not null;index" json:"plan_id"`
	Plan        *SubscriptionPlan `gorm:"foreignKey:PlanID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"plan,omitempty"`
	FeatureKey  string            `gorm:"type:varchar;not null" json:"feature_key"` // e.g., "branches", "staff", "analytics"
	DisplayName string            `gorm:"type:varchar;not null" json:"display_name"`
	LimitValue  string            `gorm:"type:text;not null" json:"limit_value"`   // Can be "unlimited", "10", "true", etc.
	LimitType   string            `gorm:"type:varchar;not null" json:"limit_type"` // "integer", "boolean", "string"
}

type Tenant struct {
	gorm.Model
	Name               string           `gorm:"type:varchar;not null;uniqueIndex" json:"name"`
	BrandName          string           `gorm:"type:varchar;not null;uniqueIndex" json:"brand_name"`
	SubscriptionPlanID uint             `json:"subscription_plan_id"`
	SubscriptionPlan   SubscriptionPlan `gorm:"foreignKey:SubscriptionPlanID" json:"subscription_plan,omitempty"`
	Status             string           `gorm:"type:varchar" json:"status"`

	// Relasi
	TenantSubscriptions []TenantSubscription `gorm:"foreignKey:TenantID" json:"tenant_subscriptions,omitempty"`
	Users               []User               `gorm:"foreignKey:TenantID" json:"users,omitempty"`
}

type TenantSubscription struct {
	gorm.Model
	TenantID  uint             `gorm:"not null;index" json:"tenant_id"`
	PlanID    uint             `gorm:"not null" json:"plan_id"`
	Plan      SubscriptionPlan `gorm:"foreignKey:PlanID" json:"plan,omitempty"`
	StartDate time.Time        `gorm:"type:date" json:"start_date"`
	EndDate   time.Time        `gorm:"type:date" json:"end_date"`
	Status    string           `gorm:"type:varchar" json:"status"` // sekarang string
}

// --- AUTH & RBAC ---

type Role struct {
	gorm.Model
	TenantID uint   `gorm:"index;not null" json:"tenant_id"`
	Name     string `gorm:"type:varchar;not null" json:"name"`

	// Relasi
	Permissions []Permission `gorm:"many2many:role_permissions;" json:"permissions,omitempty"`
	Users       []User       `gorm:"foreignKey:RoleID" json:"users,omitempty"`
}

type Permission struct {
	gorm.Model
	Code        string `gorm:"type:varchar;uniqueIndex;not null" json:"code"`
	Description string `gorm:"type:text" json:"description"`
}

type RolePermission struct {
	RoleID       uint `gorm:"primaryKey" json:"role_id"`
	PermissionID uint `gorm:"primaryKey" json:"permission_id"`
}

type User struct {
	gorm.Model
	TenantID uint  `gorm:"not null;index" json:"tenant_id"`
	BranchID *uint `gorm:"index" json:"branch_id"` // nullable - can be nil for users without branch assignment
	RoleID   uint  `gorm:"not null" json:"role_id"`

	Name            string `gorm:"type:varchar;not null" json:"name"`
	Email           string `gorm:"type:varchar;not null;uniqueIndex:idx_tenant_email" json:"email"`
	Password        string `gorm:"type:varchar;not null" json:"-"`
	PhotoURL        string `gorm:"type:varchar(1024)" json:"photo_url,omitempty"`
	PhotoObjectName string `gorm:"type:varchar(512)" json:"photo_object_name,omitempty"`

	Status string `gorm:"type:varchar;default:'active'" json:"status"`

	// Relasi dengan constraint lebih aman
	Tenant *Tenant `gorm:"foreignKey:TenantID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"tenant,omitempty"`
	Role   *Role   `gorm:"foreignKey:RoleID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"role,omitempty"`
	Branch *Branch `gorm:"foreignKey:BranchID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"branch,omitempty"`
}

// --- OPERATIONS ---

type Branch struct {
	gorm.Model
	TenantID       uint   `gorm:"not null;index" json:"tenant_id"`
	Name           string `gorm:"type:varchar;not null;uniqueIndex:idx_branch_tenant_name:tenant_id,name" json:"name"`
	Address        string `gorm:"type:text" json:"address"`
	Phone          string `gorm:"type:varchar" json:"phone"`
	OpenTime       string `gorm:"type:varchar" json:"open_time"`  // format HH:MM
	CloseTime      string `gorm:"type:varchar" json:"close_time"` // format HH:MM
	LogoURL        string `gorm:"type:varchar" json:"logo_url"`
	LogoObjectName string `gorm:"column:logo_object_name"`
	Status         string `gorm:"type:varchar" json:"status"`

	// Relasi
	BarberChairs []BarberChair `gorm:"foreignKey:BranchID" json:"barber_chairs,omitempty"`
	Shifts       []Shift       `gorm:"foreignKey:BranchID" json:"shifts,omitempty"`
	Users        []User        `gorm:"foreignKey:BranchID" json:"users,omitempty"` // User assigned to branch
	Photos       []BranchPhoto `gorm:"foreignKey:BranchID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}

type BarberChair struct {
	gorm.Model
	TenantID    uint   `gorm:"not null;index;uniqueIndex:idx_chair_tenant_branch_num" json:"tenant_id"`
	BranchID    uint   `gorm:"not null;index;uniqueIndex:idx_chair_tenant_branch_num" json:"branch_id"`
	ChairNumber int    `gorm:"not null;uniqueIndex:idx_chair_tenant_branch_num" json:"chair_number"`
	Status      string `gorm:"type:varchar" json:"status"`

	Branch *Branch `gorm:"foreignKey:BranchID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"branch,omitempty"`
}

type Shift struct {
	gorm.Model
	TenantID  uint   `gorm:"not null;index;uniqueIndex:idx_shift_tenant_branch_name" json:"tenant_id"`
	BranchID  uint   `gorm:"not null;index;uniqueIndex:idx_shift_tenant_branch_name" json:"branch_id"`
	Name      string `gorm:"type:varchar;not null;uniqueIndex:idx_shift_tenant_branch_name" json:"name"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`

	Branch *Branch `gorm:"foreignKey:BranchID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"branch,omitempty"`
}

type StaffShift struct {
	gorm.Model
	TenantID uint      `gorm:"not null;index" json:"tenant_id"`
	BranchID uint      `gorm:"not null;index" json:"branch_id"`
	UserID   uint      `gorm:"not null;index;uniqueIndex:idx_staffshift_user_date" json:"user_id"`
	ShiftID  uint      `gorm:"not null" json:"shift_id"`
	Date     time.Time `gorm:"type:date;uniqueIndex:idx_staffshift_user_date" json:"date"`
	Status   string    `gorm:"type:varchar" json:"status"`

	User  *User  `gorm:"foreignKey:UserID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"user,omitempty"`
	Shift *Shift `gorm:"foreignKey:ShiftID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"shift,omitempty"`
}

type Attendance struct {
	gorm.Model
	TenantID        uint       `gorm:"not null;index" json:"tenant_id"`
	BranchID        uint       `gorm:"not null;index" json:"branch_id"`
	UserID          uint       `gorm:"not null;index" json:"user_id"`
	CheckIn         time.Time  `gorm:"type:timestamp" json:"check_in"`
	CheckOut        *time.Time `gorm:"type:timestamp" json:"check_out"`
	LateMinutes     int        `json:"late_minutes"`
	OvertimeMinutes int        `json:"overtime_minutes"`
}

// --- HR & PAYROLL ---

type EmployeeProfile struct {
	gorm.Model
	TenantID           uint             `gorm:"not null;index" json:"tenant_id"`
	UserID             uint             `gorm:"not null;uniqueIndex" json:"user_id"`
	BaseSalary         float64          `gorm:"type:decimal" json:"base_salary"`
	CommissionSchemeID uint             `gorm:"index" json:"commission_scheme_id"`
	JoinDate           time.Time        `gorm:"type:date" json:"join_date"`
	CommissionScheme   CommissionScheme `gorm:"foreignKey:CommissionSchemeID" json:"commission_scheme,omitempty"`
}

type CommissionScheme struct {
	gorm.Model
	TenantID  uint   `gorm:"not null;index" json:"tenant_id"`
	Name      string `gorm:"type:varchar;not null" json:"name"`
	Type      string `gorm:"type:varchar;not null" json:"type"` // sekarang string
	RulesJson string `gorm:"type:text" json:"rules_json"`
}

type EmployeeCommission struct {
	gorm.Model
	TenantID      uint    `gorm:"not null;index" json:"tenant_id"`
	TransactionID uint    `gorm:"index" json:"transaction_id"`
	UserID        uint    `gorm:"not null;index" json:"user_id"`
	Amount        float64 `gorm:"type:decimal" json:"amount"`
	Role          string  `gorm:"type:varchar" json:"role"`
}

type EmployeeLoan struct {
	gorm.Model
	TenantID        uint    `gorm:"not null;index" json:"tenant_id"`
	UserID          uint    `gorm:"not null;index" json:"user_id"`
	Amount          float64 `gorm:"type:decimal" json:"amount"`
	Reason          string  `gorm:"type:text" json:"reason"`
	RemainingAmount float64 `gorm:"type:decimal" json:"remaining_amount"`
	Status          string  `gorm:"type:varchar" json:"status"` // sekarang string
}

type Reimbursement struct {
	gorm.Model
	TenantID    uint    `gorm:"not null;index" json:"tenant_id"`
	UserID      uint    `gorm:"not null;index" json:"user_id"`
	Amount      float64 `gorm:"type:decimal" json:"amount"`
	Description string  `gorm:"type:text" json:"description"`
	Status      string  `gorm:"type:varchar" json:"status"` // sekarang string
}

type Payroll struct {
	gorm.Model
	TenantID        uint    `gorm:"not null;index" json:"tenant_id"`
	UserID          uint    `gorm:"not null;index" json:"user_id"`
	PeriodMonth     string  `gorm:"type:varchar;not null" json:"period_month"` // e.g., "2023-10"
	TotalSalary     float64 `gorm:"type:decimal" json:"total_salary"`
	TotalCommission float64 `gorm:"type:decimal" json:"total_commission"`
	TotalDeduction  float64 `gorm:"type:decimal" json:"total_deduction"`
	NetSalary       float64 `gorm:"type:decimal" json:"net_salary"`
	Status          string  `gorm:"type:varchar" json:"status"` // sekarang string
}

// --- SCHEDULER ---

type ScheduledJob struct {
	gorm.Model
	TenantID   uint       `gorm:"not null;index" json:"tenant_id"`
	Type       string     `gorm:"type:varchar;not null;index" json:"type"` // check_expiry_products, generate_daily_report, etc.
	Name       string     `gorm:"type:varchar;not null" json:"name"`
	CronExpr   string     `gorm:"type:varchar;not null" json:"cron_expression"`
	Parameters string     `gorm:"type:text" json:"parameters"` // JSON string for job-specific parameters
	IsActive   bool       `gorm:"default:true" json:"is_active"`
	Status     string     `gorm:"type:varchar;default:'pending'" json:"status"` // pending, running, completed, failed
	LastRunAt  *time.Time `json:"last_run_at,omitempty"`
	NextRunAt  *time.Time `json:"next_run_at,omitempty"`
}

type JobExecutionLog struct {
	gorm.Model
	TenantID   uint       `gorm:"not null;index" json:"tenant_id"`
	JobID      uint       `gorm:"not null;index" json:"job_id"`
	JobType    string     `gorm:"type:varchar;not null" json:"job_type"`
	Status     string     `gorm:"type:varchar;default:'running'" json:"status"` // running, completed, failed
	StartedAt  time.Time  `gorm:"type:timestamp" json:"started_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Output     string     `gorm:"type:text" json:"output"`
	Error      string     `gorm:"type:text" json:"error,omitempty"`
}

// --- CATALOG & INVENTORY ---

type Service struct {
	gorm.Model
	TenantID        uint    `gorm:"not null;index" json:"tenant_id"`
	BranchID        uint    `gorm:"not null;index" json:"branch_id"`
	Name            string  `gorm:"type:varchar;not null" json:"name"`
	Description     string  `gorm:"type:text" json:"description,omitempty"`
	Price           float64 `gorm:"type:decimal" json:"price"`
	DurationMinutes int     `json:"duration_minutes"`
	Status          string  `gorm:"type:varchar" json:"status"`
}

type Product struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	TenantID     uint    `gorm:"not null;index;uniqueIndex:idx_tenant_sku" json:"tenant_id"`
	Name         string  `gorm:"type:varchar(255);not null" json:"name"`
	SKU          string  `gorm:"type:varchar(100);not null;uniqueIndex:idx_tenant_sku" json:"sku"`
	SellingPrice float64 `gorm:"type:decimal;not null" json:"selling_price"` // Tambah untuk bisnis pricing
	Status       string  `gorm:"type:varchar(50);not null" json:"status"`
}

type Inventory struct {
	gorm.Model
	TenantID          uint       `gorm:"not null;index"`
	BranchID          uint       `gorm:"not null;index"`
	ProductID         uint       `gorm:"not null;index"`
	Stock             int        `gorm:"not null"`
	HPP               float64    `gorm:"type:decimal"`
	MinStockThreshold int        `gorm:"default:0" json:"min_stock_threshold"` // Tambah untuk alerts/analytics
	ExpiryDate        *time.Time `json:"expiry_date,omitempty"`                // Tambah untuk perishable
}

type StockMovement struct {
	gorm.Model

	TenantID       uint   `gorm:"not null;index"`
	BranchID       uint   `gorm:"not null;index"`
	ProductID      uint   `gorm:"not null;index"`
	Type           string `gorm:"type:varchar;not null"`
	Qty            int    `gorm:"column:quantity;not null"`
	ReferenceType  string
	ReferenceID    uint
	Note           string
	SourceBranchID *uint `json:"source_branch_id,omitempty"` // For transfers
	DestBranchID   *uint `json:"dest_branch_id,omitempty"`   // For transfers
}

// --- NOTIFICATIONS ---

type Notification struct {
	gorm.Model
	TenantID uint   `gorm:"not null;index"`
	UserID   *uint  `gorm:"index"`                 // nil for broadcast/all staff
	Type     string `gorm:"type:varchar;not null"` // "low_stock", "expiry", "audit_variance"
	Title    string `gorm:"type:varchar;not null"`
	Message  string `gorm:"type:text"`
	IsRead   bool   `gorm:"default:false"`
	ReadAt   *time.Time
	Metadata string `gorm:"type:text"` // JSON for related IDs (product_id, branch_id, etc.)
}

// --- INVENTORY AUDIT ---

type InventoryCount struct {
	gorm.Model
	TenantID   uint      `gorm:"not null;index"`
	BranchID   uint      `gorm:"not null;index"`
	CountDate  time.Time `gorm:"type:date;not null"`
	Status     string    `gorm:"type:varchar;default:'pending'"` // pending, completed
	CountedBy  *uint     `gorm:"index"`                          // User who performed the count
	ApprovedBy *uint     `gorm:"index"`                          // User who approved/rejected
	ApprovedAt *time.Time
	Notes      string `gorm:"type:text"`
}

type InventoryCountDetail struct {
	gorm.Model
	InventoryCountID uint   `gorm:"not null;index"`
	ProductID        uint   `gorm:"not null"`
	ExpectedStock    int    `gorm:"not null"`
	ActualStock      int    `gorm:"not null"`
	Variance         int    `gorm:"not null"` // Actual - Expected
	Note             string `gorm:"type:text"`
}

// --- TENANT SETTINGS ---

type TenantInventorySetting struct {
	gorm.Model
	TenantID          uint `gorm:"uniqueIndex;not null"`
	MinStockThreshold int  `gorm:"default:5"`
	ExpiryAlertDays   int  `gorm:"default:7"` // Days before expiry to alert
}

// --- POS & TRANSACTIONS ---

type Transaction struct {
	gorm.Model
	TenantID      uint    `gorm:"not null;index" json:"tenant_id"`
	BranchID      uint    `gorm:"not null;index" json:"branch_id"`
	InvoiceNumber string  `gorm:"type:varchar;uniqueIndex;not null" json:"invoice_number"`
	CustomerName  string  `gorm:"type:varchar" json:"customer_name"`
	Subtotal      float64 `gorm:"type:decimal" json:"subtotal"`
	Tax           float64 `gorm:"type:decimal" json:"tax"`
	ServiceCharge float64 `gorm:"type:decimal" json:"service_charge"`
	Total         float64 `gorm:"type:decimal" json:"total"`
	Status        string  `gorm:"type:varchar" json:"status"`

	// Relasi
	Items    []TransactionItem   `gorm:"foreignKey:TransactionID" json:"items,omitempty"`
	Barbers  []TransactionBarber `gorm:"foreignKey:TransactionID" json:"barbers,omitempty"`
	Payments []Payment           `gorm:"foreignKey:TransactionID" json:"payments,omitempty"`
}

type TransactionItem struct {
	gorm.Model
	TransactionID uint    `gorm:"not null;index" json:"transaction_id"`
	ItemType      string  `gorm:"type:varchar;not null" json:"item_type"` // sekarang string
	ItemID        uint    `gorm:"not null" json:"item_id"`                // ID dari Service atau Product
	Price         float64 `gorm:"type:decimal" json:"price"`              // Selling price
	Qty           int     `gorm:"not null" json:"qty"`
	Cost          float64 `gorm:"type:decimal" json:"cost"` // Tambah untuk profit (HPP * qty)
}

type TransactionBarber struct {
	gorm.Model
	TransactionID    uint    `gorm:"not null;index" json:"transaction_id"`
	UserID           uint    `gorm:"not null" json:"user_id"`
	ChairID          uint    `gorm:"not null" json:"chair_id"`
	Role             string  `gorm:"type:varchar" json:"role"`
	CommissionAmount float64 `gorm:"type:decimal" json:"commission_amount"`
}

type Payment struct {
	gorm.Model
	TransactionID   string  `gorm:"type:varchar;index" json:"transaction_id"`
	PaymentMethodID uint    `gorm:"not null" json:"payment_method_id"`
	Amount          float64 `gorm:"type:decimal" json:"amount"`
	Status          string  `gorm:"type:varchar;default:'pending'" json:"status"`
	BookingID       *uint   `gorm:"index" json:"booking_id,omitempty"`
}

type PaymentMethod struct {
	gorm.Model
	TenantID   uint    `gorm:"not null;index" json:"tenant_id"`
	Name       string  `gorm:"type:varchar;not null" json:"name"` // sekarang string
	MDRPercent float64 `gorm:"type:decimal" json:"mdr_percent"`
}

// --- FINANCE (CASH) ---

type CashAccount struct {
	gorm.Model
	TenantID uint    `gorm:"not null;index" json:"tenant_id"`
	BranchID uint    `gorm:"not null;index" json:"branch_id"`
	Name     string  `gorm:"type:varchar;not null" json:"name"`
	Balance  float64 `gorm:"type:decimal" json:"balance"`
}

type CashTransaction struct {
	gorm.Model
	TenantID      uint    `gorm:"not null;index" json:"tenant_id"`
	BranchID      uint    `gorm:"not null;index" json:"branch_id"`
	CashAccountID uint    `gorm:"not null;index" json:"cash_account_id"`
	Type          string  `gorm:"type:varchar;not null" json:"type"` // sekarang string
	Amount        float64 `gorm:"type:decimal" json:"amount"`
	ReferenceType string  `gorm:"type:varchar" json:"reference_type"`
	ReferenceID   uint    `gorm:"index" json:"reference_id"`
}

type Customer struct {
	gorm.Model
	TenantID      uint   `gorm:"not null;index" json:"tenant_id"`
	Name          string `gorm:"type:varchar" json:"name"`
	Email         string `gorm:"type:varchar" json:"email"`
	Phone         string `gorm:"type:varchar" json:"phone"`
	LoyaltyPoints int    `json:"loyalty_points"`
	Status        string `gorm:"type:varchar" json:"status"`
}

// Transaction type constants
const (
	LoyaltyTypeEarn       = "earn"
	LoyaltyTypeRedeem     = "redeem"
	LoyaltyTypeExpiry     = "expiry"
	LoyaltyTypeAdjustment = "adjustment"
)

type LoyaltyTransaction struct {
	gorm.Model
	TenantID   uint   `gorm:"not null;index" json:"tenant_id"`
	CustomerID uint   `gorm:"not null;index" json:"customer_id"`
	UserID     uint   `gorm:"not null;index" json:"user_id"`     // Staff who processed
	Type       string `gorm:"type:varchar;not null" json:"type"` // "earn", "redeem", "expiry", "adjustment"
	Points     int    `gorm:"not null" json:"points"`            // Positive for earn, negative for redeem
	Balance    int    `gorm:"not null" json:"balance"`           // Balance after transaction
	Reference  string `gorm:"type:varchar" json:"reference"`     // Transaction ID, etc.
	Note       string `gorm:"type:text" json:"note"`

	// Relationships
	Customer *Customer `gorm:"foreignKey:CustomerID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"customer,omitempty"`
}

type BranchPhoto struct {
	gorm.Model
	BranchID     uint   `gorm:"index"`
	ObjectName   string `gorm:"size:255;not null"` // path di MinIO, e.g. "tenant_6/branches/14/photos/photo_123456789.png"
	Caption      string `gorm:"size:255"`          // optional
	DisplayOrder int    `gorm:"default:0"`         // urutan tampil (0 = pertama)
	IsPrimary    bool   `gorm:"default:false"`     // foto utama / cover
}

type Booking struct {
	gorm.Model
	TenantID   uint      `gorm:"not null;index" json:"tenant_id"`
	BranchID   uint      `gorm:"not null;index" json:"branch_id"`
	CustomerID uint      `gorm:"index" json:"customer_id"`
	UserID     uint      `gorm:"index" json:"user_id"` // Barber
	ServiceID  uint      `gorm:"index" json:"service_id"`
	DateTime   time.Time `gorm:"type:timestamp" json:"date_time"`
	Status     string    `gorm:"type:varchar" json:"status"`
	Notes      string    `gorm:"type:text" json:"notes"`

	// Relationships
	Branch   *Branch   `gorm:"foreignKey:BranchID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"branch,omitempty"`
	User     *User     `gorm:"foreignKey:UserID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"user,omitempty"`
	Customer *Customer `gorm:"foreignKey:CustomerID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"customer,omitempty"`
	Service  *Service  `gorm:"foreignKey:ServiceID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL" json:"service,omitempty"`
}

// QueueItem represents a customer waiting in queue for a service
type QueueItem struct {
	gorm.Model
	TenantID   uint       `gorm:"not null;index" json:"tenant_id"`
	BranchID   uint       `gorm:"not null;index" json:"branch_id"`
	CustomerID uint       `gorm:"not null;index" json:"customer_id"`
	ServiceID  uint       `gorm:"not null" json:"service_id"`
	Position   int        `gorm:"not null;default:1" json:"position"`
	Status     string     `gorm:"type:varchar;default:'waiting'" json:"status"` // waiting, serving, completed, skipped
	JoinedAt   time.Time  `gorm:"type:timestamp;default:CURRENT_TIMESTAMP" json:"joined_at"`
	ServedAt   *time.Time `json:"served_at,omitempty"`
	Notes      string     `gorm:"type:text" json:"notes"`

	// Relationships
	Customer *Customer `gorm:"foreignKey:CustomerID" json:"customer,omitempty"`
	Service  *Service  `gorm:"foreignKey:ServiceID" json:"service,omitempty"`
	Branch   *Branch   `gorm:"foreignKey:BranchID" json:"branch,omitempty"`
}

// Hooks untuk QueueItem (isolation)
func (q *QueueItem) BeforeCreate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (q.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

// SyncQueue represents offline data that needs to be synchronized with the server
type SyncQueue struct {
	gorm.Model
	TenantID      uint       `gorm:"not null;index" json:"tenant_id"`
	BranchID      uint       `gorm:"not null;index" json:"branch_id"`
	UserID        uint       `gorm:"not null;index" json:"user_id"`
	EntityType    string     `gorm:"type:varchar;not null" json:"entity_type"` // "transaction", "booking", "inventory", etc.
	EntityID      uint       `gorm:"not null" json:"entity_id"`
	Operation     string     `gorm:"type:varchar;not null" json:"operation"`       // "create", "update", "delete"
	Data          string     `gorm:"type:jsonb" json:"data"`                       // JSON data of entity
	Status        string     `gorm:"type:varchar;default:'pending'" json:"status"` // pending, syncing, synced, failed
	AttemptCount  int        `gorm:"default:0" json:"attempt_count"`
	LastAttemptAt *time.Time `json:"last_attempt_at,omitempty"`
	SyncedAt      *time.Time `json:"synced_at,omitempty"`
	ErrorMessage  string     `gorm:"type:text" json:"error_message,omitempty"`
}

// SyncLog tracks version numbers for offline-first sync delta sync
type SyncLog struct {
	gorm.Model
	TenantID   uint      `gorm:"not null;index" json:"tenant_id"`
	BranchID   uint      `gorm:"not null;index" json:"branch_id"`
	EntityType string    `gorm:"type:varchar;not null;index" json:"entity_type"`
	Version    int64     `gorm:"not null;default:1" json:"version"` // Monotonic increasing version
	Action     string    `gorm:"type:varchar" json:"action"`        // "push", "pull"
	Timestamp  time.Time `gorm:"type:timestamp;default:CURRENT_TIMESTAMP" json:"timestamp"`
	Data       string    `gorm:"type:jsonb" json:"data"`
}

// Hooks untuk SyncQueue (isolation)
func (s *SyncQueue) BeforeCreate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (s.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

// Hooks untuk SyncLog (isolation)
func (s *SyncLog) BeforeCreate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (s.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

func (p *Product) BeforeCreate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (p.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

func (p *Product) BeforeUpdate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (p.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

// Hooks untuk Inventory (isolation + alert di AfterUpdate)
func (i *Inventory) BeforeCreate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (i.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

func (i *Inventory) BeforeUpdate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (i.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

func (i *Inventory) AfterUpdate(tx *gorm.DB) error {
	if i.Stock < i.MinStockThreshold {
		// Implementasi alert: e.g., queue email atau log (pindah ke service jika kompleks)
		// Misal: log.Printf("Low stock alert for inventory ID %d", i.ID)
	}
	return nil
}

// Hooks untuk Transaction (isolation)
func (t *Transaction) BeforeCreate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (t.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

func (t *Transaction) BeforeUpdate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (t.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

// Hooks untuk User (isolation + validation role/branch)
func (u *User) BeforeCreate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (u.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}

	var role Role
	if err := tx.First(&role, u.RoleID).Error; err != nil {
		return err
	}
	// Validasi: Staff, Barber, dan Assistant harus di-assign ke branch
	if (role.Name == "Staff" || role.Name == "Barber" || role.Name == "Assistant") && u.BranchID == nil {
		return errors.New("staff, barber, dan assistant harus di-assign ke branch")
	}
	return nil
}

func (u *User) BeforeUpdate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (u.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

func (u *User) AfterCreate(tx *gorm.DB) error {
	// Bisa tambah audit log di sini nanti
	return nil
}

func (u *User) AfterUpdate(tx *gorm.DB) error {
	return nil
}

func (u *User) AfterDelete(tx *gorm.DB) error {
	// Cleanup storage bisa dilakukan di controller, bukan di sini
	return nil
}

// Hooks untuk Role (auto-assign permissions ke Owner)
func (r *Role) AfterCreate(tx *gorm.DB) error {
	if r.Name == "Owner" {
		// Auto assign all permissions
		var perms []Permission
		if err := tx.Find(&perms).Error; err != nil {
			return err
		}
		for _, p := range perms {
			if err := tx.Create(&RolePermission{RoleID: r.ID, PermissionID: p.ID}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// Hooks untuk LoyaltyTransaction (tenant isolation)
func (l *LoyaltyTransaction) BeforeCreate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (l.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}

func (l *LoyaltyTransaction) BeforeUpdate(tx *gorm.DB) error {
	claims, ok := tx.Statement.Context.Value("claims").(*common.Claims)
	if !ok || (l.TenantID != claims.TenantID && !claims.IsPlatform) {
		return errors.New("tenant ID mismatch or missing claims")
	}
	return nil
}
