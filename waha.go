package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"
)

type wahaClient struct {
	baseURL string
	apiKey  string
	session string
	client  *http.Client
}

func newWAHAClient(db *gorm.DB) (*wahaClient, error) {
	settings := map[string]string{}
	var rows []Settings
	if err := db.Where("key IN ?", []string{"waha_base_url", "waha_session_name", "waha_api_key", "waha_secret_access_key"}).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		settings[row.Key] = strings.TrimSpace(row.Value)
	}

	baseURL := strings.TrimRight(settings["waha_base_url"], "/")
	session := settings["waha_session_name"]
	apiKey := settings["waha_api_key"]
	if apiKey == "" {
		apiKey = settings["waha_secret_access_key"]
	}

	if baseURL == "" || session == "" {
		return nil, errors.New("waha settings incomplete")
	}

	return &wahaClient{
		baseURL: baseURL,
		apiKey:  apiKey,
		session: session,
		client:  &http.Client{Timeout: 15 * time.Second},
	}, nil
}

func normalizeWAHAChatID(phone string) string {
	re := regexp.MustCompile(`\D`)
	digits := re.ReplaceAllString(phone, "")
	switch {
	case digits == "":
		return ""
	case strings.HasPrefix(digits, "0"):
		digits = "62" + digits[1:]
	case strings.HasPrefix(digits, "8"):
		digits = "62" + digits
	}
	if digits == "" {
		return ""
	}
	return digits + "@c.us"
}

// phoneDigits returns digits only, Indonesian format 62xxxxxxxxxx (no + or @c.us).
func phoneDigits(phone string) string {
	re := regexp.MustCompile(`\D`)
	digits := re.ReplaceAllString(phone, "")
	switch {
	case digits == "":
		return ""
	case strings.HasPrefix(digits, "0"):
		return "62" + digits[1:]
	case strings.HasPrefix(digits, "8"):
		return "62" + digits
	}
	if strings.HasPrefix(digits, "62") {
		return digits
	}
	return digits
}

// CheckNumberExists calls WAHA /api/contacts/check-exists. Returns true only when numberExists is explicitly true; 200 + false = reject.
func CheckNumberExists(db *gorm.DB, phone string) bool {
	client, err := newWAHAClient(db)
	if err != nil {
		log.Printf("[check-exists] waha client err: %v", err)
		return false
	}
	digits := phoneDigits(phone)
	if digits == "" {
		return false
	}
	url := fmt.Sprintf("%s/api/contacts/check-exists?phone=%s&session=%s", client.baseURL, digits, client.session)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	if client.apiKey != "" {
		req.Header.Set("X-Api-Key", client.apiKey)
	}
	resp, err := client.client.Do(req)
	if err != nil {
		log.Printf("[check-exists] request err phone=%s: %v", digits, err)
		return false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	// WAHA returns 200 dengan {"numberExists": false, "chatId": "..."} saat nomor tidak terdaftar. Harus explicit false = reject.
	if resp.StatusCode != http.StatusOK {
		log.Printf("[check-exists] phone=%s status=%d body=%s", digits, resp.StatusCode, string(body))
		return false
	}
	var out struct {
		NumberExists bool `json:"numberExists"`
	}
	if json.Unmarshal(body, &out) != nil {
		log.Printf("[check-exists] phone=%s parse err body=%s", digits, string(body))
		return false
	}
	// Hanya assign bila numberExists benar-benar true. numberExists: false → return false (reject).
	if !out.NumberExists {
		log.Printf("[check-exists] phone=%s numberExists=false → reject", digits)
	}
	return out.NumberExists
}

func normalizeReadablePhone(phone string) string {
	re := regexp.MustCompile(`\D`)
	digits := re.ReplaceAllString(phone, "")
	switch {
	case digits == "":
		return ""
	case strings.HasPrefix(digits, "0"):
		return "+62" + digits[1:]
	case strings.HasPrefix(digits, "62"):
		return "+" + digits
	case strings.HasPrefix(digits, "8"):
		return "+62" + digits
	default:
		return "+" + digits
	}
}

func resolveProductName(lead Lead, product Product) string {
	productName := strings.TrimSpace(product.Name)
	if productName == "" {
		productName = strings.ToUpper(lead.ProductID)
	}
	return productName
}

func resolveAssignmentMessageTemplate(db *gorm.DB, product Product, recipientType string) (string, string) {
	switch recipientType {
	case "dealer":
		if template := strings.TrimSpace(product.DealerMessageTemplate); template != "" {
			return template, "product_dealer_message_template"
		}
	case "customer":
		if template := strings.TrimSpace(product.CustomerMessageTemplate); template != "" {
			return template, "product_customer_message_template"
		}
	}

	if template := strings.TrimSpace(product.MessageTemplate); template != "" {
		return template, "product_universal_message_template"
	}

	template, err := getSettingValue(db, defaultMessageTemplateSettingKey)
	if err != nil {
		log.Printf("failed to load default message template: %v", err)
		return "", ""
	}
	if template != "" {
		return template, "default_universal_message_template"
	}
	return "", ""
}

func renderAssignmentTemplate(template string, lead Lead, product Product, vendor Vendor) string {
	return strings.NewReplacer(
		"{{lead_id}}", lead.LeadID,
		"{{product_id}}", lead.ProductID,
		"{{product_name}}", resolveProductName(lead, product),
		"{{name}}", lead.Name,
		"{{phone}}", normalizeReadablePhone(lead.Phone),
		"{{email}}", lead.Email,
		"{{city}}", lead.City,
		"{{information}}", lead.Information,
		"{{vendor_name}}", vendor.Name,
		"{{vendor_phone}}", normalizeReadablePhone(vendor.WhatsappNumber),
	).Replace(template)
}

func buildDealerAssignedMessage(lead Lead, product Product, vendor Vendor) string {
	productName := resolveProductName(lead, product)
	lines := []string{
		fmt.Sprintf("Selamat siang Bpk/Ibu %s. Berikut kami sampaikan inquiry baru %s untuk segera dihubungi. Terima kasih.", vendor.Name, productName),
		"",
		"Nama: " + lead.Name,
		"Nomor HP: " + normalizeReadablePhone(lead.Phone),
		"Akun Instagram / TikTok: " + lead.IgTiktok,
		"Kota: " + lead.City,
		"Kebutuhan: " + lead.Information,
	}
	return strings.Join(lines, "\n")
}

func buildCustomerAssignedMessage(lead Lead, product Product) string {
	productName := strings.TrimSpace(product.Name)
	if productName == "" {
		productName = resolveProductName(lead, product)
	}
	lines := []string{
		fmt.Sprintf("Selamat siang Bapak/Ibu %s,", lead.Name),
		"",
		fmt.Sprintf("Terima kasih atas minat Anda terhadap %s.", productName),
		"Kami telah menghubungkan Anda dengan partner resmi kami di kota Anda. Tim kami akan segera menghubungi Anda untuk memberikan informasi lebih lanjut mengenai kebutuhan Anda.",
		"",
		"Terima kasih.",
	}
	return strings.Join(lines, "\n")
}

type wahaSendResult struct {
	ProviderMessageID string
	Response          JSONB
}

func buildMessageLog(lead Lead, vendor Vendor, recipientType, templateKey, recipientNumber, messageBody string) MessageLog {
	var vendorID *string
	if vendor.ID != "" {
		vendorID = &vendor.ID
	}
	return MessageLog{
		LeadID:          lead.LeadID,
		VendorID:        vendorID,
		RecipientType:   recipientType,
		TemplateKey:     templateKey,
		RecipientNumber: recipientNumber,
		Provider:        "waha",
		Status:          "pending",
		MessageBody:     messageBody,
	}
}

func markMessageLog(db *gorm.DB, log MessageLog, status string, providerResult *wahaSendResult, err error) {
	updates := map[string]any{"status": status}
	now := time.Now()
	if status == "sent" {
		updates["sent_at"] = &now
	}
	if providerResult != nil {
		updates["provider_message_id"] = providerResult.ProviderMessageID
		updates["provider_response"] = providerResult.Response
	}
	if err != nil {
		updates["error_message"] = err.Error()
	}
	db.Model(&MessageLog{}).Where("id = ?", log.ID).Updates(updates)
}

func sendAssignmentMessages(db *gorm.DB, lead Lead, vendor Vendor, product Product) {
	client, clientErr := newWAHAClient(db)

	dealerMessage := buildDealerAssignedMessage(lead, product, vendor)
	dealerTemplateKey := "dealer_assigned_lead"
	dealerTemplate, dealerResolvedTemplateKey := resolveAssignmentMessageTemplate(db, product, "dealer")
	if dealerTemplate != "" {
		dealerMessage = renderAssignmentTemplate(dealerTemplate, lead, product, vendor)
		dealerTemplateKey = dealerResolvedTemplateKey
	}

	customerMessage := buildCustomerAssignedMessage(lead, product)
	customerTemplateKey := "customer_assigned_lead"
	customerTemplate, customerResolvedTemplateKey := resolveAssignmentMessageTemplate(db, product, "customer")
	if customerTemplate != "" {
		customerMessage = renderAssignmentTemplate(customerTemplate, lead, product, vendor)
		customerTemplateKey = customerResolvedTemplateKey
	}

	dealerLog := buildMessageLog(lead, vendor, "dealer", dealerTemplateKey, vendor.WhatsappNumber, dealerMessage)
	if err := db.Create(&dealerLog).Error; err == nil {
		switch {
		case vendor.WhatsappNumber == "":
			markMessageLog(db, dealerLog, "skipped", nil, errors.New("dealer whatsapp_number is empty"))
		case clientErr != nil:
			markMessageLog(db, dealerLog, "failed", nil, clientErr)
		default:
			result, err := client.sendTextWithButton(normalizeWAHAChatID(vendor.WhatsappNumber), dealerMessage, "Konfirm")
			if err != nil {
				markMessageLog(db, dealerLog, "failed", result, err)
			} else {
				markMessageLog(db, dealerLog, "sent", result, nil)
			}
		}
	}

	customerLog := buildMessageLog(lead, vendor, "customer", customerTemplateKey, lead.Phone, customerMessage)
	if err := db.Create(&customerLog).Error; err == nil {
		switch {
		case lead.Phone == "":
			markMessageLog(db, customerLog, "skipped", nil, errors.New("customer phone is empty"))
		case clientErr != nil:
			markMessageLog(db, customerLog, "failed", nil, clientErr)
		default:
			result, err := client.sendTextWithButton(normalizeWAHAChatID(lead.Phone), customerMessage, "Terima Kasih")
			if err != nil {
				markMessageLog(db, customerLog, "failed", result, err)
			} else {
				markMessageLog(db, customerLog, "sent", result, nil)
			}
		}
	}
}

// sendTextWithButton sends message with a reply button (tombol seperti di gambar: "Terima Kasih" / "Konfirm").
// Menggunakan WAHA POST /api/sendButtons (interactive message). Jika gagal (engine/Plus), fallback ke sendText.
func (w *wahaClient) sendTextWithButton(chatID, text, buttonText string) (*wahaSendResult, error) {
	payload := map[string]any{
		"session": w.session,
		"chatId":  chatID,
		"body":    text,
		"buttons": []map[string]any{
			{"type": "reply", "text": buttonText},
		},
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, w.baseURL+"/api/sendButtons", bytes.NewReader(body))
	if err != nil {
		return w.sendText(chatID, text)
	}
	if w.apiKey != "" {
		req.Header.Set("X-Api-Key", w.apiKey)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.client.Do(req)
	if err != nil {
		return w.sendText(chatID, text)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	var responsePayload JSONB
	if len(respBody) > 0 {
		_ = json.Unmarshal(respBody, &responsePayload)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		result := &wahaSendResult{Response: responsePayload}
		if id, ok := responsePayload["id"].(string); ok {
			result.ProviderMessageID = id
		}
		return result, nil
	}
	// Fallback: kirim teks biasa (sendButtons butuh WAHA Plus / engine yang support)
	return w.sendText(chatID, text)
}

func (w *wahaClient) sendText(chatID, text string) (*wahaSendResult, error) {
	body, err := json.Marshal(map[string]string{
		"session": w.session,
		"chatId":  chatID,
		"text":    text,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, w.baseURL+"/api/sendText", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if w.apiKey != "" {
		req.Header.Set("X-Api-Key", w.apiKey)
	}

	resp, err := w.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	responseBody, _ := io.ReadAll(resp.Body)
	var responsePayload JSONB
	if len(responseBody) > 0 {
		if err := json.Unmarshal(responseBody, &responsePayload); err != nil {
			responsePayload = JSONB{"raw": string(responseBody)}
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &wahaSendResult{Response: responsePayload}, fmt.Errorf("waha sendText failed with status %d", resp.StatusCode)
	}

	result := &wahaSendResult{Response: responsePayload}
	if id, ok := responsePayload["id"].(string); ok {
		result.ProviderMessageID = id
	}
	return result, nil
}
