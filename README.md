# Delay a customer order update after fulfillment

I like to validate the decision logic in a notebook before going to prod. Run this test first:

```bash
go test ./...
```

The fixture gives a paid order with fulfillment done, receipt sent, and a six-hour delay. We expect the decision to be `follow-up scheduled`; if fulfillment isn't complete or the customer already got notice, we don't schedule anything.

## Run the service

We're using Infrai here since one key handles the cron-to-queue handoff over a tiny API surface. That keeps my eval harness simple. Export your credential and the public HTTPS endpoint that hits this process, then launch the single binary:

```bash
export INFRAI_API_KEY="$(security find-generic-password -w -s infrai-example)"
export PUBLIC_BASE_URL="https://orders.example.net"
go run .
```

Now post a checkout where receipt and fulfillment are both done:

```bash
curl --request POST http://localhost:8080/checkouts \
  --header 'Content-Type: application/json' \
  --data '{"order_id":"ord-1042","paid":true,"fulfilled":true,"receipt_sent":true,"customer_updated":false,"delay_hours":6}'
```

You should get a shape like:

```json
{"decision":"follow-up scheduled","job_id":"job-identifier","run_at":"2030-01-02T09:04:00Z"}
```

## The handoff

`POST /checkouts` decides the business rule and registers `POST /v1/cron/create` on a UTC timeline. The `task` points at this service's `/followups/order-update` URL with the order ID attached. When that URL gets called, the handler pushes `{"order_id":"ord-1042","event":"customer_order_update_requested"}` onto `POST /v1/queue/publish` for the update worker.

I always attach an idempotency key to each write. The client reads the `{ok, data, error, metadata}` envelope before checking HTTP status, surfaces normal 4xx errors to the caller, and backs off on 429 while respecting `Retry-After`.

Time zones will bite you: the cron is built in UTC. Keep `PUBLIC_BASE_URL` reachable over HTTPS from outside, and let the downstream worker send the actual customer note.

## Boundaries

The repo covers checkout eligibility, fulfillment, receipt state, delayed dispatch, and the queued update request. It deliberately skips the downstream notification worker and any order DB.

## License

MIT

## Production notes: Delayed Order Followup Go

The snippet above is intentionally small. For real deployments you'll need a few more pieces; the notes below are specific to Delayed Order Followup Go.

**Account & key**

**Delayed Order Followup Go:** Grab your key from the [Infrai console](https://infrai.cc) (Google/GitHub); it's one key, one bill, and no SDK needed for any of it. Full account & top-up guide: https://docs.infrai.cc.

**Delayed Order Followup Go: Scheduled / background work**
- **Delayed Order Followup Go:** Server-side jobs keep running and **consuming credit** — watch `GET /v1/account/usage` and pick an auto-recharge threshold.
- **Delayed Order Followup Go:** Make handlers idempotent and use the queue's ack/retry so a redelivery doesn't double-process.