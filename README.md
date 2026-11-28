# PEP Brands Internal Purchase Order (PO) Portal

- **Full Name**: Vian
- **Admission Number**: `23JE1082`
- **GitHub Repository**: `23JE1082_mCaffeine_FDE`
- **Live URL**: https://two3je1082-mcaffeine-fde.onrender.com

---

## 1. Tech Stack

| Layer | Technology | Purpose |
| :--- | :--- | :--- |
| **Backend** | **Go 1.23**, `chi/v5`, `log/slog` | Layered modular monolith with structured JSON logging |
| **Auth & Security** | `golang.org/x/crypto/bcrypt`, HS256 JWT, DB Refresh Tokens | Password hashing, stateless access tokens (`HttpOnly` cookies / `Bearer`), and rotating refresh sessions |
| **Database** | **Neon PostgreSQL**, `jackc/pgx/v5`, `golang-migrate/v4` | ACID storage, connection pooling (`pgxpool`), and versioned SQL migrations |
| **Object Storage** | **Neon Object Storage** (AWS SigV4 S3 API) + Supabase fallback | Private `uploads` bucket for original PDFs with 5-minute presigned download URLs |
| **PDF Engine** | **Poppler (`pdftotext -layout`)** via `stdin`/`stdout` | Deterministic, zero-temp-file layout extraction and garble/scan detection |
| **Frontend** | **HTML5, Vanilla JS, Tailwind CSS** (via `//go:embed`) | Single-binary embedded UI with Light/Dark mode, KPI cards, editable review form, and PDF preview |
| **Infrastructure** | **Multi-stage Docker** (`golang:1.23-bookworm` → `debian:bookworm-slim`) on **Render** | Minimal non-root runtime image with `poppler-utils` and automated DB/storage wiring |

---

## 2. Test Logins & Roles

Seeded idempotently via `go run ./cmd/seed`:

| Username | Email | Password | Role | Purpose |
| :--- | :--- | :--- | :--- | :--- |
| `creator1` | `creator1@pepbrands.local` | `Creator1@123` | Creator | Uploads/creates, edits, and submits POs |
| `creator2` | `creator2@pepbrands.local` | `Creator2@123` | Creator | Verifies cross-creator isolation |
| `approver1` | `approver1@pepbrands.local` | `Approver1@123` | Approver | Reviews `SUBMITTED` queue and approves/rejects |
| `lead1` | `lead1@pepbrands.local` | `Lead1@123` | Creator + Approver | Verifies separation of duties (cannot self-approve/reject) |

*(Public self-signup is intentionally omitted: financial approval accounts must be provisioned internally.)*

---

## 3. Implemented Scope

- **Authentication & Workflow Governance**:
  - `bcrypt` credential login issuing 15-minute HS256 Access JWTs (`pep_access`) and 7-day DB-backed rotating & revocable Refresh Tokens (`pep_refresh`).
  - Role-based access control (`RequireCreator`, `RequireApprover`), creator isolation across POs, separation-of-duties guard blocking self-approval/rejection, mandatory rejection reasons, and append-only audit logs (`po_action_history`).
  - Atomic state machine (`DRAFT → SUBMITTED → APPROVED | REJECTED → SUBMITTED`) enforced in PostgreSQL transactions.
- **Cloud Hosting & Persistence**:
  - Dockerized Go service hosted on Render backed by Neon PostgreSQL (`DATABASE_URL` pooled for runtime traffic, `DATABASE_URL_UNPOOLED` direct for migrations) and a private Neon Object Storage bucket (`uploads`).
  - `/health` endpoint verifying active database readiness (`200` / `503`), sanitized HTTP error responses (no stack traces), and environment template (`.env.example`).
- **Digital PDF Extraction & Validation (L1 + L2)**:
  - **L1 (Header & Totals)**: Extracts `po_number`, `po_date`, `vendor_name`, and `document_total`, normalizes Indian currency (`₹`, `Rs.`, `INR`) and dates, checks arithmetic & duplicates, and tracks `extraction_method`.
  - **L2 (Line Items)**: Parses line-item tables (`sku`, `description`, `quantity`, `unit_price`, `line_total`) including wrapped multi-line descriptions (`MC-027`).
  - **Sample PDFs Verified**:
    - `sample_1_digital.pdf`: Extracts 5 items (`₹2,54,200.00`, `totals_match: true`, wrapped `MC-027` merged).
    - `sample_2_mismatch.pdf`: Flags `₹1,24,500.00` line-item sum vs. `₹1,42,500.00` printed total and blocks submission until corrected.
    - `sample_3_resent.pdf`: Rejects duplicate `PO-2026-001` without exposing existing owner or PO data.
    - `sample_4_garbled.pdf`: Detects unreadable text encoding (`extraction_method: "manual"`), avoids injecting garbage text, and opens a clean editable form beside the signed PDF preview.

---

## 4. System Architecture

The application is built as a **layered Go Modular Monolith** with strict boundaries between HTTP transport, business logic, SQL persistence, PDF parsing, and object storage:

```mermaid
flowchart TB
    Client["Browser UI (Light/Dark) / API Client"]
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
    REPO -->|"pgxpool (Pooled Runtime) / pgx (Unpooled Migrations)"| DB[("Neon PostgreSQL")]
```

### Package Layout
- `cmd/server`, `cmd/migrate`, `cmd/seed`, `cmd/mockstorage`: Binaries for the HTTP server, SQL migrations, idempotent user seeding (`--reset` support), and a local S3-compatible emulator.
- `internal/domain`: Core domain models (`User`, `PurchaseOrder`, `LineItem`, `ActionHistory`) and typed sentinel errors.
- `internal/service`: `AuthService` (JWT + refresh token lifecycle), `POService` (ACID state transitions, ownership & separation-of-duties rules), and `EvaluatePOChecks`.
- `internal/repository/postgres`: SQL repositories accepting `DBTX` (`*pgxpool.Pool` or `pgx.Tx`), using `FOR UPDATE` row locks and conditional atomic state updates.
- `internal/pdf`: `pdftotext -layout` runner, readability heuristic (`CheckReadability`), Indian currency/date normalizers, and table parser.
- `internal/storage`: AWS SigV4 path-style S3 client (`s3.go`) with Supabase Storage fallback (`supabase.go`).
- `internal/transport/http`: `chi` router, auth/role middlewares, JSON handlers, and embedded static file serving (`web/`).
- `migrations/` & `web/`: Embedded `.up`/`.down` SQL migrations and embedded frontend assets (`index.html`, `app.js`, `styles.css`).

---

## 5. Sample Request Workflow

The core ingestion path streams the uploaded PDF directly through Poppler in memory, enforces uniqueness before writing blobs, persists the PO and line items inside one ACID transaction, and returns a short-lived signed URL for side-by-side verification:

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
    MW->>MW: Verify HS256 JWT & Creator Role
    MW->>Handler: Forward authorized request
    Handler->>PDF: Verify %PDF- magic bytes & pipe to `pdftotext -layout - -`
    PDF-->>Handler: Layout text -> CheckReadability -> ParseDigitalPOText (or manual fallback)
    Handler->>DB: ExistsPONumber check (fast duplicate guard, no owner leak)
    Handler->>S3: SigV4 PUT /{bucket}/pos/{userId}/uploads/{rand}.pdf
    S3-->>Handler: 200 OK
    Handler->>DB: BEGIN Tx -> INSERT purchase_orders (UNIQUE po_number) + po_line_items + po_action_history ('CREATED') -> COMMIT
    Handler->>S3: Generate 5-minute SigV4 Presigned GET URL
    Handler-->>Creator: 201 Created (DRAFT PO + validation issues/warnings + signed PDF URL)
```

Once uploaded as a `DRAFT`, the PO moves through the remaining stages:
1. **Review & Submit**: The creator edits header fields or line items (including 1-click math reconciliation helpers in the UI) and calls `POST /api/pos/{id}/submit`, which re-runs all server-side math and duplicate checks before moving the PO to `SUBMITTED`.
2. **Approve or Reject**: A distinct Approver reviews the `SUBMITTED` queue alongside the presigned PDF preview and either approves (`APPROVED`, terminal) or rejects with a mandatory reason (`REJECTED`, allowing the creator to fix and resubmit).

---

## 6. Key Design Decisions & Trade-Offs

| Decision | Choice Made | Rationale & Trade-Offs |
| :--- | :--- | :--- |
| **Architecture** | **Go Modular Monolith** | Eliminates microservice network hops and multi-container cold starts while preserving strict package boundaries (`domain`, `service`, `repository`, `transport`). Enables single-DB **ACID transactions** across headers, line items, and audit history. |
| **PDF Extraction** | **`pdftotext -layout` (`stdin`/`stdout`) + deterministic parser** | Zero API cost, zero LLM hallucination risk, zero external vendor document leakage, and sub-50ms execution with no temp files on disk. Trade-off: requires Poppler in the container image and falls back to manual entry for scanned/custom-encoded PDFs. |
| **Authentication** | **15m HS256 Access JWT + DB-backed Rotating Refresh Token** | Balances stateless request speed with instant DB revocation, token rotation (`replaced_by`), and replay detection (reusing a rotated refresh token revokes the user's active session chain). |
| **Database Connections** | **Pooled `DATABASE_URL` + Unpooled `DATABASE_URL_UNPOOLED` + IPv4-first DNS** | Runtime traffic uses Neon's PgBouncer pooler, while `golang-migrate` uses direct connections (`UNPOOLED`) to avoid transaction-pooling issues. Added an IPv4-first `LookupFunc` + 5s `ConnectTimeout` in `internal/db/postgres.go` so unreachable IPv6 (`AAAA`) routes fail fast. |
| **Object Storage** | **Neon Object Storage (`s3.go`, path-style SigV4) + Supabase fallback** | Consolidates Postgres and private PDF storage (`uploads`) inside one Neon project without 7-day project pauses, using standard AWS SigV4 presigned URLs. |
| **Money & Dates** | **`BIGINT` paise + `DATE` (`YYYY-MM-DD`)** | Prevents IEEE-754 floating-point rounding drift in financial totals; UI formats Indian grouping (`₹1,24,500.00`) and `DD-MM-YYYY` dates cleanly. |
| **Frontend Delivery** | **Embedded HTML/JS/Tailwind (`//go:embed`)** | Ships everything in one container with zero CORS configuration or separate static hosting, while providing Light/Dark mode, KPI filters, drag-and-drop upload, math fix buttons, and inline PDF preview. |
| **Deletion & Demo Reset** | **`DRAFT`-only `DELETE /api/pos/{id}` + `POST /api/admin/reset`** | Creators can discard unsubmitted `DRAFT`s, while submitted/decided POs and audit trails stay immutable. Approvers can reset demo records via the **Reset All POs** button (`ALLOW_DEMO_RESET`, defaults `true` for testing and toggleable to `false` in production). |

---

## 7. Readability Heuristic & OCR Extension Path

- **Readability Heuristic** (`internal/pdf/garble.go`, `CheckReadability`):
  1. Flags `< 40` non-whitespace characters as an image scan.
  2. Requires `>= 85%` standard printable ASCII + `₹`/`–`/`—` (rejects custom font/CID garbling like `sample_4_garbled.pdf`'s `×¸÷ ¿«°×¦¶...`).
  3. Requires `>= 45%` alphanumeric characters and `>= 2` PO domain keywords (`purchase`, `order`, `vendor`, `total`, `qty`, `sku`, etc.).
- **Adding OCR Later**: Install `tesseract-ocr` in `Dockerfile`, render pages via `pdftoppm -png -r 200` → `tesseract stdin stdout --psm 6`, adapt `ParseDigitalPOText` for boxed/noisy layouts, and route extracted values through the existing `EvaluatePOChecks` server validation pipeline.

---

## 8. Edge Cases Handled, Limitations & Local Setup

- **Formatting Messiness Handled**: `₹` / `Rs.` / `INR` symbols with Indian lakh grouping (`1,24,500.00`), mixed date formats (`15-11-2026`, `15/11/2026`, `15.11.2026`, `15 Nov 2026`), label variants (`PO Number`, `P.O. #`, `Order No.`), wrapped 2-line descriptions (`MC-027`), and garbled text layers.
- **Known Limitations**: Scanned/garbled PDFs require manual data entry (OCR out of scope); the line-item parser expects `2+` space column separators from `pdftotext -layout`; Render free instances and Neon free computes scale down when idle (30–60s cold wake-up on the first request).

**Quick local demo (local Postgres on `:5433` + in-memory storage emulator on `:9090`):**
```bash
./scripts/local_preview.sh
# Open http://localhost:8080
```

**Run against Neon Postgres & Neon Object Storage:**
```bash
cp .env.example .env   # set DATABASE_URL, DATABASE_URL_UNPOOLED, AUTH_SECRET, AWS_*
go run ./cmd/migrate up
go run ./cmd/seed      # add --reset to wipe POs/PDFs and re-seed default users
go run ./cmd/server
```

**Run build & automated test suite:**
```bash
npm run build && go test -v -race ./...
```
