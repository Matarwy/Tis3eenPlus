# Tis3een+

Tis3een+ is a live football scores project. A simulator sends match events to the HTTP API, which publishes them to Kafka. A consumer applies those events to update scores, match status, cards, and the event timeline. Redis serves live score reads, with a database fallback. The frontend displays match data from the API.

## Repository layout

| Path | Purpose |
| --- | --- |
| `frontend/` | Match list, live scores, and match details |
| `backend/` | HTTP API and Kafka consumer |
| `scripts/` | Course simulator, watcher, and reference server once available |
| `compose.yaml` | Local Kafka, Redis, and PostgreSQL |

## Local development

Run these commands from the repository root with Docker running and Docker Compose available:

```sh
docker compose up -d --wait
docker compose ps
```

| Service | From your terminal | From a Compose container |
| --- | --- | --- |
| Kafka | `localhost:9092` | `kafka:19092` |
| Redis | `localhost:6379` | `redis:6379` |
| PostgreSQL | `localhost:5432` | `postgres:5432` |

The local PostgreSQL database, username, and password are all `tis3een`. Compose binds the published ports to loopback for local development. Kafka initializes the `match_updates` topic with 12 partitions. Use `docker compose down` to stop the environment and keep the data volumes.

## First milestone

1. Create a match with `POST /api/v1/matches`.
2. Publish a goal with `POST /api/v1/events` and let the consumer apply it.
3. Read the updated score with `GET /api/v1/matches/{match_id}/score` and show it in the frontend.

The course's [Live Score API Reference](API_REFERENCE.md) defines the nine endpoints and their request and response formats. Keep those formats compatible with the course simulator and watcher. The backend and frontend are pending implementation.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for branches and reviews. Track delivery in the [Course Submission milestone](https://github.com/Matarwy/Tis3eenPlus/milestone/1).
