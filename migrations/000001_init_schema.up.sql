-- 000001_init_schema.up.sql
-- Core schema for PEP Brands Internal Purchase Order (PO) Tool.
-- Monetary values are stored as integer paise (BIGINT) to avoid floating-point rounding drift.

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username TEXT NOT NULL UNIQUE,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    is_creator BOOLEAN NOT NULL DEFAULT FALSE,
    is_approver BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_users_has_role CHECK (is_creator OR is_approver)
);

CREATE TABLE IF NOT EXISTS purchase_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    po_number TEXT UNIQUE,
    po_date DATE,
    vendor_name TEXT,
    document_total_paise BIGINT,
    calculated_total_paise BIGINT,
    totals_match BOOLEAN NOT NULL DEFAULT FALSE,
    status TEXT NOT NULL DEFAULT 'DRAFT',
    extraction_method TEXT NOT NULL DEFAULT 'manual',
    extraction_warning TEXT NOT NULL DEFAULT '',
    pdf_storage_key TEXT NOT NULL,
    pdf_filename TEXT NOT NULL,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_po_number_non_empty CHECK (po_number IS NULL OR length(btrim(po_number)) > 0),
    CONSTRAINT chk_po_status CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'REJECTED')),
    CONSTRAINT chk_po_extraction_method CHECK (extraction_method IN ('text_layer', 'manual', 'ocr'))
);

-- Enforce case-insensitive / trimmed uniqueness on non-null PO numbers across all creators & statuses
CREATE UNIQUE INDEX IF NOT EXISTS uq_purchase_orders_po_number_normalized
    ON purchase_orders (UPPER(BTRIM(po_number)))
    WHERE po_number IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_purchase_orders_created_by_status
    ON purchase_orders (created_by, status, updated_at DESC);

CREATE INDEX IF NOT EXISTS idx_purchase_orders_status_updated
    ON purchase_orders (status, updated_at DESC);

CREATE TABLE IF NOT EXISTS po_line_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    po_id UUID NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
    line_order INTEGER NOT NULL,
    sku TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    quantity NUMERIC(12, 3) NOT NULL DEFAULT 0,
    unit_price_paise BIGINT NOT NULL DEFAULT 0,
    line_total_paise BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_po_line_items_po_id
    ON po_line_items (po_id, line_order);

-- Append-only audit log for PO lifecycle actions
CREATE TABLE IF NOT EXISTS po_action_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    po_id UUID NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
    actor_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    actor_username TEXT NOT NULL,
    action TEXT NOT NULL,
    from_status TEXT,
    to_status TEXT NOT NULL,
    remark TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_history_action CHECK (action IN ('CREATED', 'SUBMITTED', 'RESUBMITTED', 'APPROVED', 'REJECTED')),
    CONSTRAINT chk_history_to_status CHECK (to_status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'REJECTED'))
);

CREATE INDEX IF NOT EXISTS idx_po_action_history_po_id
    ON po_action_history (po_id, created_at ASC);
