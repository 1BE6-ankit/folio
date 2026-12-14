# Folio — Product Requirements & System Architecture Specification

> **Product Name:** Folio  
> **Category:** Commercial Multi-Tenant Granular Expense & Receipt Intelligence Platform  
> **Target Platforms:** Web (React), iOS & Android (React Native / Expo) — **100% Feature Parity**  
> **Primary Region & Compliance:** EU-First (GCP `europe-west3` Frankfurt), GDPR-Compliant from Day 1  
> **Core Differentiator:** Line-item semantic receipt tracking, unlimited hierarchical categorization, cross-cutting behavioral modifiers, auto-learning item mappings, and a sleek "Digital Master Ledger" experience.

---

## 1. Product Vision & Core Concepts

Most expense trackers stop at the merchant level (e.g., *"Penny — 66.04 EUR"*). **Folio** digitizes and elevates line-by-line personal accounting into a commercial-grade, high-craft SaaS product with Trade Republic-level visual clarity and responsiveness.

### 1.1 Domain Model Concepts

1. **Workspaces (Multi-Tenant Isolation):**
   - Every user belongs to one or more `Workspaces` (auto-provisioned personal workspace on first login; architected for future shared household/business workspaces).
   - All domain records, hierarchies, modifiers, bills, recurring templates, mappings, and receipt images are strictly scoped to `workspace_id`.

2. **Unlimited-Depth Category Hierarchy:**
   - Users construct an arbitrary-depth tree of categories (e.g., `Essentials -> Food -> Fruits -> W-Melon`, `Fixed -> Subscriptions -> Urban`, `Misc -> Clothes`).
   - **Root Nodes (Umbrellas)** carry:
     - A distinct **semantic color** (inherited visually by descendant nodes unless overridden).
     - An **`include_in_baseline`** default boolean (e.g., `true` for `Essentials` & `Fixed`; `false` for `Investments` & `One-Offs / Travel`).
   - Users can manage the full tree in a dedicated Hierarchy Manager **and** create new nodes on the fly inline while entering or tagging a bill.
   - Every bill (or every line item inside a bill) must be assigned to at least one node at any depth in the tree.

3. **Built-in Cross-Cutting Modifiers:**
   - First-class, user-defined behavioral tags orthogonal to the category tree (e.g., `Healthy` [`+`], `Lazy / Convenience` [`-L`], `Treat / Extra` [`-X`], `Vegan` [`-LV`]).
   - Attachable (many-to-many) to bill line items (or single-line bills).
   - Enables powerful cross-category slicing (e.g., *"How much did I spend on `-L` (Lazy/Convenience) items across Food, Meat, and Snacks this month?"*).

4. **Auto-Learning Item Mappings (Top-5 History):**
   - Whenever a user maps a raw receipt item (e.g., `Bio Blattspinat` at `Penny` $\rightarrow$ Category `Shake` + Modifiers `[]`), Folio records the mapping normalized by `(workspace_id, normalized_merchant, normalized_raw_item_name)`.
   - Up to the **5 most recent distinct mappings** are retained per item key.
   - On subsequent scans or manual entries:
     - Folio automatically pre-selects the **most recently used mapping** as default.
     - The UI exposes a sleek one-tap pill selector displaying up to the **4 other recent mappings** so users can instantly switch when an item is used differently.

5. **Granular Line Items + Overview Display Name Roll-Up:**
   - Bills can contain multiple individually categorized line items (e.g., a supermarket receipt) **and/or** a bill-level **`overview_display_name`** (e.g., `"TK-Maxx Clothes"`, `"Amazon lifting belt"`) paired with an **`overview_category_id`** (e.g., `Misc -> Clothes`).
   - **Display Rule:** If `overview_display_name` is set, the Monthly Ledger and Summary views display that single human-readable name under its assigned category/umbrella with its net total and a subtle item-count indicator (e.g., `3 items`).
   - **Data Integrity Rule:** All underlying line items remain stored, inspectable on tap, and retain their category labels so multi-month/yearly category analytics stay 100% accurate.

6. **Bill-Level Notes:**
   - Notes exist strictly at the **bill level** (not per line item), capturing context such as `"Work -> Home"`, `"machine fault"`, or `"deferred to 15th Aug"`.

7. **Running Monthly Accumulators (Organic Grouping):**
   - Micro-transactions with the same merchant or leaf category (e.g., coin-operated `Laundry`, `Miles` carsharing, `Lime` scooters) are entered as fast individual bills with dates and bill-level notes.
   - The Monthly Ledger automatically aggregates them into collapsible monthly summary rows/cards showing the cumulative sum and expandable dated entries.

8. **Recurring Templates with One-Tap Confirm:**
   - Fixed monthly commitments (`Rent`, `Sparkasse`, `PYUR`, `BVG`, `SIM`, `Urban`, etc.) are defined as recurring templates.
   - Each accounting month surfaces pending templates as **Draft / Pending** items with a **One-Tap Confirm** (or quick-edit-and-confirm) workflow.

9. **Baseline ("Normal") vs. Total Spend:**
   - Dashboards and the Monthly Ledger compute both **Baseline (Normal) Spend** (sum of umbrellas configured as `include_in_baseline = true`) and **Total Spend** (all umbrellas).
   - Interactive umbrella filter pills allow ticking/unticking any umbrella on or off dynamically during exploration without altering saved defaults.

---

## 2. Exact Accounting & Currency Rules

To guarantee zero floating-point drift, **all monetary amounts are stored as 64-bit integers in minor currency units (`BIGINT`)** (e.g., `1992` represents `19.92 EUR`).

### 2.1 Currency Handling
- Workspace default base currency: `EUR` (configurable per workspace).
- Every bill stores:
  - `currency_code` (ISO 4217, default workspace base currency, e.g., `EUR`)
  - `exchange_rate` (`NUMERIC(18,8)`, default `1.00000000` when matching base currency; auto-fetched on date selection with manual override).
- Derived base-currency amounts are computed and persisted on write to ensure fast SQL aggregation.

### 2.2 Per-Item & Per-Bill Accounting Math
For each line item $i$ in bill $B$:
- $g_i \in \mathbb{Z}$: `gross_amount_minor` (signed integer; negative values supported for refunds or Pfand bottle returns).
- $d_i \in \mathbb{Z}_{\ge 0}$: `discount_amount_minor` (optional per-item discount, default $0$).
- Net item amount before split:
  $$n_i = g_i - d_i$$
- Optional split / "My Share" control (either divisor $k_i \ge 1$, e.g., $k_i = 2$ for 50/50 split, or explicit `my_share_amount_minor` $s_i$):
  $$e_i = \begin{cases} s_i & \text{if explicit share is set} \\ \text{round}\!\left(\frac{n_i}{k_i}\right) & \text{if split divisor } k_i \text{ is set} \\ n_i & \text{otherwise} \end{cases}$$
- Effective base-currency amount:
  $$e_i^{\text{base}} = \text{round}(e_i \cdot r_{\text{fx}})$$

For bill $B$:
- Bill-level optional discount: $d_B \in \mathbb{Z}_{\ge 0}$ (for cart-wide coupons not tied to a single item).
- Automatic total discount roll-up:
  $$D_B = d_B + \sum_{i \in B} d_i$$
- Total gross amount: $G_B = \sum_{i \in B} g_i$ (or directly entered bill gross when entered without itemized breakdown).
- Total net amount (before bill-level split): $N_B = G_B - D_B$.
- If a bill-level split ($k_B$ or $s_B$) is applied instead of per-item splits, effective bill spend is:
  $$E_B = \begin{cases} s_B & \text{if explicit bill share is set} \\ \text{round}\!\left(\frac{N_B}{k_B}\right) & \text{if bill split divisor } k_B \text{ is set} \\ \sum_{i \in B} e_i - d_B & \text{otherwise} \end{cases}$$
- **Accounting Date vs. Transaction Date:**
  - `transaction_date` (`DATE`): actual purchase date on receipt.
  - `accounting_month` (`CHAR(7)`, format `YYYY-MM`, derived from `accounting_date` which defaults to `transaction_date`, user-overridable for deferred billing). All monthly ledgers and monthly charts group by `accounting_month`.

---

## 3. System Architecture Overview

```text
┌─────────────────────────────────────────────────────────────────────────┐
│                          Clients (100% Parity)                          │
│   ┌───────────────────────────────┐  ┌──────────────────────────────┐   │
│   │  React Web App (apps/web)     │  │ Expo iOS & Android App       │   │
│   │  Vite + Tailwind + TS         │  │ (apps/mobile) RN + NativeWind│   │
│   └──────────────┬────────────────┘  └──────────────┬───────────────┘   │
│                  │        Shared packages/shared    │                   │
└──────────────────┼──────────────────────────────────┼───────────────────┘
                   │ OIDC PKCE                        │ HTTPS / REST + SSE
                   ▼                                  ▼
┌──────────────────────────────┐      ┌───────────────────────────────────┐
│   Keycloak Pod (Auth / IAM)  │      │     Go Core API (services/api)    │
│  - Google & Apple OAuth IdP  │◄─────┤  - Chi Router + JWKS Validator    │
│  - Realm Export Auto-Import  │ JWKS │  - Multi-Tenant Workspace Guard   │
│  - PKCE Clients (Web/Mobile) │      │  - Image Compression (WebP/EXIF)  │
└──────────────┬───────────────┘      │  - Accounting, Trees, Analytics   │
               │                      └──────┬──────────────┬─────────────┘
               ▼                             │              │ Internal HTTP
      ┌─────────────────┐                    │              ▼
      │  PostgreSQL 16  │◄───────────────────┘   ┌────────────────────────┐
      │  - folio db     │                        │  Go OCR Microservice   │
      │  - keycloak db  │                        │  (services/ocr)        │
      │  - ltree/pg_trgm│                        │  Pluggable Provider:   │
      └─────────────────┘                        │   1. Ollama (Local) ───┼──► MacBook Ollama
                                                 │   2. Mock (CI/Tests)   │    (host.k3d.internal:11434)
      ┌─────────────────┐                        │   3. Cloud Vision (TBD)│
      │ Object Storage  │◄───────────────────────┴────────────────────────┘
      │ - MinIO (k3d)   │  Private Bucket (Compressed WebP Receipts & PDFs)
      │ - GCS (GCP GKE) │
      └─────────────────┘
```

### 3.1 Core Tech Stack

| Layer | Technology | Rationale |
| :--- | :--- | :--- |
| **Core Backend** | Go 1.23+, `chi/v5`, `pgx/v5`, `sqlc`, `golang-migrate`, `log/slog` | Fast, strongly typed, low-memory footprint in K8s, idiomatic SQL safety. |
| **OCR Microservice** | Go 1.23+ (independent deployable pod) | Clean `OCRProvider` interface; connects to MacBook Ollama locally, swappable for Gemini/OpenAI/Document AI in commercial prod. |
| **Database** | PostgreSQL 16 (`ltree`, `pg_trgm`, `uuid-ossp`) | Unlimited tree depth queries, fuzzy item search, strict relational integrity. |
| **Authentication** | Keycloak 26+ (separate pod) | Enterprise OIDC/OAuth2, Google & Apple IdP brokering, PKCE for Web/Mobile, zero vendor lock-in. |
| **Object Storage** | MinIO (local k3d) / Google Cloud Storage (GKE) | Production best practice; S3-compatible/unified `StorageProvider` interface; private buckets + signed URLs. |
| **Image Compression** | Go pipeline (`chai2010/webp` or pure-Go JPEG/WebP + `disintegration/imaging`) | Resizes max dimension to `1600px`, compresses to quality `78`, strips all EXIF/GPS metadata. |
| **Web Frontend** | React 19, TypeScript, Vite, Tailwind CSS v4, TanStack Query, Framer Motion, Recharts | Crisp Trade Republic responsiveness, fast HMR, strict type sharing. |
| **Mobile App** | React Native (Expo SDK 52+), Expo Router, NativeWind, `react-native-reanimated`, `expo-camera`, `expo-haptics`, `expo-auth-session` | True native iOS & Android performance with shared TS business logic and design tokens. |
| **Monorepo** | `pnpm` Workspaces + Go Workspace (`go.work`) | Shared `packages/shared` (API client, Zod schemas, math helpers, design tokens). |
| **Local K8s & DevEx** | `k3d` + `Tilt` (hot-reload) + `Makefile` (standalone execution & testing) | Local cluster parity with GKE + ability to run/test any service standalone. |
| **Cloud Target** | Google Cloud GKE (`europe-west3` Frankfurt), Kustomize overlays | EU data residency, GDPR compliance, Cloud SQL + GCS + Workload Identity ready. |

---

## 4. Database Schema (PostgreSQL 16)

All domain tables include `workspace_id UUID NOT NULL` with composite indexes leading on `workspace_id`.

### 4.1 Multi-Tenancy & IAM
- **`users`**: `id UUID PK`, `keycloak_sub TEXT UNIQUE NOT NULL`, `email TEXT NOT NULL`, `display_name TEXT`, `locale TEXT DEFAULT 'en-DE'`, `created_at`, `updated_at`, `deleted_at`.
- **`workspaces`**: `id UUID PK`, `name TEXT NOT NULL`, `base_currency CHAR(3) NOT NULL DEFAULT 'EUR'`, `created_by UUID FK(users)`, `created_at`, `updated_at`.
- **`workspace_members`**: `workspace_id UUID FK`, `user_id UUID FK`, `role TEXT CHECK (role IN ('owner','admin','member'))`, `created_at`. `PK (workspace_id, user_id)`.
- **`data_export_jobs`**: `id UUID PK`, `workspace_id UUID FK`, `requested_by UUID FK`, `status TEXT`, `object_key TEXT`, `expires_at TIMESTAMPTZ`, `created_at`.

### 4.2 Unlimited-Depth Category Hierarchy & Modifiers
- **`categories`**:
  - `id UUID PK`
  - `workspace_id UUID NOT NULL FK(workspaces) ON DELETE CASCADE`
  - `parent_id UUID NULL FK(categories) ON DELETE RESTRICT`
  - `root_umbrella_id UUID NOT NULL FK(categories)` (points to self if `parent_id IS NULL`; maintained atomically on create/move for $O(1)$ umbrella rollups)
  - `path LTREE NOT NULL` (e.g., `c_<uuid_no_dashes>.c_<child>...` for instant subtree queries via GIST index)
  - `depth INT NOT NULL DEFAULT 0`
  - `name TEXT NOT NULL`
  - `color_hex CHAR(7) NULL` (required on root umbrellas; optional override on descendants)
  - `icon TEXT NULL` (Lucide icon name)
  - `include_in_baseline BOOLEAN NOT NULL DEFAULT TRUE` (effective on root umbrellas)
  - `sort_order INT NOT NULL DEFAULT 0`
  - `archived_at TIMESTAMPTZ NULL`
  - `created_at`, `updated_at`
  - Indexes: `GIST(workspace_id, path)`, `BTREE(workspace_id, parent_id, sort_order)`, `BTREE(workspace_id, root_umbrella_id)`.

- **`modifiers`**:
  - `id UUID PK`, `workspace_id UUID NOT NULL FK`, `name TEXT NOT NULL`, `short_code TEXT NOT NULL` (e.g., `+`, `-L`, `-X`, `-LV`), `color_hex CHAR(7) NOT NULL`, `sort_order INT DEFAULT 0`, `archived_at TIMESTAMPTZ NULL`, `created_at`.
  - Unique: `(workspace_id, LOWER(name))`.

### 4.3 Bills, Line Items, Attachments & Recurring Templates
- **`bills`**:
  - `id UUID PK`, `workspace_id UUID NOT NULL FK`
  - `bill_number INT NOT NULL` (auto-incrementing per `(workspace_id, accounting_month)` for clean ledger numbering like `#13`)
  - `merchant_name TEXT NOT NULL` (e.g., `Penny`, `Amazon`, `Laundry`, `Rent`)
  - `normalized_merchant TEXT NOT NULL` (lowercased, trimmed for mapping lookup)
  - `overview_display_name TEXT NULL` (optional collapsed display name, e.g., `TK-Maxx Clothes`)
  - `overview_category_id UUID NULL FK(categories)` (required if bill has no line items OR if `overview_display_name` is set)
  - `note TEXT NULL` (**bill-level note only**)
  - `transaction_date DATE NOT NULL`
  - `accounting_date DATE NOT NULL`
  - `accounting_month CHAR(7) NOT NULL` (`YYYY-MM`, indexed)
  - `currency_code CHAR(3) NOT NULL DEFAULT 'EUR'`
  - `exchange_rate NUMERIC(18,8) NOT NULL DEFAULT 1.0`
  - `bill_discount_minor BIGINT NOT NULL DEFAULT 0`
  - `total_discount_minor BIGINT NOT NULL DEFAULT 0` (computed: `bill_discount_minor + SUM(item.discount_amount_minor)`)
  - `gross_amount_minor BIGINT NOT NULL`
  - `net_amount_minor BIGINT NOT NULL`
  - `split_divisor NUMERIC(6,2) NULL`
  - `my_share_amount_minor BIGINT NULL`
  - `effective_amount_minor BIGINT NOT NULL` (final user spend in bill currency)
  - `effective_base_amount_minor BIGINT NOT NULL` (final user spend in workspace base currency)
  - `status TEXT NOT NULL DEFAULT 'confirmed' CHECK (status IN ('draft','pending_recurring','confirmed'))`
  - `recurring_template_id UUID NULL FK(recurring_templates)`
  - `is_reconciled BOOLEAN NOT NULL DEFAULT FALSE` (digitizes the double-check marks in manual ledger)
  - `created_by UUID FK(users)`, `created_at`, `updated_at`
  - Indexes: `(workspace_id, accounting_month, transaction_date DESC)`, `(workspace_id, normalized_merchant)`.

- **`bill_items`**:
  - `id UUID PK`, `workspace_id UUID NOT NULL FK`, `bill_id UUID NOT NULL FK(bills) ON DELETE CASCADE`
  - `sort_order INT NOT NULL DEFAULT 0`
  - `raw_name TEXT NOT NULL` (text as printed on receipt or typed)
  - `normalized_raw_name TEXT NOT NULL`
  - `display_name TEXT NULL` (optional clean label)
  - `category_id UUID NOT NULL FK(categories)`
  - `quantity NUMERIC(10,3) NOT NULL DEFAULT 1`
  - `gross_amount_minor BIGINT NOT NULL`
  - `discount_amount_minor BIGINT NOT NULL DEFAULT 0`
  - `split_divisor NUMERIC(6,2) NULL`
  - `my_share_amount_minor BIGINT NULL`
  - `effective_amount_minor BIGINT NOT NULL`
  - `effective_base_amount_minor BIGINT NOT NULL`
  - `created_at`, `updated_at`
  - Indexes: `(workspace_id, bill_id, sort_order)`, `(workspace_id, category_id)`.

- **`bill_item_modifiers`**: `bill_item_id UUID FK(bill_items) ON DELETE CASCADE`, `modifier_id UUID FK(modifiers) ON DELETE CASCADE`, `PK(bill_item_id, modifier_id)`.
- **`bill_modifiers`**: `bill_id UUID FK(bills) ON DELETE CASCADE`, `modifier_id UUID FK(modifiers) ON DELETE CASCADE`, `PK(bill_id, modifier_id)`.

- **`bill_attachments`** (Multiple Images / PDFs per Bill):
  - `id UUID PK`, `workspace_id UUID NOT NULL FK`, `bill_id UUID NULL FK(bills) ON DELETE CASCADE` (nullable briefly while scanning before bill save)
  - `object_key TEXT NOT NULL`, `original_filename TEXT`, `content_type TEXT NOT NULL` (`image/webp` or `application/pdf`), `size_bytes BIGINT NOT NULL`, `width INT NULL`, `height INT NULL`, `page_order INT NOT NULL DEFAULT 0`, `created_at`.

- **`recurring_templates`**:
  - `id UUID PK`, `workspace_id UUID NOT NULL FK`
  - `name TEXT NOT NULL` (e.g., `Rent`, `Urban Sports Club`)
  - `merchant_name TEXT NOT NULL`
  - `overview_display_name TEXT NULL`
  - `category_id UUID NOT NULL FK(categories)`
  - `default_amount_minor BIGINT NOT NULL`
  - `currency_code CHAR(3) NOT NULL DEFAULT 'EUR'`
  - `day_of_month INT NOT NULL CHECK (day_of_month BETWEEN 1 AND 31)`
  - `note TEXT NULL`
  - `is_active BOOLEAN NOT NULL DEFAULT TRUE`
  - `created_at`, `updated_at`.

### 4.4 Auto-Learning Item Mappings & OCR Jobs
- **`item_mapping_history`**:
  - `id UUID PK`, `workspace_id UUID NOT NULL FK`
  - `normalized_merchant TEXT NOT NULL DEFAULT ''`
  - `normalized_raw_name TEXT NOT NULL`
  - `category_id UUID NOT NULL FK(categories) ON DELETE CASCADE`
  - `modifier_ids UUID[] NOT NULL DEFAULT '{}'`
  - `display_name TEXT NULL`
  - `use_count INT NOT NULL DEFAULT 1`
  - `last_used_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
  - Unique Index: `(workspace_id, normalized_merchant, normalized_raw_name, category_id, modifier_ids)`.
  - Lookup Query: returns top 5 ordered by `(normalized_merchant = $merchant) DESC, last_used_at DESC LIMIT 5`. Pruning keeps the top 5 per `(workspace_id, normalized_merchant, normalized_raw_name)` on upsert.

- **`ocr_scan_jobs`**:
  - `id UUID PK`, `workspace_id UUID NOT NULL FK`, `created_by UUID FK(users)`
  - `attachment_ids UUID[] NOT NULL`
  - `provider_used TEXT NOT NULL` (e.g., `ollama:qwen2.5vl:7b`)
  - `status TEXT NOT NULL CHECK (status IN ('pending','processing','completed','failed'))`
  - `raw_result_json JSONB NULL` (structured receipt extraction + enriched mapping suggestions)
  - `error_message TEXT NULL`
  - `created_at`, `completed_at`.

---

## 5. OCR Microservice Architecture (`services/ocr`)

Designed as a completely decoupled internal microservice so Ollama can power local development today and be swapped cleanly for a commercial cloud Vision API tomorrow without touching the core API or frontends.

### 5.1 Provider Interface
```go
type ImageInput struct {
    Data        []byte
    ContentType string
    PageOrder   int
}

type ExtractedItem struct {
    RawName            string   `json:"raw_name"`
    Quantity           float64  `json:"quantity"`
    GrossAmountMinor   int64    `json:"gross_amount_minor"`
    DiscountMinor      int64    `json:"discount_amount_minor"`
    SuggestedCategory  string   `json:"suggested_category,omitempty"`
    Confidence         float64  `json:"confidence"`
}

type ExtractedReceipt struct {
    MerchantName      string          `json:"merchant_name"`
    TransactionDate   string          `json:"transaction_date"` // YYYY-MM-DD
    CurrencyCode      string          `json:"currency_code"`
    BillDiscountMinor int64           `json:"bill_discount_minor"`
    Items             []ExtractedItem `json:"items"`
    RawTotalMinor     int64           `json:"raw_total_minor"`
    Warnings          []string        `json:"warnings,omitempty"`
}

type OCRProvider interface {
    Name() string
    Extract(ctx context.Context, images []ImageInput, categoryHints []string) (*ExtractedReceipt, error)
}
```

### 5.2 Supported Providers (Selected via `OCR_PROVIDER` Env Var)
1. **`ollama` (Default for Local Dev):**
   - Calls MacBook Ollama at `OLLAMA_BASE_URL` (in k3d: `http://host.k3d.internal:11434`, standalone: `http://localhost:11434`) using `/api/chat` with `format: "json"` and base64-encoded compressed images.
   - Configurable model via `OLLAMA_MODEL` (default `qwen2.5vl:7b`, compatible with `llama3.2-vision` or `minicpm-v`).
   - Prompt engineered specifically for European/German & international receipts: handles comma decimals (`1,99`), German abbreviations (`ToiPa`, `TaTü`, `Pfand`), multi-image stitching (deduplicating overlap lines across 2+ photos of a long receipt), and line-item discounts.
2. **`mock` (For Automated Tests & Fast UI Dev):**
   - Returns realistic deterministic supermarket receipt JSON immediately without requiring Ollama.
3. **`cloud_stub` (Future Commercial Extension Point):**
   - Documented skeleton for Gemini Flash / OpenAI Vision / Google Document AI.

### 5.3 Async Extraction & Mapping Enrichment Flow
1. Client uploads 1..N images (camera or device library) or PDF via `POST /api/v1/workspaces/{wid}/attachments` (compressed to WebP, EXIF stripped, stored in MinIO/GCS).
2. Client starts scan via `POST /api/v1/workspaces/{wid}/scans` with `attachment_ids`.
3. `services/api` creates `ocr_scan_jobs` (`status=pending`) and triggers background worker calling `services/ocr` (`POST /internal/v1/extract`).
4. Client polls `GET /api/v1/workspaces/{wid}/scans/{jobId}` (or subscribes via SSE `GET .../scans/{jobId}/events`).
5. When `services/ocr` returns `ExtractedReceipt`, `services/api` automatically enriches every extracted item against `item_mapping_history`, attaching:
   - `default_mapping` (most recent match)
   - `alternative_mappings` (up to 4 other historical matches)
6. Client opens the **Bill Review & Tagging Sheet** pre-filled with all items, discounts, total reconciliation check, and one-tap mapping chips!

---

## 6. REST API Specification (`services/api`)

All routes under `/api/v1` require a valid Keycloak Bearer JWT validated via JWKS (cached with automatic key rotation). Workspace routes enforce membership via `workspace_members`.

### Core Endpoints
- **Health & Observability:** `GET /healthz`, `GET /readyz`, `GET /metrics`
- **Auth & Profile / GDPR:**
  - `GET /api/v1/me` (auto-provisions user & default workspace on first login)
  - `PATCH /api/v1/me`
  - `DELETE /api/v1/me` (GDPR Right to Erasure: purges DB, MinIO/GCS objects, Keycloak account)
  - `GET /api/v1/workspaces`, `POST /api/v1/workspaces`, `PATCH /api/v1/workspaces/{wid}`
  - `POST /api/v1/workspaces/{wid}/seed-starter` (optional starter hierarchy: Essentials, Fixed, Misc, Investments)
  - `POST /api/v1/workspaces/{wid}/exports` & `GET /api/v1/workspaces/{wid}/exports/{eid}` (GDPR full JSON/CSV/Images ZIP export)
- **Categories (Unlimited Tree):**
  - `GET /api/v1/workspaces/{wid}/categories` (returns flat list + nested tree)
  - `POST /api/v1/workspaces/{wid}/categories` (supports inline on-the-fly creation)
  - `PATCH /api/v1/workspaces/{wid}/categories/{cid}` (rename, recolor, toggle `include_in_baseline`, reorder)
  - `POST /api/v1/workspaces/{wid}/categories/{cid}/move` (reparent subtree safely, cycle-checked)
  - `DELETE /api/v1/workspaces/{wid}/categories/{cid}` (archive or reassign-and-delete)
- **Modifiers:**
  - `GET / POST / PATCH / DELETE /api/v1/workspaces/{wid}/modifiers`
- **Bills & Line Items:**
  - `GET /api/v1/workspaces/{wid}/bills` (filters: `accounting_month`, `category_id`, `umbrella_ids[]`, `modifier_ids[]`, `merchant`, `status`, `search`)
  - `POST /api/v1/workspaces/{wid}/bills` (atomic creation of bill + items + modifiers + mapping history update)
  - `GET / PATCH / DELETE /api/v1/workspaces/{wid}/bills/{bid}`
  - `POST /api/v1/workspaces/{wid}/bills/{bid}/reconcile` (toggle reconciliation checkmark)
- **Item Mapping Suggestions:**
  - `GET /api/v1/workspaces/{wid}/mappings/suggest?merchant=...&raw_name=...` (returns up to 5 recent mappings)
- **Attachments & OCR Scans:**
  - `POST /api/v1/workspaces/{wid}/attachments` (multipart upload; compresses & strips EXIF)
  - `GET /api/v1/workspaces/{wid}/attachments/{aid}/url` (short-lived signed URL)
  - `DELETE /api/v1/workspaces/{wid}/attachments/{aid}`
  - `POST /api/v1/workspaces/{wid}/scans`
  - `GET /api/v1/workspaces/{wid}/scans/{jobId}`
  - `GET /api/v1/workspaces/{wid}/scans/{jobId}/events` (SSE live status updates)
- **Recurring Templates:**
  - `GET / POST / PATCH / DELETE /api/v1/workspaces/{wid}/recurring`
  - `GET /api/v1/workspaces/{wid}/recurring/pending?month=YYYY-MM` (lazily materializes pending drafts)
  - `POST /api/v1/workspaces/{wid}/recurring/{tid}/confirm` (one-tap confirm with optional amount/note override)
- **Analytics & Monthly Ledger:**
  - `GET /api/v1/workspaces/{wid}/ledger?month=YYYY-MM&umbrella_ids=...` (returns hierarchical umbrella/group/label rollup, collapsed overview bills, running accumulators, total discounts, Baseline vs. Total spend)
  - `GET /api/v1/workspaces/{wid}/analytics/overview?from=YYYY-MM&to=YYYY-MM&umbrella_ids=...` (time-series trends, category tree breakdown, baseline average)
  - `GET /api/v1/workspaces/{wid}/analytics/modifiers?from=YYYY-MM&to=YYYY-MM` (spending breakdown by modifier across categories)
  - `GET /api/v1/workspaces/{wid}/analytics/item-inflation?category_id=...&months=12` (tracks price/spend evolution of specific staples like `Eggs`, `Milk`, `Shake` over time)
  - `GET /api/v1/fx/rate?from=USD&to=EUR&date=YYYY-MM-DD` (ECB/Frankfurter FX lookup with cache)

---

## 7. UI/UX Design System — "Trade Republic Sleekness + Color-Coded Umbrellas"

### 7.1 Visual Philosophy
- **Ultra-Clean Surfaces:**
  - **Dark Mode (OLED First):** Background `#000000`, Elevated Card `#0F1115`, Secondary Surface `#171A21`, Hairline Border `rgba(255,255,255,0.08)`, Primary Text `#FAFAFA`, Secondary Text `#8E95A2`.
  - **Light Mode:** Background `#FFFFFF`, Elevated Card `#F7F8FA`, Secondary Surface `#EFEFF3`, Hairline Border `rgba(0,0,0,0.07)`, Primary Text `#0A0B0E`, Secondary Text `#646B78`.
- **Typography:**
  - Clean geometric sans (`Inter` / `SF Pro Display`) with tight display tracking (`-0.025em`) for hero balances.
  - **Mandatory `tabular-nums`** (`font-variant-numeric: tabular-nums`) on **every** currency figure, price, discount, and percentage so ledger columns align razor-sharp.
- **Tasteful Color-Coded Umbrellas:**
  - Instead of noisy full-card rainbow fills, umbrella colors are applied with surgical restraint: crisp `3px` vertical accent rails, soft `12%` opacity tinted pills, clean dot indicators, and rich chart segments.
  - Curated default umbrella palette (user-customizable):
    - `Essentials`: Emerald `#10B981`
    - `Fixed`: Indigo `#6366F1`
    - `Misc / Extras`: Amber `#F59E0B`
    - `Investments & Heavy`: Violet `#8B5CF6`
    - `Travel & Experiences`: Sky `#0EA5E9`
    - `Health & Wellness`: Rose `#F43F5E`
- **Motion & Tactility:**
  - Crisp spring transitions (`stiffness: 420, damping: 32`), swipe-to-reconcile / swipe-to-confirm gestures on mobile, subtle haptics (`expo-haptics`) on confirmation/scan completion, and zero jarring layout shifts.

### 7.2 100% Feature Parity Screens (Web & Mobile)

1. **Home / Pulse Dashboard:**
   - Hero KPI Header showing **Baseline ("Normal") Spend** & **Total Spend** for the active accounting month with month-over-month delta.
   - Interactive **Umbrella Filter Pill Bar** (color-coded) to toggle umbrellas in/out of the live figures instantly.
   - **Pending Recurring Strip:** Horizontal cards for unconfirmed monthly bills (`Rent — 1,050.00 €`) with **One-Tap Confirm**.
   - **Quick Capture Dock:** Prominent action triggers for `Scan Receipt (Camera)`, `Upload Image/PDF`, `Quick Manual Entry`, and `Quick Accumulator (+3€ Laundry)`.
   - Recent Bills feed with merchant, overview name, umbrella color rail, and reconciliation dot.

2. **Monthly Ledger Sheet (Digital Page 1):**
   - High-density, beautifully structured master sheet mirroring the user's handwritten monthly summary.
   - Grouped by color-coded **Umbrellas $\rightarrow$ Sub-Groups $\rightarrow$ Labels** with instant collapsible subtotals at every tree depth.
   - Bills with `overview_display_name` appear cleanly under their category with an expandable chevron to inspect underlying items & receipts.
   - Dedicated **Discounts Saved** footer card and **Running Accumulator** cards (`Miles`, `Lime`, `Laundry`).
   - Reconcile toggle (`✓`) per bill for end-of-month verification.

3. **Capture & Bill Editor (Manual + Camera + Upload):**
   - Multi-image attachment carousel (snap multiple segments of a long receipt or upload photos/PDFs) with pinch-to-zoom lightbox.
   - Live OCR scanning progress indicator (SSE-driven) that streams into an editable line-item table.
   - **Intuitive Inline Hierarchy Picker:** Fuzzy-searchable cascading tree picker with **"Create `+ New Category` right here"** at any nesting level.
   - **Smart Mapping Suggestion Strip:** For each line item, auto-applies the latest mapping and renders clickable chips for up to 4 alternative past mappings.
   - **Inline Modifier Chips:** One-tap toggle for `+`, `-L`, `-X`, etc.
   - Per-item optional **Discount** and **Split / My Share** popover (e.g., `/ 2`, `/ 3`, or exact amount).
   - Bill header controls: Merchant, optional **Overview Display Name** + Overview Category, **Transaction Date**, optional **Accounting Month** override, Currency + FX rate, and **Bill-Level Note**.

4. **Analytics & Insights:**
   - Interactive Umbrella Toggle Bar controlling all charts simultaneously.
   - **Monthly Trend Bar/Area Chart** (Baseline average line vs. Total monthly bars across 6–12 months).
   - **Interactive Hierarchy Treemap / Sunburst / Drill-Down Donut** (click any Umbrella $\rightarrow$ drill infinitely into sub-branches).
   - **Modifier Intelligence Chart** (spend by `+`, `-L`, `-X` across categories).
   - **Item & Category Inflation Tracker** (track monthly spend & unit price trends for specific labels like `Eggs`, `Milk`, `Shake`).

5. **Hierarchy, Modifiers & Recurring Manager:**
   - Visual drag-and-drop / arrow-reorderable unlimited-depth category tree editor with color picker, icon picker, and `Include in Baseline` toggle on root umbrellas.
   - Modifier CRUD manager.
   - Recurring Templates manager.

6. **Settings, Workspace & GDPR Privacy Center:**
   - Theme selector (`System`, `OLED Dark`, `Light`).
   - Workspace currency & baseline umbrella defaults.
   - Keycloak account profile & linked OAuth providers (Google / Apple).
   - **Export All Data (ZIP: JSON + CSV + Receipt Images)** and **Delete Account & Purge Data**.

---

## 8. Monorepo Structure

```text
folio/
├── go.work                           # Go workspace linking services/api & services/ocr
├── package.json                      # pnpm workspace root
├── pnpm-workspace.yaml
├── Makefile                          # Cluster AND standalone dev/test commands
├── Tiltfile                          # Hot-reloading inside local k3d cluster
├── README.md
├── packages/
│   └── shared/                       # Shared TS package (Web + Mobile 100% parity)
│       ├── src/
│       │   ├── api/                  # Typed API client & TanStack Query hooks
│       │   ├── schemas/              # Zod validation schemas
│       │   ├── math/                 # Minor-unit money formatting, split & discount math
│       │   ├── tokens/               # Colors (Dark/Light + Umbrellas), typography, radii
│       │   └── types/                # Domain models matching Go DTOs
├── services/
│   ├── api/                          # Go Core Backend
│   │   ├── cmd/api/main.go
│   │   ├── internal/
│   │   │   ├── auth/                 # Keycloak JWKS verifier & tenant middleware
│   │   │   ├── config/
│   │   │   ├── db/                   # migrations/ + sqlc queries & generated code
│   │   │   ├── domain/               # Accounting math, tree ops, mapping history
│   │   │   ├── handlers/             # Chi HTTP handlers & SSE
│   │   │   ├── media/                # Image compression (WebP + EXIF strip)
│   │   │   ├── ocrclient/            # HTTP client to services/ocr
│   │   │   └── storage/              # StorageProvider interface (MinIO / GCS)
│   │   ├── Dockerfile
│   │   └── Dockerfile.dev            # Air hot-reload for Tilt
│   └── ocr/                          # Go OCR Microservice
│       ├── cmd/ocr/main.go
│       ├── internal/
│       │   ├── provider/             # OCRProvider interface, OllamaProvider, MockProvider
│       │   └── server/               # Internal HTTP API (/internal/v1/extract, /healthz)
│       ├── Dockerfile
│       └── Dockerfile.dev
├── apps/
│   ├── web/                          # React + Vite + Tailwind Web App
│   └── mobile/                       # React Native (Expo) iOS & Android App
└── infra/
    ├── k3d/
    │   └── cluster.yaml              # Local k3d cluster + registry + host.k3d.internal
    ├── keycloak/
    │   └── folio-realm.json          # Pre-configured realm, PKCE clients, Google/Apple IdP stubs
    └── k8s/
        ├── base/                     # Kustomize base: api, ocr, web, keycloak, postgres, minio
        └── overlays/
            ├── local-k3d/            # Local PVCs, MinIO, host Ollama URL, dev secrets
            └── gcp-gke/              # europe-west3, GCS Workload Identity, Cloud SQL, Ingress TLS
```

---

## 9. Local Kubernetes (`k3d`), Ollama & GKE Deployment Plan

### 9.1 Local MacBook Cluster (`k3d` + `Tilt`)
- **k3d Cluster:** `infra/k3d/cluster.yaml` spins up a local lightweight Kubernetes cluster with a local container registry (`folio-registry.localhost:5050`) and Ingress mapped to `localhost:8080`.
- **Connecting k3d `services/ocr` to MacBook Ollama:**
  - User runs Ollama on macOS bound to `OLLAMA_HOST=0.0.0.0:11434`.
  - `services/ocr` pod calls `http://host.k3d.internal:11434` (automatically routed by k3d to the MacBook host).
  - Fallback `OCR_PROVIDER=mock` available for instant offline testing or CI.
- **Hot Reloading (`Tiltfile`):**
  - Watches `services/api`, `services/ocr`, and `apps/web` for live sync/rebuild inside k3d.
  - Exposes port-forwards cleanly:
    - Web App: `http://localhost:5173`
    - Core API: `http://localhost:8080`
    - Keycloak Admin/Auth: `http://localhost:8180`
    - MinIO Console: `http://localhost:9001`
- **Standalone Execution & Testing (`Makefile`):**
  - `make up-deps` — Starts only Postgres, MinIO, and Keycloak (for running Go/React/Expo natively).
  - `make run-api`, `make run-ocr`, `make run-web`, `make run-mobile` — Launches any single component standalone on macOS.
  - `make test-api`, `make test-ocr`, `make test-shared`, `make test-web`, `make test-mobile` — Runs isolated unit & integration tests per component.
  - `make cluster-up` / `make dev` / `make cluster-down` — Full k3d + Tilt lifecycle.

### 9.2 GCP GKE Production Readiness (`infra/k8s/overlays/gcp-gke`)
- Region: **`europe-west3` (Frankfurt, Germany)** for EU/GDPR compliance.
- Non-root distroless Go containers, strict resource `requests`/`limits`, `livenessProbe` (`/healthz`) and `readinessProbe` (`/readyz`), HorizontalPodAutoscaler (HPA) for `api` and `ocr`.
- Externalized secrets via Google Secret Manager / ExternalSecrets pattern (no hardcoded secrets in manifests).
- Google Cloud Storage bucket (`europe-west3`) accessed via GKE **Workload Identity**; Cloud SQL PostgreSQL 16 private IP connection.