# payment-shared

The gRPC contracts, the Kafka events, and the Go code that the services of the Payment Orchestration Gateway share. To run the whole system, start at [payment-platform](https://github.com/shoelfikar/payment-platform).

## Packages

| Folder | Content |
|---|---|
| `proto/` | The contracts of the gRPC services and of the Kafka events |
| `gen/` | The Go code that `make proto` generates from `proto/`. Do not edit it by hand |
| `kit/rpc` | gRPC servers and clients with mTLS. Each method has a list of the services that may call it |
| `kit/db` | The Postgres connection. It applies new files in `migrations/` when a service starts |
| `kit/events` | The outbox, the inbox, the retries, and the dead letter topic for Kafka |
| `kit/telemetry` | Traces for Jaeger, and JSON logs with the `trace_id` |
| `kit/support` | Which methods can be refunded at which provider, and whether a partial refund is allowed |
| `kit/config` | The check that `XENDIT_SECRET_KEY` is a test mode key |
| `kit/devcert` | Certificates for development and tests. Do not use them in production |
| `cmd/dev-certs` | The command that writes those certificates to a folder |

The tables that `kit/events` needs are in the migrations of each service. The tests of `kit/events` are in payment-platform, because they need Kafka and Postgres.

## Rules

- **A call is never repeated.** `rpc.Dial` turns retries off, because a second create request can make a second payment.
- **A method without a list refuses every caller.** Add the method to the `rpc.Callers` of the server when you add it to `proto/`.
- **An event can arrive more than once.** `events.Consume` runs the database change of a handler only for an event that is new.
- **An event is written with the change that causes it.** Call `events.Write` in the same transaction.
- **A broken event does not stop the queue.** After five tries, it goes to a topic with `.dlq` after its name. If the database or another service is down, the consumer waits instead.

## Commands

| Command | What it does |
|---|---|
| `make proto` | Generates `gen/` again. Run it after every change in `proto/` |
| `make test` | Runs the tests |
| `make lint` | Checks the format of the code, and whether `gen/` matches `proto/` |
| `make vuln` | Looks for known vulnerabilities in the code and its dependencies |
