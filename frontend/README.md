# Tis3een+ frontend

React + TypeScript + Vite.

## Commands (run inside `frontend/`)

```bash
npm install       # install dependencies
npm run dev       # development server: http://localhost:5173
npm run build     # production build into dist/
```

## Structure

- `src/components/`: reusable status badge and score card
- `src/pages/`: matches page (sample data for now)
- `src/services/`: API types
- `src/hooks/useMatchDetails`: live refresh for the details page
- `src/utils/` : timeline helpers (ordering and de_duplication)
- `src/styles/`: shared styles

## Match details page

Open `/matches/{match_id}` (for example `/matches/1001`), or click a match on the matches page.

- It reads `GET /api/v1/matches/{match_id}` (score, status, cards) and `GET /api/v1/matches/{match_id}/events?after_seq=` (timeline).
- It refreshes every 2 seconds and asks only for events after the last `seq` it already has. Refreshing stops when the match is `FINISHED`.
- The timeline is ordered by `seq`. An event whose `event_id` is already shown is ignored.
- It shows loading, empty timeline, "match not found" and error states. If a refresh fails, the page keeps its data and retries.

To see live updates locally, start Docker Compose, the API and the consumer (see the root README), create a match with `POST /api/v1/matches`, then send events with `POST /api/v1/events`.
