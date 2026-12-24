// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"encoding/json"
	"net/http"
)

func readiness(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	// Preserve the lab response for older diagnostic clients. A 503 keeps
	// status-only probes from admitting this synthetic world. Integrated
	// deployments use Integration.Ready and explicit operator admission.
	w.WriteHeader(http.StatusServiceUnavailable)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "home_in_progress", "gameplay_ready": false, "tutorial_complete": true})
}
