package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"trimly/internal/models"

	"gorm.io/gorm"
)

type NotificationService struct {
	db *gorm.DB
}

func NewNotificationService(db *gorm.DB) *NotificationService {
	return &NotificationService{db: db}
}

// NotificationMetadata contains related IDs for notifications
type NotificationMetadata struct {
	ProductID  *uint `json:"product_id,omitempty"`
	BranchID   *uint `json:"branch_id,omitempty"`
	CountID    *uint `json:"count_id,omitempty"`
	Reference  string `json:"reference,omitempty"`
}

// CreateLowStockAlert creates a notification for low stock
// Checks for duplicate notification in last 24 hours
func (s *NotificationService) CreateLowStockAlert(db *gorm.DB, tenantID, productID, branchID uint, currentStock, minThreshold int) error {
	// Check for existing low stock notification in last 24 hours
	var existing models.Notification
	err := db.Where("tenant_id = ? AND type = ? AND created_at > ?",
		tenantID, "low_stock", time.Now().Add(-24*time.Hour)).
		Where("metadata LIKE ?", fmt.Sprintf(`"product_id":%%d`, productID)).
		First(&existing).Error

	if err == nil {
		// Already has notification within 24 hours, don't create new one
		return nil
	}
	if err != gorm.ErrRecordNotFound {
		return err
	}

	// Get branch staff users to notify
	var branchStaffIDs []uint
	err = db.Model(&models.User{}).
		Select("id").
		Where("tenant_id = ? AND branch_id = ? AND status = ?", tenantID, branchID, models.StatusActive).
		Pluck("id", &branchStaffIDs).Error
	if err != nil {
		return err
	}

	if len(branchStaffIDs) == 0 {
		return nil // No staff to notify
	}

	metadata := NotificationMetadata{
		ProductID: &productID,
		BranchID:  &branchID,
	}
	metadataJSON, _ := json.Marshal(metadata)

	// Create notification for each staff member
	notifications := make([]models.Notification, len(branchStaffIDs))
	for i, userID := range branchStaffIDs {
		notifications[i] = models.Notification{
			TenantID: tenantID,
			UserID:   &userID,
			Type:     "low_stock",
			Title:    "Stok Minimum Tercapai",
			Message:  fmt.Sprintf("Produk ID %d stok %d di bawah minimum %d", productID, currentStock, minThreshold),
			IsRead:   false,
			Metadata: string(metadataJSON),
		}
	}

	return db.Create(&notifications).Error
}

// CreateExpiryAlert creates a notification for products expiring soon
// Checks for existing unread notification for the same product
func (s *NotificationService) CreateExpiryAlert(db *gorm.DB, tenantID, productID, branchID uint, expiryDate time.Time, daysToExpiry int) error {
	// Check for existing unread expiry notification
	var existing models.Notification
	err := db.Where("tenant_id = ? AND type = ? AND is_read = false",
		tenantID, "expiry").
		Where("metadata LIKE ?", fmt.Sprintf(`"product_id":%%d`, productID)).
		First(&existing).Error

	if err == nil {
		// Already has unread notification, don't create new one
		return nil
	}
	if err != gorm.ErrRecordNotFound {
		return err
	}

	// Get branch staff users to notify
	var branchStaffIDs []uint
	err = db.Model(&models.User{}).
		Select("id").
		Where("tenant_id = ? AND branch_id = ? AND status = ?", tenantID, branchID, models.StatusActive).
		Pluck("id", &branchStaffIDs).Error
	if err != nil {
		return err
	}

	if len(branchStaffIDs) == 0 {
		return nil // No staff to notify
	}

	metadata := NotificationMetadata{
		ProductID: &productID,
		BranchID:  &branchID,
		Reference: expiryDate.Format("2006-01-02"),
	}
	metadataJSON, _ := json.Marshal(metadata)

	// Create notification for each staff member
	notifications := make([]models.Notification, len(branchStaffIDs))
	for i, userID := range branchStaffIDs {
		notifications[i] = models.Notification{
			TenantID: tenantID,
			UserID:   &userID,
			Type:     "expiry",
			Title:    "Produk Mendekati Kadaluarsa",
			Message:  fmt.Sprintf("Produk ID %d akan kadaluarsa dalam %d hari (%s)", productID, daysToExpiry, expiryDate.Format("2006-01-02")),
			IsRead:   false,
			Metadata: string(metadataJSON),
		}
	}

	return db.Create(&notifications).Error
}

// CreateAuditVarianceAlert creates a notification for large variance in inventory count
func (s *NotificationService) CreateAuditVarianceAlert(db *gorm.DB, tenantID, productID, branchID, countID uint, expectedStock, actualStock, variance int) error {
	// Get tenant admins to notify
	var adminIDs []uint
	err := db.Table("users u").
		Joins("JOIN roles r ON u.role_id = r.id").
		Select("u.id").
		Where("u.tenant_id = ? AND r.name IN (?) AND u.status = ?",
			tenantID, []string{"Owner", "Manager", "Admin"}, models.StatusActive).
		Pluck("id", &adminIDs).Error
	if err != nil {
		return err
	}

	if len(adminIDs) == 0 {
		return nil // No admins to notify
	}

	metadata := NotificationMetadata{
		ProductID: &productID,
		BranchID:  &branchID,
		CountID:   &countID,
	}
	metadataJSON, _ := json.Marshal(metadata)

	// Create notification for each admin
	notifications := make([]models.Notification, len(adminIDs))
	for i, userID := range adminIDs {
		notifications[i] = models.Notification{
			TenantID: tenantID,
			UserID:   &userID,
			Type:     "audit_variance",
			Title:    "Variance Besar Terdeteksi",
			Message:  fmt.Sprintf("Stock opname menunjukkan variance %d (expected: %d, actual: %d)", variance, expectedStock, actualStock),
			IsRead:   false,
			Metadata: string(metadataJSON),
		}
	}

	return db.Create(&notifications).Error
}

// ListNotifications returns notifications for a user with pagination
func (s *NotificationService) ListNotifications(tenantID, userID uint, page, limit int, unreadOnly bool) ([]models.Notification, int64, error) {
	var notifications []models.Notification
	var total int64

	query := s.db.Model(&models.Notification{}).
		Where("tenant_id = ?", tenantID)

	if unreadOnly {
		query = query.Where("is_read = false")
	}

	query = query.Where("user_id = ? OR user_id IS NULL", userID).

		Count(&total)
	if query.Error != nil {
		return nil, 0, query.Error
	}

	offset := (page - 1) * limit
	err := query.Order("created_at DESC").
		Limit(limit).
		Offset(offset).
		Find(&notifications).Error

	return notifications, total, err
}

// GetUnreadCount returns the count of unread notifications for a user
func (s *NotificationService) GetUnreadCount(tenantID, userID uint) (int64, error) {
	var count int64
	err := s.db.Model(&models.Notification{}).
		Where("tenant_id = ? AND (user_id = ? OR user_id IS NULL) AND is_read = false",
			tenantID, userID).
		Count(&count).Error
	return count, err
}

// MarkAsRead marks a notification as read
func (s *NotificationService) MarkAsRead(tenantID, userID, notificationID uint) error {
	var notification models.Notification
	err := s.db.Where("id = ? AND tenant_id = ?", notificationID, tenantID).First(&notification).Error
	if err != nil {
		return err
	}

	// Only allow marking own notifications or broadcast notifications
	if notification.UserID != nil && *notification.UserID != userID {
		return errors.New("unauthorized: notification does not belong to user")
	}

	now := time.Now()
	notification.IsRead = true
	notification.ReadAt = &now

	return s.db.Save(&notification).Error
}

// MarkAllAsRead marks all notifications as read for a user
func (s *NotificationService) MarkAllAsRead(tenantID, userID uint) error {
	now := time.Now()
	return s.db.Model(&models.Notification{}).
		Where("tenant_id = ? AND (user_id = ? OR user_id IS NULL) AND is_read = false",
			tenantID, userID).
		Updates(map[string]interface{}{
			"is_read": true,
			"read_at": now,
		}).Error
}

// CheckExpiryProducts checks for products expiring soon and creates alerts
// This is meant to be called by a scheduled job
func (s *NotificationService) CheckExpiryProducts(db *gorm.DB) error {
	// Get tenant inventory settings with default
	settingsMap := make(map[uint]*models.TenantInventorySetting)
	var settings []models.TenantInventorySetting
	db.Find(&settings)
	for _, s := range settings {
		settingsMap[s.TenantID] = &s
	}

	// Query inventories with expiry dates
	var inventories []models.Inventory
	expiryCheckDate := time.Now().Add(7 * 24 * time.Hour) // Default 7 days ahead

	err := db.Where("expiry_date IS NOT NULL AND expiry_date <= ?", expiryCheckDate).
		Find(&inventories).Error
	if err != nil {
		return err
	}

	// Create expiry alerts for each inventory
	for _, inv := range inventories {
		daysToExpiry := int(inv.ExpiryDate.Sub(time.Now()).Hours() / 24)
		alertDays := 7 // Default

		if setting, ok := settingsMap[inv.TenantID]; ok && setting.ExpiryAlertDays > 0 {
			alertDays = setting.ExpiryAlertDays
		}

		// Only alert if within configured days
		if daysToExpiry > alertDays {
			continue
		}

		// Create alert (service handles deduplication)
		if err := s.CreateExpiryAlert(db, inv.TenantID, inv.ProductID, inv.BranchID, *inv.ExpiryDate, daysToExpiry); err != nil {
			// Log but continue processing other products
			continue
		}
	}

	return nil
}

// GetTenantSetting returns or creates tenant inventory setting
func (s *NotificationService) GetTenantSetting(db *gorm.DB, tenantID uint) (*models.TenantInventorySetting, error) {
	var setting models.TenantInventorySetting
	err := db.Where("tenant_id = ?", tenantID).First(&setting).Error
	if err == nil {
		return &setting, nil
	}
	if err == gorm.ErrRecordNotFound {
		// Create default setting
		setting = models.TenantInventorySetting{
			TenantID:          tenantID,
			MinStockThreshold: 5,
			ExpiryAlertDays:   7,
		}
		if err := db.Create(&setting).Error; err != nil {
			return nil, err
		}
		return &setting, nil
	}
	return nil, err
}

// GetTenantMinThreshold returns the minimum stock threshold for a tenant
func (s *NotificationService) GetTenantMinThreshold(db *gorm.DB, tenantID uint) (int, error) {
	setting, err := s.GetTenantSetting(db, tenantID)
	if err != nil {
		return 5, err // Return default on error
	}
	return setting.MinStockThreshold, nil
}

// GetDB returns the database connection for this service
func (s *NotificationService) GetDB() *gorm.DB {
	return s.db
}

// WithDB returns a new service instance with the provided DB connection (for transaction support)
func (s *NotificationService) WithDB(db *gorm.DB) *NotificationService {
	return &NotificationService{db: db}
}
