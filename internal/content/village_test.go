// SPDX-License-Identifier: GPL-3.0-only
package content

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVillagePages(t *testing.T) {
	mux := http.NewServeMux()
	RegisterVillage(mux, nil)
	get := func(path string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/resources/village/"+path, nil))
		if w.Code != code {
			t.Fatalf("%s status %d", path, w.Code)
		}
		if code == 200 && (w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("Set-Cookie") != "") {
			t.Fatal("unsafe bulletin")
		}
		return w.Body.String()
	}
	for _, p := range villagePages {
		body := get(p.Slug, 200)
		if !strings.Contains(body, "<h1>"+p.Title+"</h1>") || strings.Count(body, "<article>") != len(p.Entries) ||
			strings.Count(body, "href=\"/resources/village/") != 4 || strings.Contains(body, "://") || !strings.Contains(body, "</html>") {
			t.Fatal(p.Slug)
		}
		get(p.Slug+"?token=unsupported", 400)
	}
	get("unpublished", 404)
}
