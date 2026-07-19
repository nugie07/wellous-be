package main

import (
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"
)

func seed(db *gorm.DB) {
	seedProducts(db)
	seedVendorConfig(db)
	seedUsers(db)
	seedSettings(db)
}

func seedProducts(db *gorm.DB) {
	var count int64
	db.Model(&Product{}).Count(&count)
	if count > 0 {
		return
	}

	products := []Product{
		{ID: "dvn", Name: "D.V.N", ColorHex: "#fee4e7"},
		{ID: "erojan", Name: "Erojan", ColorHex: "#face34"},
		{ID: "blz_pro", Name: "BLZ Pro", ColorHex: "#efceb3"},
		{ID: "novia", Name: "NOVIA", ColorHex: "#f2e4ff"},
	}
	for i := range products {
		db.Create(&products[i])
	}
	log.Println("seeded products")
}

func seedVendorConfig(db *gorm.DB) {
	var count int64
	db.Model(&VendorConfig{}).Count(&count)
	if count > 0 {
		return
	}

	db.Create(&VendorConfig{ID: "default", DistributionType: "by_alphabet"})
	log.Println("seeded vendor_config")
}

func seedUsers(db *gorm.DB) {
	users := []struct {
		Name     string
		Email    string
		Password string
		Role     string
	}{
		{Name: "Admin Wellous", Email: "admin@wellous.test", Password: "admin123", Role: "Admin"},
		{Name: "Nugi Hiday", Email: "nugi@wellous.test", Password: "staff1234", Role: "Admin"},
		{Name: "Sarah Vendor", Email: "sarah@wellous.test", Password: "staff1234", Role: "Staff"},
		{Name: "Bima Sales", Email: "bima@wellous.test", Password: "staff1234", Role: "Staff"},
	}

	for _, item := range users {
		var existing User
		if db.Where("email = ?", item.Email).First(&existing).Error == nil {
			continue
		}
		hash, _ := hashPassword(item.Password)
		db.Create(&User{
			Name:         item.Name,
			Email:        item.Email,
			PasswordHash: hash,
			Role:         item.Role,
		})
	}

	log.Println("seeded users")
}

func seedVendors(db *gorm.DB) {
	vendors := []Vendor{
		{Name: "Vendor A", Code: "VDA", Email: "vendor.a@example.com", WhatsappNumber: "628111111111", Address: "Jakarta Selatan", Long: 106.8272, Lat: -6.1751},
		{Name: "Vendor B", Code: "VDB", Email: "vendor.b@example.com", WhatsappNumber: "628122222222", Address: "Bandung", Long: 107.6191, Lat: -6.9175},
		{Name: "Vendor C", Code: "VDC", Email: "vendor.c@example.com", WhatsappNumber: "628133333333", Address: "Surabaya", Long: 112.7688, Lat: -7.2504},
		{Name: "Vendor D", Code: "VDD", Email: "vendor.d@example.com", WhatsappNumber: "628144444444", Address: "Medan", Long: 98.6722, Lat: 3.5952},
	}
	for i := range vendors {
		var existing Vendor
		if db.Where("name = ?", vendors[i].Name).First(&existing).Error == nil {
			continue
		}
		db.Create(&vendors[i])
	}

	log.Println("seeded vendors")
}

func seedVendorPerformance(db *gorm.DB) {
	var count int64
	db.Model(&VendorPerformance{}).Count(&count)
	if count > 0 {
		return
	}

	var vendors []Vendor
	db.Order("name ASC").Find(&vendors)
	if len(vendors) == 0 {
		return
	}

	now := time.Now()
	for i, vendor := range vendors {
		db.Create(&VendorPerformance{
			VendorID:        vendor.ID,
			TransactionType: "lead_assigned",
			Value:           float64(12 + (i * 4)),
			RecordedAt:      now.AddDate(0, 0, -(i + 1)),
		})
		db.Create(&VendorPerformance{
			VendorID:        vendor.ID,
			TransactionType: "lead_converted",
			Value:           float64(3 + i),
			RecordedAt:      now.AddDate(0, 0, -(i + 3)),
		})
	}

	log.Println("seeded vendor_performance")
}

func seedLeads(db *gorm.DB) {
	var users []User
	var vendors []Vendor
	db.Order("created_at ASC").Find(&users)
	db.Order("name ASC").Find(&vendors)
	if len(users) == 0 || len(vendors) == 0 {
		return
	}

	// lead_id format WL_DDMMYYNNN (e.g. WL_160326001 = 16 Mar 2026, 001). Seeds use fixed date 160326.
	leadSeed := []Lead{
		{LeadID: "WL_160326001", ProductID: "dvn", Status: "Assigned", Name: "Ahmad Rizki", Phone: "08123456789", Email: "ahmad@example.com", IgTiktok: "@ahmadr", VendorPhone: "628111111111", City: "Jakarta", Information: "Interested in bundle package", VoucherCode: "DVN-2026-001", UTMSource: "meta_ads", UTMMedium: "cpc", Purchased: "Ya", TermsAccepted: "Ya", Remark: ""},
		{LeadID: "WL_160326002", ProductID: "erojan", Status: "Unassigned", Name: "Siti Nurhaliza", Phone: "08234567890", Email: "siti@example.com", IgTiktok: "@sitin", VendorPhone: "", City: "Bandung", Information: "Asked about ingredients", VoucherCode: "", UTMSource: "tiktok", UTMMedium: "organic", Purchased: "Tidak", TermsAccepted: "Ya", Remark: "WhatsApp Not Verified"},
		{LeadID: "WL_160326003", ProductID: "blz_pro", Status: "Assigned", Name: "Budi Santoso", Phone: "08345678901", Email: "budi@example.com", IgTiktok: "@budis", VendorPhone: "628133333333", City: "Surabaya", Information: "Needs reseller price", VoucherCode: "BLZ-2026-003", UTMSource: "google", UTMMedium: "search", Purchased: "Ya", TermsAccepted: "Ya", Remark: ""},
		{LeadID: "WL_160326004", ProductID: "novia", Status: "Unassigned", Name: "Dewi Lestari", Phone: "08456789012", Email: "dewi@example.com", IgTiktok: "@dewil", VendorPhone: "", City: "Medan", Information: "Asked about delivery", VoucherCode: "", UTMSource: "meta_ads", UTMMedium: "cpc", Purchased: "Tidak", TermsAccepted: "Ya", Remark: "No response"},
		{LeadID: "WL_160326005", ProductID: "dvn", Status: "Assigned", Name: "Eko Prasetyo", Phone: "08567890123", Email: "eko@example.com", IgTiktok: "@ekop", VendorPhone: "628111111111", City: "Yogyakarta", Information: "Ready to buy", VoucherCode: "DVN-2026-005", UTMSource: "referral", UTMMedium: "partner", Purchased: "Ya", TermsAccepted: "Ya", Remark: ""},
		{LeadID: "WL_160326006", ProductID: "erojan", Status: "Unassigned", Name: "Fitri Handayani", Phone: "08678901234", Email: "fitri@example.com", IgTiktok: "@fitrih", VendorPhone: "", City: "Semarang", Information: "Needs doctor recommendation", VoucherCode: "", UTMSource: "instagram", UTMMedium: "organic", Purchased: "Tidak", TermsAccepted: "Ya", Remark: "Duplicate phone"},
		{LeadID: "WL_160326007", ProductID: "blz_pro", Status: "Assigned", Name: "Gilang Ramadhan", Phone: "08789012345", Email: "gilang@example.com", IgTiktok: "@gilangr", VendorPhone: "628133333333", City: "Makassar", Information: "Asked for installment option", VoucherCode: "BLZ-2026-007", UTMSource: "meta_ads", UTMMedium: "retargeting", Purchased: "Ya", TermsAccepted: "Ya", Remark: ""},
		{LeadID: "WL_160326008", ProductID: "novia", Status: "Unassigned", Name: "Hesti Wulandari", Phone: "08890123456", Email: "hesti@example.com", IgTiktok: "@hestiw", VendorPhone: "", City: "Palembang", Information: "Asked for consultation", VoucherCode: "", UTMSource: "tiktok", UTMMedium: "paid", Purchased: "Tidak", TermsAccepted: "Ya", Remark: "WhatsApp Not Verified"},
		{LeadID: "WL_160326009", ProductID: "dvn", Status: "Assigned", Name: "Indra Kusuma", Phone: "08901234567", Email: "indra@example.com", IgTiktok: "@indrak", VendorPhone: "628111111111", City: "Bali", Information: "Corporate order inquiry", VoucherCode: "DVN-2026-009", UTMSource: "google", UTMMedium: "display", Purchased: "Ya", TermsAccepted: "Ya", Remark: ""},
		{LeadID: "WL_160326010", ProductID: "erojan", Status: "Assigned", Name: "Joko Saputra", Phone: "08112233445", Email: "joko@example.com", IgTiktok: "@jokos", VendorPhone: "628122222222", City: "Solo", Information: "Need side effect info", VoucherCode: "", UTMSource: "meta_ads", UTMMedium: "cpc", Purchased: "Tidak", TermsAccepted: "Ya", Remark: ""},
		{LeadID: "WL_160326011", ProductID: "blz_pro", Status: "Assigned", Name: "Kartika Sari", Phone: "08123344556", Email: "kartika@example.com", IgTiktok: "@kartikas", VendorPhone: "628133333333", City: "Malang", Information: "Asked for reseller catalog", VoucherCode: "BLZ-2026-011", UTMSource: "email", UTMMedium: "newsletter", Purchased: "Ya", TermsAccepted: "Ya", Remark: ""},
		{LeadID: "WL_160326012", ProductID: "novia", Status: "Unassigned", Name: "Lukman Hakim", Phone: "08134455667", Email: "lukman@example.com", IgTiktok: "@lukmanh", VendorPhone: "", City: "Batam", Information: "General inquiry", VoucherCode: "", UTMSource: "referral", UTMMedium: "community", Purchased: "Tidak", TermsAccepted: "Ya", Remark: "Invalid email"},
	}

	now := time.Now()
	for i := range leadSeed {
		var existing Lead
		if db.Where("lead_id = ?", leadSeed[i].LeadID).First(&existing).Error == nil {
			continue
		}
		leadSeed[i].CreatedAt = now.AddDate(0, 0, -(len(leadSeed) - i))
		leadSeed[i].UpdatedAt = leadSeed[i].CreatedAt
		db.Create(&leadSeed[i])
	}

	adminUserID := users[0].ID
	assignedPairs := []struct {
		LeadID    string
		VendorIdx int
		DaysAgo   int
	}{
		{LeadID: "WL_160326001", VendorIdx: 0, DaysAgo: 9},
		{LeadID: "WL_160326003", VendorIdx: 1, DaysAgo: 8},
		{LeadID: "WL_160326005", VendorIdx: 2, DaysAgo: 7},
		{LeadID: "WL_160326007", VendorIdx: 0, DaysAgo: 6},
		{LeadID: "WL_160326009", VendorIdx: 1, DaysAgo: 5},
		{LeadID: "WL_160326010", VendorIdx: 3, DaysAgo: 4},
		{LeadID: "WL_160326011", VendorIdx: 2, DaysAgo: 3},
	}
	for _, item := range assignedPairs {
		var existing LeadTrx
		if db.Where("lead_id = ?", item.LeadID).First(&existing).Error == nil {
			continue
		}
		assignedAt := now.AddDate(0, 0, -item.DaysAgo)
		db.Create(&LeadTrx{
			LeadID:            item.LeadID,
			VendorID:          vendors[item.VendorIdx%len(vendors)].ID,
			AssignedTimestamp: assignedAt,
			AssignedByUserID:  &adminUserID,
		})
	}

	log.Println("seeded leads and lead_trx")
}

func seedNotifications(db *gorm.DB) {
	var count int64
	db.Model(&Notification{}).Count(&count)
	if count > 0 {
		return
	}

	var users []User
	db.Order("created_at ASC").Find(&users)
	if len(users) == 0 {
		return
	}

	userID := users[0].ID
	notifications := []Notification{
		{UserID: &userID, Type: "Lead Assigned", Title: "New lead assigned", Message: "Lead WL_160326001 has been assigned to Vendor A.", LeadID: stringPtr("WL_160326001"), Read: false},
		{UserID: &userID, Type: "Export Ready", Title: "Export ready", Message: "Your export request is ready for download.", Read: false},
		{UserID: &userID, Type: "Assignment", Title: "Assignment completed", Message: "Batch assignment finished successfully.", Read: true},
		{UserID: &userID, Type: "Reminder", Title: "Reminder", Message: "There are 5 unassigned leads waiting for action.", Read: false},
		{UserID: &userID, Type: "System", Title: "System update", Message: "Lead Tracker maintenance scheduled tonight.", Read: true},
	}

	now := time.Now()
	for i := range notifications {
		notifications[i].CreatedAt = now.Add(-time.Duration(i+1) * time.Hour)
		db.Create(&notifications[i])
	}

	log.Println("seeded notifications")
}

func seedSettings(db *gorm.DB) {
	settings := []Settings{
		{Key: "gmail_email", Value: "", UpdatedAt: time.Now()},
		{Key: "gmail_token", Value: "", UpdatedAt: time.Now()},
		{Key: "telegram_token", Value: "telegram-token-demo", UpdatedAt: time.Now()},
		{Key: "default_message_template", Value: "", UpdatedAt: time.Now()},
		{Key: "waha_secret_access_key", Value: "wellous-waha-local-2026", UpdatedAt: time.Now()},
		{Key: "waha_base_url", Value: "http://waha:3000", UpdatedAt: time.Now()},
		{Key: "waha_session_name", Value: "default", UpdatedAt: time.Now()},
		{Key: "whatsapp_provider", Value: "waha", UpdatedAt: time.Now()},
		{Key: "appshd_base_url", Value: "", UpdatedAt: time.Now()},
		{Key: "appshd_api_key", Value: "", UpdatedAt: time.Now()},
		{Key: "appshd_client_id", Value: "", UpdatedAt: time.Now()},
		{Key: "appshd_sender_id_wa", Value: "", UpdatedAt: time.Now()},
		{Key: "appshd_dealer_template_code", Value: "", UpdatedAt: time.Now()},
		{Key: "appshd_customer_template_code", Value: "", UpdatedAt: time.Now()},
		{Key: "auto_assign_enabled", Value: "false", UpdatedAt: time.Now()},
	}
	for i := range settings {
		var existing Settings
		if db.Where("key = ?", settings[i].Key).First(&existing).Error == nil {
			continue
		}
		db.Create(&settings[i])
	}

	log.Println("seeded settings")
}

func seedTypeformTrx(db *gorm.DB) {
	var count int64
	db.Model(&TypeformTrx{}).Count(&count)
	if count > 0 {
		return
	}

	for i := 0; i < 3; i++ {
		submittedAt := time.Now().Add(-time.Duration((i+1)*6) * time.Hour)
		payload := JSONB{
			"event_id": fmt.Sprintf("evt_seed_%03d", i+1),
			"form_id":  "typeform-demo-form",
			"form_response": map[string]any{
				"form_id":      "typeform-demo-form",
				"token":        fmt.Sprintf("resp_seed_%03d", i+1),
				"submitted_at": submittedAt.Format(time.RFC3339),
				"answers": []map[string]any{
					{"type": "email", "email": fmt.Sprintf("seed%02d@example.com", i+1)},
				},
			},
		}
		db.Create(&TypeformTrx{
			FormID:      "typeform-demo-form",
			Payload:     payload,
			Status:      "processed",
			CreatedAt:   submittedAt,
			ProcessedAt: timePtr(submittedAt.Add(5 * time.Minute)),
		})
	}

	log.Println("seeded typeform_trx")
}

func stringPtr(v string) *string { return &v }

func timePtr(v time.Time) *time.Time { return &v }
