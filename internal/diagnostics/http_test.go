// SPDX-License-Identifier: GPL-3.0-only
package diagnostics

import (
	"bluestone-fixture-world/internal/content"
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestManifestEvidence(t *testing.T) {
	var buf bytes.Buffer
	mux := http.NewServeMux()
	content.RegisterManifest(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { t.Error("escaped download handling") })
	h := Observe(slog.New(slog.NewJSONHandler(&buf, nil)), "http", mux)
	seen := map[string]bool{}
	for _, tc := range []struct {
		method, path, span string
		status             int
		file               string
	}{
		{"GET", "/reslist_28010.list", "", 200, "reslist_28010.list"},
		{"GET", "/reslist_28010.list", "bytes=6-", 206, "reslist_28010.list"},
		{"GET", "/reslist_28010.list", "bytes=99-", 416, "reslist_28010.list"},
		{"HEAD", "/reslist_1634804.list", "", 200, "reslist_1634804.list"},
		{"GET", "/reslist_98765.list", "", 404, "reslist_98765.list"},
		{"GET", "/reslist_98765.list", "", 404, "reslist_98765.list"},
		{"POST", "/private/alpha.LIST", "sensitive", 404, "alpha.LIST"},
		{"GET", "/unknown.manifest", "", 404, "unknown.manifest"},
		{"GET", "/reslist_new.bin", "", 404, "reslist_new.bin"},
		{"GET", "/reslist_%20sensitive.list", "", 404, "redacted"},
	} {
		r := httptest.NewRequest(tc.method, tc.path+"?otp=sensitive", strings.NewReader("sensitive"))
		r.Header.Set("Range", tc.span)
		r.Header.Set("Authorization", "sensitive")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var row map[string]any
		id := w.Header().Get("X-World-Request-ID")
		if w.Code != tc.status || id == "" || seen[id] || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(buf.String(), "sensitive") || strings.Contains(buf.String(), "/private") || json.Unmarshal(buf.Bytes(), &row) != nil || row["status"] != float64(tc.status) || row["file"] != tc.file || row["request_id"] != id || row["kind"] != "manifest" {
			t.Fatal(tc, w.Code, buf.String())
		}
		if tc.method == "HEAD" && row["bytes"] != float64(0) {
			t.Fatal(row)
		}
		seen[id] = true
		buf.Reset()
	}
}

func TestGameFailureWithSuccessfulHTTP(t *testing.T) {
	var buf bytes.Buffer
	h := Observe(slog.New(slog.NewJSONHandler(&buf, nil)), "private", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		Game(r, "/world/GetUserDetail")
		Annotate(r, "reply", "result_code", 3)
		w.Write([]byte("secret"))
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/world/GetUserDetail?token=secret", nil))
	if strings.Contains(buf.String(), "secret") || !strings.Contains(buf.String(), `"result_code":3`) || !strings.Contains(buf.String(), `"status":200`) {
		t.Fatal(buf.String())
	}
}
