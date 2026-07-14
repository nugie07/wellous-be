# api-wellous

Wellous REST API (Lead Tracker, Notifications, Global Settings).  
Auth: JWT. Webhook: Typeform → `typeform_trx`.

- **API base:** `http://api-wellous.lokal.test/v1`
- **Swagger:** `http://swg-wellous.lokal.test` (OpenAPI spec in `services/swagger/swg_wellous/openapi.yaml`)
- **Typeform webhook:** `POST http://api-wellous.lokal.test/v1/webhooks/typeform`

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
- `POST /v1/webhooks/typeform` — Typeform webhook (no JWT; use secret)

All other routes require `Authorization: Bearer <access_token>`.

## Typeform webhook

Webhook URL:

```bash
http://api-wellous.lokal.test/v1/webhooks/typeform
```

Jika `WEBHOOK_TYPEFORM_SECRET` diisi di `.env`, kirim salah satu:

```bash
Authorization: Bearer <WEBHOOK_TYPEFORM_SECRET>
```

atau query string:

```bash
http://api-wellous.lokal.test/v1/webhooks/typeform?secret=<WEBHOOK_TYPEFORM_SECRET>
```

Payload JSON dari Typeform akan disimpan utuh ke kolom `typeform_trx.payload`, sehingga hasil submission, answers, hidden fields, metadata, dan struktur asli request tetap tersimpan untuk diproses nanti.
