package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"pep-po-tool/internal/db"
	"pep-po-tool/internal/domain"
)

// PORepo implements service.PORepository backed by PostgreSQL.
type PORepo struct {
	db DBTX
}

// NewPORepo constructs a PORepo bound to db (pool or tx).
func NewPORepo(dbConn DBTX) *PORepo {
	return &PORepo{db: dbConn}
}

func (r *PORepo) Create(ctx context.Context, po *domain.PurchaseOrder) (*domain.PurchaseOrder, error) {
	const q = `
		INSERT INTO purchase_orders (
			po_number, po_date, vendor_name,
			document_total_paise, calculated_total_paise, totals_match,
			status, extraction_method, extraction_warning,
			pdf_storage_key, pdf_filename, created_by
		)
		VALUES ($1, $2::date, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::uuid)
		RETURNING id::text, created_at, updated_at
	`

	poNum := normalizeNullableString(po.PONumber)
	poDate := normalizeNullableString(po.PODate)
	vendor := normalizeNullableString(po.VendorName)

	err := r.db.QueryRow(ctx, q,
		poNum,
		poDate,
		vendor,
		po.DocumentTotalPaise,
		po.CalculatedTotalPaise,
		po.TotalsMatch,
		string(po.Status),
		string(po.ExtractionMethod),
		po.ExtractionWarning,
		po.PDFStorageKey,
		po.PDFFilename,
		po.CreatedBy,
	).Scan(&po.ID, &po.CreatedAt, &po.UpdatedAt)
	if err != nil {
		if db.IsUniqueViolation(err) {
			return nil, domain.ErrDuplicatePO
		}
		return nil, fmt.Errorf("insert purchase order: %w", err)
	}

	return po, nil
}

func (r *PORepo) Update(ctx context.Context, po *domain.PurchaseOrder) (*domain.PurchaseOrder, error) {
	const q = `
		UPDATE purchase_orders
		SET po_number = $2,
			po_date = $3::date,
			vendor_name = $4,
			document_total_paise = $5,
			calculated_total_paise = $6,
			totals_match = $7,
			extraction_warning = $8,
			updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING updated_at
	`

	poNum := normalizeNullableString(po.PONumber)
	poDate := normalizeNullableString(po.PODate)
	vendor := normalizeNullableString(po.VendorName)

	err := r.db.QueryRow(ctx, q,
		po.ID,
		poNum,
		poDate,
		vendor,
		po.DocumentTotalPaise,
		po.CalculatedTotalPaise,
		po.TotalsMatch,
		po.ExtractionWarning,
	).Scan(&po.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		if db.IsUniqueViolation(err) {
			return nil, domain.ErrDuplicatePO
		}
		return nil, fmt.Errorf("update purchase order: %w", err)
	}
	return po, nil
}

func (r *PORepo) ReplaceLineItems(ctx context.Context, poID string, items []domain.LineItem) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM po_line_items WHERE po_id = $1::uuid`, poID); err != nil {
		return fmt.Errorf("delete line items: %w", err)
	}

	const insertQ = `
		INSERT INTO po_line_items (
			po_id, line_order, sku, description, quantity, unit_price_paise, line_total_paise
		)
		VALUES ($1::uuid, $2, $3, $4, $5::numeric(12,3), $6, $7)
		RETURNING id::text
	`

	for i := range items {
		items[i].POID = poID
		items[i].LineOrder = i + 1
		err := r.db.QueryRow(ctx, insertQ,
			poID,
			items[i].LineOrder,
			strings.TrimSpace(items[i].SKU),
			strings.TrimSpace(items[i].Description),
			items[i].Quantity,
			items[i].UnitPricePaise,
			items[i].LineTotalPaise,
		).Scan(&items[i].ID)
		if err != nil {
			return fmt.Errorf("insert line item %d: %w", i+1, err)
		}
	}
	return nil
}

func (r *PORepo) GetByID(ctx context.Context, id string) (*domain.PurchaseOrder, error) {
	return r.getByID(ctx, id, false)
}

func (r *PORepo) GetByIDForUpdate(ctx context.Context, id string) (*domain.PurchaseOrder, error) {
	return r.getByID(ctx, id, true)
}

func (r *PORepo) getByID(ctx context.Context, id string, forUpdate bool) (*domain.PurchaseOrder, error) {
	lockClause := ""
	if forUpdate {
		lockClause = " FOR UPDATE OF po"
	}

	q := `
		SELECT
			po.id::text, po.po_number, po.po_date, po.vendor_name,
			po.document_total_paise, po.calculated_total_paise, po.totals_match,
			po.status, po.extraction_method, po.extraction_warning,
			po.pdf_storage_key, po.pdf_filename, po.created_by::text, u.username,
			po.created_at, po.updated_at
		FROM purchase_orders po
		JOIN users u ON u.id = po.created_by
		WHERE po.id = $1::uuid
	` + lockClause

	po, err := scanPO(r.db.QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		// Invalid UUID syntax should behave as not found rather than 500
		if strings.Contains(err.Error(), "22P02") {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("get purchase order: %w", err)
	}

	items, err := r.listLineItems(ctx, po.ID)
	if err != nil {
		return nil, err
	}
	po.LineItems = items
	return po, nil
}

func (r *PORepo) listLineItems(ctx context.Context, poID string) ([]domain.LineItem, error) {
	const q = `
		SELECT id::text, po_id::text, line_order, sku, description, quantity::double precision, unit_price_paise, line_total_paise
		FROM po_line_items
		WHERE po_id = $1::uuid
		ORDER BY line_order ASC
	`
	rows, err := r.db.Query(ctx, q, poID)
	if err != nil {
		return nil, fmt.Errorf("list line items: %w", err)
	}
	defer rows.Close()

	var items []domain.LineItem
	for rows.Next() {
		var li domain.LineItem
		if err := rows.Scan(
			&li.ID, &li.POID, &li.LineOrder, &li.SKU, &li.Description,
			&li.Quantity, &li.UnitPricePaise, &li.LineTotalPaise,
		); err != nil {
			return nil, fmt.Errorf("scan line item: %w", err)
		}
		items = append(items, li)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate line items: %w", err)
	}
	if items == nil {
		items = []domain.LineItem{}
	}
	return items, nil
}

func (r *PORepo) ListVisible(ctx context.Context, user domain.AuthUser, scope string) ([]domain.PurchaseOrder, error) {
	var where string
	var args []any

	switch scope {
	case "my":
		if !user.IsCreator {
			return []domain.PurchaseOrder{}, nil
		}
		where = "po.created_by = $1::uuid"
		args = []any{user.ID}
	case "queue":
		if !user.IsApprover {
			return []domain.PurchaseOrder{}, nil
		}
		where = "po.status = 'SUBMITTED'"
	default:
		switch {
		case user.IsCreator && user.IsApprover:
			where = "(po.created_by = $1::uuid OR po.status IN ('SUBMITTED', 'APPROVED', 'REJECTED'))"
			args = []any{user.ID}
		case user.IsCreator:
			where = "po.created_by = $1::uuid"
			args = []any{user.ID}
		case user.IsApprover:
			where = "po.status IN ('SUBMITTED', 'APPROVED', 'REJECTED')"
		default:
			return []domain.PurchaseOrder{}, nil
		}
	}

	q := `
		SELECT
			po.id::text, po.po_number, po.po_date, po.vendor_name,
			po.document_total_paise, po.calculated_total_paise, po.totals_match,
			po.status, po.extraction_method, po.extraction_warning,
			po.pdf_storage_key, po.pdf_filename, po.created_by::text, u.username,
			po.created_at, po.updated_at
		FROM purchase_orders po
		JOIN users u ON u.id = po.created_by
		WHERE ` + where + `
		ORDER BY po.updated_at DESC
	`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list purchase orders: %w", err)
	}
	defer rows.Close()

	var pos []domain.PurchaseOrder
	for rows.Next() {
		po, err := scanPO(rows)
		if err != nil {
			return nil, fmt.Errorf("scan purchase order list row: %w", err)
		}
		po.LineItems = []domain.LineItem{}
		pos = append(pos, *po)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate purchase orders: %w", err)
	}
	if pos == nil {
		pos = []domain.PurchaseOrder{}
	}
	return pos, nil
}

func (r *PORepo) ExistsPONumber(ctx context.Context, poNumber string, excludePOID string) (bool, error) {
	trimmed := strings.TrimSpace(poNumber)
	if trimmed == "" {
		return false, nil
	}

	var exists bool
	var err error
	if excludePOID == "" {
		err = r.db.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM purchase_orders WHERE UPPER(BTRIM(po_number)) = UPPER($1))`,
			trimmed,
		).Scan(&exists)
	} else {
		err = r.db.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM purchase_orders WHERE UPPER(BTRIM(po_number)) = UPPER($1) AND id <> $2::uuid)`,
			trimmed, excludePOID,
		).Scan(&exists)
	}
	if err != nil {
		return false, fmt.Errorf("check duplicate po_number: %w", err)
	}
	return exists, nil
}

func (r *PORepo) UpdatePDF(ctx context.Context, poID, storageKey, filename string) error {
	const q = `
		UPDATE purchase_orders
		SET pdf_storage_key = $2,
			pdf_filename = $3,
			updated_at = NOW()
		WHERE id = $1::uuid
	`
	tag, err := r.db.Exec(ctx, q, poID, storageKey, filename)
	if err != nil {
		return fmt.Errorf("update po pdf metadata: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PORepo) DeleteDraft(ctx context.Context, poID, creatorID string) (bool, error) {
	const q = `
		DELETE FROM purchase_orders
		WHERE id = $1::uuid
			AND created_by = $2::uuid
			AND status = 'DRAFT'
	`
	tag, err := r.db.Exec(ctx, q, poID, creatorID)
	if err != nil {
		return false, fmt.Errorf("delete draft po: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *PORepo) TransitionToSubmitted(ctx context.Context, poID, creatorID string, totalsMatch bool, calculatedTotalPaise *int64, warning string) (bool, error) {
	const q = `
		UPDATE purchase_orders
		SET status = 'SUBMITTED',
			totals_match = $3,
			calculated_total_paise = $4,
			extraction_warning = $5,
			updated_at = NOW()
		WHERE id = $1::uuid
			AND created_by = $2::uuid
			AND status IN ('DRAFT', 'REJECTED')
	`
	tag, err := r.db.Exec(ctx, q, poID, creatorID, totalsMatch, calculatedTotalPaise, warning)
	if err != nil {
		if db.IsUniqueViolation(err) {
			return false, domain.ErrDuplicatePO
		}
		return false, fmt.Errorf("transition to submitted: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *PORepo) TransitionDecision(ctx context.Context, poID, approverID string, targetStatus domain.POStatus) (bool, error) {
	const q = `
		UPDATE purchase_orders
		SET status = $3,
			updated_at = NOW()
		WHERE id = $1::uuid
			AND status = 'SUBMITTED'
			AND created_by <> $2::uuid
	`
	tag, err := r.db.Exec(ctx, q, poID, approverID, string(targetStatus))
	if err != nil {
		return false, fmt.Errorf("transition decision: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *PORepo) ResetAllData(ctx context.Context) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT pdf_storage_key FROM purchase_orders WHERE pdf_storage_key <> '' AND pdf_storage_key <> 'manual-entry'`)
	if err != nil {
		return nil, fmt.Errorf("list pdf storage keys for reset: %w", err)
	}
	var keys []string
	for rows.Next() {
		var k string
		if scanErr := rows.Scan(&k); scanErr == nil {
			keys = append(keys, k)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate storage keys: %w", err)
	}

	if _, err := r.db.Exec(ctx, `TRUNCATE TABLE po_action_history, po_line_items, purchase_orders RESTART IDENTITY CASCADE`); err != nil {
		return nil, fmt.Errorf("truncate purchase orders: %w", err)
	}
	return keys, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPO(row rowScanner) (*domain.PurchaseOrder, error) {
	var po domain.PurchaseOrder
	var poDate pgtype.Date
	var status string
	var method string

	err := row.Scan(
		&po.ID, &po.PONumber, &poDate, &po.VendorName,
		&po.DocumentTotalPaise, &po.CalculatedTotalPaise, &po.TotalsMatch,
		&status, &method, &po.ExtractionWarning,
		&po.PDFStorageKey, &po.PDFFilename, &po.CreatedBy, &po.CreatedByUsername,
		&po.CreatedAt, &po.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	po.Status = domain.POStatus(status)
	po.ExtractionMethod = domain.ExtractionMethod(method)
	if poDate.Valid {
		formatted := time.Time(poDate.Time).Format("2006-01-02")
		po.PODate = &formatted
	}
	return &po, nil
}

func normalizeNullableString(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
