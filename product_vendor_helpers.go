package main

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

const defaultMessageTemplateSettingKey = "default_message_template"
const whatsappProviderSettingKey = "whatsapp_provider"

func normalizeStringList(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func normalizeOptionalString(value string) string {
	return strings.TrimSpace(value)
}

func ensureProductsExist(db *gorm.DB, productIDs []string) error {
	productIDs = normalizeStringList(productIDs)
	if len(productIDs) == 0 {
		return nil
	}

	var products []Product
	if err := db.Where("id IN ?", productIDs).Find(&products).Error; err != nil {
		return err
	}

	if len(products) != len(productIDs) {
		found := map[string]struct{}{}
		for _, product := range products {
			found[product.ID] = struct{}{}
		}

		missing := make([]string, 0)
		for _, productID := range productIDs {
			if _, ok := found[productID]; !ok {
				missing = append(missing, productID)
			}
		}
		return fmt.Errorf("invalid product_ids: %s", strings.Join(missing, ", "))
	}

	return nil
}

func syncVendorProducts(tx *gorm.DB, vendorID string, productIDs []string) error {
	productIDs = normalizeStringList(productIDs)
	if err := ensureProductsExist(tx, productIDs); err != nil {
		return err
	}
	if err := tx.Where("vendor_id = ?", vendorID).Delete(&VendorProduct{}).Error; err != nil {
		return err
	}
	if len(productIDs) == 0 {
		return nil
	}

	rows := make([]VendorProduct, 0, len(productIDs))
	for _, productID := range productIDs {
		rows = append(rows, VendorProduct{VendorID: vendorID, ProductID: productID})
	}
	return tx.Create(&rows).Error
}

func getVendorProductIDs(db *gorm.DB, vendorID string) ([]string, error) {
	var rows []VendorProduct
	if err := db.Where("vendor_id = ?", vendorID).Order("product_id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}

	productIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		productIDs = append(productIDs, row.ProductID)
	}
	return productIDs, nil
}

func getVendorProductMap(db *gorm.DB, vendorIDs []string) (map[string][]string, error) {
	result := map[string][]string{}
	vendorIDs = normalizeStringList(vendorIDs)
	if len(vendorIDs) == 0 {
		return result, nil
	}

	var rows []VendorProduct
	if err := db.Where("vendor_id IN ?", vendorIDs).Order("product_id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}

	for _, vendorID := range vendorIDs {
		result[vendorID] = []string{}
	}
	for _, row := range rows {
		result[row.VendorID] = append(result[row.VendorID], row.ProductID)
	}
	return result, nil
}

const (
	vendorStatusActive    = "active"
	vendorStatusSuspended = "suspended"
)

func normalizeVendorStatus(status string) string {
	if strings.EqualFold(strings.TrimSpace(status), vendorStatusSuspended) {
		return vendorStatusSuspended
	}
	return vendorStatusActive
}

func isVendorSuspended(v Vendor) bool {
	return normalizeVendorStatus(v.Status) == vendorStatusSuspended
}

func vendorStatusFilterSQL() string {
	return "LOWER(COALESCE(NULLIF(TRIM(vendors.status), ''), '" + vendorStatusActive + "')) = '" + vendorStatusActive + "'"
}

func vendorSupportsProduct(db *gorm.DB, vendorID, productID string) (bool, error) {
	var count int64
	if err := db.Model(&VendorProduct{}).
		Where("vendor_id = ? AND product_id = ?", vendorID, productID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func eligibleVendorsForProduct(db *gorm.DB, productID string) ([]Vendor, error) {
	var vendors []Vendor
	err := db.Model(&Vendor{}).
		Joins("JOIN vendor_products ON vendor_products.vendor_id = vendors.id").
		Where("vendor_products.product_id = ?", productID).
		Where(vendorStatusFilterSQL()).
		Order("vendors.name ASC").
		Find(&vendors).Error
	return vendors, err
}

func eligibleAssignableVendorsForProduct(db *gorm.DB, productID string) ([]Vendor, error) {
	var vendors []Vendor
	err := db.Model(&Vendor{}).
		Joins("JOIN vendor_products ON vendor_products.vendor_id = vendors.id").
		Where("vendor_products.product_id = ?", productID).
		Where("TRIM(COALESCE(vendors.whatsapp_number, '')) <> ''").
		Where(vendorStatusFilterSQL()).
		Order("vendors.name ASC").
		Find(&vendors).Error
	return vendors, err
}

func getSettingValue(db *gorm.DB, key string) (string, error) {
	var setting Settings
	if err := db.Where("key = ?", key).First(&setting).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(setting.Value), nil
}

// activeWhatsAppProvider returns the currently configured WhatsApp provider
// ("waha" or "waba"). Defaults to "waha" when unset/empty or on lookup error,
// so existing installs keep their current behavior unless explicitly switched.
func activeWhatsAppProvider(db *gorm.DB) string {
	value, err := getSettingValue(db, whatsappProviderSettingKey)
	if err != nil || value == "" {
		return "waha"
	}
	if value != "waha" && value != "waba" {
		return "waha"
	}
	return value
}

func ensureUniqueTypeformID(db *gorm.DB, typeformID, exceptProductID string) error {
	typeformID = normalizeOptionalString(typeformID)
	exceptProductID = normalizeOptionalString(exceptProductID)
	if typeformID == "" {
		return nil
	}

	query := db.Model(&Product{}).Where("typeform_id = ?", typeformID)
	if exceptProductID != "" {
		query = query.Where("id <> ?", exceptProductID)
	}

	var count int64
	if err := query.Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("typeform_id already used by another product")
	}
	return nil
}
