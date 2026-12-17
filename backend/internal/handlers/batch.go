package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
	"github.com/Matarwy/Tis3eenPlus/backend/internal/postgres"
	goredis "github.com/redis/go-redis/v9"
)

const maxBatchEvents = 5000

func ingestEventBatch(repo eventRepository, producer eventPublisher, redisClient *goredis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var batch struct {
			Events []json.RawMessage `json:"events"`
		}

		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()

		if err := decoder.Decode(&batch); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid JSON")
			return
		}

		var extra any
		if err := decoder.Decode(&extra); err != io.EOF {
			writeError(w, http.StatusBadRequest, "INVALID_BODY", "request must contain one JSON object")
			return
		}

		if batch.Events == nil {
			writeError(w, http.StatusBadRequest, "INVALID_BODY", "events must be an array")
			return
		}

		if len(batch.Events) > maxBatchEvents {
			writeError(w, http.StatusRequestEntityTooLarge, "BATCH_TOO_LARGE", "batch must not exceed 5000 events")
			return
		}

		ctx := r.Context()

		var published, rejected int64

		defer func() {
			recordIngestion(ctx, redisClient, published, rejected)
		}()

		results := validateBatchEvents(batch.Events)
		events := make([]models.Event, 0, len(results))
		indexes := make([]int, 0, len(results))

		for index := range results {
			item := &results[index]
			if item.code != "" {
				rejected++
				continue
			}

			event := &item.event
			seq, err := repo.PrepareEvent(ctx, event.MatchID, event.Seq)
			switch {
			case errors.Is(err, postgres.ErrMatchNotFound):
				item.code = "MATCH_NOT_FOUND"
				rejected++
				continue
			case errors.Is(err, postgres.ErrInvalidSequence):
				item.code = "INVALID_SEQ"
				rejected++
				continue
			case err != nil:
				writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "database unavailable")
				return
			}

			event.Seq = &seq
			if event.EventID == "" {
				event.EventID = fmt.Sprintf("%d-%d", event.MatchID, seq)
			}

			events = append(events, *event)
			indexes = append(indexes, index)
		}

		accepted := 0
		if len(events) > 0 {
			writeErrors, err := producer.PublishBatch(ctx, events)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "failed to publish batch to Kafka")
				return
			}

			accepted = len(events)
			for i, writeErr := range writeErrors {
				if writeErr != nil {
					results[indexes[i]].code = "UNAVAILABLE"
					rejected++
					accepted--
				}
			}

			published = int64(accepted)

			if accepted == 0 {
				writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "failed to publish batch to Kafka")
				return
			}
		}

		response := models.AcceptBatchResponse{
			Status:   "accepted",
			Accepted: accepted,
			Rejected: len(results) - accepted,
			Errors:   make([]models.BatchEventError, 0, 10),
		}
		for index, item := range results {
			if item.code != "" && len(response.Errors) < 10 {
				response.Errors = append(response.Errors, models.BatchEventError{
					Index: index,
					Code:  item.code,
				})
			}
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(response)
	}
}

type batchEvent struct {
	event models.Event
	code  string
}

func validateBatchEvents(rawEvents []json.RawMessage) []batchEvent {
	results := make([]batchEvent, len(rawEvents))

	for index, raw := range rawEvents {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()

		var event *models.Event
		if err := decoder.Decode(&event); err != nil || event == nil {
			results[index].code = "INVALID_JSON"
			continue
		}

		if validationErr := validateEvent(event); validationErr != nil {
			results[index].code = validationErr.code
			continue
		}

		results[index].event = *event
	}

	return results
}
