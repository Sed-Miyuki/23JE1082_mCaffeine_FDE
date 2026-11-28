# PEP Brands Internal Purchase Order (PO) Portal

- **Full Name**: Vian
- **Admission Number**: `23JE1082`
- **GitHub Repository**: `23JE1082_mCaffeine_FDE`
- **Live URL**: https://two3je1082-mcaffeine-fde.onrender.com *(Docker on Render + Neon PostgreSQL + Neon Object Storage)*

---

## 1. Test Logins & Roles

Seeded idempotently via `go run ./cmd/seed`:

| Username | Email | Password | Role | Purpose |
| :--- | :--- | :--- | :--- | :--- |
| `creator1` | `creator1@pepbrands.local` | `Creator1@123` | Creator | Uploads/creates, edits, and submits POs |
| `creator2` | `creator2@pepbrands.local` | `Creator2@123` | Creator | Verifies cross-creator isolation (`404`) |
| `approver1` | `approver1@pepbrands.local` | `Approver1@123` | Approver | Reviews `SUBMITTED` queue and approves/rejects |
| `lead1` | `lead1@pepbrands.local` | `Lead1@123` | Creator + Approver | Verifies separation of duties (`403` on self-approval) |

*(Self-signup is intentionally omitted: financial approval accounts must be provisioned internally, not open to public registration.)*

---

## 2. Implemented Scope (Core A + Core B + Part 1 L1 & L2)

- **Core A (Compulsory)**: `bcrypt` credential login, 15-minute HS256 Access JWT (`pep_access` `HttpOnly` cookie / `Bearer`), 7-day DB-backed rotating & revocable Refresh Tokens (`pep_refresh`), server-side RBAC middlewares + ownership/self-approval guards, atomic status machine (`DRAFT → SUBMITTED → APPROVED | REJECTED → SUBMITTED`), and append-only `po_action_history`.
- **Core B (Compulsory)**: Dockerized Go monolith on Render, hosted Neon PostgreSQL (`DATABASE_URL` pooled for runtime, `DATABASE_URL_UNPOOLED` direct for migrations), versioned SQL migrations (`migrations/`), DB-enforced unique `po_number`, private Neon Object Storage bucket (`uploads`) with 5-minute presigned URLs, `/health` DB readiness check (`200` / `503`), timestamped `log/slog` JSON logs (no stack traces exposed), and `.env.example`.
- **Part 1 — L1 & L2 Working**:
  - **L1**: Digital PDF upload (≤ 5 MB) → layout-preserving extraction (`pdftotext -layout`) → header (`po_number`, `po_date`, `vendor_name`), `document_total`, arithmetic & duplicate checks, editable review form, `extraction_method` saved & shown.
  - **L2**: Line-item table extraction (`sku`, `description`, `quantity`, `unit_price`, `line_total`) including wrapped multi-line descriptions (`MC-027`).
  - **Sample PDFs Verified**:
    - `sample_1_digital.pdf`: Extracted 5 items (`₹2,54,200.00`, `totals_match: true`, wrapped `MC-027` merged).
    - `sample_2_mismatch.pdf`: Flags `₹1,24,500.00` line sum vs `₹1,42,500.00` printed total (`422` blocks submit until fixed).
    - `sample_3_resent.pdf`: Blocked as duplicate `PO-2026-001` (`409`) without revealing owner or contents.
    - `sample_4_garbled.pdf`: Detected as unreadable text layer (`extraction_method: "manual"`), zero garbage injected, opens editable form beside the signed PDF preview.

---

## 3. System Architecture

The application is structured as a **layered Go Modular Monolith** with strict separation between HTTP transport, business/transaction orchestration, domain types, SQL repositories, and external adapters:

```mermaid
flowchart TB
    Client["Browser UI (Light/Dark) / curl / Postman"]
    Client -->|"HTTPS + HttpOnly Cookies / Bearer JWT"| MW["Transport Middlewares (RequestID -> Recoverer -> slog Logger -> RequireAuth -> RequireRole)"]

    subgraph Monolith["Go Modular Monolith (Single Docker Container)"]
        MW --> H["HTTP Handlers (internal/transport/http/handler)"]
        H -->|"Domain calls"| SVC["Service Layer (internal/service: AuthService, POService, Validator)"]
        SVC -->|"In-memory stdin/stdout"| PDF["PDF Engine (internal/pdf: pdftotext, Garble Check, Parser)"]
        SVC -->|"Path-style SigV4 S3"| ST["Storage Adapter (internal/storage: S3Storage / Supabase)"]
        SVC -->|"TxManager.WithTx (ACID pgx.Tx)"| REPO["Postgres Repositories (internal/repository/postgres)"]
        UI["Embedded UI (web/ via //go:embed)"] -.-> H
    end

    ST -->|"HTTPS PUT / Presigned GET"| OBJ[("Neon Object Storage (Private 'uploads' bucket)")]
    REPO -->|"pgxpool (Pooled Runtime) / pgx5 (Unpooled Migrations)"| DB[("Neon PostgreSQL 18")]
```

### Package Layout
- `cmd/server`, `cmd/migrate`, `cmd/seed`, `cmd/mockstorage`: Entrypoints (HTTP server, migration CLI, idempotent user seeder + `--reset`, local storage emulator).
- `internal/domain`: Pure entities (`User`, `PurchaseOrder`, `LineItem`, `ActionHistory`) and typed sentinel errors.
- `internal/service`: `AuthService` (HS256 JWT + DB refresh rotation), `POService` (ACID transactions, ownership & separation-of-duties enforcement), `EvaluatePOChecks`.
- `internal/repository/postgres`: Pure SQL repositories accepting `DBTX` (`*pgxpool.Pool` or `pgx.Tx`), including `FOR UPDATE` locks and conditional atomic transitions.
- `internal/pdf`: `pdftotext -layout` wrapper, garble detector, date/money normalizers, table parser.
- `internal/storage`: AWS SigV4 path-style S3 client (`s3.go`) + Supabase Storage client (`supabase.go`).
- `internal/transport/http`: `chi` router, `RequireAuth` (`401`) / `RequireCreator` (`403`) / `RequireApprover` (`403`) middlewares, error-sanitizing handlers, and embedded UI handler.
- `migrations/` & `web/`: Embedded SQL `.up`/`.down` migrations and embedded frontend assets (`index.html`, `app.js`, `styles.css`).

---

## 4. Sample Request Workflows

### A. Upload Request Journey (`POST /api/pos/upload`)

```mermaid
sequenceDiagram
    autonumber
    actor Creator as Ops Executive (Browser)
    participant MW as AuthN/RBAC Middleware
    participant Handler as POHandler.UploadPDF
    participant PDF as PDF Engine (pdftotext)
    participant S3 as Neon Object Storage
    participant DB as Neon PostgreSQL (ACID Tx)

    Creator->>MW: POST /api/pos/upload (multipart PDF <= 5 MB + pep_access cookie)
    MW->>MW: Verify HS256 JWT (401) & IsCreator (403)
    MW->>Handler: Forward authorized request
    Handler->>PDF: Check %PDF- header + pipe bytes to `pdftotext -layout - -`
    PDF-->>Handler: Layout text -> CheckReadability -> ParseDigitalPOText (or manual fallback)
    Handler->>DB: ExistsPONumber check (fast 409 if duplicate, no owner leak)
    Handler->>S3: SigV4 PUT /{bucket}/pos/{userId}/uploads/{rand}.pdf
    S3-->>Handler: 200 OK
    Handler->>DB: BEGIN Tx -> INSERT purchase_orders (UNIQUE po_number) + po_line_items + po_action_history ('CREATED') -> COMMIT
    Handler->>S3: Generate 5-minute SigV4 Presigned GET URL
    Handler-->>Creator: 201 Created (DRAFT PO + validation issues/warnings + signed PDF URL)
```

### B. Sample End-to-End Lifecycle (`curl`)

```bash
BASE="https://two3je1082-mcaffeine-fde.onrender.com"

# 1. Login as creator1 (stores pep_access + pep_refresh HttpOnly cookies)
curl -sS -c c1.cookies -X POST "$BASE/api/auth/login" \
  -H "Content-Type: application/json" \
  -d '{"login":"creator1","password":"Creator1@123"}'

# 2. Upload digital PO PDF -> 201 DRAFT with extracted items & math check
PO_ID=$(curl -sS -b c1.cookies -F "file=@sample_1_digital.pdf" "$BASE/api/pos/upload" \
  | python3 -c "import sys,json; print(json.load(sys.stdin)['purchase_order']['id'])")

# 3. Submit PO -> 200 SUBMITTED (re-runs all server math & duplicate checks)
curl -sS -b c1.cookies -X POST "$BASE/api/pos/$PO_ID/submit"

# 4. Login as approver1 & reject with reason -> 200 REJECTED (blank reason fails with 400)
curl -sS -c a1.cookies -X POST "$BASE/api/auth/login" \
  -H "Content-Type: application/json" \
  -d '{"login":"approver1","password":"Approver1@123"}'

curl -sS -b a1.cookies -X POST "$BASE/api/pos/$PO_ID/reject" \
  -H "Content-Type: application/json" -d '{"reason":"Verify unit rate"}'

# 5. Creator1 updates & resubmits -> 200 SUBMITTED; Approver1 approves -> 200 APPROVED (final)
curl -sS -b c1.cookies -X POST "$BASE/api/pos/$PO_ID/submit"
curl -sS -b a1.cookies -X POST "$BASE/api/pos/$PO_ID/approve"

# 6. Second approve fails -> 409 Conflict (enforced atomically in SQL)
curl -i -sS -b a1.cookies -X POST "$BASE/api/pos/$PO_ID/approve"
```

---

## 5. Key Design Decisions & Trade-Offs

| Decision | Choice Made | Why & Trade-Offs |
| :--- | :--- | :--- |
| **Architecture** | **Go Modular Monolith** | Avoids microservices network hops and multi-container free-tier cold starts while keeping clean package boundaries (`domain`, `service`, `repository`, `transport`). Enables single-DB **ACID transactions** across `purchase_orders`, `po_line_items`, and `po_action_history`. |
| **PDF Extraction** | **`pdftotext -layout` (`stdin`/`stdout`) + deterministic parser** | Zero external API cost, zero LLM hallucination risk, zero third-party vendor document leakage, and sub-50ms execution with no local temp files. Trade-off: relies on Poppler binary inside Docker (`Dockerfile`) and assumes structured text tables (mitigated by clean manual fallback + editable review UI). |
| **Authentication** | **15m HS256 Access JWT + DB-backed Rotating Refresh Token** | Combines fast stateless JWT auth with instant DB revocation, rotation (`replaced_by`), and replay/reuse detection (replaying a rotated refresh token revokes all active tokens for that user). Trade-off: role edits take effect on refresh/login rather than mid-15m window. |
| **Database Connections** | **Pooled `DATABASE_URL` + Unpooled `DATABASE_URL_UNPOOLED` + IPv4-first DNS** | Follows Neon best practices: runtime traffic uses PgBouncer (`-pooler`), while `golang-migrate` uses direct `DATABASE_URL_UNPOOLED` to avoid transaction-pooling issues. Added IPv4-first `LookupFunc` + 5s `ConnectTimeout` in `internal/db/postgres.go` to prevent stalling when `AAAA` IPv6 routes are unreachable. |
| **Object Storage** | **Neon Object Storage (`s3.go`, path-style SigV4) + Supabase fallback** | Keeps Postgres and the private PDF bucket (`uploads`) in one Neon project without Supabase's 7-day inactivity pause, using standard AWS SigV4 presigned URLs. |
| **Money & Dates** | **`BIGINT` paise + `DATE` (`YYYY-MM-DD`)** | Eliminates IEEE-754 floating-point drift on currency math; UI formats rupees (`₹1,24,500.00`) and dates (`DD-MM-YYYY`) cleanly. |
| **Frontend Delivery** | **Embedded HTML/JS/Tailwind (`//go:embed`)** | Single deployable binary with zero separate frontend hosting or CORS issues, featuring Dark/Light mode, KPI cards, drag-and-drop upload, 1-click math fix helpers, and an inline PDF viewer. |
| **Reset & Deletion** | **`DELETE /api/pos/{id}` (`DRAFT` only) + `POST /api/admin/reset`** | Creators can delete unsubmitted `DRAFT`s, while `SUBMITTED`/`REJECTED`/`APPROVED` POs and action history entries remain immutable (`409`). Approvers can trigger a full demo reset via `POST /api/admin/reset` (configurable via `ALLOW_DEMO_RESET`, defaults `true` for easy re-testing and settable to `false` in strict prod). |

---

## 6. Readable vs. Unreadable PDFs & Adding OCR

- **Readability Heuristic** (`internal/pdf/garble.go`, `CheckReadability`):
  1. Flags `< 40` non-whitespace characters as an image scan.
  2. Requires `>= 85%` standard printable ASCII + `₹`/`–`/`—` (rejects custom/garbled font mappings like `sample_4_garbled.pdf`'s `×¸÷ ¿«°×¦¶...`).
  3. Requires `>= 45%` alphanumeric characters and `>= 2` PO domain tokens (`purchase`, `order`, `vendor`, `total`, `qty`, `sku`, etc.).
- **Adding OCR later (out of scope per brief)**: Install `tesseract-ocr` in `Dockerfile`, render pages via `pdftoppm -png -r 200` → `tesseract stdin stdout --psm 6`, extend `ParseDigitalPOText` for boxed headers/`Sr.`/`Grand Total` templates, and pass output through the exact same `EvaluatePOChecks` server checks.

---

## 7. `401 / 403 / 404` Choices & Permission Check Locations

- **`401 Unauthorized`**: Missing, expired, or forged (`alg: none`) Access JWT or revoked/reused Refresh Token.
- **`403 Forbidden`**: Missing role capability (`approver1` creating/editing/submitting; `creator1` approving/rejecting) or **self-approval/self-rejection** (`lead1` on their own PO).
- **`404 Not Found` (Cross-creator PO access)**: `GET / PUT / DELETE / POST submit / POST pdf` by `creator2` on `creator1`'s PO returns `404` rather than `403` to prevent PO ID enumeration (matching duplicate-PO errors never revealing whose PO exists).

| Rule | Exact Code Location |
| :--- | :--- |
| Valid Access JWT (`401`) | `RequireAuth` in `internal/transport/http/middleware/auth.go:L20-L39` |
| Creator / Approver role (`403`) | `RequireCreator` (`L42-L55`) & `RequireApprover` (`L58-L71`) in `middleware/auth.go` |
| Creator isolation (`GET`, `404`) | `canViewPO` (`L664-L672`) & `GetPO` (`L227-L229`) in `internal/service/po_service.go` |
| Creator-only edit & status lock (`404`/`409`) | `UpdatePO` (`L258-L264`) & `SubmitPO` (`L329-L334`) in `internal/service/po_service.go` |
| Draft-only delete (`404`/`409`) | `DeleteDraftPO` in `internal/service/po_service.go:L549-L586` |
| No self-approve / self-reject (`403`) | `decidePO` (`L435-L438`) in `internal/service/po_service.go` & SQL `WHERE created_by <> $2` in `po_repo.go:L373` |
| Atomic approve/reject (`409` on double-click) | `TransitionDecision` in `internal/repository/postgres/po_repo.go:L366-L380` |
| Non-empty rejection reason (`400`) | `RejectPO` in `internal/service/po_service.go:L409-L415` |
| Unique `po_number` (`409` no leak) | `uq_purchase_orders_po_number_normalized` in `migrations/000001_init_schema.up.sql:L38-L40` & `IsUniqueViolation` in `po_repo.go:L58` |

---

## 8. Messiness Handled, Known Limitations & Running Locally

- **Messiness Handled**: `₹` / `Rs.` / `INR` with Indian lakh grouping (`1,24,500.00`), dates (`15-11-2026`, `15/11/2026`, `15.11.2026`, `15 Nov 2026`), label variants (`PO Number`, `P.O. #`, `Order No.`), wrapped 2-line descriptions (`MC-027`), and garbled text layers.
- **Known Limitations / Next Steps**: Scanned/garbled PDFs require manual entry (no OCR yet); line-item parser expects `2+` space column separators in `pdftotext -layout` output; Render free tier sleeps when idle (30–60s first wakeup) and Neon computes scale to zero when idle.

**Quick local demo (local Postgres on `:5433` + in-memory storage emulator on `:9090`):**
```bash
./scripts/local_preview.sh
# Open http://localhost:8080
```

**With `.env` / `.env.local` (Neon Postgres + Neon Object Storage):**
```bash
cp .env.example .env   # fill DATABASE_URL, DATABASE_URL_UNPOOLED, AUTH_SECRET, AWS_*
go run ./cmd/migrate up
go run ./cmd/seed          # add --reset to wipe test POs/PDFs and re-seed fresh users
go run ./cmd/server
```

**Run build & full automated test suite:**
```bash
npm run build && go test -v -race ./...
```
