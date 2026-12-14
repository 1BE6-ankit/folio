package service

import (
	"time"

	"github.com/google/uuid"

	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/money"
	"github.com/folio/folio/services/api/internal/httpx"
)

// The DTOs below are the public API contract (mirrored by packages/shared).
// Money is always *_minor int64; FX rates, divisors and quantities are exact
// decimal strings; dates are YYYY-MM-DD.

type UserDTO struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	EmailMissing bool      `json:"email_missing"`
	DisplayName  *string   `json:"display_name"`
	Locale       string    `json:"locale"`
	CreatedAt    time.Time `json:"created_at"`
}

type WorkspaceDTO struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	BaseCurrency string    `json:"base_currency"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}

type MeDTO struct {
	User       UserDTO        `json:"user"`
	Workspaces []WorkspaceDTO `json:"workspaces"`
}

type CategoryDTO struct {
	ID                uuid.UUID   `json:"id"`
	ParentID          *uuid.UUID  `json:"parent_id"`
	RootUmbrellaID    uuid.UUID   `json:"root_umbrella_id"`
	AncestorIDs       []uuid.UUID `json:"ancestor_ids"`
	Depth             int         `json:"depth"`
	Name              string      `json:"name"`
	ColorHex          *string     `json:"color_hex"`
	EffectiveColor    string      `json:"effective_color"`
	Icon              *string     `json:"icon"`
	IncludeInBaseline bool        `json:"include_in_baseline"`
	SortOrder         int         `json:"sort_order"`
	Archived          bool        `json:"archived"`
}

type CategoryTreeDTO struct {
	CategoryDTO
	Children []*CategoryTreeDTO `json:"children"`
}

type CategoriesDTO struct {
	Categories []CategoryDTO      `json:"categories"`
	Tree       []*CategoryTreeDTO `json:"tree"`
}

type ModifierDTO struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	ShortCode string    `json:"short_code"`
	ColorHex  string    `json:"color_hex"`
	SortOrder int       `json:"sort_order"`
	Archived  bool      `json:"archived"`
}

func modifierDTO(m gen.Modifier) ModifierDTO {
	return ModifierDTO{ID: m.ID, Name: m.Name, ShortCode: m.ShortCode, ColorHex: m.ColorHex, SortOrder: int(m.SortOrder), Archived: m.ArchivedAt != nil}
}

type BillItemDTO struct {
	ID                       uuid.UUID      `json:"id"`
	SortOrder                int            `json:"sort_order"`
	RawName                  string         `json:"raw_name"`
	NormalizedRawName        string         `json:"normalized_raw_name"`
	DisplayName              *string        `json:"display_name"`
	CategoryID               uuid.UUID      `json:"category_id"`
	Quantity                 money.Quantity `json:"quantity"`
	GrossAmountMinor         int64          `json:"gross_amount_minor"`
	DiscountAmountMinor      int64          `json:"discount_amount_minor"`
	SplitDivisor             *money.Divisor `json:"split_divisor"`
	MyShareAmountMinor       *int64         `json:"my_share_amount_minor"`
	EffectiveAmountMinor     int64          `json:"effective_amount_minor"`
	EffectiveBaseAmountMinor int64          `json:"effective_base_amount_minor"`
	ModifierIDs              []uuid.UUID    `json:"modifier_ids"`
}

type AttachmentDTO struct {
	ID               uuid.UUID  `json:"id"`
	BillID           *uuid.UUID `json:"bill_id"`
	ContentType      string     `json:"content_type"`
	SizeBytes        int64      `json:"size_bytes"`
	Width            *int32     `json:"width"`
	Height           *int32     `json:"height"`
	PageOrder        int        `json:"page_order"`
	OriginalFilename *string    `json:"original_filename"`
	CreatedAt        time.Time  `json:"created_at"`
}

func attachmentDTO(a gen.BillAttachment) AttachmentDTO {
	return AttachmentDTO{ID: a.ID, BillID: a.BillID, ContentType: a.ContentType, SizeBytes: a.SizeBytes, Width: a.Width,
		Height: a.Height, PageOrder: int(a.PageOrder), OriginalFilename: a.OriginalFilename, CreatedAt: a.CreatedAt}
}

type BillDTO struct {
	ID                       uuid.UUID       `json:"id"`
	BillNumber               int             `json:"bill_number"`
	MerchantName             string          `json:"merchant_name"`
	NormalizedMerchant       string          `json:"normalized_merchant"`
	OverviewDisplayName      *string         `json:"overview_display_name"`
	OverviewCategoryID       *uuid.UUID      `json:"overview_category_id"`
	Note                     *string         `json:"note"`
	TransactionDate          httpx.Date      `json:"transaction_date"`
	AccountingDate           httpx.Date      `json:"accounting_date"`
	AccountingMonth          string          `json:"accounting_month"`
	CurrencyCode             string          `json:"currency_code"`
	ExchangeRate             money.Rate      `json:"exchange_rate"`
	BaseCurrency             string          `json:"base_currency"`
	BillDiscountMinor        int64           `json:"bill_discount_minor"`
	TotalDiscountMinor       int64           `json:"total_discount_minor"`
	GrossAmountMinor         int64           `json:"gross_amount_minor"`
	NetAmountMinor           int64           `json:"net_amount_minor"`
	SplitDivisor             *money.Divisor  `json:"split_divisor"`
	MyShareAmountMinor       *int64          `json:"my_share_amount_minor"`
	EffectiveAmountMinor     int64           `json:"effective_amount_minor"`
	EffectiveBaseAmountMinor int64           `json:"effective_base_amount_minor"`
	Status                   string          `json:"status"`
	RecurringTemplateID      *uuid.UUID      `json:"recurring_template_id"`
	IsReconciled             bool            `json:"is_reconciled"`
	ModifierIDs              []uuid.UUID     `json:"modifier_ids"`
	ItemCount                int             `json:"item_count"`
	Items                    []BillItemDTO   `json:"items"`
	Attachments              []AttachmentDTO `json:"attachments"`
	CreatedAt                time.Time       `json:"created_at"`
	UpdatedAt                time.Time       `json:"updated_at"`
}

type MappingDTO struct {
	ID                 uuid.UUID   `json:"id"`
	CategoryID         uuid.UUID   `json:"category_id"`
	ModifierIDs        []uuid.UUID `json:"modifier_ids"`
	DisplayName        *string     `json:"display_name"`
	NormalizedMerchant string      `json:"normalized_merchant"`
	MerchantMatch      bool        `json:"merchant_match"`
	UseCount           int         `json:"use_count"`
	LastUsedAt         time.Time   `json:"last_used_at"`
}

type SuggestionsDTO struct {
	NormalizedMerchant  string       `json:"normalized_merchant"`
	NormalizedRawName   string       `json:"normalized_raw_name"`
	DefaultMapping      *MappingDTO  `json:"default_mapping"`
	AlternativeMappings []MappingDTO `json:"alternative_mappings"`
}

type RecurringTemplateDTO struct {
	ID                  uuid.UUID `json:"id"`
	Name                string    `json:"name"`
	MerchantName        string    `json:"merchant_name"`
	OverviewDisplayName *string   `json:"overview_display_name"`
	CategoryID          uuid.UUID `json:"category_id"`
	DefaultAmountMinor  int64     `json:"default_amount_minor"`
	CurrencyCode        string    `json:"currency_code"`
	DayOfMonth          int       `json:"day_of_month"`
	Note                *string   `json:"note"`
	IsActive            bool      `json:"is_active"`
	CreatedAt           time.Time `json:"created_at"`
}

func templateDTO(t gen.RecurringTemplate) RecurringTemplateDTO {
	return RecurringTemplateDTO{ID: t.ID, Name: t.Name, MerchantName: t.MerchantName, OverviewDisplayName: t.OverviewDisplayName,
		CategoryID: t.CategoryID, DefaultAmountMinor: t.DefaultAmountMinor, CurrencyCode: t.CurrencyCode,
		DayOfMonth: int(t.DayOfMonth), Note: t.Note, IsActive: t.IsActive, CreatedAt: t.CreatedAt}
}

type ExportJobDTO struct {
	ID           uuid.UUID  `json:"id"`
	Status       string     `json:"status"`
	SizeBytes    *int64     `json:"size_bytes"`
	ErrorMessage *string    `json:"error_message"`
	CreatedAt    time.Time  `json:"created_at"`
	CompletedAt  *time.Time `json:"completed_at"`
	ExpiresAt    *time.Time `json:"expires_at"`
	DownloadURL  *string    `json:"download_url"`
}

type FXRateDTO struct {
	From          string     `json:"from"`
	To            string     `json:"to"`
	RequestedDate httpx.Date `json:"requested_date"`
	Date          httpx.Date `json:"date"`
	Rate          money.Rate `json:"rate"`
}
