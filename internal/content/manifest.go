// SPDX-License-Identifier: GPL-3.0-only
// Package content serves the local HTTP manifest and Village pages.
package content

import (
	"net/http"
	"strings"
	"time"
)

// Use the APK build as the revision. The two zeroes mean no packages and
// zero download bytes. Keep each of the three header lines LF-terminated.
const build = "28010"

const ManifestName = "reslist_" + build + ".list"

func RegisterManifest(mux *http.ServeMux) {
	const name = ManifestName
	const header = build + "\n0\n0\n"
	mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.ServeContent(w, r, name, time.Time{}, strings.NewReader(header))
	})
}
