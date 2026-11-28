# PEP Brands Internal Purchase Order (PO) Portal

- **Full Name**: Vian
- **Admission Number**: `23JE1082`
- **GitHub Repository**: `23JE1082_mCaffeine_FDE`
- **Live URL**: https://two3je1082-mcaffeine-fde.onrender.com

---

## 1. Test Logins & Roles

Seeded idempotently via `go run ./cmd/seed`:

| Username | Email | Password | Role | Purpose |
| :--- | :--- | :--- | :--- | :--- |
| `creator1` | `creator1@pepbrands.local` | `Creator1@123` | Creator | Uploads/creates, edits, and submits POs |
| `creator2` | `creator2@pepbrands.local` | `Creator2@123` | Creator | Verifies cross-creator isolation (`404`) |
| `approver1` | `approver1@pepbrands.local` | `Approver1@123` | Approver | Reviews `SUBMITTED` queue and approves/rejects |
| `lead1` | `lead1@pepbrands.local` | `Lead1@123` | Creator + Approver | Verifies separation of duties (`403` on self-approval) |

*(Public self-signup is omitted intentionally: financial approval accounts must be provisioned internally.)*

---

## 2. Tech Stack, Libraries & Starter Templates

No external starter template or boilerplate was used; the backend and embedded UI were written from scratch using the libraries below:

| Layer | Libraries & Tools | Purpose |
| :--- | :--- | :--- |
| **Backend** | **Go 1.23**, `github.com/go-chi/chi/v5`, `log/slog` | Layered modular monolith, HTTP routing/middlewares, structured JSON logs |
| **Auth & Security** | `golang.org/x/crypto/bcrypt`, HS256 JWT (`crypto/hmac`), DB Refresh Tokens | Password hashing, stateless 15m Access JWTs (`HttpOnly` cookies / `Bearer`), 7d rotating refresh sessions |
| **Database** | **Neon PostgreSQL**, `github.com/jackc/pgx/v5`, `github.com/golang-migrate/migrate/v4` | ACID transactions, pooled runtime (`pgxpool`), unpooled schema migrations |
| **Object Storage** | **Neon Object Storage** (AWS SigV4 S3 client) + Supabase Storage fallback | Private `uploads` bucket for source PDFs with 5-minute presigned GET URLs |
| **PDF Engine** | **Poppler (`pdftotext -layout`)** via `stdin`/`stdout` | In-memory layout-preserving text extraction and garble/scan detection |
| **Frontend** | **HTML5, Vanilla JS, Tailwind CSS CDN, Google Fonts (`Inter`, `JetBrains Mono`)** via `//go:embed` | Single-binary UI with Light/Dark mode, KPI filters, math fix helpers, and inline PDF viewer |
| **Deployment** | **Multi-stage Docker** (`golang:1.23-bookworm` → `debian:bookworm-slim`) on **Render** | Non-root container with `poppler-utils` and environment-based config |

---

## 3. Implemented Scope (Core A + Core B + Part 1 L1 & L2)

- **Core A (Compulsory)**: `bcrypt` login, HS256 Access JWT + DB-backed rotating/revocable Refresh Tokens, server-side RBAC, creator isolation, separation of duties (no self-approval/rejection), atomic PostgreSQL status flow (`DRAFT → SUBMITTED → APPROVED | REJECTED → SUBMITTED`), mandatory rejection reason, and append-only `po_action_history`.
- **Core B (Compulsory)**: Dockerized Go service on Render, Neon PostgreSQL (with unique `po_number` index), private Neon Object Storage (`uploads` bucket + 5-min presigned PDF links), `/health` DB connectivity check (`200` / `503`), sanitized HTTP errors (no stack traces), structured logs, and `.env.example`.
- **Part 1 — L1 & L2 Working**:
  - **L1**: Digital PDF upload (≤ 5 MB) → `pdftotext -layout` extraction → header (`po_number`, `po_date`, `vendor_name`), `document_total`, server-side math & duplicate checks, editable review form, `extraction_method` persisted & displayed.
  - **L2**: Line-item table extraction (`sku`, `description`, `quantity`, `unit_price`, `line_total`) including wrapped multi-line descriptions (`MC-027`).
  - **Sample Data Verified (uploaded via UI / `POST /api/pos/upload`)**:
    - `sample_1_digital.pdf`: Extracts all 5 items (`₹2,54,200.00`, `totals_match: true`, wrapped `MC-027` merged).
    - `sample_2_mismatch.pdf`: Flags `₹1,24,500.00` line sum vs. `₹1,42,500.00` printed total and blocks submit until fixed.
    - `sample_3_resent.pdf`: Blocked as duplicate `PO-2026-001` without revealing existing owner or PO details.
    - `sample_4_garbled.pdf`: Detected as unreadable text layer (`extraction_method: "manual"`), injects zero garbage text, and opens a clean form beside the signed PDF preview. *(Optional OCR challenge was not implemented; see Section 6.)*

---

## 4. Architecture & Request Journey

### System Architecture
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

### Upload Request Journey (`browser → backend → storage → database → response`)
```mermaid
sequenceDiagram
    autonumber
    actor Creator as Browser (Ops Executive)
    participant Backend as Backend (Middleware -> POHandler -> POService)
    participant PDF as PDF Engine (pdftotext -layout)
    participant Storage as Neon Object Storage (uploads)
    participant DB as Neon PostgreSQL (ACID Tx)

    Creator->>Backend: POST /api/pos/upload (multipart PDF <= 5 MB + pep_access cookie)
    Backend->>Backend: Validate HS256 JWT (401) & Creator role (403)
    Backend->>PDF: Check %PDF- magic bytes & pipe bytes to `pdftotext -layout - -`
    PDF-->>Backend: Layout text -> CheckReadability -> ParseDigitalPOText (or manual fallback)
    Backend->>DB: ExistsPONumber duplicate check (fast 409 before uploading blob)
    Backend->>Storage: SigV4 PUT /{bucket}/pos/{userId}/uploads/{rand}.pdf
    Storage-->>Backend: 200 OK
    Backend->>DB: BEGIN Tx -> INSERT purchase_orders + po_line_items + po_action_history ('CREATED') -> COMMIT
    Backend->>Storage: Generate 5-minute SigV4 Presigned GET URL
    Backend-->>Creator: 201 Created (DRAFT PO + validation issues/warnings + signed PDF URL)
```

---

## 5. `401 / 403 / 404` Choices & Permission Check Locations

- **`401 Unauthorized`**: Missing, malformed, tampered (`alg: none`), or expired Access JWT, or revoked/reused Refresh Token.
- **`403 Forbidden`**: Authenticated user lacks role capability (`approver1` attempting create/edit/submit/delete; `creator1` attempting approve/reject) OR attempts **self-approval / self-rejection** (`lead1` on their own PO).
- **`404 Not Found` (Cross-creator PO access)**: When `creator2` requests `GET / PUT / DELETE / submit / pdf` for a PO owned by `creator1`, the server returns **`404` instead of `403`**. Returning `403` confirms that a given PO UUID exists under another creator; `404` prevents ID enumeration (consistent with duplicate-PO errors concealing owner details).

| Security / Workflow Rule | HTTP Code | Exact Code Location |
| :--- | :--- | :--- |
| Valid Access JWT | `401` | `RequireAuth` in `internal/transport/http/middleware/auth.go:L20-L39` |
| Creator / Approver role check | `403` | `RequireCreator` (`L42-L55`) & `RequireApprover` (`L58-L71`) in `middleware/auth.go` |
| Creator isolation (`GET` by ID) | `404` | `canViewPO` (`L664-L672`) & `GetPO` (`L227-L229`) in `internal/service/po_service.go` |
| Creator-only edit & editable status lock | `404` / `409` | `UpdatePO` (`L258-L264`) & `SubmitPO` (`L329-L334`) in `internal/service/po_service.go` |
| Draft-only delete | `404` / `409` | `DeleteDraftPO` in `internal/service/po_service.go:L549-L586` |
| No self-approve / self-reject | `403` | `decidePO` (`L436-L438`) in `internal/service/po_service.go` & SQL `WHERE created_by <> $2::uuid` in `internal/repository/postgres/po_repo.go:L373` |
| Atomic single approve/reject | `409` | `TransitionDecision` in `internal/repository/postgres/po_repo.go:L366-L380` |
| Mandatory non-empty rejection reason | `400` | `RejectPO` in `internal/service/po_service.go:L409-L415` |
| Unique `po_number` across all statuses | `409` | `uq_purchase_orders_po_number_normalized` in `migrations/000001_init_schema.up.sql:L38-L40` |

---

## 6. Readable vs. Unreadable PDFs & Adding OCR

- **How readability is detected** (`CheckReadability` in `internal/pdf/garble.go`):
  1. Fewer than `40` non-whitespace characters → treated as an image scan.
  2. Fewer than `85%` standard printable ASCII + `₹`/`–`/`—` → rejected as a garbled custom font encoding (e.g., `sample_4_garbled.pdf`'s `×¸÷ ¿«°×¦¶...`).
  3. Fewer than `45%` alphanumeric characters or fewer than `2` PO keywords (`purchase`, `order`, `vendor`, `total`, `qty`, `sku`, etc.) → treated as non-usable text and routed to manual entry (`extraction_method: "manual"`).
- **How OCR would be added (not attempted; skipped cleanly per brief)**:
  - Install `tesseract-ocr` in `Dockerfile`, render pages with `pdftoppm -png -r 200` and run `tesseract stdin stdout --psm 6` when `CheckReadability` fails, set `extraction_method = "ocr"`, extend parser rules for `Purchase Order No.` / `Sr.` / `Grand Total` layouts, and run the exact same `EvaluatePOChecks` server math and duplicate validations (since OCR often confuses `1`/`l`/`I` or `0`/`O`).

---

## 7. Key Decisions & Trade-Offs

- **Go Modular Monolith + Embedded Frontend (`//go:embed`)**: Avoids microservice latency/CORS and multi-service free-tier cold starts while allowing single-DB ACID transactions across `purchase_orders`, `po_line_items`, and `po_action_history`.
- **Poppler `pdftotext -layout` (`stdin`/`stdout`) vs. LLMs**: Zero API cost, zero hallucinated numbers, no third-party supplier data exposure, and no temp files on disk.
- **15m HS256 Access JWT + DB Rotating Refresh Tokens**: Stateless fast auth paired with immediate session revocation and reuse detection (`replaced_by` replay revokes all user refresh tokens).
- **Neon Pooled + Unpooled URLs & IPv4-first DNS**: Runtime uses PgBouncer (`DATABASE_URL`); migrations use `DATABASE_URL_UNPOOLED`. Custom IPv4-first `LookupFunc` + 5s `ConnectTimeout` (`internal/db/postgres.go`) prevents stalls on unreachable IPv6 `AAAA` routes.
- **`BIGINT` Paise & `DATE` (`YYYY-MM-DD`)**: Eliminates floating-point rounding drift in server checks; UI displays `₹1,24,500.00` and `DD-MM-YYYY`.
- **Draft Delete + Env-Gated Demo Reset**: Creators can delete unsubmitted `DRAFT`s (`DELETE /api/pos/{id}`); submitted/decided history remains immutable (`409`). Approvers have a **Reset All POs** control (`POST /api/admin/reset`, controlled by `ALLOW_DEMO_RESET`, defaulting `true` for test resets and switchable to `false` in production).

---

## 8. Running Locally

**Quick local stack (Docker Postgres on `:5433` + built-in in-memory storage emulator on `:9090`):**
```bash
./scripts/local_preview.sh
# Open http://localhost:8080
```

**Using `.env` / `.env.local` (Neon PostgreSQL + Neon Object Storage):**
```bash
cp .env.example .env   # set DATABASE_URL, DATABASE_URL_UNPOOLED, AUTH_SECRET, AWS_*
go run ./cmd/migrate up
go run ./cmd/seed      # add --reset to clear test POs/PDFs and re-seed default users
go run ./cmd/server
```

**Build & run automated tests:**
```bash
npm run build && go test -v -race ./...
```

---

## 9. Known Limitations & What I Would Do Next

- **Messiness Handled**: `₹`/`Rs.`/`INR` currency prefixes with Indian lakh grouping (`1,24,500.00`), mixed `DD-MM-YYYY` / `DD/MM/YYYY` / `DD.MM.YYYY` / `15 Nov 2026` dates, label variations (`PO Number`, `Order No.`, `P.O. #`), wrapped 2-line descriptions (`MC-027`), and garbled text layers.
- **Known Limitations**: Scanned/garbled PDFs require manual entry (no OCR); table parser relies on `2+` spaces between columns in `pdftotext -layout` output; Render free tier (30–60s cold wake-up) and Neon free compute scale down when idle.
- **What I Would Do Next**: Add `tesseract-ocr` fallback for unreadable PDFs, vendor-specific parser profiles for non-tabular PDFs, pagination/CSV audit export, and automated CI checks on PRs.
