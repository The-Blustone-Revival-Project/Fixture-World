// SPDX-License-Identifier: GPL-3.0-only
package content

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBundledResources(t *testing.T) {
	mux := http.NewServeMux()
	RegisterManifest(mux)
	for _, path := range []string{"/reslist_28010.list", "/reslist_1634804.list"} {
		for _, tc := range []struct {
			method, byteRange string
			status            int
			body              string
		}{
			{"GET", "", 200, "28010\n0\n0\n"},
			{"HEAD", "", 200, ""},
			{"GET", "bytes=6-", 206, "0\n0\n"},
		} {
			r := httptest.NewRequest(tc.method, path, nil)
			if tc.byteRange != "" {
				r.Header.Set("Range", tc.byteRange)
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.status || w.Body.String() != tc.body || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
				t.Fatalf("%s %s: got %d %q %q", tc.method, tc.byteRange, w.Code, w.Body.String(), w.Header().Get("Content-Type"))
			}
		}
	}
	for _, retired := range []string{"/nested/reslist_1634804.list", "/reslist_2000001.list", "/CUT_T1_1634804.pkg", "/UI_TUTO_28010.pkg"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", retired, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s returned %d", retired, w.Code)
		}
	}
}
