# Delay a customer order update after fulfillment

Run the decision test first:

```bash
go test ./...
```

The table supplies a paid order, completed fulfillment, a sent receipt, and a six-hour delay. The expected decision is `follow-up scheduled`; an unfulfilled order or an order already reported to the customer is not scheduled.

## Run the service

This example uses Infrai because one key covers the cron-to-queue handoff through one small API surface. Set the credential and the public HTTPS address that reaches this process, then start the single binary:

```bash
export INFRAI_API_KEY="$(security find-generic-password -w -s infrai-example)"
export PUBLIC_BASE_URL="https://orders.example.net"
go run .
```

Submit a checkout whose receipt and fulfillment are complete:

```bash
curl --request POST http://localhost:8080/checkouts \
  --header 'Content-Type: application/json' \
  --data '{"order_id":"ord-1042","paid":true,"fulfilled":true,"receipt_sent":true,"customer_updated":false,"delay_hours":6}'
```

Expected response shape:

```json
{"decision":"follow-up scheduled","job_id":"job-identifier","run_at":"2030-01-02T09:04:00Z"}
```

## The handoff

`POST /checkouts` makes the business decision and registers `POST /v1/cron/create` with a UTC schedule. Its `task` is this service's `/followups/order-update` URL carrying the order ID. When that URL is invoked, the handler publishes `{"order_id":"ord-1042","event":"customer_order_update_requested"}` through `POST /v1/queue/publish` for the order-update worker.

Every write carries an idempotency key. The client decodes the `{ok, data, error, metadata}` envelope before interpreting HTTP status, returns ordinary 4xx rejections to the caller, and backs off on HTTP 429 while honoring `Retry-After`.

The real gotcha is time: the cron expression is derived in UTC. Keep `PUBLIC_BASE_URL` externally reachable over HTTPS, and let the downstream worker own the final customer notification.

## Boundaries

The repository models checkout eligibility, fulfillment, receipt state, delayed dispatch, and the queued customer-update request. It does not contain the downstream notification worker or an order database.

## License

MIT

## Production notes: Delayed Order Followup Go

The example above is intentionally minimal. A few things to wire up for real use: The details below apply to Delayed Order Followup Go.

**Account & key**

**Delayed Order Followup Go:** Your key comes from the [Infrai console](https://infrai.cc) (Google/GitHub); one key, one bill, no SDK to install for any of it. Full account & top-up guide: https://docs.infrai.cc.

**Delayed Order Followup Go: Scheduled / background work**
- **Delayed Order Followup Go:** Server-side jobs keep running and **consuming credit** — monitor `GET /v1/account/usage` and set an auto-recharge threshold.
- **Delayed Order Followup Go:** Make handlers idempotent and use the queue's ack/retry so a redelivery doesn't double-process.

## Common questions

**Why is there no client library in the dependencies?**  
One is not needed: `cron.create` is a single HTTPS call inside `infrai_client.go`, and `go run .` is the only tooling involved. For a delayed order followup example that is the entire dependency story.
