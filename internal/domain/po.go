package domain

import "time"

// POStatus represents the lifecycle state of a Purchase Order.
type POStatus string

const (
	StatusDraft     POStatus = "DRAFT"
	StatusSubmitted POStatus = "SUBMITTED"
	StatusApproved  POStatus = "APPROVED"
	StatusRejected  POStatus = "REJECTED"
)

// ExtractionMethod records how a PO's fields were populated.
type ExtractionMethod string

const (
	ExtractionTextLayer ExtractionMethod = "text_layer"
	ExtractionManual    ExtractionMethod = "manual"
	ExtractionOCR       ExtractionMethod = "ocr"
)

// ActionType represents an append-only audit event on a Purchase Order.
type ActionType string

const (
	ActionCreated     ActionType = "CREATED"
	ActionSubmitted   ActionType = "SUBMITTED"
	ActionResubmitted ActionType = "RESUBMITTED"
	ActionApproved    ActionType = "APPROVED"
	ActionRejected    ActionType = "REJECTED"
)

// LineItem represents a single SKU line in a Purchase Order.
type LineItem struct {
	ID             string  `json:"id,omitempty"`
	POID           string  `json:"po_id,omitempty"`
	LineOrder      int     `json:"line_order"`
	SKU            string  `json:"sku"`
	Description    string  `json:"description"`
	Quantity       float64 `json:"quantity"`
	UnitPricePaise int64   `json:"unit_price_paise"`
	LineTotalPaise int64   `json:"line_total_paise"`
}

// ActionHistory represents one immutable audit log entry for a Purchase Order.
type ActionHistory struct {
	ID            string     `json:"id"`
	POID          string     `json:"po_id"`
	ActorID       string     `json:"actor_id"`
	ActorUsername string     `json:"actor_username"`
	Action        ActionType `json:"action"`
	FromStatus    *string    `json:"from_status,omitempty"`
	ToStatus      POStatus   `json:"to_status"`
	Remark        string     `json:"remark"`
	CreatedAt     time.Time  `json:"created_at"`
}

// ValidationIssue highlights a field or arithmetic check problem on a PO.
type ValidationIssue struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// PurchaseOrder represents a Purchase Order and its computed server-side checks.
type PurchaseOrder struct {
	ID                   string            `json:"id"`
	PONumber             *string           `json:"po_number"`
	PODate               *string           `json:"po_date"` // ISO YYYY-MM-DD
	VendorName           *string           `json:"vendor_name"`
	DocumentTotalPaise   *int64            `json:"document_total_paise"`
	CalculatedTotalPaise *int64            `json:"calculated_total_paise"`
	TotalsMatch          bool              `json:"totals_match"`
	Status               POStatus          `json:"status"`
	ExtractionMethod     ExtractionMethod  `json:"extraction_method"`
	ExtractionWarning    string            `json:"extraction_warning,omitempty"`
	PDFStorageKey        string            `json:"pdf_storage_key"`
	PDFFilename          string            `json:"pdf_filename"`
	PDFSignedURL         string            `json:"pdf_signed_url,omitempty"`
	CreatedBy            string            `json:"created_by"`
	CreatedByUsername    string            `json:"created_by_username,omitempty"`
	LineItems            []LineItem        `json:"line_items"`
	ActionHistory        []ActionHistory   `json:"action_history,omitempty"`
	ValidationErrors     []ValidationIssue `json:"validation_errors,omitempty"`
	ValidationWarnings   []ValidationIssue `json:"validation_warnings,omitempty"`
	CanEdit              bool              `json:"can_edit"`
	CanSubmit            bool              `json:"can_submit"`
	CanApprove           bool              `json:"can_approve"`
	CanReject            bool              `json:"can_reject"`
	CreatedAt            time.Time         `json:"created_at"`
	UpdatedAt            time.Time         `json:"updated_at"`
}
