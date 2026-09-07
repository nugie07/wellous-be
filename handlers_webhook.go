package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type WebhookHandler struct {
	db  *gorm.DB
	cfg Config
}

func newWebhookHandler(db *gorm.DB, cfg Config) *WebhookHandler {
	return &WebhookHandler{db: db, cfg: cfg}
}

type typeformWebhookPayload struct {
	EventType    string `json:"event_type"`
	FormID       string `json:"form_id"`
	FormResponse struct {
		FormID     string `json:"form_id"`
		Definition struct {
			Fields []struct {
				Ref   string `json:"ref"`
				Title string `json:"title"`
			} `json:"fields"`
		} `json:"definition"`
		Hidden struct {
			Product   string `json:"product"`
			UTMSource string `json:"utm_source"`
			UTMMedium string `json:"utm_medium"`
		} `json:"hidden"`
		Answers []struct {
			Type        string `json:"type"`
			Text        string `json:"text,omitempty"`
			Email       string `json:"email,omitempty"`
			PhoneNumber string `json:"phone_number,omitempty"`
			Boolean     bool   `json:"boolean,omitempty"`
			Url         string `json:"url,omitempty"`
			Field       struct {
				Ref string `json:"ref"`
			} `json:"field"`
			Choice struct {
				Label string `json:"label"`
			} `json:"choice,omitempty"`
		} `json:"answers"`
	} `json:"form_response"`
}

func yesNo(value bool) string {
	if value {
		return "Ya"
	}
	return "Tidak"
}

func canonicalTypeformField(ref string, titles map[string]string) string {
	candidate := strings.TrimSpace(strings.ToLower(ref))
	switch candidate {
	case "name", "phone", "email", "city", "information", "vendor_phone", "ig_tiktok", "voucher_code", "purchased", "terms_accepted", "remark", "utm_source", "utm_medium":
		return candidate
	}

	title := strings.TrimSpace(strings.ToLower(titles[ref]))
	title = strings.ReplaceAll(title, "*", "")

	if strings.Contains(title, "nama lengkap") || strings.Contains(title, "nama kamu") || title == "nama" || strings.Contains(title, "nama") {
		return "name"
	}
	if strings.Contains(title, "nomor telepon") {
		return "phone"
	}
	if strings.Contains(title, "alamat email") {
		return "email"
	}
	if strings.Contains(title, "kota tempat tinggal") {
		return "city"
	}
	if strings.Contains(title, "informasi yang") {
		return "information"
	}
	if strings.Contains(title, "nomor whatsapp dealer") {
		return "vendor_phone"
	}
	if strings.Contains(title, "instagram") || strings.Contains(title, "tiktok") {
		return "ig_tiktok"
	}
	if strings.Contains(title, "kode voucher") {
		return "voucher_code"
	}
	if strings.Contains(title, "pernah membeli") {
		return "purchased"
	}
	if strings.Contains(title, "syarat dan ketentuan") {
		return "terms_accepted"
	}

	return candidate
}

func extractTypeformFormID(payload JSONB) string {
	if id, ok := payload["form_id"].(string); ok {
		return strings.TrimSpace(id)
	}
	if formResponse, ok := payload["form_response"].(map[string]any); ok {
		if id, ok := formResponse["form_id"].(string); ok {
			return strings.TrimSpace(id)
		}
	}
	if form, ok := payload["form"].(map[string]any); ok {
		if id, ok := form["id"].(string); ok {
			return strings.TrimSpace(id)
		}
	}
	return ""
}

func findProductByTypeformID(db *gorm.DB, typeformID string) (*Product, error) {
	typeformID = strings.TrimSpace(typeformID)
	if typeformID == "" {
		return nil, nil
	}

	var product Product
	if err := db.Where("typeform_id = ?", typeformID).First(&product).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &product, nil
}

func findProductByID(db *gorm.DB, productID string) (*Product, error) {
	productID = strings.TrimSpace(productID)
	if productID == "" {
		return nil, nil
	}

	var product Product
	if err := db.Where("id = ?", productID).First(&product).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &product, nil
}

func resolveLeadProductIDFromTypeform(db *gorm.DB, formID, hiddenProductID string) (string, string, error) {
	formProduct, err := findProductByTypeformID(db, formID)
	if err != nil {
		return "", "", err
	}

	hiddenProduct, err := findProductByID(db, hiddenProductID)
	if err != nil {
		return "", "", err
	}

	if formProduct != nil {
		if strings.TrimSpace(hiddenProductID) != "" && hiddenProduct != nil && hiddenProduct.ID != formProduct.ID {
			return "", "typeform form_id conflicts with hidden product", nil
		}
		return formProduct.ID, "", nil
	}

	if hiddenProduct != nil {
		return hiddenProduct.ID, "", nil
	}

	if strings.TrimSpace(hiddenProductID) != "" {
		return "", "hidden product does not match any product", nil
	}

	return "", "unable to resolve product from form_id or hidden product", nil
}

func buildLeadFromTypeform(db *gorm.DB, payload typeformWebhookPayload, productID string) (Lead, error) {
	fieldTitles := make(map[string]string, len(payload.FormResponse.Definition.Fields))
	for _, field := range payload.FormResponse.Definition.Fields {
		fieldTitles[field.Ref] = field.Title
	}

	nextID, err := NextLeadID(db)
	if err != nil {
		log.Printf("typeform webhook: nextLeadID err: %v", err)
		return Lead{}, err
	}
	lead := Lead{
		LeadID:    nextID,
		ProductID: strings.TrimSpace(productID),
		Status:    "Unassigned",
		UTMSource: strings.TrimSpace(payload.FormResponse.Hidden.UTMSource),
		UTMMedium: strings.TrimSpace(payload.FormResponse.Hidden.UTMMedium),
	}

	for _, answer := range payload.FormResponse.Answers {
		switch canonicalTypeformField(answer.Field.Ref, fieldTitles) {
		case "name":
			lead.Name = strings.TrimSpace(answer.Text)
		case "phone":
			lead.Phone = strings.TrimSpace(answer.PhoneNumber)
		case "email":
			lead.Email = strings.TrimSpace(answer.Email)
		case "city":
			if choice := strings.TrimSpace(answer.Choice.Label); choice != "" {
				lead.City = choice
			} else {
				lead.City = strings.TrimSpace(answer.Text)
			}
		case "information":
			if choice := strings.TrimSpace(answer.Choice.Label); choice != "" {
				lead.Information = choice
			} else {
				lead.Information = strings.TrimSpace(answer.Text)
			}
		case "vendor_phone":
			lead.VendorPhone = strings.TrimSpace(answer.PhoneNumber)
			if lead.VendorPhone == "" {
				lead.VendorPhone = strings.TrimSpace(answer.Text)
			}
		case "ig_tiktok":
			if answer.Url != "" {
				lead.IgTiktok = strings.TrimSpace(answer.Url)
			} else {
				lead.IgTiktok = strings.TrimSpace(answer.Text)
			}
		case "voucher_code":
			lead.VoucherCode = strings.TrimSpace(answer.Text)
		case "purchased":
			if choice := strings.TrimSpace(answer.Choice.Label); choice != "" {
				lead.Purchased = choice
			} else {
				lead.Purchased = yesNo(answer.Boolean)
			}
		case "terms_accepted":
			lead.TermsAccepted = yesNo(answer.Boolean)
		case "remark":
			lead.Remark = strings.TrimSpace(answer.Text)
		case "utm_source":
			if lead.UTMSource == "" {
				lead.UTMSource = strings.TrimSpace(answer.Text)
			}
		case "utm_medium":
			if lead.UTMMedium == "" {
				lead.UTMMedium = strings.TrimSpace(answer.Text)
			}
		case "submitted_at":
			if lead.Remark == "" {
				lead.Remark = strings.TrimSpace(answer.Text)
			}
		}
	}

	return lead, nil
}

func markTypeformTrxFailed(db *gorm.DB, trx TypeformTrx, reason string) {
	now := time.Now()
	updates := map[string]any{
		"status":       "failed",
		"processed_at": &now,
	}
	if err := db.Model(&trx).Updates(updates).Error; err != nil {
		log.Printf("typeform webhook update failed trx_id=%s err=%v", trx.ID, err)
	}
	if reason != "" {
		log.Printf("typeform webhook failed trx_id=%s reason=%s", trx.ID, reason)
	}
}

// Typeform receives POST from Typeform (legacy global secret). Prefer per-product URL.
func (h *WebhookHandler) Typeform(c *gin.Context) {
	if !validateGlobalTypeformWebhookSecret(c, h.cfg.WebhookTypeformSecret) {
		if strings.TrimSpace(h.cfg.WebhookTypeformSecret) != "" {
			secret := webhookSecretFromRequest(c)
			if secret == "" {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Missing webhook secret"})
			} else {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid webhook secret"})
			}
			return
		}
	}

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid body"})
		return
	}

	h.handleTypeformPayload(c, body, nil)
}

// TypeformForProduct receives POST for a specific product webhook URL.
func (h *WebhookHandler) TypeformForProduct(c *gin.Context) {
	productID := strings.TrimSpace(c.Param("product_id"))
	if productID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing product id"})
		return
	}

	var product Product
	if err := h.db.First(&product, "id = ?", productID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Product not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
		return
	}

	if strings.TrimSpace(product.TypeformWebhookSecret) == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Product webhook secret is not configured"})
		return
	}
	if !validateProductTypeformWebhookSecret(c, product.TypeformWebhookSecret) {
		secret := webhookSecretFromRequest(c)
		if secret == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Missing webhook secret"})
		} else {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid webhook secret"})
		}
		return
	}

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid body"})
		return
	}

	h.handleTypeformPayload(c, body, &product)
}

func (h *WebhookHandler) handleTypeformPayload(c *gin.Context, body []byte, forcedProduct *Product) {
	var payload JSONB
	if err := json.Unmarshal(body, &payload); err != nil {
		payload = JSONB{"raw": string(body)}
	}
	if payload == nil {
		payload = JSONB{}
	}

	formID := extractTypeformFormID(payload)
	storedFormID := formID
	if storedFormID == "" {
		storedFormID = "unknown"
	}

	trx := TypeformTrx{
		FormID:  storedFormID,
		Payload: payload,
		Status:  "pending",
	}
	if err := h.db.Create(&trx).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to store webhook"})
		return
	}

	var webhookPayload typeformWebhookPayload
	if err := json.Unmarshal(body, &webhookPayload); err != nil {
		markTypeformTrxFailed(h.db, trx, "invalid typeform webhook payload")
		c.JSON(http.StatusOK, gin.H{"received": true, "id": trx.ID, "status": "failed"})
		return
	}

	var resolvedProductID string
	var failureReason string
	var err error

	if forcedProduct != nil {
		resolvedProductID = forcedProduct.ID
		if strings.TrimSpace(forcedProduct.TypeformID) != "" && formID != "" && formID != strings.TrimSpace(forcedProduct.TypeformID) {
			failureReason = "typeform form_id does not match product typeform_id"
		}
	} else {
		resolvedProductID, failureReason, err = resolveLeadProductIDFromTypeform(h.db, formID, webhookPayload.FormResponse.Hidden.Product)
		if err != nil {
			markTypeformTrxFailed(h.db, trx, "failed to resolve product")
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to resolve product"})
			return
		}
	}

	if failureReason != "" {
		markTypeformTrxFailed(h.db, trx, failureReason)
		c.JSON(http.StatusOK, gin.H{"received": true, "id": trx.ID, "status": "failed"})
		return
	}

	lead, err := buildLeadFromTypeform(h.db, webhookPayload, resolvedProductID)
	if err != nil {
		markTypeformTrxFailed(h.db, trx, "failed to generate lead_id")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate lead_id"})
		return
	}
	if lead.ProductID == "" || lead.Name == "" {
		markTypeformTrxFailed(h.db, trx, "missing required lead fields")
		c.JSON(http.StatusOK, gin.H{"received": true, "id": trx.ID, "status": "failed"})
		return
	}

	// Cek nomor WA valid via WAHA /api/contacts/check-exists. Jika tidak valid, masuk Unassigned + remark.
	// Gate ini WAHA-spesifik — dilewati saat provider aktif = waba.
	if strings.TrimSpace(lead.Phone) != "" {
		provider := activeWhatsAppProvider(h.db)
		if provider == "waha" && !CheckNumberExists(h.db, lead.Phone) {
			lead.Remark = "Nomer Whatsapp Tidak Valid"
		} else if provider == "waba" && !CheckWabaNumberExists(lead.Phone) {
			lead.Remark = "Nomer Whatsapp Tidak Valid"
		}
	}

	if err := h.db.Create(&lead).Error; err != nil {
		markTypeformTrxFailed(h.db, trx, "failed to insert lead")
		log.Printf("typeform webhook insert lead failed: trx_id=%s err=%v", trx.ID, err)
		c.JSON(http.StatusOK, gin.H{
			"received": true,
			"id":       trx.ID,
			"status":   "failed",
		})
		return
	}

	now := time.Now()
	if err := h.db.Model(&trx).Updates(map[string]any{
		"status":       "processed",
		"processed_at": &now,
	}).Error; err != nil {
		log.Printf("typeform webhook update trx failed: trx_id=%s err=%v", trx.ID, err)
	}

	c.JSON(http.StatusOK, gin.H{
		"received":   true,
		"id":         trx.ID,
		"status":     "processed",
		"lead_id":    lead.LeadID,
		"product_id": lead.ProductID,
	})
}

// WAHA incoming message webhook: when user taps "Terima Kasih" or "Konfirm", set message_log.confirmation_at.
// WAHA format: { "event": "message", "payload": { "body": "...", "replyTo": "id_pesan_yang_dibalas" } }.
// Juga terima format flat: quotedMessageId/quotedMsgId + body/text.
func (h *WebhookHandler) WAHAIncoming(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid body"})
		return
	}
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		c.JSON(http.StatusOK, gin.H{"ok": true})
		return
	}
	// WAHA mengirim nested: payload.replyTo = id pesan yang dibalas, payload.body = teks
	inner, _ := payload["payload"].(map[string]any)
	quotedID, _ := payload["quotedMessageId"].(string)
	if quotedID == "" {
		quotedID, _ = payload["quotedMsgId"].(string)
	}
	if quotedID == "" && inner != nil {
		if id, ok := inner["replyTo"].(string); ok && id != "" {
			quotedID = id
		}
	}
	msgBody, _ := payload["body"].(string)
	if msgBody == "" {
		msgBody, _ = payload["text"].(string)
	}
	if msgBody == "" && inner != nil {
		msgBody, _ = inner["body"].(string)
		if msgBody == "" {
			msgBody, _ = inner["text"].(string)
		}
	}
	msgBody = strings.TrimSpace(strings.ToLower(msgBody))
	if quotedID == "" || (msgBody != "terima kasih" && msgBody != "konfirm") {
		log.Printf("[waha-incoming] skip: quotedID=%q body=%q", quotedID, msgBody)
		c.JSON(http.StatusOK, gin.H{"ok": true})
		return
	}
	now := time.Now()
	// Cocokkan dengan provider_message_id (id dari WAHA saat kita kirim). WAHA bisa pakai format false_xxx@c.us_yyy.
	res := h.db.Model(&MessageLog{}).Where("provider_message_id = ?", quotedID).Update("confirmation_at", &now)
	if res.RowsAffected == 0 {
		// Coba variasi id (WAHA kadang pakai false_ atau true_ prefix)
		altID := strings.TrimPrefix(strings.TrimPrefix(quotedID, "true_"), "false_")
		if altID != quotedID {
			res = h.db.Model(&MessageLog{}).Where("provider_message_id = ?", altID).Update("confirmation_at", &now)
		}
	}
	if res.RowsAffected > 0 {
		log.Printf("[waha-incoming] confirmation_at set quotedID=%s body=%s rows=%d", quotedID, msgBody, res.RowsAffected)
	} else {
		log.Printf("[waha-incoming] no message_log match for quotedID=%s (check provider_message_id)", quotedID)
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
