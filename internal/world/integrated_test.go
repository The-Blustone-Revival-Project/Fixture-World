// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIntegratedSession(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "world.db"), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	pv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k := range r.Header {
			if strings.HasPrefix(k, "X-Fixture") {
				t.Error("lab header", k)
			}
		}
		switch r.URL.Path {
		case "/internal/accounts/v1/validate":
			json.NewEncoder(w).Encode(Object{"valid": true, "pvid": 42, "display_name": "Player", "welcome_fuel_claimed": true})
		case "/internal/accounts/v1/world-context":
			json.NewEncoder(w).Encode(Object{"world_id": 1, "pvid": 42, "friend_vip": Object{"43": 16, "44": 19}, "vip_exp": 27})
		case "/internal/accounts/v1/world-ready":
			json.NewEncoder(w).Encode(Object{"world_id": 1})
		default:
			w.WriteHeader(404)
		}
	}))
	defer pv.Close()
	i := Integration{store: s, world: 1, client: pv.Client(), origin: pv.URL}
	for _, want := range []int{503, 200, 503} {
		w := httptest.NewRecorder()
		i.Ready(w, httptest.NewRequest("GET", "/readyz", nil))
		if w.Code != want {
			t.Fatal(w.Code)
		}
		if i.admit {
			i.world = 2
		}
		i.admit = true
	}
	if _, e := i.Validate(t.Context(), 42, "sample"); e == nil {
		t.Fatal("wrong world")
	}
	i.world = 1
	who, e := i.Validate(t.Context(), 42, "sample")
	if e != nil || *who.VIP != 27 || who.WelcomeFuel != nil {
		t.Fatal(who, e)
	}
	_, e = s.apply(t.Context(), 43, func(*Player, int64) Reply { return ok(nil) })
	if e != nil {
		t.Fatal(e)
	}
	if e = s.loadPeers(t.Context(), &who, "/world/GetUserDetail", "[43,44]"); e != nil || len(who.Peers) != 1 || who.Peers[43].Supply.veteranXP() != 16 {
		t.Fatal(e, who.Peers)
	}
}

func TestPrivateWorldCallbacks(t *testing.T) {
	s, e := Open(filepath.Join(t.TempDir(), "world.db"), time.Now)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	i := Integration{store: s, world: 1, identity: "spiffe://example/mail", transport: "spiffe://example/transport"}
	h := i.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	post := func(uri, path, body string, want int) string {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if uri != "" {
			u, _ := url.Parse(uri)
			leaf := &x509.Certificate{URIs: []*url.URL{u}}
			r.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{leaf}}, PeerCertificates: []*x509.Certificate{leaf}}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s status %d wanted %d", path, w.Code, want)
		}
		return w.Body.String()
	}
	const summary = "/internal/world/v1/summary"
	const query = `{"world_id":1,"pvid":42}`
	post("", summary, query, 403)
	post(i.transport, summary, query, 403)
	post(i.identity, "/world/Login", "", 403)
	post(i.transport, "/world/Login", "", 204)
	if !strings.Contains(post(i.identity, summary, query, 200), `"exists":false`) {
		t.Fatal("missing save")
	}
	_, e = s.apply(t.Context(), 42, func(p *Player, _ int64) Reply { p.Free = 47; return ok(nil) })
	if e != nil {
		t.Fatal(e)
	}
	const grant = "/internal/mail/v1/grants"
	body := `{"world_id":1,"pvid":42,"grant_id":"` + strings.Repeat("a", 48) + `","item_list":[{"code":"local_ap_coupon","quantity":5}]}`
	post(i.identity, grant, strings.Replace(body, "local_ap_coupon", "unknown", 1), 503)
	for range 2 {
		post(i.identity, grant, body, 200)
	}
	p, e := saved(t.Context(), s.db, 42)
	if e != nil {
		t.Fatal(e)
	}
	total := 0
	for _, item := range p.Items {
		if item.Ref == "local_ap_coupon" {
			total += item.Qty
		}
	}
	if total != 5 || !strings.Contains(post(i.identity, summary, query, 200), `"free_manda":47`) {
		t.Fatal(total)
	}
}
