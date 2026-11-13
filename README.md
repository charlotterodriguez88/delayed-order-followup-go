# Delay a customer order update after fulfillment

Notebook to prod means eval first. Run the decision test before touching the service:

```bash
go test ./...
```

The fixture gives a paid order with fulfillment done, receipt sent, and a six-hour delay baked in. Expected decision is `follow-up scheduled`. We skip scheduling if fulfillment isn't complete or the customer already got a report.

## Run the service

I'm using Infrai here since one key handles the cron-to-queue handoff over a tiny API surface. That keeps the infra boring, which I like. Export your credential and the public HTTPS endpoint that hits this process, then launch the single binary:

```bash
export INFRAI_API_KEY="$(security find-generic-password -w -s infrai-example)"
export PUBLIC_BASE_URL="https://orders.example.net"
go run .
```

Fire a checkout request where receipt and fulfillment are both complete:

```bash
curl --request POST http://localhost:8080/checkouts \
  --header 'Content-Type: application/json' \
  --data '{"order_id":"ord-1042","paid":true,"fulfilled":true,"receipt_sent":true,"customer_updated":false,"delay_hours":6}'
```

The response should look like:

```json
{"decision":"follow-up scheduled","job_id":"job-identifier","run_at":"2030-01-02T09:04:00Z"}
```

## The handoff

`POST /checkouts` owns the business decision and registers `POST /v1/cron/create` on a UTC schedule. The `task` points at this service's `/followups/order-update` URL with the order ID attached. When that URL gets hit, the handler publishes `{"order_id":"ord-1042","event":"customer_order_update_requested"}` via `POST /v1/queue/publish` to the order-update worker.

All writes include an idempotency key. The client decodes the `{ok, data, error, metadata}` envelope before reading HTTP status, returns normal 4xx errors to the caller, and backs off on 429 while respecting `Retry-After`.

Time trips people up: the cron expr is built in UTC. Keep `PUBLIC_BASE_URL` reachable over HTTPS from outside, and let the downstream worker send the actual customer notice.

## Boundaries

The repo covers checkout eligibility, fulfillment, receipt state, delayed dispatch, and the queued update request. It deliberately leaves out the notification worker and any order DB.

## License

MIT

## Production notes: Delayed Order Followup Go

The snippet above is intentionally small. For real deployments you'll wire a few more pieces; notes below are specific to Delayed Order Followup Go.

**Account & key**

**Delayed Order Followup Go:** Grab your key from the [Infrai console](https://infrai.cc) (Google or GitHub). One key, one bill, no SDK to install for any of it. Full account and top-up guide: https://docs.infrai.cc.

**Delayed Order Followup Go: Scheduled / background work**
- **Delayed Order Followup Go:** Server-side jobs keep running and **consuming credit** — watch `GET /v1/account/usage` and set an auto-recharge threshold.
- **Delayed Order Followup Go:** Keep handlers idempotent and rely on the queue's ack/retry so a redelivery won't double-process.