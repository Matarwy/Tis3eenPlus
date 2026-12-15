package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/Matarwy/Tis3eenPlus/backend/internal/models"
)

const maxBatchEvents = 5000

func ingestEventBatch(w http.ResponseWriter, r *http.Request) {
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

	unavailable(w, r)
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
