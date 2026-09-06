package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func migrate(db *gorm.DB) error {
	// Lead omitted: table and constraint (uni_leads_lead_id) managed in migrateSchemaDetails only.
	return db.AutoMigrate(
		&User{},
		&RefreshToken{},
		&Product{},
		&Vendor{},
		&VendorProduct{},
		&VendorConfig{},
		&VendorPerformance{},
		&LeadTrx{},
		&Notification{},
		&MessageLog{},
		&Settings{},
		&TypeformTrx{},
	)
}

func main() {
	cfg := loadConfig()
	gin.SetMode(cfg.GinMode)

	db, err := gorm.Open(postgres.Open(cfg.dsn()), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to connect database: %v", err)
	}
	if err := migrate(db); err != nil {
		log.Fatalf("failed to migrate: %v", err)
	}
	if err := migrateSchemaDetails(db); err != nil {
		log.Fatalf("failed to apply schema details: %v", err)
	}
	seed(db)
	backfillProductWebhookSecrets(db)

	r := gin.Default()
	r.Use(corsMiddleware())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": cfg.AppName})
	})
	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "Wellous API", "service": cfg.AppName})
	})

	auth := newAuthHandler(db, cfg)
	r.POST("/v1/auth/login", auth.Login)
	r.POST("/v1/auth/refresh", auth.Refresh)
	r.POST("/v1/auth/logout", auth.Logout)

	// Webhook (no JWT)
	webhook := newWebhookHandler(db, cfg)
	r.POST("/v1/webhooks/typeform", webhook.Typeform)
	r.POST("/v1/webhooks/typeform/:product_id", webhook.TypeformForProduct)
	r.POST("/v1/webhooks/waha-incoming", webhook.WAHAIncoming)

	protected := r.Group("/v1")
	protected.Use(authMiddleware(cfg))
	{
		protected.POST("/auth/change-password", auth.ChangePassword)
		protected.POST("/auth/reset-password", auth.ResetPassword)

		users := newUsersHandler(db)
		protected.GET("/users", users.List)
		protected.POST("/users", users.Create)
		protected.GET("/users/:id", users.Get)
		protected.PUT("/users/:id", users.Update)
		protected.DELETE("/users/:id", users.Delete)

		products := newProductsHandler(db, cfg)
		protected.GET("/products", products.List)
		protected.POST("/products", products.Create)
		protected.GET("/products/:id", products.Get)
		protected.PUT("/products/:id", products.Update)
		protected.POST("/products/:id/regenerate-typeform-webhook", products.RegenerateTypeformWebhook)
		protected.DELETE("/products/:id", products.Delete)

		vendors := newVendorsHandler(db)
		protected.GET("/vendors", vendors.List)
		protected.POST("/vendors", vendors.Create)
		protected.POST("/vendors/suspend", vendors.Suspend)
		protected.POST("/vendors/active", vendors.Active)
		protected.GET("/vendors/:id", vendors.Get)
		protected.PUT("/vendors/:id", vendors.Update)
		protected.DELETE("/vendors/:id", vendors.Delete)

		vc := newVendorConfigHandler(db)
		protected.GET("/vendor-config", vc.Get)
		protected.PUT("/vendor-config", vc.Update)

		dashboard := newDashboardHandler(db)
		protected.GET("/dashboard/lead-tracker", dashboard.LeadTracker)

		leadTrx := newLeadTrxHandler(db)
		protected.GET("/lead-trx", leadTrx.List)

		msgLogs := newMessageLogsHandler(db)
		protected.GET("/message-logs", msgLogs.List)

		leads := newLeadsHandler(db)
		protected.GET("/leads", leads.List)
		protected.GET("/leads/:lead_id", leads.Get)
		protected.POST("/leads", leads.Create)
		protected.PUT("/leads/:lead_id", leads.Update)
		protected.POST("/leads/:lead_id/assign", leads.Assign)
		export := newExportHandler(db)
		protected.POST("/leads/export", export.Leads)
		// Bulk assign uses a separate top-level path to avoid httprouter wildcard conflicts
		// with the existing /leads/:lead_id routes.
		protected.POST("/lead-assign-bulk", leads.AssignBulk)
		protected.GET("/lead-assign-jobs/:job_id", leads.GetAssignJob)

		// Start background auto-assign cron (every 1 minute).
		startAutoAssignCron(db, leads)

		notif := newNotificationsHandler(db)
		protected.GET("/notifications", notif.List)
		protected.PATCH("/notifications/:id/read", notif.MarkRead)

		settings := newSettingsHandler(db)
		protected.GET("/settings", settings.Get)
		protected.PUT("/settings/:key", settings.Update)

		protected.GET("/waba-validator/status", ProxyWAValidatorStatus)
		protected.GET("/waba-validator/qr", ProxyWAValidatorQR)
		protected.POST("/waba-validator/logout", ProxyWAValidatorLogout)

		emailTest := newEmailTestHandler(db)
		protected.POST("/email/test", emailTest.SendTest)
	}

	addr := fmt.Sprintf(":%s", cfg.AppPort)
	if err := r.Run(addr); err != nil {
		log.Fatalf("failed to run: %v", err)
	}
}
