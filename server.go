package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/pina-abaca-fiber-traceability/internal/trace"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin and there is no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/batch", s.handleBatch)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/register.csv", s.handleExportRegister)
	s.mux.HandleFunc("GET /api/batch.csv", s.handleExportBatch)

	s.mux.HandleFunc("POST /api/open", s.handleOpen)
	s.mux.HandleFunc("POST /api/hop", s.handleHop)
	s.mux.HandleFunc("POST /api/correct", s.handleCorrect)
	s.mux.HandleFunc("POST /api/seal", s.handleSeal)
	s.mux.HandleFunc("PUT /api/org", s.handleOrg)
}

// ---------- reads ----------

type labelled struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type stateResponse struct {
	DataFile  string                `json:"dataFile"`
	Org       string                `json:"org"`
	Today     trace.Date            `json:"today"`
	Batches   []trace.BatchSummary  `json:"batches"`
	Stages    []labelled            `json:"stages"`
	Units     []string              `json:"units"`
	Anchors   []labelled            `json:"anchors"`
	Integrity trace.IntegrityReport `json:"integrity"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		DataFile: s.store.Path(),
		Today:    trace.Today(),
		Batches:  []trace.BatchSummary{},
		Units:    trace.InputUnits,
	}
	for _, st := range trace.StageOrder {
		out.Stages = append(out.Stages, labelled{Code: string(st), Label: trace.StageLabel(st)})
	}
	for _, a := range trace.RA9242Anchors {
		out.Anchors = append(out.Anchors, labelled{Code: a.Key, Label: a.Label})
	}
	s.store.Read(func(reg *trace.Register) {
		out.Org = reg.Org
		if b := reg.Batches(); b != nil {
			out.Batches = b
		}
		out.Integrity = reg.Verify()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBatch(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which batch? give its id"))
		return
	}
	var view trace.BatchView
	var known bool
	s.store.Read(func(reg *trace.Register) {
		for _, b := range reg.Batches() {
			if strings.EqualFold(strings.TrimSpace(b.ID), id) || foldEq(b.ID, id) {
				known = true
			}
		}
		view = reg.Batch(id)
	})
	if !known {
		writeError(w, http.StatusNotFound, fmt.Errorf("no batch %q is open", id))
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func foldEq(a, b string) bool {
	return strings.Join(strings.Fields(strings.ToLower(a)), " ") ==
		strings.Join(strings.Fields(strings.ToLower(b)), " ")
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var rep trace.IntegrityReport
	s.store.Read(func(reg *trace.Register) { rep = reg.Verify() })
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) handleExportRegister(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="fibre-custody-log.csv"`)
	s.store.Read(func(reg *trace.Register) { _ = trace.WriteRegisterCSV(w, reg) })
}

func (s *Server) handleExportBatch(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which batch? give its id"))
		return
	}
	var err error
	// Peek first so an error is a JSON error, not a half-written CSV.
	s.store.Read(func(reg *trace.Register) {
		var found bool
		for _, b := range reg.Batches() {
			if foldEq(b.ID, id) {
				found = true
			}
		}
		if !found {
			err = fmt.Errorf("no batch %q is open", id)
		}
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="batch-provenance.csv"`)
	s.store.Read(func(reg *trace.Register) { _ = trace.WriteBatchCSV(w, reg, id) })
}

// ---------- writes ----------

type openResponse struct {
	Entry    trace.Entry `json:"entry"`
	Warnings []string    `json:"warnings"`
}

func (s *Server) handleOpen(w http.ResponseWriter, r *http.Request) {
	var in trace.OpenReq
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := openResponse{Warnings: []string{}}
	if err := s.store.Write(func(reg *trace.Register) error {
		e, warnings, err := reg.Open(in, time.Now())
		if err != nil {
			return err
		}
		out.Entry = e
		if warnings != nil {
			out.Warnings = warnings
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleHop(w http.ResponseWriter, r *http.Request) {
	var in trace.HopReq
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved trace.Entry
	if err := s.store.Write(func(reg *trace.Register) error {
		e, err := reg.Hop(in, time.Now())
		if err != nil {
			return err
		}
		saved = e
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleCorrect(w http.ResponseWriter, r *http.Request) {
	var in trace.CorrectReq
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved trace.Entry
	if err := s.store.Write(func(reg *trace.Register) error {
		e, err := reg.Correct(in, time.Now())
		if err != nil {
			return err
		}
		saved = e
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type sealReq struct {
	BatchID string `json:"batchId"`
}

func (s *Server) handleSeal(w http.ResponseWriter, r *http.Request) {
	var in sealReq
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved trace.Entry
	if err := s.store.Write(func(reg *trace.Register) error {
		e, err := reg.Seal(in.BatchID, time.Now())
		if err != nil {
			return err
		}
		saved = e
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type orgReq struct {
	Org string `json:"org"`
}

func (s *Server) handleOrg(w http.ResponseWriter, r *http.Request) {
	var in orgReq
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	org := strings.TrimSpace(in.Org)
	if len(org) > 200 {
		org = org[:200]
	}
	if err := s.store.Write(func(reg *trace.Register) error {
		reg.Org = org
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
