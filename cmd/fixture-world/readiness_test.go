// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIncompleteWorldCannotPassStatusOnlyReadinessCheck(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /readyz", readiness)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
	var body struct {
		Ready    bool `json:"gameplay_ready"`
		Tutorial bool `json:"tutorial_complete"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusServiceUnavailable || body.Ready || !body.Tutorial {
		t.Fatalf("incomplete world advertised readiness: %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("readiness response is cacheable")
	}
}
