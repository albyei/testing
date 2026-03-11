package routes

import (
	"net/http"
	"trimly/internal/common"
	"trimly/internal/controllers"
	"trimly/internal/middleware"
	"trimly/internal/services"
	"trimly/pkg/database"

	"github.com/gin-gonic/gin"
)

func SetupRoutes(r *gin.Engine) {
	// Get database and redis instances
	db := database.DB
	redis := database.Redis

	// Initialize services
	notificationService := services.NewNotificationService(nil) // DB from middleware
	reportService := services.NewReportService(nil)
	inventoryService := services.NewInventoryService(notificationService)
	inventoryCountService := services.NewInventoryCountService(inventoryService, notificationService)
	loyaltyService := services.NewLoyaltyService(nil)
	paymentGatewayService := services.NewPaymentGatewayService(nil, nil)
	notificationChannelService := services.NewNotificationChannelService(nil)
	payrollService := services.NewPayrollService(nil)
	schedulerService := services.NewSchedulerService(nil)

	// Initialize feature gating and usage tracking services
	var featureGatingSvc *services.FeatureGatingService
	var usageTrackingSvc *services.UsageTrackingService
	var securitySvc *services.SecurityService

	if db != nil {
		featureGatingSvc = services.NewFeatureGatingService(db, redis)
		usageTrackingSvc = services.NewUsageTrackingService(db, redis)
		securitySvc = services.NewSecurityService(redis)
	}

	// Initialize security middleware
	rateLimitingMW := middleware.NewRateLimitingMiddleware(securitySvc)
	accountLockoutMW := middleware.NewAccountLockoutMiddleware(securitySvc)
	featureGatingMW := middleware.NewFeatureGatingMiddleware(featureGatingSvc)

	// Initialize controllers
	authCtrl := controllers.NewAuthController(securitySvc)
	branchCtrl := controllers.NewBranchController(featureGatingSvc, usageTrackingSvc)
	userCtrl := controllers.NewUserController(usageTrackingSvc, securitySvc)
	usageCtrl := controllers.NewUsageController(featureGatingSvc, usageTrackingSvc)
	securityCtrl := controllers.NewSecurityController(securitySvc)
	barberChairCtrl := &controllers.BarberChairController{}
	serviceCtrl := &controllers.ServiceController{}
	productCtrl := &controllers.ProductController{}
	inventoryCtrl := controllers.NewInventoryController(
		notificationService,
		inventoryService,
		inventoryCountService,
	)
	notificationCtrl := controllers.NewNotificationController(notificationService)
	stockMovementCtrl := controllers.NewStockMovementController(inventoryService)
	paymentCtrl := &controllers.PaymentController{}
	reportCtrl := controllers.NewReportController(reportService)
	shiftCtrl := &controllers.ShiftController{}
	staffShiftCtrl := &controllers.StaffShiftController{}
	roleCtrl := &controllers.RoleController{}
	transactionCtrl := controllers.NewTransactionController(nil)
	transactionService := services.NewTransactionService(nil)
	loyaltyCtrl := controllers.NewLoyaltyController(loyaltyService)
	cartCtrl := controllers.NewCartController(transactionService)
	paymentGatewayCtrl := controllers.NewPaymentGatewayController(paymentGatewayService)
	payrollCtrl := controllers.NewPayrollController(payrollService)
	queueCtrl := controllers.NewQueueController(services.NewQueueService(nil), notificationChannelService)
	superAdminCtrl := controllers.NewSuperAdminController()
	schedulerCtrl := controllers.NewSchedulerController(schedulerService)

	// Booking controller
	bookingService := services.NewBookingService(nil, notificationChannelService)
	bookingCtrl := controllers.NewBookingController(bookingService)

	// === SUPER ADMIN ROUTES (Protected) ===
	// These routes are only accessible by SUPER_ADMIN platform users
	superAdmin := r.Group("/super-admin")
	superAdmin.Use(middleware.AuthMiddleware())
	superAdmin.Use(middleware.SuperAdminOnly())
	{
		// Subscription Plan Management (CRUD)
		superAdmin.POST("/subscription-plans", superAdminCtrl.CreateSubscriptionPlan)
		superAdmin.GET("/subscription-plans", superAdminCtrl.GetSubscriptionPlans)
		superAdmin.GET("/subscription-plans/:id", superAdminCtrl.GetSubscriptionPlan)
		superAdmin.PUT("/subscription-plans/:id", superAdminCtrl.UpdateSubscriptionPlan)
		superAdmin.PATCH("/subscription-plans/:id/status", superAdminCtrl.UpdatePlanStatus)
		superAdmin.DELETE("/subscription-plans/:id", superAdminCtrl.DeleteSubscriptionPlan)
	}

	// === PUBLIC ROUTES ===
	public := r.Group("/api")
	// Apply rate limiting to public endpoints (IP-based, more restrictive)
	public.Use(rateLimitingMW.ByIP())
	{
		public.GET("/plans", superAdminCtrl.GetPublicPlans)
		public.POST("/register", authCtrl.RegisterTenant)
		public.POST("/auth/login", authCtrl.LoginUser)
		public.POST("/platform/login", authCtrl.LoginPlatform)
		public.POST("/auth/refresh", authCtrl.RefreshToken)
	}

	// === PROTECTED ROUTES ===
	protected := r.Group("/api/v1")
	// Apply auth middleware and rate limiting to all protected routes
	protected.Use(middleware.AuthMiddleware())
	protected.Use(rateLimitingMW.ByToken())
	{
		// Auth & Profile
		protected.GET("/me", func(c *gin.Context) {
			claims := c.MustGet(middleware.CurrentUserKey).(*common.Claims)
			c.JSON(200, claims)
		})

		// Branches
		protected.POST("/branches", featureGatingMW.CheckBranchLimit(), branchCtrl.Create)
		protected.GET("/branches", branchCtrl.List)
		protected.GET("/branches/:id", branchCtrl.Get)
		protected.PATCH("/branches/:id", branchCtrl.Update)
		protected.DELETE("/branches/:id", branchCtrl.Delete)
		protected.PATCH("/branches/:id/upload-logo", branchCtrl.UploadLogo)

		// Users
		protected.GET("/profile", userCtrl.GetProfile)
		protected.GET("/users/:id", middleware.PermissionMiddleware("view_users"), userCtrl.Get)
		protected.POST("/users", featureGatingMW.CheckStaffLimit(), userCtrl.Create)
		protected.PATCH("/users/:id", userCtrl.Update)
		protected.DELETE("/users/:id", userCtrl.Delete)

		// Shifts (konsisten pakai /shifts)
		protected.GET("/shifts", shiftCtrl.GetShifts) // list — read allowed for all authenticated
		protected.POST("/shifts",
			middleware.PermissionMiddleware("manage_shifts"),
			shiftCtrl.CreateShift,
		)
		protected.GET("/shifts/:id", shiftCtrl.GetShift) // detail — read allowed for all authenticated
		protected.PATCH("/shifts/:id",
			middleware.PermissionMiddleware("manage_shifts"),
			shiftCtrl.UpdateShift,
		)
		protected.DELETE("/shifts/:id",
			middleware.PermissionMiddleware("manage_shifts"),
			shiftCtrl.DeleteShift,
		)

		// Staff Shifts (konsisten pakai /staff-shifts)
		protected.GET("/staff-shifts", staffShiftCtrl.GetStaffShifts) // list — read allowed for all authenticated
		protected.POST("/staff-shifts",
			middleware.PermissionMiddleware("manage_shifts"),
			staffShiftCtrl.CreateStaffShift,
		)
		protected.GET("/staff-shifts/:id", staffShiftCtrl.GetStaffShift) // detail — read allowed for all authenticated
		protected.PATCH("/staff-shifts/:id",
			middleware.PermissionMiddleware("manage_shifts"),
			staffShiftCtrl.UpdateStaffShift,
		)
		protected.DELETE("/staff-shifts/:id",
			middleware.PermissionMiddleware("manage_shifts"),
			staffShiftCtrl.DeleteStaffShift,
		)

		barberChairs := protected.Group("/barber-chairs")
		{
			barberChairs.GET("", barberChairCtrl.List) // read allowed for all authenticated
			barberChairs.POST("",
				middleware.PermissionMiddleware("manage_barber_chairs"),
				barberChairCtrl.Create,
			)
			barberChairs.GET("/:id", barberChairCtrl.GetByID) // read allowed for all authenticated
			barberChairs.PATCH("/:id",
				middleware.PermissionMiddleware("manage_barber_chairs"),
				barberChairCtrl.Update,
			)
			barberChairs.DELETE("/:id",
				middleware.PermissionMiddleware("manage_barber_chairs"),
				barberChairCtrl.Delete,
			)
		}

		services := protected.Group("/services")
		{
			services.GET("", serviceCtrl.ListServices) // List boleh semua (tapi filter per branch)

			services.POST("",
				middleware.PermissionMiddleware("manage_services"),
				serviceCtrl.CreateService, // Controller handles validation
			)

			services.GET("/:id",
				middleware.BranchAccessFor("services"),
				serviceCtrl.GetService,
			)

			services.PATCH("/:id",
				middleware.PermissionMiddleware("manage_services"),
				middleware.BranchAccessFor("services"),
				serviceCtrl.UpdateService,
			)

			services.DELETE("/:id",
				middleware.PermissionMiddleware("manage_services"),
				middleware.BranchAccessFor("services"),
				serviceCtrl.DeleteService,
			)
		}

		// Inventory List (read-only, no perm khusus)
		protected.GET("/inventories", middleware.BranchAccessFromQuery(), inventoryCtrl.List)

		// Stock Movements (group untuk konsistensi)
		stockMovements := protected.Group("/stock-movements")
		{
			stockMovements.GET("",
				middleware.PermissionMiddleware("manage_inventory"), // Tambah perm untuk read history
				stockMovementCtrl.List,
			)
			stockMovements.POST("",
				middleware.PermissionMiddleware("manage_inventory"), // Hanya yang punya perm
				stockMovementCtrl.Create,
			)
		}

		// Inventory Transfers & Counts
		inventory := protected.Group("/inventory")
		{
			// Transfer stock between branches
			inventory.POST("/transfer",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.TransferStock,
			)
			// Inventory Counts (Stock Opname)
			inventory.POST("/counts",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.CreateCount,
			)
			inventory.GET("/counts",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.ListCounts,
			)
			inventory.GET("/counts/:id",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.GetCount,
			)
			inventory.PUT("/counts/:id/details",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.UpdateCountDetails,
			)
			inventory.PUT("/counts/:id/approve",
				middleware.PermissionMiddleware("manage_inventory"),
				inventoryCtrl.ApproveCount,
			)
		}

		// Notifications
		notifications := protected.Group("/notifications")
		{
			notifications.GET("",
				notificationCtrl.List,
			)
			notifications.GET("/unread-count",
				notificationCtrl.UnreadCount,
			)
			notifications.PUT("/:id/read",
				notificationCtrl.MarkAsRead,
			)
			notifications.PUT("/read-all",
				notificationCtrl.ReadAll,
			)
		}

		// Inventory Reports
		reports := protected.Group("/reports/inventory")
		{
			reports.GET("/valuation",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.InventoryValuation,
			)
			reports.GET("/low-stock",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.LowStock,
			)
			reports.GET("/expiring",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.Expiring,
			)
		}

		// Stock Movements Report (extended endpoint for filtering)
		protected.GET("/reports/stock-movements",
			middleware.PermissionMiddleware("view_reports"),
			reportCtrl.StockMovements,
		)

		// ===== NEW REPORTS (Track A) =====
		// Sales & Revenue Reports
		salesReports := protected.Group("/reports/sales")
		{
			salesReports.GET("",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.GetSalesReport,
			)
		}
		revenueReports := protected.Group("/reports/revenue")
		{
			revenueReports.GET("/branch",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.GetRevenueByBranch,
			)
			revenueReports.GET("/service",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.GetRevenueByService,
			)
			revenueReports.GET("/barber",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.GetRevenueByBarber,
			)
		}
		// Customer Reports
		customerReports := protected.Group("/reports/customers")
		{
			customerReports.GET("/top",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.GetTopCustomers,
			)
		}
		// Booking Reports
		bookingReports := protected.Group("/reports/bookings")
		{
			bookingReports.GET("/no-show",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.GetNoShowReport,
			)
			bookingReports.GET("/conversion",
				middleware.PermissionMiddleware("view_reports"),
				reportCtrl.GetConversionRateReport,
			)
		}

		// ===== PAYROLL (Track B) =====
		payroll := protected.Group("/payroll")
		{
			// Commission Schemes
			payroll.POST("/commission-schemes",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.CreateCommissionScheme,
			)
			payroll.GET("/commission-schemes",
				middleware.PermissionMiddleware("view_reports"),
				payrollCtrl.ListCommissionSchemes,
			)
			payroll.GET("/commission-schemes/:id",
				middleware.PermissionMiddleware("view_reports"),
				payrollCtrl.GetCommissionScheme,
			)
			payroll.PUT("/commission-schemes/:id",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.UpdateCommissionScheme,
			)
			payroll.DELETE("/commission-schemes/:id",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.DeleteCommissionScheme,
			)

			// Commission Calculations
			payroll.POST("/commissions/calculate",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.CalculateCommission,
			)
			payroll.POST("/commissions",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.CreateEmployeeCommission,
			)
			payroll.GET("/commissions",
				middleware.PermissionMiddleware("view_reports"),
				payrollCtrl.ListCommissions,
			)
			payroll.PUT("/commissions/:id/approve",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.ApproveCommission,
			)
			payroll.PUT("/commissions/:id/pay",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.MarkCommissionPaid,
			)

			// Payroll Management
			payroll.POST("/calculate",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.CalculatePayroll,
			)
			payroll.POST("/create",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.CreatePayroll,
			)
			payroll.PUT("/:id/approve",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.ApprovePayroll,
			)
			payroll.PUT("/:id/pay",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.PayPayroll,
			)
			payroll.GET("",
				middleware.PermissionMiddleware("view_reports"),
				payrollCtrl.ListPayrolls,
			)

			// Loan Management
			payroll.POST("/loans",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.CreateLoan,
			)
			payroll.GET("/loans",
				middleware.PermissionMiddleware("view_reports"),
				payrollCtrl.ListLoans,
			)
			payroll.POST("/loans/:id/pay",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.PayLoanInstallment,
			)

			// Reimbursement Management
			payroll.POST("/reimbursements",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.CreateReimbursement,
			)
			payroll.GET("/reimbursements",
				middleware.PermissionMiddleware("view_reports"),
				payrollCtrl.ListReimbursements,
			)
			payroll.PUT("/reimbursements/:id/approve",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.ApproveReimbursement,
			)
			payroll.PUT("/reimbursements/:id/pay",
				middleware.PermissionMiddleware("manage_payroll"),
				payrollCtrl.PayReimbursement,
			)
		}

		// ===== SCHEDULER (Track C - Part 1) =====
		scheduler := protected.Group("/scheduler")
		{
			scheduler.POST("/jobs",
				middleware.PermissionMiddleware("manage_settings"),
				schedulerCtrl.CreateJob,
			)
			scheduler.GET("/jobs",
				middleware.PermissionMiddleware("view_settings"),
				schedulerCtrl.ListJobs,
			)
			scheduler.GET("/jobs/:id",
				middleware.PermissionMiddleware("view_settings"),
				schedulerCtrl.GetJob,
			)
			scheduler.PUT("/jobs/:id",
				middleware.PermissionMiddleware("manage_settings"),
				schedulerCtrl.UpdateJob,
			)
			scheduler.DELETE("/jobs/:id",
				middleware.PermissionMiddleware("manage_settings"),
				schedulerCtrl.DeleteJob,
			)
			scheduler.POST("/jobs/:id/trigger",
				middleware.PermissionMiddleware("manage_settings"),
				schedulerCtrl.TriggerJob,
			)
			scheduler.GET("/jobs/:id/logs",
				middleware.PermissionMiddleware("view_settings"),
				schedulerCtrl.GetJobLogs,
			)
		}

		// Loyalty Points
		loyalty := protected.Group("/loyalty")
		{
			loyalty.GET("/balance", loyaltyCtrl.GetBalance)
			loyalty.GET("/history", loyaltyCtrl.GetHistory)
			loyalty.POST("/redeem", loyaltyCtrl.RedeemPoints)
			// ===== LOYALTY TIER BENEFITS (Track C - Part 3) =====
			loyalty.GET("/tiers/benefits", loyaltyCtrl.GetAllTierBenefits)
			loyalty.GET("/tiers/discount", loyaltyCtrl.GetTierDiscount)
			loyalty.POST("/birthdays/:customer_id/reward",
				middleware.PermissionMiddleware("manage_loyalty"),
				loyaltyCtrl.ProcessBirthdayReward,
			)
			loyalty.GET("/check-deposit-waiver", loyaltyCtrl.CheckCanBookWithoutDeposit)
		}

		// Cart
		cart := protected.Group("/cart")
		{
			cart.POST("/", cartCtrl.CreateCart)
			cart.POST("/items", cartCtrl.AddItem)
			cart.DELETE("/items/:id", cartCtrl.RemoveItem)
			cart.GET("/:id", cartCtrl.GetCart)
			cart.POST("/checkout", cartCtrl.Checkout)
			cart.GET("/receipt/:transactionId", cartCtrl.GenerateReceipt)
		}

		// Bookings
		bookings := protected.Group("/bookings")
		{
			bookings.POST("", bookingCtrl.CreateBooking)
			bookings.GET("", bookingCtrl.GetBookings)
			bookings.GET("/:id", bookingCtrl.GetBooking)
			bookings.PATCH("/:id/status", bookingCtrl.UpdateBookingStatus)
			bookings.POST("/:id/cancel", bookingCtrl.CancelBooking)
			bookings.GET("/availability", bookingCtrl.CheckAvailability)
			// ===== BOOKING ENHANCEMENTS (Track C - Part 4) =====
			bookings.POST("/:id/reschedule", bookingCtrl.RescheduleBooking)
			bookings.GET("/:id/available-slots", bookingCtrl.GetAvailableTimeSlots)
		}

		// Payment Gateway
		payment := protected.Group("/payments")
		{
			payment.POST("/booking-deposit", paymentGatewayCtrl.CreateDepositPayment)
			payment.GET("/check-status",
				middleware.PermissionMiddleware("view_transactions"),
				paymentGatewayCtrl.CheckPaymentStatus,
			)
			payment.POST("/:id/refund",
				middleware.PermissionMiddleware("manage_transactions"),
				paymentGatewayCtrl.ProcessRefund,
			)
		}

		// Queue
		queue := protected.Group("/queue")
		{
			queue.POST("/join", queueCtrl.JoinQueue)
			queue.GET("/:branchId", queueCtrl.GetQueue)
			queue.GET("/status", queueCtrl.GetMyQueueStatus)
			queue.POST("/:branchId/dequeue", middleware.OwnerOrManagerOnly(), queueCtrl.DequeueNext)
			queue.POST("/:id/complete", middleware.OwnerOrManagerOnly(), queueCtrl.CompleteQueue)
			queue.DELETE("/:id", queueCtrl.LeaveQueue)
		}

		// Webhooks (public but authenticated via signature)
		r.POST("/api/webhooks/midtrans", paymentGatewayCtrl.HandleWebhook)

		products := protected.Group("/products")
		{
			// READ (no perm khusus, asumsi semua staff bisa lihat)
			products.GET("", productCtrl.List)    // GET /api/v1/products
			products.GET("/:id", productCtrl.Get) // GET /api/v1/products/1

			// WRITE (perm manage_inventory atau manage_transactions)
			products.POST("",
				middleware.PermissionMiddleware("manage_inventory"),
				productCtrl.Create,
			)

			products.PATCH("/:id",
				middleware.PermissionMiddleware("manage_inventory"),
				productCtrl.Update,
			)

			products.DELETE("/:id",
				middleware.PermissionMiddleware("manage_inventory"),
				productCtrl.Delete,
			)
		}

		// Users list (contoh sederhana)
		// Users list secured
		protected.GET("/users", userCtrl.List)
		// Placeholder untuk fitur lain

		// Role management (semua user bisa lihat, Owner/Manager bisa CRUD)
		protected.GET("/roles", roleCtrl.List)
		protected.GET("/roles/:id", roleCtrl.GetByID)
		protected.POST("/roles",
			middleware.OwnerOrManagerOnly(), // Hanya Owner/Manager bisa buat role
			roleCtrl.CreateRole,
		)
		protected.PATCH("/roles/:id",
			middleware.OwnerOrManagerOnly(), // Hanya Owner/Manager bisa update role
			roleCtrl.UpdateRole,
		)
		protected.DELETE("/roles/:id",
			middleware.OwnerOrManagerOnly(), // Hanya Owner/Manager bisa hapus role
			roleCtrl.DeleteRole,
		)

		// Transactions
		transactions := protected.Group("/transactions")
		{
			transactions.POST("",
				middleware.PermissionMiddleware("manage_transactions"),
				transactionCtrl.Create,
			)
			transactions.GET("",
				middleware.PermissionMiddleware("view_transactions"),
				transactionCtrl.GetList,
			)
			transactions.GET("/:id",
				middleware.PermissionMiddleware("view_transactions"),
				transactionCtrl.GetByID,
			)
			transactions.GET("/:id/receipt",
				middleware.PermissionMiddleware("view_transactions"),
				transactionCtrl.GenerateReceipt,
			)
			// ===== TRANSACTION ENHANCEMENTS (Track C - Part 2) =====
			transactions.PUT("/:id/void",
				middleware.PermissionMiddleware("manage_transactions"),
				transactionCtrl.VoidTransaction,
			)
			transactions.POST("/:id/refund",
				middleware.PermissionMiddleware("manage_transactions"),
				transactionCtrl.RefundTransaction,
			)
		}

		protected.POST("/payments",
			middleware.PermissionMiddleware("manage_payments"),
			paymentCtrl.Create,
		)
	}

	// ===== ADMIN ROUTES (Protected with RBAC) =====
	// These routes require proper permissions for administrative operations
	admin := protected.Group("/admin")
	{
		// Usage Management Routes
		usageRoutes := admin.Group("/tenants")
		{
			usageRoutes.GET("/:id/usage",
				middleware.PermissionMiddleware("view_reports"),
				usageCtrl.GetTenantUsage,
			)
			usageRoutes.POST("/:id/limits/refresh",
				middleware.PermissionMiddleware("manage_settings"),
				usageCtrl.RefreshTenantLimits,
			)
			usageRoutes.POST("/:id/usage/sync",
				middleware.PermissionMiddleware("manage_settings"),
				usageCtrl.SyncTenantUsage,
			)
			usageRoutes.GET("/usage/summary",
				middleware.PermissionMiddleware("view_reports"),
				usageCtrl.GetAllTenantsUsage,
			)
		}

		// Security Management Routes
		securityRoutes := admin.Group("/security")
		{
			securityRoutes.GET("/rate-limits",
				middleware.PermissionMiddleware("view_settings"),
				securityCtrl.GetRateLimits,
			)
			securityRoutes.GET("/locked-accounts",
				middleware.PermissionMiddleware("view_settings"),
				securityCtrl.GetLockedAccounts,
			)
			securityRoutes.POST("/accounts/unlock",
				middleware.PermissionMiddleware("manage_settings"),
				securityCtrl.UnlockAccount,
			)
			securityRoutes.GET("/accounts/:email/lockout",
				middleware.PermissionMiddleware("view_settings"),
				securityCtrl.GetAccountLockoutInfo,
			)
			securityRoutes.GET("/rate-limit/:identifier",
				middleware.PermissionMiddleware("view_settings"),
				securityCtrl.GetRateLimitInfo,
			)
			securityRoutes.GET("/stats",
				middleware.PermissionMiddleware("view_settings"),
				securityCtrl.GetSecurityStats,
			)
		}
	}

	// 404 handler
	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Endpoint not found"})
	})
}
