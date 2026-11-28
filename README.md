# PEP Brands Internal Purchase Order (PO) Portal

- **Full Name**: Vian
- **Admission Number**: `23JE1082`
- **Repository**: `23JE1082_mCaffeine_FDE`
- **Live URL**: https://two3je1082-mcaffeine-fde.onrender.com *(deployed via Docker on Render + Neon Postgres + Neon Object Storage)*

---

## 1. Test Logins & Roles

Seeded idempotently via `go run ./cmd/seed`:

| Username | Email | Password | Role | Purpose |
| :--- | :--- | :--- | :--- | :--- |
| `creator1` | `creator1@pepbrands.local` | `Creator1@123` | Creator | Uploads/creates and submits POs |
| `creator2` | `creator2@pepbrands.local` | `Creator2@123` | Creator | Verifies cross-creator isolation (`404`) |
| `approver1` | `approver1@pepbrands.local` | `Approver1@123` | Approver | Reviews `SUBMITTED` queue and approves/rejects |
| `lead1` | `lead1@pepbrands.local` | `Lead1@123` | Creator + Approver | Verifies self-approval is blocked (`403`) |

---

## 2. Implemented Scope (Core A + Core B + Part 1 L1 & L2)

- **Core A (Compulsory)**: `bcrypt` login, short-lived HS256 Access JWT (`pep_access` `HttpOnly` cookie / `Bearer`) + DB-backed revocable/rotating Refresh Tokens (`pep_refresh`), server-side RBAC middlewares + ownership/separation-of-duties checks, atomic state transitions (`DRAFT → SUBMITTED → APPROVED | REJECTED → SUBMITTED`), and append-only `po_action_history`.
- **Core B (Compulsory)**: Dockerized Go monolith, hosted PostgreSQL (Neon — pooled `DATABASE_URL` for runtime + direct `DATABASE_URL_UNPOOLED` for migrations) with versioned SQL migrations (`migrations/`), `UNIQUE` PO number constraint, private PDF object storage (**Neon Object Storage** private `uploads` bucket via path-style SigV4 S3, with Supabase Storage fallback) with 5-minute presigned URLs, `/health` DB readiness check, timestamped `log/slog` JSON logs (no stack traces to clients), and `.env.example`.
- **Part 1 — L1 & L2 Working**:
  - **L1**: Digital PDF upload (≤ 5 MB) → layout-preserving text extraction (`pdftotext -layout`) → header (`po_number`, `po_date`, `vendor_name`), `document_total`, math & duplicate checks, editable review form, `extraction_method` saved & shown.
  - **L2**: Line-item table parsing (`sku`, `description`, `quantity`, `unit_price`, `line_total`) including wrapped multi-line descriptions (`MC-027`).
  - **Sample PDFs Verified**: `sample_1_digital.pdf` (5 items, `totals_match: true`), `sample_2_mismatch.pdf` (flags `₹1,24,500` vs `₹1,42,500`, blocks submit with `422`), `sample_3_resent.pdf` (blocked as duplicate `409` without exposing owner/contents), and `sample_4_garbled.pdf` (detected as unreadable → clean `manual` fallback with signed PDF preview and zero garbage fields).

---

## 3. Architecture & Request Journey

```mermaid
flowchart LR
    B["Browser / curl"] -->|"1. HTTPS + HttpOnly Cookies"| MW["Chi Router + AuthN/RBAC Middlewares"]
    subgraph Monolith["Go Modular Monolith (Docker)"]
        MW -->|"RequireAuth (401) / RequireRole (403)"| H["HTTP Handlers"]
        H --> S["POService & AuthService"]
        S -->|"pdftotext -layout (stdin/stdout)"| PDF["PDF Extractor, Garble Check & Parser"]
        S -->|"Upload & Presign (SigV4)"| ST["Neon Object Storage (S3 Client)"]
        S -->|"ACID TxManager (pgx.Tx)"| REPO["Postgres Repositories"]
    end
    ST -->|"HTTPS (Path-style S3)"| OBJ[("Neon Private Bucket (uploads)")]
    REPO -->|"pgxpool"| DB[("Neon PostgreSQL")]
```

### Upload Request Journey (`POST /api/pos/upload`)
1. **Browser** sends a `multipart/form-data` PDF (≤ 5 MB) with the `pep_access` `HttpOnly` cookie.
2. **Backend (`RequireAuth` → `RequireCreator` → `POHandler.UploadPDF`)** verifies the HS256 JWT (`401` if invalid/expired), checks `IsCreator` (`403` if approver-only), and enforces `<= 5 MB` + `%PDF-` magic header.
3. **PDF Engine (`internal/pdf`)** pipes PDF bytes into `pdftotext -layout - -` in memory (no temp files), checks text readability (`CheckReadability`), and parses header/line items/total (`ParseDigitalPOText`). If the text layer is garbled/scanned (`sample_4_garbled.pdf`), it cleanly switches to `extraction_method = "manual"` with empty fields.
4. **Duplicate Guard & Object Storage (`internal/storage`)**: If a `po_number` was extracted and already exists in Postgres, `UploadPDFAndCreatePO` immediately aborts with `409` without uploading a redundant file or leaking owner details. Otherwise it uploads the raw PDF to the Neon Object Storage private `uploads` bucket under `pos/{userId}/uploads/{rand}.pdf` via path-style AWS SigV4 `PUT`.
5. **Database (`TxManager.WithTx`)** atomically inserts into `purchase_orders` (where `uq_purchase_orders_po_number_normalized` enforces uniqueness at the DB level), `po_line_items`, and `po_action_history ('CREATED')`, then generates a 5-minute signed PDF URL and returns `201 Created` with any highlighted validation errors/warnings.

---

## 4. Readable vs. Unreadable PDFs & Adding OCR

- **How readability is checked** (`internal/pdf/garble.go`, `CheckReadability`):
  1. Rejects files with `< 40` non-whitespace characters (image-only scans).
  2. Computes the ratio of standard printable ASCII + `₹`/`–`/`—` runes (`< 0.85` fails—catches garbled custom font encodings like `sample_4_garbled.pdf`'s `×¸÷ ¿«°×¦¶...`).
  3. Checks alphanumeric character density (`< 0.45` fails) and requires at least 2 PO keywords (`purchase`, `order`, `vendor`, `total`, `qty`, `sku`, etc.).
- **How OCR would be added (out of scope per brief)**:
  - Install `tesseract-ocr` in `Dockerfile`, render pages in memory/pipe via `pdftoppm -png -r 200` → `tesseract stdin stdout --psm 6`, and pass the resulting text into an extended `ParseDigitalPOText` (handling `sample_4`'s `Purchase Order No.`, `Sr.` column, and `Grand Total` labels) followed by the exact same `EvaluatePOChecks` server validations.

---

## 5. `401 / 403 / 404` Choices & Permission Check Map

- **`401 Unauthorized`**: Missing, expired, or invalid/forged (`alg: none`) Access JWT or revoked/reused Refresh Token.
- **`403 Forbidden`**: Authenticated user lacks the required role (`approver1` creating/submitting; `creator1` approving/rejecting) or attempts **self-approval/self-rejection** (`lead1` on their own PO).
- **`404 Not Found` (Cross-creator PO access)**: When `creator2` requests `GET / PUT / POST submit / POST pdf` on `creator1`'s PO ID, the server returns `404` rather than `403` to prevent PO ID enumeration (consistent with duplicate-PO errors never revealing whose PO exists).

| Rule | Where Enforced |
| :--- | :--- |
| Valid Access JWT (`401`) | `RequireAuth` in `internal/transport/http/middleware/auth.go:L20-L39` |
| Creator / Approver role (`403`) | `RequireCreator` (`L42-L55`) & `RequireApprover` (`L58-L71`) in `middleware/auth.go` |
| Creator isolation (`GET`, `404`) | `canViewPO` (`L589-L597`) & `GetPO` (`L227-L229`) in `internal/service/po_service.go` |
| Creator-only edit & status lock (`404`/`409`) | `UpdatePO` (`L258-L264`) & `SubmitPO` (`L329-L334`) in `internal/service/po_service.go` |
| No self-approve / self-reject (`403`) | `decidePO` (`L435-L438`) in `internal/service/po_service.go` & SQL `WHERE created_by <> $2` in `po_repo.go:L359` |
| Atomic approve/reject (`409` on double-click) | `TransitionDecision` in `internal/repository/postgres/po_repo.go:L352-L366` |
| Non-empty rejection reason (`400`) | `RejectPO` in `internal/service/po_service.go:L409-L415` |
| Unique `po_number` (`409` no leak) | `uq_purchase_orders_po_number_normalized` in `migrations/000001_init_schema.up.sql:L38-L40` & `IsUniqueViolation` in `po_repo.go:L58` |

---

## 6. Key Decisions, Libraries & Limitations

- **Stack & Libraries**: Go (`1.23+` / `1.27`), `go-chi/chi/v5`, `jackc/pgx/v5` (`pgxpool` + explicit `pgx.Tx`), `golang-migrate/migrate/v4` (`iofs`), `golang.org/x/crypto/bcrypt`, `poppler-utils` (`pdftotext`), Tailwind CSS (CDN), and `//go:embed` for static assets and migrations.
- **Exact Money & Dates**: Money is stored strictly as integer paise (`BIGINT`); dates are stored as `DATE` (`YYYY-MM-DD`) and rendered as `DD-MM-YYYY`.
- **Auth Trade-off**: Short-lived 15-min HS256 Access JWTs + DB-stored SHA-256 Refresh Tokens with rotation and reuse detection (replay of a rotated token revokes all active tokens for that user).
- **Messiness Handled & Known Limitations**:
  - Handles `₹`/`Rs.`/`INR` + Indian lakh commas (`1,24,500.00`), dates (`15-11-2026`, `15/11/2026`, `15.11.2026`, `15 Nov 2026`), label variants (`PO Number`, `P.O. #`, `Order No.`), and 2-line wrapped item descriptions.
  - **Limitations / Next Steps**: Scanned/garbled PDFs require manual entry (no OCR yet); line-item parser expects single-page or contiguous table rows with `2+` space column separators; free-tier hosts (Render cold start 30–60s, Neon compute wake-up, Supabase 7-day inactivity pause) add initial latency after idle periods.

---

## 7. Running Locally & Tests

**Quick local demo (auto-starts local Postgres on `:5433` + in-memory storage emulator on `:9090`):**
```bash
./scripts/local_preview.sh
# Open http://localhost:8080
```

**With hosted `.env` / `.env.local` (Neon Postgres + Neon Object Storage):**
```bash
cp .env.example .env   # fill DATABASE_URL, DATABASE_URL_UNPOOLED, AUTH_SECRET, AWS_*
go run ./cmd/migrate up
go run ./cmd/seed          # add --reset to clear test POs/PDFs and re-seed fresh users
go run ./cmd/server
```

**Run all unit, PDF sample, JWT, and RBAC tests:**
```bash
go test -v -race ./...
```
