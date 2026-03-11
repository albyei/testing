package main

import (
	"log"
	"os"
	"time"
	"trimly/internal/jobs"
	"trimly/internal/models"
	"trimly/internal/routes"
	"trimly/pkg/database"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/gin-contrib/cors"
	"github.com/go-playground/validator/v10"
	"github.com/joho/godotenv"
)

// RegisterCustomValidations mendaftarkan tag custom time_format
func RegisterCustomValidations() error {
	if v, ok := binding.Validator.Engine().(*validator.Validate); ok {
		// Registrasi time_format untuk format HH:MM
		return v.RegisterValidation("time_format", func(fl validator.FieldLevel) bool {
			format := fl.Param() // ambil parameter dari tag, misal "15:04"
			if format == "" {
				format = "15:04" // default kalau tag tanpa parameter
			}

			_, err := time.Parse(format, fl.Field().String())
			return err == nil
		})
	}
	return nil
}

func main() {
	// Load .env
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not found, using system environment variables")
	}

	// Init DB
	database.InitDB()
	defer func() {
		sqlDB, _ := database.DB.DB()
		sqlDB.Close()
	}()

	// Init Redis
	database.InitRedis()
	defer func() {
		if database.Redis != nil {
			database.Redis.Close()
		}
	}()

	log.Println("Running Database Migrations...")
	err := database.DB.AutoMigrate(
		&models.PlatformUser{},
		&models.SubscriptionPlan{},
		&models.PlanFeature{}, // Tambahkan ini untuk feature plan
		&models.Tenant{},
		&models.TenantSubscription{}, // Pindah ke sini karena FK subscription_plan
		&models.Role{},
		&models.Permission{},
		&models.RolePermission{},
		&models.Branch{},
		&models.User{}, // setelah branch (FK branch_id)
		&models.Shift{},
		&models.StaffShift{}, // setelah user & shift
		&models.BarberChair{},
		&models.Attendance{},
		&models.CommissionScheme{},
		&models.EmployeeProfile{},
		&models.EmployeeCommission{},
		&models.EmployeeLoan{},
		&models.Reimbursement{},
		&models.Payroll{},
		&models.Service{},
		&models.Product{},
		&models.Inventory{},
		&models.StockMovement{},
		&models.Transaction{},
		&models.TransactionItem{},
		&models.TransactionBarber{},
		&models.Payment{},
		&models.PaymentMethod{},
		&models.CashAccount{},
		&models.CashTransaction{},
		&models.Customer{},
		&models.Booking{},
		&models.BranchPhoto{},
		&models.AuditLog{},
		// New models for inventory improvements
		&models.Notification{},
		&models.InventoryCount{},
		&models.InventoryCountDetail{},
		&models.TenantInventorySetting{},
		// New models for scheduler and sync
		&models.ScheduledJob{},
		&models.JobExecutionLog{},
		&models.SyncQueue{},
		&models.SyncLog{},
	)
	if err != nil {
		log.Fatalf("Failed to run database migrations: %v", err)
	}

	// Register custom validations
	if err := RegisterCustomValidations(); err != nil {
		log.Fatalf("Failed to register custom validations: %v", err)
	}

	// Setup routes with CORS
	r := gin.Default()

	// CORS Configuration - allows frontend to access API
	// Security: Configure allowed origins based on environment
	allowedOrigins := []string{"*"} // Development - allow all origins
	// In production, use specific origins:
	// allowedOrigins := []string{"https://your-frontend.com", "https://app.yourdomain.com"}

	r.Use(cors.New(cors.Config{
		AllowOrigins:     allowedOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "X-Requested-With"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	routes.SetupRoutes(r)

	// Start scheduled jobs
	expiryCheckJob := jobs.NewExpiryCheckJob(database.DB)
	expiryCheckJob.Start()

	// Get port from environment or use default
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	address := ":" + port

	log.Printf("Server starting on port %s...", port)
	r.Run(address)
}
