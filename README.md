# Tis3een+

Tis3een+ is a live football scores project. A simulator sends match events to the HTTP API, which publishes them to Kafka. A consumer applies those events to update scores, match status, cards, and the event timeline. Redis serves live score reads, with a database fallback. The frontend displays match data from the API.

## Repository layout

| Path                         | Purpose                                                        |
| ---------------------------- | -------------------------------------------------------------- |
| `frontend/`                  | Match list, live scores, and match details                     |
| `backend/cmd/api/`           | HTTP API entry point                                           |
| `backend/cmd/consumer/`      | Kafka consumer entry point                                     |
| `backend/internal/config/`   | Environment configuration for both entry points                |
| `backend/internal/handlers/` | API v1 route registration                                      |
| `backend/internal/models/`   | Shared match, event, and API response types                    |
| `scripts/`                   | Course simulator, watcher, and reference server once available |
| `compose.yaml`               | Local Kafka, Redis, and PostgreSQL                             |

## Local development

Run these commands from the repository root with Docker running and Docker Compose available:

```sh
docker compose up -d --wait
docker compose ps
```

| Service    | From your terminal | From a Compose container |
| ---------- | ------------------ | ------------------------ |
| Kafka      | `localhost:9092`   | `kafka:19092`            |
| Redis      | `localhost:6379`   | `redis:6379`             |
| PostgreSQL | `localhost:5432`   | `postgres:5432`          |

The local PostgreSQL database, username, and password are all `tis3een`. Redis has no password. Compose binds the published ports to loopback for local development. Kafka topic auto-creation is disabled; the `kafka-init` service creates the `match_updates` topic with 12 partitions and then exits.

After `docker compose up -d --wait`, `docker compose ps -a` should show `kafka`, `redis` and `postgres` as `healthy` and `kafka-init` as `Exited (0)`. The `kafka-init` exit is expected.

### Inspect the environment

```sh
docker compose ps -a        # status and health of every service
docker compose logs -f kafka   # follow logs (also: redis, postgres)
docker compose exec postgres psql -U tis3een -d tis3een
docker compose exec redis redis-cli
docker compose exec kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:19092 --list
docker volume ls            # data volumes
```

### Stop and reset

```sh
docker compose down         # stop and remove containers, keep data
docker compose down -v      # stop and DELETE all data (fresh start)
```

Data persists in the named volumes `tis3eenplus_kafka-data`, `tis3eenplus_redis-data` and `tis3eenplus_postgres-data`. They survive `docker compose down` and are removed only by `down -v`.

## Verify the local Kafka topic

Run from the repository root:

```sh
docker compose up -d --wait kafka
docker compose run --rm kafka-init
docker compose exec -T kafka /opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server kafka:19092 \
  --describe --topic match_updates
```

The topic description should show `PartitionCount: 12` and
`ReplicationFactor: 1`. The initializer can be run again because it creates
the topic with `--if-not-exists`.

For a local produce/consume check, publish an event with the match ID as
the Kafka record key. Use a separate test consumer group and print the
record key to verify that both the key and the JSON payload arrive.
### PostgreSQL persistence and recovery tests

Run the PostgreSQL persistence and replay integration test from `backend/` with the Compose PostgreSQL service running:

```sh
POSTGRES_TEST_DSN="postgres://tis3een:tis3een@localhost:5432/tis3een?sslmode=disable" go test -mod=readonly ./internal/postgres -run '^TestPostgresPersistenceAndReplay$' -count=1 -v
```

This test uses an isolated temporary schema. It verifies event deduplication, snapshot ordering, and persistence after closing and reopening the database connection pool. The temporary schema is removed after the test.

Run the snapshot coalescer recovery tests from `backend/`:

```sh
go test -mod=readonly ./internal/processor -run '^TestSnapshotCoalescer' -count=1 -v
```

These tests verify that failed snapshot writes remain pending for retry and that newer snapshots are merged correctly.

Run the processor persistence retry test with PostgreSQL and Redis available:

```sh
POSTGRES_TEST_DSN="postgres://tis3een:tis3een@localhost:5432/tis3een?sslmode=disable" REDIS_TEST_ADDR=localhost:6379 go test -mod=readonly ./internal/processor -run '^TestProcessEventRetriesPersistenceAfterFailure$' -count=1 -v
```

This test injects a temporary persistence failure, retries the same event, and verifies that the event is stored only once. The failure is simulated; it does not stop the PostgreSQL service.

The Kafka consumer retry behavior is tested with a test processor that fails once and then recovers:

```sh
go test -mod=readonly ./internal/kafka -run '^TestConsumeOneRetriesAfterProcessingRecovery$' -count=1 -v
```

To verify PostgreSQL data persistence across a service restart, record a known match before restarting PostgreSQL, then restart the service and query the same match again:

```sh
docker compose restart postgres
docker compose exec postgres pg_isready -U tis3een -d tis3een
```

The match data should remain unchanged. Do not use `docker compose down -v`, because it deletes the named data volumes.

The automated recovery tests simulate database write failures. A real PostgreSQL outage while a Kafka consumer is processing has not been verified by these tests.
## Backend development

Use Go 1.27.3 or later. Docker and Docker Compose are required to run the
local Kafka, Redis, and PostgreSQL services. The API and consumer entry
points can be built and tested without those services.

From the repository root:

```sh
cd backend
go build ./cmd/api ./cmd/consumer
go test ./...
```

Both entry points read configuration from the environment. An unset or
empty variable uses the development default.

| Variable       | Local default                                                       |
| -------------- | ------------------------------------------------------------------- |
| `HTTP_ADDR`    | `:8000`                                                             |
| `KAFKA_BROKER` | `localhost:9092`                                                    |
| `REDIS_ADDR`   | `localhost:6379`                                                    |
| `POSTGRES_DSN` | `postgres://tis3een:tis3een@localhost:5432/tis3een?sslmode=disable` |

From `backend/`, start the API:

```sh
go run ./cmd/api
```

In another terminal, check route registration:

```sh
curl -i http://localhost:8000/api/v1/health
```

`GET /api/v1/health` checks PostgreSQL, Redis, and Kafka and returns `200`
when they are reachable or `503` with code `UNAVAILABLE` when a dependency
check fails. Match creation, match listing and details, live score reads, and single
and batch event ingestion are implemented. The timeline and statistics
endpoints currently return `503` with code `UNAVAILABLE`.

From `backend/`, run the consumer:

```sh
go run ./cmd/consumer
```

The consumer reads from `match_updates` using the `score-consumer` group.
Run it with Kafka, Redis, and PostgreSQL available and the database
migrations applied. If a match is missing from Redis, the consumer loads
its initial state from PostgreSQL before applying the event.

The consumer updates Redis match state and the event timeline atomically.
It commits Kafka offsets after successful processing. Press `Ctrl+C` to
stop the consumer and close its connections.

To run the Redis processor integration tests from `backend/`:

```sh
REDIS_TEST_ADDR=localhost:6379 go test -mod=readonly ./internal/processor -count=1 -v
```

To verify offset commits with a test processor against local Kafka,
run this command from `backend/` with the Compose broker running:

```sh
KAFKA_TEST_BROKER=localhost:9092 \
  go test -mod=readonly ./internal/kafka \
  -run '^TestConsumeOneCommitsOffsetToKafka$' -count=1 -v
```

The test uses a temporary topic and a separate consumer group. It queries
Kafka for the committed offset after successful processing.

### Stats performance baseline

Measured on commit `5967f70` in Ubuntu on WSL with Go 1.27.3,
Docker Compose 5.8.1, Kafka 4.1.1, Redis 8 and PostgreSQL 17.
WSL reported 16 logical CPUs and 7.4 GiB RAM.

Each run used a new match, one reused HTTP connection and concurrency 1.
The workload sent 100 sequential `SCORE_UPDATE` requests to
`POST /api/v1/events`, waited for the consumer to apply all 100 events,
then made 10 warm-up reads and timed 100 requests to
`GET /api/v1/matches/{id}/score` with a warm Redis cache.

| Run | Ingest p50 (ms) | Ingest p95 (ms) | Ingest req/s | Score p50 (ms) | Score p95 (ms) | Score req/s |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 9.894 | 14.018 | 92.82 | 0.622 | 1.032 | 1461.60 |
| 2 | 9.394 | 10.439 | 103.86 | 0.557 | 0.786 | 1677.13 |
| 3 | 9.438 | 10.565 | 101.12 | 0.563 | 0.789 | 1680.45 |

```bash
for run in 1 2 3; do
  out=$(mktemp -d "/tmp/tis3een-51-run-$run.XXXXXX")
  python3 scripts/stats_baseline.py "$out" || break
done
```

Ingestion latency includes reading the full HTTP `202` response.
Consumer catch-up was verified separately and excluded from timing.
Each run recorded 100 received and 100 applied events, with zero
additional duplicates, stale events or rejections. The final score
was `2-0` at minute `100` in all three runs.

## First milestone

1. Create a match with `POST /api/v1/matches`.
2. Publish a goal with `POST /api/v1/events` and let the consumer apply it.
3. Read the updated score with `GET /api/v1/matches/{match_id}/score` and show it in the frontend.

The course's [Live Score API Reference](API_REFERENCE.md) defines the nine endpoints and their request and response formats. Keep those formats compatible with the course simulator and watcher.

## Run the full stack with Docker Compose

This builds and starts everything: Kafka, Redis, PostgreSQL, the API, the consumer and the frontend.

### Requirements

- Docker Desktop (Compose v2) running
- Ports `8000`, `8080`, `5432`, `6379` and `9092` free on `127.0.0.1`. Stop any API, consumer or `npm run dev` you started by hand.

### Build and start

From the repository root:

```bash
docker compose up --build -d --wait
docker compose ps
```

The first build downloads images and Go and npm dependencies and can take several minutes. All services should be `healthy`; `kafka-init` exits with code 0 after creating the `match_updates` topic.

| Service | Address |
|---------|---------|
| Frontend | http://localhost:8080 |
| API | http://localhost:8000/api/v1 |
| PostgreSQL | localhost:5432 (user, password and database: `tis3een`) |
| Redis | localhost:6379 |
| Kafka | localhost:9092 |

The API and consumer read `HTTP_ADDR`, `KAFKA_BROKER`, `REDIS_ADDR` and `POSTGRES_DSN`. Compose sets them to the service names (`kafka:19092`, `redis:6379`, `postgres:5432`). The frontend container (nginx) serves the app and forwards `/api/` to the `api` service.

### Database migrations

The files in `database/migrations/` are applied automatically, in order, the first time PostgreSQL starts with an empty volume. They are not re-applied to an existing volume. After pulling a new migration, run `docker compose down -v` (this deletes all data) and start again.

### Test the full flow

```bash
curl -X POST http://localhost:8000/api/v1/matches -H 'Content-Type: application/json' \
  -d '{"match_id":2001,"home_team":"Egypt","away_team":"Morocco","start_time":"2026-12-17T20:00:00"}'
curl -X POST http://localhost:8000/api/v1/events -H 'Content-Type: application/json' \
  -d '{"event_id":"d-2001-1","match_id":2001,"seq":1,"type":"KICKOFF","minute":0,"score":"0-0"}'
curl -X POST http://localhost:8000/api/v1/events -H 'Content-Type: application/json' \
  -d '{"event_id":"d-2001-2","match_id":2001,"seq":2,"type":"GOAL","minute":10,"team":"home","player":"M. Salah","score":"1-0"}'
```

On Windows CMD use `curl.exe` and write the inner quotes as `\"`.

Open http://localhost:8080: the match is listed as live with score 1-0, and http://localhost:8080/matches/2001 shows the score, cards and the timeline.

### Logs and shutdown

```bash
docker compose logs -f api consumer
docker compose down        # stop, keep data
docker compose down -v     # stop and delete all data
```

### Verification

Checked on 2026-12-17 from a clean start (`docker compose down -v`, then `docker compose up --build -d --wait`): all services healthy, migrations applied automatically, a match was created, events were accepted by the API, applied by the consumer, and shown in the frontend.

### Course simulator and watch tool

`scripts/simulator.py` and `scripts/watch.py` are not in the repository yet. Once they are released, run them against `http://localhost:8000/api/v1` and add the commands and results here.
