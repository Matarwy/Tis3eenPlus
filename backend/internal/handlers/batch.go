package handlers

import (
	"encoding/json"
	"io"
	"net/http"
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
