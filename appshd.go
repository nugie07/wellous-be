package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	appshdBaseURLSettingKey              = "appshd_base_url"
	appshdAPIKeySettingKey               = "appshd_api_key"
	appshdClientIDSettingKey             = "appshd_client_id"
	appshdSenderIDSettingKey             = "appshd_sender_id_wa"
	appshdDealerTemplateCodeSettingKey   = "appshd_dealer_template_code"
	appshdCustomerTemplateCodeSettingKey = "appshd_customer_template_code"
)

type appshdClient struct {
	baseURL  string
	apiKey   string
	clientID string
	senderID string
	client   *http.Client
}

func newAppSHDClient(db *gorm.DB) (*appshdClient, error) {
	settings := map[string]string{}
	var rows []Settings
	keys := []string{appshdBaseURLSettingKey, appshdAPIKeySettingKey, appshdClientIDSettingKey, appshdSenderIDSettingKey}
	if err := db.Where("key IN ?", keys).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		settings[row.Key] = strings.TrimSpace(row.Value)
	}

	baseURL := strings.TrimRight(settings[appshdBaseURLSettingKey], "/")
	apiKey := settings[appshdAPIKeySettingKey]
	clientID := settings[appshdClientIDSettingKey]

	if baseURL == "" || apiKey == "" || clientID == "" {
		return nil, fmt.Errorf("appshd settings incomplete")
	}

	return &appshdClient{
		baseURL:  baseURL,
		apiKey:   apiKey,
		clientID: clientID,
		senderID: settings[appshdSenderIDSettingKey],
		client:   &http.Client{Timeout: 15 * time.Second},
	}, nil
}

// resolveWABATemplateCode returns the product-level template code if set,
// else the global default from settings, else "".
func resolveWABATemplateCode(db *gorm.DB, productTemplateCode, settingKey string) string {
	if code := strings.TrimSpace(productTemplateCode); code != "" {
		return code
	}
	code, err := getSettingValue(db, settingKey)
	if err != nil {
		return ""
	}
	return code
}

type appshdSendRequest struct {
	Channel       string  `json:"channel"`
	Destination   string  `json:"destination"`
	Message       string  `json:"message"`
	SenderID      string  `json:"sender_id,omitempty"`
	Subject       *string `json:"subject"`
	AttachmentURL *string `json:"attachment_url"`
	TemplateCode  string  `json:"template_code"`
}

type appshdSendResponse struct {
	Success bool   `json:"success"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    struct {
		RequestID string `json:"request_id"`
	} `json:"data"`
}

// sendTemplateMessage sends a pre-approved WhatsApp template message via
// AppSHD API V2 (POST {baseURL}/api/v2/send). variables are joined with "|"
// to form the positional-variable message body the template expects.
func (a *appshdClient) sendTemplateMessage(destination, templateCode string, variables []string, senderIDOverride string) (*providerSendResult, error) {
	senderID := a.senderID
	if senderIDOverride != "" {
		senderID = senderIDOverride
	}

	reqBody := appshdSendRequest{
		Channel:      "wa",
		Destination:  phoneDigits(destination),
		Message:      strings.Join(variables, "|"),
		SenderID:     senderID,
		TemplateCode: templateCode,
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(http.MethodPost, a.baseURL+"/api/v2/send", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("X-Client-Id", a.clientID)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	var responsePayload JSONB
	if len(respBody) > 0 {
		_ = json.Unmarshal(respBody, &responsePayload)
	}

	var parsed appshdSendResponse
	if len(respBody) > 0 {
		_ = json.Unmarshal(respBody, &parsed)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !parsed.Success {
		msg := parsed.Message
		if msg == "" {
			msg = fmt.Sprintf("http status %d", resp.StatusCode)
		}
		code := parsed.Code
		if code == "" {
			code = "unknown_error"
		}
		return &providerSendResult{Response: responsePayload}, fmt.Errorf("appshd send failed: %s (%s)", msg, code)
	}

	return &providerSendResult{
		ProviderMessageID: parsed.Data.RequestID,
		Response:          responsePayload,
	}, nil
}
