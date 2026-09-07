package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var rrMutex sync.Mutex
var rrIndex = map[string]int{}

func getNextVendorID(db *gorm.DB, productID string) string {
	vendors, _ := eligibleAssignableVendorsForProduct(db, productID)
	if len(vendors) == 0 {
		return ""
	}
	rrMutex.Lock()
	defer rrMutex.Unlock()
	idx := rrIndex[productID] % len(vendors)
	rrIndex[productID] = idx + 1
	return vendors[idx].ID
}

type LeadsHandler struct {
	db *gorm.DB
}

func newLeadsHandler(db *gorm.DB) *LeadsHandler {
	return &LeadsHandler{db: db}
}

func parseLeadListDateParam(value string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", strings.TrimSpace(value), time.Local)
}

func (h *LeadsHandler) List(c *gin.Context) {
	status := c.Query("status")
	productID := c.Query("product_id")
	dateFrom := strings.TrimSpace(c.Query("date_from"))
	dateTo := strings.TrimSpace(c.Query("date_to"))
	list := strings.TrimSpace(c.Query("list")) // "unassigned" = Unassigned + remark null/empty; "failed" = Unassigned + remark not null
	search := strings.TrimSpace(c.Query("search"))
	page := 1
	perPage := 10

	var leads []Lead
	q := h.db.Model(&Lead{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if productID != "" {
		q = q.Where("product_id = ?", productID)
	}
	if dateFrom != "" {
		parsed, err := parseLeadListDateParam(dateFrom)
		if err != nil {
			fail(c, http.StatusBadRequest, "Validation failed", "date_from must use YYYY-MM-DD format")
			return
		}
		q = q.Where("created_at >= ?", parsed)
	}
	if dateTo != "" {
		parsed, err := parseLeadListDateParam(dateTo)
		if err != nil {
			fail(c, http.StatusBadRequest, "Validation failed", "date_to must use YYYY-MM-DD format")
			return
		}
		q = q.Where("created_at < ?", parsed.AddDate(0, 0, 1))
	}
	switch list {
	case "unassigned":
		q = q.Where("status = ?", "Unassigned").Where("(remark IS NULL OR TRIM(COALESCE(remark, '')) = '')")
	case "failed":
		q = q.Where("status = ?", "Unassigned").Where("remark IS NOT NULL AND TRIM(remark) != ''")
	}
	if search != "" {
		q = q.Where("name ILIKE ? OR email ILIKE ? OR phone ILIKE ? OR lead_id ILIKE ? OR city ILIKE ?",
			"%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}
	var total int64
	q.Count(&total)
	q.Order("created_at DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&leads)

	var leadIDs []string
	for _, l := range leads {
		if l.Status == "Assigned" {
			leadIDs = append(leadIDs, l.LeadID)
		}
	}

	vendorMap := make(map[string]*Vendor)
	var trxMap map[string]LeadTrx
	if len(leadIDs) > 0 {
		var trxs []LeadTrx
		h.db.Where("lead_id IN ?", leadIDs).Order("assigned_timestamp DESC").Find(&trxs)
		trxMap = make(map[string]LeadTrx)
		var vendorIDs []string
		for _, t := range trxs {
			if _, exists := trxMap[t.LeadID]; !exists {
				trxMap[t.LeadID] = t
				vendorIDs = append(vendorIDs, t.VendorID)
			}
		}

		if len(vendorIDs) > 0 {
			var vendors []Vendor
			h.db.Where("id IN ?", vendorIDs).Find(&vendors)
			for i := range vendors {
				vendorMap[vendors[i].ID] = &vendors[i]
			}
		}
	}

	dataList := make([]gin.H, 0, len(leads))
	for _, l := range leads {
		var v *Vendor
		if t, ok := trxMap[l.LeadID]; ok {
			v = vendorMap[t.VendorID]
		}
		dataList = append(dataList, leadToResp(l, v))
	}
	success(c, gin.H{
		"data": dataList,
		"meta": gin.H{"current_page": page, "per_page": perPage, "total": total},
	})
}

func leadToResp(l Lead, vendor *Vendor) gin.H {
	resp := gin.H{
		"id":             l.ID,
		"lead_id":        l.LeadID,
		"product_id":     l.ProductID,
		"status":         l.Status,
		"name":           l.Name,
		"phone":          l.Phone,
		"email":          l.Email,
		"ig_tiktok":      l.IgTiktok,
		"vendor_phone":   l.VendorPhone,
		"city":           l.City,
		"information":    l.Information,
		"voucher_code":   l.VoucherCode,
		"utm_source":     l.UTMSource,
		"utm_medium":     l.UTMMedium,
		"purchased":      l.Purchased,
		"terms_accepted": l.TermsAccepted,
		"remark":         l.Remark,
		"created_at":     l.CreatedAt,
		"updated_at":     l.UpdatedAt,
	}
	if vendor != nil {
		resp["current_vendor"] = gin.H{"id": vendor.ID, "name": vendor.Name}
	}
	return resp
}

func (h *LeadsHandler) Get(c *gin.Context) {
	leadID := c.Param("lead_id")
	var lead Lead
	if err := h.db.Where("lead_id = ?", leadID).First(&lead).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusNotFound, "Lead not found", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}
	var vendor *Vendor
	var lastTrx LeadTrx
	if h.db.Where("lead_id = ?", lead.LeadID).Order("assigned_timestamp DESC").First(&lastTrx).Error == nil {
		var v Vendor
		if h.db.First(&v, lastTrx.VendorID).Error == nil {
			vendor = &v
		}
	}
	success(c, leadToResp(lead, vendor))
}

func (h *LeadsHandler) Create(c *gin.Context) {
	var body struct {
		ProductID     string `json:"product_id" binding:"required"`
		Name          string `json:"name" binding:"required"`
		Phone         string `json:"phone"`
		Email         string `json:"email"`
		IgTiktok      string `json:"ig_tiktok"`
		VendorPhone   string `json:"vendor_phone"`
		City          string `json:"city"`
		Information   string `json:"information"`
		VoucherCode   string `json:"voucher_code"`
		UTMSource     string `json:"utm_source"`
		UTMMedium     string `json:"utm_medium"`
		Purchased     string `json:"purchased"`
		TermsAccepted string `json:"terms_accepted"`
		Remark        string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	leadID, nextErr := NextLeadID(h.db)
	if nextErr != nil {
		fail(c, http.StatusInternalServerError, "Failed to generate lead_id", nextErr.Error())
		return
	}
	lead := Lead{
		LeadID:        leadID,
		ProductID:     body.ProductID,
		Status:        "Unassigned",
		Name:          body.Name,
		Phone:         body.Phone,
		Email:         body.Email,
		IgTiktok:      body.IgTiktok,
		VendorPhone:   body.VendorPhone,
		City:          body.City,
		Information:   body.Information,
		VoucherCode:   body.VoucherCode,
		UTMSource:     body.UTMSource,
		UTMMedium:     body.UTMMedium,
		Purchased:     body.Purchased,
		TermsAccepted: body.TermsAccepted,
		Remark:        body.Remark,
	}
	if err := h.db.Create(&lead).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to create lead", err.Error())
		return
	}
	created(c, leadToResp(lead, nil))
}

func (h *LeadsHandler) Update(c *gin.Context) {
	leadID := c.Param("lead_id")
	var lead Lead
	if err := h.db.Where("lead_id = ?", leadID).First(&lead).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusNotFound, "Lead not found", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}
	var body struct {
		Name          string `json:"name"`
		Phone         string `json:"phone"`
		Email         string `json:"email"`
		IgTiktok      string `json:"ig_tiktok"`
		VendorPhone   string `json:"vendor_phone"`
		City          string `json:"city"`
		Information   string `json:"information"`
		VoucherCode   string `json:"voucher_code"`
		UTMSource     string `json:"utm_source"`
		UTMMedium     string `json:"utm_medium"`
		Purchased     string `json:"purchased"`
		TermsAccepted string `json:"terms_accepted"`
		Remark        string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	updates := map[string]any{}
	if body.Name != "" {
		updates["name"] = body.Name
	}
	if body.Phone != "" {
		updates["phone"] = body.Phone
	}
	if body.Email != "" {
		updates["email"] = body.Email
	}
	if body.IgTiktok != "" {
		updates["ig_tiktok"] = body.IgTiktok
	}
	if body.VendorPhone != "" {
		updates["vendor_phone"] = body.VendorPhone
	}
	if body.City != "" {
		updates["city"] = body.City
	}
	if body.Information != "" {
		updates["information"] = body.Information
	}
	if body.VoucherCode != "" {
		updates["voucher_code"] = body.VoucherCode
	}
	if body.UTMSource != "" {
		updates["utm_source"] = body.UTMSource
	}
	if body.UTMMedium != "" {
		updates["utm_medium"] = body.UTMMedium
	}
	if body.Purchased != "" {
		updates["purchased"] = body.Purchased
	}
	if body.TermsAccepted != "" {
		updates["terms_accepted"] = body.TermsAccepted
	}
	if body.Remark != "" {
		updates["remark"] = body.Remark
	}
	if len(updates) > 0 {
		h.db.Model(&lead).Updates(updates)
	}
	success(c, leadToResp(lead, nil))
}

// processAssignment performs a single lead assignment with full idempotency.
// If the lead is already "Assigned" it returns nil without re-sending messages.
func (h *LeadsHandler) processAssignment(leadID, vendorID, userID string) error {
	var lead Lead
	if err := h.db.Where("lead_id = ?", leadID).First(&lead).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("lead not found: %s", leadID)
		}
		return fmt.Errorf("database error looking up lead: %w", err)
	}

	// Idempotency: skip leads that are already assigned to avoid duplicate WA messages.
	// Note: we do NOT re-validate number here; if lead was assigned earlier (e.g. before check was added), it stays Assigned.
	if lead.Status == "Assigned" {
		log.Printf("[assign] lead_id=%s already Assigned, skip (no re-check)", leadID)
		return nil
	}

	var vendor Vendor
	if err := h.db.First(&vendor, "id = ?", vendorID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("vendor not found: %s", vendorID)
		}
		return fmt.Errorf("database error looking up vendor: %w", err)
	}
	if isVendorSuspended(vendor) {
		return fmt.Errorf("vendor %s is suspended", vendorID)
	}
	if strings.TrimSpace(vendor.WhatsappNumber) == "" {
		return fmt.Errorf("vendor %s has no whatsapp_number", vendorID)
	}
	supportsProduct, err := vendorSupportsProduct(h.db, vendorID, lead.ProductID)
	if err != nil {
		return fmt.Errorf("failed to validate vendor product mapping: %w", err)
	}
	if !supportsProduct {
		return fmt.Errorf("vendor %s is not assigned to product %s", vendorID, lead.ProductID)
	}

	// Cek nomor WA customer aktif via WAHA /api/contacts/check-exists. Jika tidak valid, lead tetap Unassigned + remark.
	// Gate ini WAHA-spesifik (AppSHD/WABA tidak punya endpoint setara) — dilewati saat provider aktif = waba.
	leadPhone := strings.TrimSpace(lead.Phone)
	if leadPhone == "" {
		log.Printf("[assign] lead_id=%s phone kosong, skip validasi WAHA (tetap lanjut assign)", leadID)
	} else {
		provider := activeWhatsAppProvider(h.db)
		if provider == "waha" && !CheckNumberExists(h.db, lead.Phone) {
			_ = h.db.Model(&lead).Update("remark", "Nomer Whatsapp Tidak Valid")
			log.Printf("[assign] lead_id=%s ditolak: nomor WA tidak valid/ tidak terdaftar (phone=%s)", leadID, leadPhone)
			return fmt.Errorf("nomor WhatsApp lead tidak valid atau tidak terdaftar: %s", lead.LeadID)
		} else if provider == "waba" && !CheckWabaNumberExists(lead.Phone) {
			_ = h.db.Model(&lead).Update("remark", "Nomer Whatsapp Tidak Valid")
			log.Printf("[assign] lead_id=%s ditolak: nomor WA tidak valid/ tidak terdaftar (phone=%s)", leadID, leadPhone)
			return fmt.Errorf("nomor WhatsApp lead tidak valid atau tidak terdaftar: %s", lead.LeadID)
		}
	}

	now := time.Now()
	trx := LeadTrx{
		LeadID:            lead.LeadID,
		VendorID:          vendorID,
		AssignedTimestamp: now,
	}
	if userID != "" {
		trx.AssignedByUserID = &userID
	}
	if err := h.db.Create(&trx).Error; err != nil {
		return fmt.Errorf("failed to create assignment record: %w", err)
	}
	if err := h.db.Model(&lead).Update("status", "Assigned").Error; err != nil {
		return fmt.Errorf("failed to update lead status: %w", err)
	}

	var product Product
	if err := h.db.First(&product, "id = ?", lead.ProductID).Error; err != nil {
		log.Printf("product lookup failed for assignment messaging: lead_id=%s product_id=%s err=%v", lead.LeadID, lead.ProductID, err)
	}
	sendAssignmentMessages(h.db, lead, vendor, product)
	return nil
}

func (h *LeadsHandler) Assign(c *gin.Context) {
	leadID := c.Param("lead_id")
	var body struct {
		VendorID string `json:"vendor_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}

	var lead Lead
	if err := h.db.Where("lead_id = ?", leadID).First(&lead).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusNotFound, "Lead not found", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}

	// Idempotency: already assigned — return success without re-processing.
	if lead.Status == "Assigned" {
		success(c, gin.H{
			"lead_id":   lead.LeadID,
			"vendor_id": body.VendorID,
			"skipped":   true,
			"message":   "Lead already assigned",
		})
		return
	}

	var vendor Vendor
	if err := h.db.First(&vendor, "id = ?", body.VendorID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusNotFound, "Vendor not found", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}
	if isVendorSuspended(vendor) {
		fail(c, http.StatusBadRequest, "Vendor is suspended and cannot receive leads", nil)
		return
	}
	if strings.TrimSpace(vendor.WhatsappNumber) == "" {
		fail(c, http.StatusBadRequest, "Vendor whatsapp_number is required for assignment", nil)
		return
	}
	supportsProduct, err := vendorSupportsProduct(h.db, body.VendorID, lead.ProductID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to validate vendor product mapping", err.Error())
		return
	}
	if !supportsProduct {
		fail(c, http.StatusBadRequest, "Vendor is not assigned to this product", nil)
		return
	}
	// Validasi nomor WA customer (sama seperti Assign All / processAssignment).
	// Gate ini WAHA-spesifik — dilewati saat provider aktif = waba.
	leadPhone := strings.TrimSpace(lead.Phone)
	if leadPhone != "" {
		provider := activeWhatsAppProvider(h.db)
		if provider == "waha" && !CheckNumberExists(h.db, lead.Phone) {
			_ = h.db.Model(&lead).Update("remark", "Nomer Whatsapp Tidak Valid")
			fail(c, http.StatusBadRequest, "Nomor WhatsApp lead tidak valid atau tidak terdaftar di WA", nil)
			return
		} else if provider == "waba" && !CheckWabaNumberExists(lead.Phone) {
			_ = h.db.Model(&lead).Update("remark", "Nomer Whatsapp Tidak Valid")
			fail(c, http.StatusBadRequest, "Nomor WhatsApp lead tidak valid atau tidak terdaftar di WA", nil)
			return
		}
	}
	userID := currentUserID(c)
	now := time.Now()
	trx := LeadTrx{
		LeadID:            lead.LeadID,
		VendorID:          body.VendorID,
		AssignedTimestamp: now,
	}
	if userID != "" {
		trx.AssignedByUserID = &userID
	}
	if err := h.db.Create(&trx).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to create assignment", err.Error())
		return
	}
	if err := h.db.Model(&lead).Update("status", "Assigned").Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to update lead status", err.Error())
		return
	}
	var product Product
	if err := h.db.First(&product, "id = ?", lead.ProductID).Error; err != nil {
		log.Printf("product lookup failed for assignment messaging: lead_id=%s product_id=%s err=%v", lead.LeadID, lead.ProductID, err)
	}
	sendAssignmentMessages(h.db, lead, vendor, product)
	success(c, gin.H{
		"lead_id":            lead.LeadID,
		"vendor_id":          body.VendorID,
		"assigned_timestamp": now,
		"id":                 trx.ID,
	})
}

// AssignBulk queues a batch of lead assignments and returns a job_id for polling.
// Assignments are processed sequentially in the background to avoid sending
// duplicate WhatsApp messages even if the endpoint is called multiple times.
func (h *LeadsHandler) AssignBulk(c *gin.Context) {
	var body struct {
		Assignments []struct {
			LeadID   string `json:"lead_id"`
			VendorID string `json:"vendor_id"`
		} `json:"assignments"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || len(body.Assignments) == 0 {
		fail(c, http.StatusBadRequest, "assignments array is required and must not be empty", nil)
		return
	}

	userID := currentUserID(c)
	job := newAssignJob(len(body.Assignments))

	go func() {
		for _, a := range body.Assignments {
			vid := a.VendorID
			if vid == "" {
				var lead Lead
				if err := h.db.Where("lead_id = ?", a.LeadID).First(&lead).Error; err == nil {
					vid = getNextVendorID(h.db, lead.ProductID)
				}
			}
			if vid == "" {
				job.increment(true)
				continue
			}
			err := h.processAssignment(a.LeadID, vid, userID)
			if err != nil {
				log.Printf("assign bulk job %s: failed lead_id=%s vendor_id=%s err=%v", job.ID, a.LeadID, vid, err)
			}
			job.increment(err != nil)
		}
		job.complete()
		log.Printf("assign bulk job %s completed: total=%d done=%d failed=%d", job.ID, job.Total, job.Done, job.Failed)
	}()

	success(c, jobToResponse(job))
}

// GetAssignJob returns the current progress of a background assign-bulk job.
func (h *LeadsHandler) GetAssignJob(c *gin.Context) {
	jobID := c.Param("job_id")
	val, ok := globalAssignJobs.Load(jobID)
	if !ok {
		fail(c, http.StatusNotFound, "Job not found", nil)
		return
	}
	job := val.(*AssignJob)
	success(c, jobToResponse(job))
}
