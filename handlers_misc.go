package main

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Products
type ProductsHandler struct {
	db  *gorm.DB
	cfg Config
}

func newProductsHandler(db *gorm.DB, cfg Config) *ProductsHandler {
	return &ProductsHandler{db: db, cfg: cfg}
}

func (h *ProductsHandler) productToResp(p Product) gin.H {
	return gin.H{
		"id":                        p.ID,
		"name":                      p.Name,
		"color_hex":                 p.ColorHex,
		"typeform_id":               p.TypeformID,
		"typeform_webhook_url":      buildTypeformWebhookURL(h.cfg, p.ID, p.TypeformWebhookSecret),
		"message_template":          p.MessageTemplate,
		"dealer_message_template":   p.DealerMessageTemplate,
		"customer_message_template": p.CustomerMessageTemplate,
		"dealer_template_code":      p.DealerTemplateCode,
		"customer_template_code":    p.CustomerTemplateCode,
		"created_at":                p.CreatedAt,
	}
}

func (h *ProductsHandler) List(c *gin.Context) {
	var products []Product
	h.db.Order("id").Find(&products)
	list := make([]gin.H, 0, len(products))
	for _, p := range products {
		list = append(list, h.productToResp(p))
	}
	success(c, gin.H{"data": list})
}

func (h *ProductsHandler) Create(c *gin.Context) {
	var body struct {
		ID                      string `json:"id" binding:"required"`
		Name                    string `json:"name" binding:"required"`
		ColorHex                string `json:"color_hex"`
		TypeformID              string `json:"typeform_id"`
		MessageTemplate         string `json:"message_template"`
		DealerMessageTemplate   string `json:"dealer_message_template"`
		CustomerMessageTemplate string `json:"customer_message_template"`
		DealerTemplateCode      string `json:"dealer_template_code"`
		CustomerTemplateCode    string `json:"customer_template_code"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	if err := ensureUniqueTypeformID(h.db, body.TypeformID, ""); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	var existing Product
	if err := h.db.First(&existing, "id = ?", body.ID).Error; err == nil {
		fail(c, http.StatusBadRequest, "Product id already exists", nil)
		return
	} else if err != nil && err != gorm.ErrRecordNotFound {
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}
	product := Product{
		ID:                      body.ID,
		Name:                    body.Name,
		ColorHex:                body.ColorHex,
		TypeformID:              normalizeOptionalString(body.TypeformID),
		MessageTemplate:         body.MessageTemplate,
		DealerMessageTemplate:   body.DealerMessageTemplate,
		CustomerMessageTemplate: body.CustomerMessageTemplate,
		DealerTemplateCode:      body.DealerTemplateCode,
		CustomerTemplateCode:    body.CustomerTemplateCode,
	}
	if err := h.db.Create(&product).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to create product", err.Error())
		return
	}
	if err := ensureProductWebhookSecret(h.db, &product); err != nil {
		fail(c, http.StatusInternalServerError, "Failed to configure product webhook", err.Error())
		return
	}
	created(c, h.productToResp(product))
}

func (h *ProductsHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var product Product
	if err := h.db.First(&product, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusNotFound, "Product not found", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}
	success(c, h.productToResp(product))
}

func (h *ProductsHandler) Update(c *gin.Context) {
	id := c.Param("id")
	var product Product
	if err := h.db.First(&product, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusNotFound, "Product not found", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}
	originalProductID := product.ID
	var body struct {
		ID                      string  `json:"id"`
		Name                    string  `json:"name"`
		ColorHex                string  `json:"color_hex"`
		TypeformID              *string `json:"typeform_id"`
		MessageTemplate         *string `json:"message_template"`
		DealerMessageTemplate   *string `json:"dealer_message_template"`
		CustomerMessageTemplate *string `json:"customer_message_template"`
		DealerTemplateCode      *string `json:"dealer_template_code"`
		CustomerTemplateCode    *string `json:"customer_template_code"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	if body.ID != "" && body.ID != product.ID {
		var existing Product
		if err := h.db.First(&existing, "id = ?", body.ID).Error; err == nil {
			fail(c, http.StatusBadRequest, "Product id already exists", nil)
			return
		} else if err != nil && err != gorm.ErrRecordNotFound {
			fail(c, http.StatusInternalServerError, "Database error", nil)
			return
		}
		product.ID = body.ID
	}
	if body.TypeformID != nil {
		if err := ensureUniqueTypeformID(h.db, *body.TypeformID, originalProductID); err != nil {
			fail(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
		product.TypeformID = normalizeOptionalString(*body.TypeformID)
	}
	if body.Name != "" {
		product.Name = body.Name
	}
	product.ColorHex = body.ColorHex
	if body.MessageTemplate != nil {
		product.MessageTemplate = *body.MessageTemplate
	}
	if body.DealerMessageTemplate != nil {
		product.DealerMessageTemplate = *body.DealerMessageTemplate
	}
	if body.CustomerMessageTemplate != nil {
		product.CustomerMessageTemplate = *body.CustomerMessageTemplate
	}
	if body.DealerTemplateCode != nil {
		product.DealerTemplateCode = *body.DealerTemplateCode
	}
	if body.CustomerTemplateCode != nil {
		product.CustomerTemplateCode = *body.CustomerTemplateCode
	}
	if err := h.db.Save(&product).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to update product", err.Error())
		return
	}
	if err := ensureProductWebhookSecret(h.db, &product); err != nil {
		fail(c, http.StatusInternalServerError, "Failed to configure product webhook", err.Error())
		return
	}
	success(c, h.productToResp(product))
}

func (h *ProductsHandler) RegenerateTypeformWebhook(c *gin.Context) {
	id := c.Param("id")
	var product Product
	if err := h.db.First(&product, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusNotFound, "Product not found", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}

	product.TypeformWebhookSecret = generateTypeformWebhookSecret()
	if err := h.db.Model(&product).Update("typeform_webhook_secret", product.TypeformWebhookSecret).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to regenerate webhook secret", err.Error())
		return
	}
	success(c, h.productToResp(product))
}

func (h *ProductsHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	if err := h.db.Delete(&Product{}, "id = ?", id).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to delete product", err.Error())
		return
	}
	noContent(c)
}

// Vendors
type VendorsHandler struct {
	db *gorm.DB
}

func newVendorsHandler(db *gorm.DB) *VendorsHandler {
	return &VendorsHandler{db: db}
}

func vendorToResp(v Vendor, productIDs []string) gin.H {
	return gin.H{
		"id":              v.ID,
		"name":            v.Name,
		"code":            v.Code,
		"email":           v.Email,
		"whatsapp_number": v.WhatsappNumber,
		"address":         v.Address,
		"long":            v.Long,
		"lat":             v.Lat,
		"status":          normalizeVendorStatus(v.Status),
		"product_ids":     productIDs,
		"created_at":      v.CreatedAt,
	}
}

func (h *VendorsHandler) List(c *gin.Context) {
	search := strings.TrimSpace(c.Query("search"))
	productID := strings.TrimSpace(c.Query("product_id"))
	status := normalizeVendorStatus(c.Query("status"))
	statusFilter := strings.TrimSpace(c.Query("status"))
	var vendors []Vendor
	q := h.db.Model(&Vendor{})
	if search != "" {
		q = q.Where("name ILIKE ? OR code ILIKE ? OR email ILIKE ? OR whatsapp_number ILIKE ?", "%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}
	if productID != "" {
		q = q.Joins("JOIN vendor_products ON vendor_products.vendor_id = vendors.id").Where("vendor_products.product_id = ?", productID)
	}
	if statusFilter != "" {
		q = q.Where("LOWER(COALESCE(NULLIF(TRIM(status), ''), ?)) = ?", vendorStatusActive, status)
	}
	q.Find(&vendors)

	vendorIDs := make([]string, 0, len(vendors))
	for _, vendor := range vendors {
		vendorIDs = append(vendorIDs, vendor.ID)
	}
	productMap, err := getVendorProductMap(h.db, vendorIDs)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Database error", err.Error())
		return
	}

	list := make([]gin.H, 0, len(vendors))
	for _, v := range vendors {
		list = append(list, vendorToResp(v, productMap[v.ID]))
	}
	success(c, gin.H{"data": list})
}

func (h *VendorsHandler) Create(c *gin.Context) {
	var body struct {
		Name           string   `json:"name" binding:"required"`
		Code           string   `json:"code"`
		Email          string   `json:"email"`
		WhatsappNumber string   `json:"whatsapp_number"`
		Address        string   `json:"address"`
		Long           float64  `json:"long"`
		Lat            float64  `json:"lat"`
		ProductIDs     []string `json:"product_ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	if err := ensureProductsExist(h.db, body.ProductIDs); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}

	v := Vendor{Name: body.Name, Code: body.Code, Email: body.Email, WhatsappNumber: body.WhatsappNumber, Address: body.Address, Long: body.Long, Lat: body.Lat, Status: vendorStatusActive}
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&v).Error; err != nil {
			return err
		}
		return syncVendorProducts(tx, v.ID, body.ProductIDs)
	}); err != nil {
		fail(c, http.StatusInternalServerError, "Failed to create vendor", err.Error())
		return
	}
	productIDs, err := getVendorProductIDs(h.db, v.ID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to load vendor products", err.Error())
		return
	}
	created(c, vendorToResp(v, productIDs))
}

func (h *VendorsHandler) Get(c *gin.Context) {
	id := c.Param("id")
	var v Vendor
	if err := h.db.First(&v, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusNotFound, "Vendor not found", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}
	productIDs, err := getVendorProductIDs(h.db, v.ID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Database error", err.Error())
		return
	}
	success(c, vendorToResp(v, productIDs))
}

func (h *VendorsHandler) Update(c *gin.Context) {
	id := c.Param("id")
	var v Vendor
	if err := h.db.First(&v, "id = ?", id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			fail(c, http.StatusNotFound, "Vendor not found", nil)
			return
		}
		fail(c, http.StatusInternalServerError, "Database error", nil)
		return
	}
	var body struct {
		Name           string    `json:"name"`
		Code           string    `json:"code"`
		Email          string    `json:"email"`
		WhatsappNumber string    `json:"whatsapp_number"`
		Address        string    `json:"address"`
		Long           float64   `json:"long"`
		Lat            float64   `json:"lat"`
		Status         string    `json:"status"`
		ProductIDs     *[]string `json:"product_ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	if body.ProductIDs != nil {
		if err := ensureProductsExist(h.db, *body.ProductIDs); err != nil {
			fail(c, http.StatusBadRequest, "Validation failed", err.Error())
			return
		}
	}
	if body.Name != "" {
		v.Name = body.Name
	}
	v.Code = body.Code
	v.Email = body.Email
	v.WhatsappNumber = body.WhatsappNumber
	v.Address = body.Address
	v.Long = body.Long
	v.Lat = body.Lat
	if strings.TrimSpace(body.Status) != "" {
		v.Status = normalizeVendorStatus(body.Status)
	} else {
		v.Status = normalizeVendorStatus(v.Status)
	}

	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&v).Error; err != nil {
			return err
		}
		if body.ProductIDs != nil {
			if err := syncVendorProducts(tx, v.ID, *body.ProductIDs); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		fail(c, http.StatusInternalServerError, "Failed to update", err.Error())
		return
	}
	productIDs, err := getVendorProductIDs(h.db, v.ID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "Failed to load vendor products", err.Error())
		return
	}
	success(c, vendorToResp(v, productIDs))
}

func (h *VendorsHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	if err := h.db.Delete(&Vendor{}, "id = ?", id).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to delete", err.Error())
		return
	}
	noContent(c)
}

func (h *VendorsHandler) Suspend(c *gin.Context) {
	h.setVendorsStatus(c, vendorStatusSuspended)
}

func (h *VendorsHandler) Unsuspend(c *gin.Context) {
	h.setVendorsStatus(c, vendorStatusActive)
}

func (h *VendorsHandler) setVendorsStatus(c *gin.Context, status string) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	ids := normalizeStringList(body.IDs)
	if len(ids) == 0 {
		fail(c, http.StatusBadRequest, "ids array is required and must not be empty", nil)
		return
	}

	result := h.db.Model(&Vendor{}).Where("id IN ?", ids).Update("status", status)
	if result.Error != nil {
		fail(c, http.StatusInternalServerError, "Failed to update vendor status", result.Error.Error())
		return
	}

	success(c, gin.H{
		"status":  status,
		"ids":     ids,
		"updated": result.RowsAffected,
	})
}

// VendorConfig
type VendorConfigHandler struct {
	db *gorm.DB
}

func newVendorConfigHandler(db *gorm.DB) *VendorConfigHandler {
	return &VendorConfigHandler{db: db}
}

func (h *VendorConfigHandler) Get(c *gin.Context) {
	var vc VendorConfig
	if err := h.db.FirstOrCreate(&vc, VendorConfig{ID: "default", DistributionType: "by_alphabet"}).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to get config", err.Error())
		return
	}
	success(c, gin.H{"distribution_type": vc.DistributionType})
}

func (h *VendorConfigHandler) Update(c *gin.Context) {
	if currentUserRole(c) != "Admin" {
		fail(c, http.StatusForbidden, "Admin required", nil)
		return
	}
	var body struct {
		DistributionType string `json:"distribution_type" binding:"required,oneof=by_alphabet by_performance"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	var vc VendorConfig
	if err := h.db.FirstOrCreate(&vc, VendorConfig{ID: "default"}).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to get config", err.Error())
		return
	}
	vc.DistributionType = body.DistributionType
	if err := h.db.Save(&vc).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to update", err.Error())
		return
	}
	success(c, gin.H{"distribution_type": vc.DistributionType})
}

// LeadTrx
type LeadTrxHandler struct {
	db *gorm.DB
}

func newLeadTrxHandler(db *gorm.DB) *LeadTrxHandler {
	return &LeadTrxHandler{db: db}
}

func (h *LeadTrxHandler) List(c *gin.Context) {
	leadID := c.Query("lead_id")
	vendorID := c.Query("vendor_id")
	var list []LeadTrx
	q := h.db.Model(&LeadTrx{})
	if leadID != "" {
		q = q.Where("lead_id = ?", leadID)
	}
	if vendorID != "" {
		q = q.Where("vendor_id = ?", vendorID)
	}
	q.Order("assigned_timestamp DESC").Find(&list)
	out := make([]gin.H, 0, len(list))
	for _, t := range list {
		var v Vendor
		h.db.First(&v, t.VendorID)
		out = append(out, gin.H{
			"id":                  t.ID,
			"lead_id":             t.LeadID,
			"vendor_id":           t.VendorID,
			"vendor":              gin.H{"id": v.ID, "name": v.Name},
			"assigned_timestamp":  t.AssignedTimestamp,
			"assigned_by_user_id": t.AssignedByUserID,
		})
	}
	success(c, gin.H{"data": out})
}

// MessageLogs
type MessageLogsHandler struct {
	db *gorm.DB
}

func newMessageLogsHandler(db *gorm.DB) *MessageLogsHandler {
	return &MessageLogsHandler{db: db}
}

func (h *MessageLogsHandler) List(c *gin.Context) {
	status := c.Query("status")
	recipientType := c.Query("recipient_type")
	provider := c.Query("provider")
	leadID := c.Query("lead_id")
	page := 1
	perPage := 50
	if p := c.Query("page"); p != "" {
		if v := 0; len(p) > 0 {
			for _, ch := range p {
				if ch >= '0' && ch <= '9' {
					v = v*10 + int(ch-'0')
				}
			}
			if v > 0 {
				page = v
			}
		}
	}

	q := h.db.Model(&MessageLog{})
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if recipientType != "" {
		q = q.Where("recipient_type = ?", recipientType)
	}
	if provider != "" {
		q = q.Where("provider = ?", provider)
	}
	if leadID != "" {
		q = q.Where("lead_id = ?", leadID)
	}

	var total int64
	q.Count(&total)

	var logs []MessageLog
	q.Order("created_at DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&logs)

	// Build vendor name map for the fetched logs
	vendorIDs := []string{}
	for _, l := range logs {
		if l.VendorID != nil && *l.VendorID != "" {
			vendorIDs = append(vendorIDs, *l.VendorID)
		}
	}
	vendorMap := map[string]string{}
	if len(vendorIDs) > 0 {
		var vendors []Vendor
		h.db.Where("id IN ?", vendorIDs).Find(&vendors)
		for _, v := range vendors {
			vendorMap[v.ID] = v.Name
		}
	}

	out := make([]gin.H, 0, len(logs))
	for _, l := range logs {
		vendorName := ""
		if l.VendorID != nil {
			vendorName = vendorMap[*l.VendorID]
		}
		out = append(out, gin.H{
			"id":                  l.ID,
			"lead_id":             l.LeadID,
			"vendor_id":           l.VendorID,
			"vendor_name":         vendorName,
			"recipient_type":      l.RecipientType,
			"recipient_number":    l.RecipientNumber,
			"provider":            l.Provider,
			"status":              l.Status,
			"message_body":        l.MessageBody,
			"provider_message_id": l.ProviderMessageID,
			"error_message":       l.ErrorMessage,
			"sent_at":             l.SentAt,
			"confirmation_at":     l.ConfirmationAt,
			"created_at":          l.CreatedAt,
		})
	}
	success(c, gin.H{
		"data": out,
		"meta": gin.H{"current_page": page, "per_page": perPage, "total": total},
	})
}

// Notifications
type NotificationsHandler struct {
	db *gorm.DB
}

func newNotificationsHandler(db *gorm.DB) *NotificationsHandler {
	return &NotificationsHandler{db: db}
}

func (h *NotificationsHandler) List(c *gin.Context) {
	page := 1
	perPage := 10
	userID := currentUserID(c)
	var list []Notification
	q := h.db.Model(&Notification{})
	if userID != "" {
		q = q.Where("user_id = ?", userID)
	}
	var total int64
	q.Count(&total)
	q.Order("created_at DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&list)
	out := make([]gin.H, 0, len(list))
	for _, n := range list {
		out = append(out, gin.H{"id": n.ID, "type": n.Type, "title": n.Title, "message": n.Message, "lead_id": n.LeadID, "created_at": n.CreatedAt, "read": n.Read})
	}
	success(c, gin.H{"data": out, "meta": gin.H{"current_page": page, "per_page": perPage, "total": total}})
}

func (h *NotificationsHandler) MarkRead(c *gin.Context) {
	id := c.Param("id")
	if err := h.db.Model(&Notification{}).Where("id = ?", id).Update("read", true).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to update", err.Error())
		return
	}
	success(c, gin.H{"id": id, "read": true})
}

// Settings
type SettingsHandler struct {
	db *gorm.DB
}

func newSettingsHandler(db *gorm.DB) *SettingsHandler {
	return &SettingsHandler{db: db}
}

func (h *SettingsHandler) Get(c *gin.Context) {
	if currentUserRole(c) != "Admin" {
		fail(c, http.StatusForbidden, "Admin required", nil)
		return
	}
	keys := c.Query("keys")
	if keys == "" {
		success(c, gin.H{})
		return
	}
	out := gin.H{}
	for _, k := range strings.Split(keys, ",") {
		k = strings.TrimSpace(k)
		var s Settings
		if h.db.Where("key = ?", k).First(&s).Error == nil {
			out[k] = s.Value
		} else {
			out[k] = nil
		}
	}
	success(c, out)
}

func (h *SettingsHandler) Update(c *gin.Context) {
	if currentUserRole(c) != "Admin" {
		fail(c, http.StatusForbidden, "Admin required", nil)
		return
	}
	key := c.Param("key")
	var body struct {
		Value string `json:"value" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	var s Settings
	if err := h.db.FirstOrCreate(&s, Settings{Key: key}).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to get setting", err.Error())
		return
	}
	s.Value = body.Value
	if err := h.db.Save(&s).Error; err != nil {
		fail(c, http.StatusInternalServerError, "Failed to update", err.Error())
		return
	}
	success(c, gin.H{"key": key, "updated": true})
}

// EmailTestHandler sends a test email via Gmail settings.
type EmailTestHandler struct {
	db *gorm.DB
}

func newEmailTestHandler(db *gorm.DB) *EmailTestHandler {
	return &EmailTestHandler{db: db}
}

func (h *EmailTestHandler) SendTest(c *gin.Context) {
	if currentUserRole(c) != "Admin" {
		fail(c, http.StatusForbidden, "Admin required", nil)
		return
	}
	var body struct {
		To string `json:"to" binding:"required,email"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		fail(c, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}
	subject := "Test Email - Wellous"
	bodyPlain := "Ini adalah email percobaan dari Wellous.\n\nJika Anda menerima email ini, konfigurasi Gmail (Alamat Gmail + App Password) berhasil.\n\n— Wellous"
	if err := SendEmailGmail(h.db, body.To, subject, bodyPlain); err != nil {
		fail(c, http.StatusBadRequest, "Gagal mengirim email: "+err.Error(), nil)
		return
	}
	success(c, gin.H{"message": "Test email sent to " + body.To})
}
