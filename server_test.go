package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/pina-abaca-fiber-traceability/internal/trace"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	return NewServer(store, ui)
}

func do(t *testing.T, s *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestOpenHopBatchFlow(t *testing.T) {
	s := newTestServer(t)

	rec := do(t, s, "POST", "/api/open", `{"batchId":"LOT-7","fiberType":"pina","title":"Barong order"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("open: %d %s", rec.Code, rec.Body.String())
	}

	rec = do(t, s, "POST", "/api/hop", `{"batchId":"LOT-7","stage":"fiber-source","eventDate":"2026-02-01","place":{"municipality":"Kalibo","province":"Aklan","inPhilippines":true},"actor":"Nanay Ria","qtyOut":"1.2","qtyOutUnit":"kg"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("hop: %d %s", rec.Code, rec.Body.String())
	}

	rec = do(t, s, "GET", "/api/batch?id=lot-7", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("batch: %d %s", rec.Code, rec.Body.String())
	}
	var view trace.BatchView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Hops) != 1 {
		t.Fatalf("want 1 hop, got %d", len(view.Hops))
	}
	if view.Hops[0].QtyOut.Amount != 1200 || view.Hops[0].QtyOut.Base != "g" {
		t.Errorf("1.2 kg was stored as %d %q, want 1200 g", view.Hops[0].QtyOut.Amount, view.Hops[0].QtyOut.Base)
	}
	if view.Complete {
		t.Error("a one-hop batch was reported complete")
	}
}

func TestCorrectOverHTTP(t *testing.T) {
	s := newTestServer(t)
	do(t, s, "POST", "/api/open", `{"batchId":"LOT-7","fiberType":"abaca"}`)
	rec := do(t, s, "POST", "/api/hop", `{"batchId":"LOT-7","stage":"weaving","eventDate":"2026-02-10","place":{"municipality":"Kalibo","inPhilippines":true}}`)
	var hopEntry trace.Entry
	json.Unmarshal(rec.Body.Bytes(), &hopEntry)

	// The embedded HopReq fields must decode alongside supersedes/reason.
	body := `{"batchId":"LOT-7","stage":"weaving","eventDate":"2026-02-11","place":{"municipality":"Ibajay","inPhilippines":true},"supersedes":` +
		itoa(hopEntry.Seq) + `,"reason":"wrong town"}`
	rec = do(t, s, "POST", "/api/correct", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("correct: %d %s", rec.Code, rec.Body.String())
	}

	rec = do(t, s, "GET", "/api/batch?id=LOT-7", "")
	var view trace.BatchView
	json.Unmarshal(rec.Body.Bytes(), &view)
	if len(view.Hops) != 1 || view.Hops[0].PlaceText != "Ibajay" {
		t.Fatalf("correction did not take effect: %+v", view.Hops)
	}
}

func TestVerifyEndpointAndTamperedReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	store, _ := OpenStore(path)
	ui, _ := fs.Sub(webFiles, "web")
	s := NewServer(store, ui)

	do(t, s, "POST", "/api/open", `{"batchId":"LOT-7","fiberType":"pina"}`)
	do(t, s, "POST", "/api/hop", `{"batchId":"LOT-7","stage":"fiber-source","eventDate":"2026-02-01","place":{"municipality":"Kalibo","inPhilippines":true}}`)

	rec := do(t, s, "GET", "/api/verify", "")
	var rep trace.IntegrityReport
	json.Unmarshal(rec.Body.Bytes(), &rep)
	if !rep.OK {
		t.Fatalf("clean log failed verify: %+v", rep)
	}

	// Hand-edit the file on disk, reload, and confirm the break is detected.
	raw, _ := os.ReadFile(path)
	tampered := bytes.Replace(raw, []byte("Kalibo"), []byte("Cebu"), 1)
	if bytes.Equal(raw, tampered) {
		t.Fatal("setup: nothing changed")
	}
	os.WriteFile(path, tampered, 0o600)
	store2, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	s2 := NewServer(store2, ui)
	rec = do(t, s2, "GET", "/api/verify", "")
	rep = trace.IntegrityReport{}
	json.Unmarshal(rec.Body.Bytes(), &rep)
	if rep.OK {
		t.Fatal("verify passed a hand-edited file")
	}
}

func TestEmptyDataFileRefused(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Error("an empty (truncated) data file was opened as a new log; the loss would be hidden")
	}
}

func TestUnknownStageRejectedOverHTTP(t *testing.T) {
	s := newTestServer(t)
	do(t, s, "POST", "/api/open", `{"batchId":"LOT-7","fiberType":"pina"}`)
	rec := do(t, s, "POST", "/api/hop", `{"batchId":"LOT-7","stage":"teleportation","eventDate":"2026-02-01","place":{"inPhilippines":true}}`)
	if rec.Code == http.StatusOK {
		t.Error("an unknown stage was accepted; the server must not trust the form")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
