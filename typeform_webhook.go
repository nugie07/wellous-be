package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const defaultWebhookPublicBaseURL = "https://api-wellous.lokal.test"

func generateTypeformWebhookSecret() string {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return strings.ReplaceAll(newUUID(), "-", "")
	}
	return hex.EncodeToString(buf)
}

// normalizeWebhookPublicBaseURL forces HTTPS because Typeform rejects HTTP webhook URLs.
func normalizeWebhookPublicBaseURL(raw string) string {
	base := strings.TrimRight(strings.TrimSpace(raw), "/")
	if base == "" {
		return defaultWebhookPublicBaseURL
	}

	lower := strings.ToLower(base)
	switch {
	case strings.HasPrefix(lower, "https://"):
		return "https://" + strings.TrimSpace(base[len("https://"):])
	case strings.HasPrefix(lower, "http://"):
		return "https://" + strings.TrimSpace(base[len("http://"):])
	default:
		return "https://" + base
	}
}

func buildTypeformWebhookURL(cfg Config, productID, secret string) string {
	base := normalizeWebhookPublicBaseURL(cfg.WebhookPublicBaseURL)
	productID = strings.TrimSpace(productID)
	secret = strings.TrimSpace(secret)
	if productID == "" || secret == "" {
		return ""
	}
	return fmt.Sprintf("%s/v1/webhooks/typeform/%s?secret=%s", base, productID, secret)
}

func ensureProductWebhookSecret(db *gorm.DB, product *Product) error {
	if strings.TrimSpace(product.TypeformWebhookSecret) != "" {
		return nil
	}
	product.TypeformWebhookSecret = generateTypeformWebhookSecret()
	return db.Model(product).Update("typeform_webhook_secret", product.TypeformWebhookSecret).Error
}

func backfillProductWebhookSecrets(db *gorm.DB) {
	var products []Product
	if err := db.Find(&products).Error; err != nil {
		return
	}
	for i := range products {
		if strings.TrimSpace(products[i].TypeformWebhookSecret) != "" {
			continue
		}
		secret := generateTypeformWebhookSecret()
		if err := db.Model(&Product{}).Where("id = ?", products[i].ID).Update("typeform_webhook_secret", secret).Error; err != nil {
			continue
		}
	}
}

func webhookSecretFromRequest(c *gin.Context) string {
	auth := c.GetHeader("Authorization")
	if auth != "" && strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return strings.TrimSpace(c.Query("secret"))
}

func validateGlobalTypeformWebhookSecret(c *gin.Context, expected string) bool {
	expected = strings.TrimSpace(expected)
	if expected == "" {
		return true
	}
	return webhookSecretFromRequest(c) == expected
}

func validateProductTypeformWebhookSecret(c *gin.Context, expected string) bool {
	expected = strings.TrimSpace(expected)
	if expected == "" {
		return false
	}
	return webhookSecretFromRequest(c) == expected
}
