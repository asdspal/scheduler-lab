package scheduler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func SimulateHandler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var controls Controls
	if err := decoder.Decode(&controls); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request: expected project_a_share_percent and minimum_runtime_minutes")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid request: body must contain one JSON object")
		return
	}

	scenario, err := PriorityInflationScenario(controls)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	comparison, err := Compare(scenario)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(comparison); err != nil {
		return
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
