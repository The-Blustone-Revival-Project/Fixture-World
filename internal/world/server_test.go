// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func server(t *testing.T, db string) *Server {
	t.Helper()
	// A clean source checkout excludes data derived from the game. Once the
	// directory exists, any missing or malformed row is a hard test failure.
	if _, err := os.Stat("../../.local/reference"); os.IsNotExist(err) && os.Getenv("FIXTURE_REQUIRE_REFERENCE") != "1" {
		t.Skip("Requires local reference data. Run tools/reference.py for the full gameplay suite.")
	}
	store, err := Open(db, func() time.Time { return time.Unix(1800000000, 0) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	s := &Server{Store: store, Validate: func(_ context.Context, id uint32, otp string) (Identity, error) {
		switch otp {
		case "fail":
			return Identity{}, unavailable
		case "other":
			return Identity{Valid: true, PVID: id + 1}, nil
		}
		return Identity{Valid: otp == "synthetic", PVID: id, Name: "Snow"}, nil
	}}
	if err = s.Load("../../references/contracts.snapshot.json", "../../.local/reference"); err != nil {
		t.Fatal(err)
	}
	return s
}
func call(t *testing.T, s *Server, path string, id int, expected int, pairs ...string) any {
	t.Helper()
	f := url.Values{"pvid": {strconv.Itoa(id)}, "otp": {"synthetic"}, "app_code": {"_SR"}, "app_ver": {"2.8.0.1"}, "market": {"1"}}
	for i := 0; i < len(pairs); i += 2 {
		f.Set(pairs[i], pairs[i+1])
	}
	r := httptest.NewRequest("POST", path, strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	var result Reply
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code != expected || w.Code != 200 {
		t.Fatalf("%s got http %d code %d expected %d (%v)", path, w.Code, result.Code, expected, result.Data)
	}
	if os.Getenv("FIXTURE_CHECK_ROUTES") == "1" {
		t.Logf("fixture_result %d %s %s", expected, path, t.Name())
	}
	return result.Data
}
func TestEntryAndRestart(t *testing.T) {
	db := filepath.Join(t.TempDir(), "world.db")
	s := server(t, db)
	for token, code := range map[string]int{"other": 6, "fail": 6, "": 3, "bad": 3} {
		call(t, s, "/lobby/Enter", 45, code, "otp", token)
	}
	call(t, s, "/tuto/Clear", 45, 2001, "type", "0", "step", "5")
	var count int
	if err := s.Store.db.QueryRow("SELECT count(*) FROM players").Scan(&count); err != nil || count != 0 {
		t.Fatal("denial created state")
	}
	for i := 0; i < 2; i++ {
		call(t, s, "/tuto/Clear", 45, 1, "type", "0", "step", "0")
	}
	call(t, s, "/world/SetDeck", 45, 1, "deck_info", `[{"type":1,"list":[2,1]}]`)
	for _, bad := range []string{"null", "[]", `[{"type":1,"list":[1,1]}]`, `[{"type":1,"list":[1,3]}]`} {
		call(t, s, "/world/SetDeck", 45, 2001, "deck_info", bad)
	}
	s.Store.Close()
	s = server(t, db)
	for _, id := range []int{45, 46} {
		data := call(t, s, "/lobby/Enter", id, 1).(Object)
		rows := data["tuto"].([]any)
		first := data["deck"].([]any)[0].(Object)["inst_id_1"].(float64)
		if id == 45 && (len(rows) != 1 || first != 2) || id == 46 && (len(rows) != 0 || first != 1) {
			t.Fatal("lost or leaked state")
		}
		if len(call(t, s, "/lobby/GetCardInven", id, 1).([]any)) != 2 || len(call(t, s, "/lobby/GetCardBook", id, 1).([]any)) != 2 {
			t.Fatal("starter mismatch")
		}
		if len(call(t, s, "/lobby/GetMissionInst", id, 1).(Object)["stage"].([]any)) != 0 {
			t.Fatal("prefilled stage")
		}
	}
}
func TestReferenceLinks(t *testing.T) {
	s := server(t, ":memory:")
	for path, raw := range s.refs {
		if len(raw) < 3 || call(t, s, path, 55, 1) == nil {
			t.Fatal(path)
		}
		call(t, s, path, 55, 3, "otp", "bad")
	}
	if call(t, s, "/reference/GetExtra", 55, 1).(Object)["server_utc"] != float64(1800000000) {
		t.Fatal("clock")
	}
	monsters := call(t, s, "/reference/GetMonster", 55, 1, "list", "[]").(Object)
	for i := 1; i <= stageCount; i++ {
		id := stageID(i)
		data := call(t, s, "/reference/GetTargetStageMonster", 55, 1, "stage_id", id).(Object)
		waves := data[id].(Object)["wave_list"].([]any)
		if len(waves) == 0 {
			t.Fatal("empty encounter", id)
		}
		for _, wave := range waves {
			for _, m := range wave.([]any) {
				if monsters[m.(Object)["ref_id"].(string)] == nil {
					t.Fatal(id)
				}
			}
		}
	}
	call(t, s, "/reference/GetTargetStageMonster", 55, 2001, "stage_id", "bogus")
	// Keep testing the unimplemented fallback after the entire real catalog ships.
	const missing = "/fixture/NoHandler"
	s.catalog[missing] = true
	req := httptest.NewRequest("POST", missing, strings.NewReader("pvid=55&otp=synthetic&app_code=_SR"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != http.StatusNotImplemented || !strings.Contains(w.Body.String(), "fixture_endpoint_not_implemented") {
		t.Fatal("unimplemented operation credited")
	}
}
