package main

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func newUUID() string { return uuid.New().String() }

// User — ERD 3.1
type User struct {
	ID           string    `gorm:"type:uuid;primaryKey" json:"id"`
	Name         string    `gorm:"size:120;not null" json:"name"`
	Email        string    `gorm:"size:255;uniqueIndex;not null" json:"email"`
	PasswordHash string    `gorm:"column:password_hash;size:255;not null" json:"-"`
	Role         string    `gorm:"size:20;default:Staff" json:"role"` // Admin | Staff
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (User) TableName() string { return "users" }

func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == "" {
		u.ID = newUUID()
	}
	return nil
}

// RefreshToken — ERD 3.2
type RefreshToken struct {
	ID        string    `gorm:"type:uuid;primaryKey" json:"id"`
	UserID    string    `gorm:"type:uuid;not null;index" json:"user_id"`
	TokenHash string    `gorm:"size:255;not null" json:"-"`
	ExpiresAt time.Time `gorm:"not null" json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

func (RefreshToken) TableName() string { return "refresh_tokens" }

func (r *RefreshToken) BeforeCreate(tx *gorm.DB) error {
	if r.ID == "" {
		r.ID = newUUID()
	}
	return nil
}

// Product — ERD 3.3
type Product struct {
	ID                      string    `gorm:"size:32;primaryKey" json:"id"`
	Name                    string    `gorm:"size:64;not null" json:"name"`
	ColorHex                string    `gorm:"column:color_hex;size:20" json:"color_hex"`
	TypeformID              string    `gorm:"column:typeform_id;size:64" json:"typeform_id"`
	TypeformWebhookSecret   string    `gorm:"column:typeform_webhook_secret;size:64" json:"-"`
	MessageTemplate         string    `gorm:"column:message_template;type:text" json:"message_template"`
	DealerMessageTemplate   string    `gorm:"column:dealer_message_template;type:text" json:"dealer_message_template"`
	CustomerMessageTemplate string    `gorm:"column:customer_message_template;type:text" json:"customer_message_template"`
	DealerTemplateCode      string    `gorm:"column:dealer_template_code;size:64" json:"dealer_template_code"`
	CustomerTemplateCode    string    `gorm:"column:customer_template_code;size:64" json:"customer_template_code"`
	CreatedAt               time.Time `json:"created_at"`
}

func (Product) TableName() string { return "products" }

type VendorProduct struct {
	VendorID  string    `gorm:"column:vendor_id;type:uuid;primaryKey" json:"vendor_id"`
	ProductID string    `gorm:"column:product_id;size:32;primaryKey" json:"product_id"`
	CreatedAt time.Time `json:"created_at"`
	Vendor    Vendor    `gorm:"foreignKey:VendorID;references:ID;constraint:OnDelete:CASCADE,OnUpdate:CASCADE;" json:"-"`
	Product   Product   `gorm:"foreignKey:ProductID;references:ID;constraint:OnDelete:CASCADE,OnUpdate:CASCADE;" json:"-"`
}

func (VendorProduct) TableName() string { return "vendor_products" }

// Vendor — ERD 3.4 (address, long, lat)
type Vendor struct {
	ID             string    `gorm:"type:uuid;primaryKey" json:"id"`
	Name           string    `gorm:"size:120;not null" json:"name"`
	Code           string    `gorm:"size:32" json:"code"`
	Email          string    `gorm:"size:120" json:"email"`
	WhatsappNumber string    `gorm:"column:whatsapp_number;size:30" json:"whatsapp_number"`
	Address        string    `gorm:"size:255" json:"address"`
	Long           float64   `gorm:"type:decimal(12,8)" json:"long"`
	Lat            float64   `gorm:"type:decimal(12,8)" json:"lat"`
	Status         string    `gorm:"size:20;not null;default:active" json:"status"` // active | suspended
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (Vendor) TableName() string { return "vendors" }

func (v *Vendor) BeforeCreate(tx *gorm.DB) error {
	if v.ID == "" {
		v.ID = newUUID()
	}
	return nil
}

// VendorConfig — ERD 3.5
type VendorConfig struct {
	ID               string    `gorm:"size:32;primaryKey;default:'default'" json:"id"`
	DistributionType string    `gorm:"column:distribution_type;size:32;default:by_alphabet" json:"distribution_type"` // by_alphabet | by_performance
	UpdatedAt        time.Time `json:"updated_at"`
}

func (VendorConfig) TableName() string { return "vendor_config" }

// VendorPerformance — ERD 3.6
type VendorPerformance struct {
	ID              string    `gorm:"type:uuid;primaryKey" json:"id"`
	VendorID        string    `gorm:"type:uuid;not null;index" json:"vendor_id"`
	TransactionType string    `gorm:"column:transaction_type;size:64;not null" json:"transaction_type"`
	Value           float64   `gorm:"type:decimal(18,4);not null" json:"value"`
	RecordedAt      time.Time `gorm:"not null" json:"recorded_at"`
	CreatedAt       time.Time `json:"created_at"`
}

func (VendorPerformance) TableName() string { return "vendor_performance" }

func (v *VendorPerformance) BeforeCreate(tx *gorm.DB) error {
	if v.ID == "" {
		v.ID = newUUID()
	}
	return nil
}

// Lead — ERD 3.7 (status Assigned|Unassigned, information single, utm_source, utm_medium)
// id: UUID primary key (kolom pertama); lead_id: business key WL_DDMMYYNNN (unique, reference key).
type Lead struct {
	ID            string    `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	LeadID        string    `gorm:"column:lead_id;size:32;uniqueIndex;not null" json:"lead_id"`
	ProductID     string    `gorm:"column:product_id;size:32;not null;index" json:"product_id"`
	Status        string    `gorm:"size:20;default:Unassigned" json:"status"` // Assigned | Unassigned
	Name          string    `gorm:"size:120;not null" json:"name"`
	Phone         string    `gorm:"size:30" json:"phone"`
	Email         string    `gorm:"size:255" json:"email"`
	IgTiktok      string    `gorm:"column:ig_tiktok;size:120" json:"ig_tiktok"`
	VendorPhone   string    `gorm:"column:vendor_phone;size:30" json:"vendor_phone"`
	City          string    `gorm:"size:120" json:"city"`
	Information   string    `gorm:"type:text" json:"information"`
	VoucherCode   string    `gorm:"column:voucher_code;size:64" json:"voucher_code"`
	UTMSource     string    `gorm:"column:utm_source;size:120" json:"utm_source"`
	UTMMedium     string    `gorm:"column:utm_medium;size:120" json:"utm_medium"`
	Purchased     string    `gorm:"size:10" json:"purchased"` // Ya | Tidak
	TermsAccepted string    `gorm:"column:terms_accepted;size:10" json:"terms_accepted"`
	Remark        string    `gorm:"size:255" json:"remark"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (Lead) TableName() string { return "leads" }

func (l *Lead) BeforeCreate(tx *gorm.DB) error {
	if l.ID == "" {
		l.ID = newUUID()
	}
	return nil
}

// LeadTrx — ERD 3.8
type LeadTrx struct {
	ID                string    `gorm:"type:uuid;primaryKey" json:"id"`
	LeadID            string    `gorm:"column:lead_id;size:32;not null;index" json:"lead_id"`
	VendorID          string    `gorm:"column:vendor_id;type:uuid;not null;index" json:"vendor_id"`
	AssignedTimestamp time.Time `gorm:"column:assigned_timestamp;not null" json:"assigned_timestamp"`
	AssignedByUserID  *string   `gorm:"column:assigned_by_user_id;type:uuid" json:"assigned_by_user_id,omitempty"`
}

func (LeadTrx) TableName() string { return "lead_trx" }

func (l *LeadTrx) BeforeCreate(tx *gorm.DB) error {
	if l.ID == "" {
		l.ID = newUUID()
	}
	return nil
}

// Notification — ERD 3.9
type Notification struct {
	ID        string    `gorm:"type:uuid;primaryKey" json:"id"`
	UserID    *string   `gorm:"column:user_id;type:uuid;index" json:"user_id,omitempty"`
	Type      string    `gorm:"size:32;not null" json:"type"` // Export Ready, Lead Assigned, etc.
	Title     string    `gorm:"size:255;not null" json:"title"`
	Message   string    `gorm:"type:text;not null" json:"message"`
	LeadID    *string   `gorm:"column:lead_id;size:32" json:"lead_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	Read      bool      `gorm:"default:false" json:"read"`
}

func (Notification) TableName() string { return "notifications" }

func (n *Notification) BeforeCreate(tx *gorm.DB) error {
	if n.ID == "" {
		n.ID = newUUID()
	}
	return nil
}

// MessageLog — outbound WhatsApp audit trail
type MessageLog struct {
	ID                string     `gorm:"type:uuid;primaryKey" json:"id"`
	LeadID            string     `gorm:"column:lead_id;size:32;not null;index" json:"lead_id"`
	VendorID          *string    `gorm:"column:vendor_id;type:uuid;index" json:"vendor_id,omitempty"`
	RecipientType     string     `gorm:"column:recipient_type;size:20;not null" json:"recipient_type"` // dealer | customer
	TemplateKey       string     `gorm:"column:template_key;size:64;not null" json:"template_key"`
	RecipientNumber   string     `gorm:"column:recipient_number;size:40;not null" json:"recipient_number"`
	Provider          string     `gorm:"size:20;not null;default:waha" json:"provider"`
	Status            string     `gorm:"size:20;not null;default:pending" json:"status"` // pending | sent | failed | skipped
	MessageBody       string     `gorm:"column:message_body;type:text;not null" json:"message_body"`
	ProviderMessageID string     `gorm:"column:provider_message_id;size:120" json:"provider_message_id"`
	ProviderResponse  JSONB      `gorm:"column:provider_response;type:jsonb" json:"provider_response"`
	ErrorMessage      string     `gorm:"column:error_message;size:255" json:"error_message"`
	SentAt            *time.Time `gorm:"column:sent_at" json:"sent_at,omitempty"`
	ConfirmationAt    *time.Time `gorm:"column:confirmation_at" json:"confirmation_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

func (MessageLog) TableName() string { return "message_log" }

func (m *MessageLog) BeforeCreate(tx *gorm.DB) error {
	if m.ID == "" {
		m.ID = newUUID()
	}
	return nil
}

// Settings — ERD 3.10
type Settings struct {
	Key       string    `gorm:"size:64;primaryKey" json:"key"`
	Value     string    `gorm:"type:text" json:"-"` // never expose raw
	UpdatedAt time.Time `json:"updated_at"`
}

func (Settings) TableName() string { return "settings" }

// TypeformTrx — ERD 3.11
type TypeformTrx struct {
	ID          string     `gorm:"type:uuid;primaryKey" json:"id"`
	FormID      string     `gorm:"column:form_id;size:64;not null;index" json:"form_id"`
	Payload     JSONB      `gorm:"type:jsonb;not null" json:"payload"`
	Status      string     `gorm:"size:20;default:pending" json:"status"` // pending | processed | failed
	CreatedAt   time.Time  `json:"created_at"`
	ProcessedAt *time.Time `json:"processed_at,omitempty"`
}

func (TypeformTrx) TableName() string { return "typeform_trx" }

func (t *TypeformTrx) BeforeCreate(tx *gorm.DB) error {
	if t.ID == "" {
		t.ID = newUUID()
	}
	return nil
}

// JSONB for typeform payload
type JSONB map[string]any

func (j JSONB) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

func (j *JSONB) Scan(value any) error {
	if value == nil {
		*j = nil
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("invalid type for jsonb")
	}
	return json.Unmarshal(b, j)
}
