// SPDX-License-Identifier: GPL-3.0-only
// Package diagnostics records one completion per request, including mux misses.
// Never record the raw URI, user headers, request body or player identity.
package diagnostics

import (
	"bluestone-fixture-world/internal/content"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
)

type key struct{}
type event struct {
	kind, route, phase string
	fields             []any
}

// Annotate runs synchronously in the handler. Only pass constants, catalog
// routes and bounded measurements, even for errors.
func Annotate(r *http.Request, phase string, fields ...any) {
	if e, ok := r.Context().Value(key{}).(*event); ok {
		e.phase = phase
		e.fields = append(e.fields, fields...)
	}
}

// Unknown calls can arrive through an authorized Transport adapter before
// the pinned catalog is updated. Preserve only conventional operation names.
func UnknownGame(r *http.Request) {
	route := "unrecognized"
	if operationName.MatchString(r.URL.Path) {
		route = r.URL.Path
	}
	Game(r, route)
	Annotate(r, "unknown_operation", "failure", "unknown_operation")
}

func Game(r *http.Request, route string) {
	if e, ok := r.Context().Value(key{}).(*event); ok {
		e.kind = "game"
		e.route = route
	}
}

type response struct {
	http.ResponseWriter
	noStore   bool
	status, n int
	failed    bool
}

func (w *response) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *response) WriteHeader(code int) {
	if code >= 200 && w.status == 0 {
		w.status = code
		// ServeContent drops cache headers when a range is unsatisfiable.
		if w.noStore {
			w.Header().Set("Cache-Control", "no-store")
		}
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *response) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	n, err := w.ResponseWriter.Write(p)
	w.n += n
	if err != nil || n != len(p) {
		w.failed = true
	}
	return n, err
}

var operationName = regexp.MustCompile(`^/[a-zA-Z][a-zA-Z0-9_]{0,31}/[a-zA-Z][a-zA-Z0-9_]{0,63}$`)
var safeName = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,128}$`)
var version = regexp.MustCompile(`^reslist_([0-9]{1,10})\.list$`)
var byteRange = regexp.MustCompile(`^bytes=([0-9]{1,19}-[0-9]{0,19}|-[0-9]{1,19})$`)

func classify(r *http.Request) *event {
	p := r.URL.Path
	e := &event{kind: "other", route: "unmatched", phase: "dispatch"}
	name := path.Base(p)
	lower := strings.ToLower(name)
	switch {
	case strings.HasPrefix(lower, "reslist") || strings.HasSuffix(lower, ".list") || strings.HasSuffix(lower, ".manifest"):
		e.kind = "manifest"
		e.route = "manifest"
		// Hash the decoded path only. Distinguish nested names without retaining
		// directory names, query strings, malformed filenames or path tokens.
		sum := sha256.Sum256([]byte(p))
		file := "redacted"
		if safeName.MatchString(name) {
			file = name
		}
		revision := "unknown"
		if m := version.FindStringSubmatch(name); m != nil {
			revision = m[1]
		}
		span := r.Header.Get("Range")
		if span == "" {
			span = "none"
		} else if !byteRange.MatchString(span) {
			span = "other"
		}
		e.fields = []any{"known", p == "/"+content.ManifestName, "file", file, "revision", revision, "path_key", fmt.Sprintf("%x", sum[:12]), "root", p == "/"+name, "range", span}
	case strings.HasSuffix(lower, ".pkg"):
		e.kind = "package"
		e.route = "package"
	case p == "/healthz" || p == "/readyz":
		e.kind = "health"
		e.route = p
	case p == "/internal/mail/v1/grants" || p == "/internal/world/v1/summary":
		e.kind = "callback"
		e.route = p
	case strings.HasPrefix(p, "/resources/") || strings.HasPrefix(p, "/profiles/") || p == "/maintenance":
		e.kind = "asset"
		e.route = "content"
	}
	return e
}

func Observe(log *slog.Logger, listener string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		e := classify(r)
		id := rand.Text()
		w.Header().Set("X-World-Request-ID", id)
		if e.kind == "manifest" {
			w.Header().Set("Cache-Control", "no-store")
		}
		out := &response{ResponseWriter: w, noStore: e.kind == "manifest"}
		done := false
		defer func() {
			result := "complete"
			switch {
			case !done:
				result = "aborted"
			case out.failed:
				result = "write_error"
			case r.Context().Err() != nil:
				result = "cancelled"
			}
			if done && out.status == 0 {
				out.status = 200
			}
			method := r.Method
			switch method {
			case "GET", "HEAD", "POST", "OPTIONS":
			default:
				method = "other"
			}
			if method == "HEAD" {
				out.n = 0
			}
			fields := []any{"request_id", id, "listener", listener, "kind", e.kind, "route", e.route, "method", method, "status", out.status, "bytes", out.n, "elapsed_ms", float64(time.Since(start).Microseconds()) / 1000, "completion", result, "phase", e.phase}
			log.Info("world_request", append(fields, e.fields...)...)
		}()
		// Reject unknown downloads here, before the lab game catch-all can
		// treat one as an API call. The sole valid filename remains mux-owned.
		if listener == "http" && (e.kind == "package" || e.kind == "manifest" && r.URL.Path != "/"+content.ManifestName) {
			http.NotFound(out, r)
		} else {
			next.ServeHTTP(out, r.WithContext(context.WithValue(r.Context(), key{}, e)))
		}
		done = true
	})
}
