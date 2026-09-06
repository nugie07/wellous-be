# api-wellous

Wellous REST API (Lead Tracker, Notifications, Global Settings).  
Auth: JWT. Webhook: Typeform → `typeform_trx`.

- **API base:** `http://api-wellous.lokal.test/v1`
- **Swagger:** `http://swg-wellous.lokal.test` (OpenAPI spec in `services/swagger/swg_wellous/openapi.yaml`)
- **Typeform webhook (per product):** `POST https://api-wellous.lokal.test/v1/webhooks/typeform/{product_id}?secret=...`
- **Typeform webhook (legacy):** `POST https://api-wellous.lokal.test/v1/webhooks/typeform`

## Run locally (Docker)

```bash
# From repo root
docker compose up -d postgres
docker compose up -d backend-go-wellous
# API: http://api-wellous.lokal.test
```

## Run without Docker

```bash
cd services/backend-go/api-wellous
export DB_HOST=localhost DB_NAME=wellous DB_USER=nuradigital DB_PASSWORD=nuradmin
go run .
# API: http://localhost:8080
```

## Endpoints (see docs/wellous-api.md)

- `POST /v1/auth/login` — login
- `POST /v1/auth/refresh` — refresh token
- `GET /v1/leads` — list leads (filter: status, product_id, search)
- `POST /v1/vendors/suspend` — suspend vendors (`{ "ids": [...] }`); suspended vendors are skipped from lead assignment
- `POST /v1/vendors/unsuspend` — restore suspended vendors
- `POST /v1/webhooks/typeform/:product_id` — Typeform webhook per product (recommended)
- `POST /v1/webhooks/typeform` — legacy global webhook (optional `WEBHOOK_TYPEFORM_SECRET`)

All other routes require `Authorization: Bearer <access_token>`.

## Typeform webhook (per product)

Each product has a unique webhook URL (shown in Global Settings → Product). Copy it into Typeform Admin → Connect → Webhooks for that product's form.

Example:

```bash
https://api-wellous.lokal.test/v1/webhooks/typeform/sglow?secret=<product_secret>
```

Typeform only accepts HTTPS webhook URLs. Generated product URLs (list/create/update/regenerate) always use `https://`, even if `WEBHOOK_PUBLIC_BASE_URL` is set with `http://`.

Set `WEBHOOK_PUBLIC_BASE_URL` in `.env` to the public API base used when generating webhook URLs (prod example: `https://wellous-api.lalapan.online`).

Legacy global webhook (single secret for all forms):

```bash
https://api-wellous.lokal.test/v1/webhooks/typeform
```

Jika `WEBHOOK_TYPEFORM_SECRET` diisi di `.env`, kirim salah satu:

```bash
Authorization: Bearer <WEBHOOK_TYPEFORM_SECRET>
```

atau query string:

```bash
https://api-wellous.lokal.test/v1/webhooks/typeform?secret=<WEBHOOK_TYPEFORM_SECRET>
```

Payload JSON dari Typeform akan disimpan utuh ke kolom `typeform_trx.payload`, sehingga hasil submission, answers, hidden fields, metadata, dan struktur asli request tetap tersimpan untuk diproses nanti.
