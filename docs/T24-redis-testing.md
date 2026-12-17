# T24 - Redis Cache, Duplicates & Timeline Testing

## Purpose

This document describes how to run the Redis-related backend tests and verify Redis persistence after a container restart.

## Prerequisites

- Docker and Docker Compose installed.
- Redis, PostgreSQL, and Kafka services available through the project Compose file.
- Go installed.

## Automated Tests

Start the project services:

```bash
sudo docker compose up -d --wait
```

Verify Redis is healthy:

```bash
sudo docker compose ps redis
```

Run the complete backend test suite against local Redis:

```bash
cd backend
REDIS_TEST_ADDR=localhost:6379 go test -count=1 ./...
```

## Test Coverage

The processor tests cover:

- Duplicate event IDs are rejected.
- Duplicate card events are counted only once.
- Older score sequences do not overwrite newer score state.
- Status updates use an independent sequence.
- Concurrent event deliveries do not duplicate timeline entries or card counts.
- Finished matches are removed from the live matches set.
- Finished match Redis keys receive an approximately 24-hour TTL.

The handler tests cover:

- Redis cache hits and misses for match scores and timelines.
- Database fallback and cache rebuilding.
- Timeline pagination using sequence and limit.
- Finished-match TTL behavior.
- Timeline reads after cache expiration.

Some processor tests require `REDIS_TEST_ADDR` and skip execution when it is not set.

## Redis Persistence After Restart

The Compose configuration enables Redis AOF persistence and stores Redis data in the `redis-data` named volume.

To verify persistence, create a temporary key with a 10-minute expiration:

```bash
sudo docker compose exec -T redis redis-cli SET t24:restart-check "redis-persistence-ok" EX 600
```

Read the value before restarting Redis:

```bash
sudo docker compose exec -T redis redis-cli GET t24:restart-check
```

Restart only the Redis service:

```bash
sudo docker compose restart redis
```

Wait until Redis is healthy:

```bash
sudo docker compose ps redis
```

Read the key again:

```bash
sudo docker compose exec -T redis redis-cli GET t24:restart-check
```

Expected value:

```text
redis-persistence-ok
```

Remove the temporary test key:

```bash
sudo docker compose exec -T redis redis-cli DEL t24:restart-check
```

**Important:** Do not use `docker compose down -v` for this test. Removing named volumes can delete persisted project data. Restarting Redis temporarily interrupts services that depend on it.

## Verification Results

Tested on December 16, 2026.

- All 10 processor tests passed against local Redis.
- The complete backend test suite passed with `-count=1`.
- Redis restart persistence check passed: the temporary key was readable after Redis restarted and became healthy.
- The temporary key was deleted after the check.

The restart check verifies Redis key persistence. It does not by itself verify an API request for a match after restart.
