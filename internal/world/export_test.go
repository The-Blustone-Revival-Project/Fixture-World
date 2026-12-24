// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPrivateWorldContribution(t *testing.T) {
	s, e := Open(":memory:", time.Now)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if _, e = s.db.Exec(`INSERT INTO players VALUES(1,'{"own":true}'),(2,'{"other":true}')`); e != nil {
		t.Fatal(e)
	}
	var got []string
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Data struct{ Save json.RawMessage }
		}
		if r.URL.Path != "/export" || json.NewDecoder(r.Body).Decode(&v) != nil {
			t.Error("bad upload")
		}
		got = append(got, string(v.Data.Save))
	}))
	defer sink.Close()
	worker := ExportWorker{&ErasureWorker{store: s}, &ErasureWorker{client: sink.Client(), base: sink.URL + "/"}}
	for _, id := range []string{"1", "3"} {
		if e = worker.contribute(context.Background(), map[string]string{"type": "world.export.v1", "part_id": strings.Repeat("a", 43), "pvid": id}); e != nil {
			t.Fatal(e)
		}
	}
	var count int
	if len(got) != 2 || got[0] != `{"own":true}` || got[1] != "null" || s.db.QueryRow("SELECT count(*) FROM players").Scan(&count) != nil || count != 2 {
		t.Fatal("wrong save scope")
	}
}
