package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/legal-metrology-verification-stamping/internal/metrology"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large, and a CSV of a few hundred instruments is well inside this.
const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin and no
// outbound request of any kind.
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
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/verdict", s.handleVerdict)
	s.mux.HandleFunc("GET /api/clients", s.handleClients)
	s.mux.HandleFunc("GET /api/suggest-due", s.handleSuggestDue)
	s.mux.HandleFunc("GET /api/register.csv", s.handleExport)

	s.mux.HandleFunc("PUT /api/instrument", s.handlePutInstrument)
	s.mux.HandleFunc("DELETE /api/instrument", s.handleDeleteInstrument)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("POST /api/register.csv", s.handleImport)
}

// ---------- reads ----------

type verifierInfo struct {
	Code  metrology.VerifierKind `json:"code"`
	Label string                 `json:"label"`
}

type stateResponse struct {
	Today     metrology.Date             `json:"today"`
	DataFile  string                     `json:"dataFile"`
	Business  metrology.Business         `json:"business"`
	Tiers     metrology.Tiers            `json:"tiers"`
	Types     []metrology.InstrumentType `json:"types"`
	Verifiers []verifierInfo             `json:"verifiers"`
	Units     []string                   `json:"units"`
	Clients   []metrology.ClientSummary  `json:"clients"`
	Count     int                        `json:"count"`
	Defaults  defaultsInfo               `json:"defaults"`
}

type defaultsInfo struct {
	Tiers []int `json:"tiers"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	asOf := metrology.Today()
	out := stateResponse{
		Today:     asOf,
		DataFile:  s.store.Path(),
		Types:     metrology.InstrumentTypes(),
		Units:     metrology.Units(),
		Clients:   []metrology.ClientSummary{},
		Verifiers: []verifierInfo{},
		Defaults:  defaultsInfo{Tiers: metrology.DefaultTiers().Days()},
	}
	for _, v := range []metrology.VerifierKind{metrology.VerifierOfficer, metrology.VerifierGATC} {
		out.Verifiers = append(out.Verifiers, verifierInfo{Code: v, Label: v.Label()})
	}
	s.store.Read(func(register *metrology.Register) {
		out.Business = register.Business
		out.Tiers = register.Tiers
		out.Count = len(register.Instruments)
		out.Clients = append(out.Clients, register.Clients(asOf)...)
	})
	writeJSON(w, http.StatusOK, out)
}

type boardResponse struct {
	AsOf   metrology.Date       `json:"asOf"`
	Client string               `json:"client"`
	All    bool                 `json:"all"`
	Rows   []metrology.BoardRow `json:"rows"`
	Counts metrology.Counts     `json:"counts"`
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	client, all := clientParam(r)
	out := boardResponse{AsOf: asOf, Client: client, All: all, Rows: []metrology.BoardRow{}}
	s.store.Read(func(register *metrology.Register) {
		out.Rows = append(out.Rows, register.Board(asOf, client, all)...)
	})
	out.Counts = metrology.Summarise(out.Rows)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerdict(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	client, all := clientParam(r)
	var out metrology.Verdict
	s.store.Read(func(register *metrology.Register) {
		out = register.CanTrade(asOf, client, all)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleClients(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := []metrology.ClientSummary{}
	s.store.Read(func(register *metrology.Register) {
		out = append(out, register.Clients(asOf)...)
	})
	writeJSON(w, http.StatusOK, out)
}

type suggestResponse struct {
	Suggested   metrology.Date `json:"suggested"`
	Found       bool           `json:"found"`
	Provisional bool           `json:"provisional"`
	Note        string         `json:"note"`
}

func (s *Server) handleSuggestDue(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	typeCode, err := metrology.ParseTypeCode(query.Get("type"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	lastVerified, err := metrology.ParseDate(query.Get("lastVerified"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	interval := 0
	if raw := strings.TrimSpace(query.Get("interval")); raw != "" {
		interval, err = strconv.Atoi(raw)
		if err != nil || interval < 0 {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a number of months", raw))
			return
		}
	}
	var out suggestResponse
	s.store.Read(func(register *metrology.Register) {
		out.Suggested, out.Found, out.Provisional, out.Note = register.SuggestDue(typeCode, interval, lastVerified)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	asOf := metrology.Today()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="instrument-register.csv"`)
	s.store.Read(func(register *metrology.Register) {
		_ = metrology.WriteRegisterCSV(w, register, asOf)
	})
}

// ---------- writes ----------

func (s *Server) handlePutInstrument(w http.ResponseWriter, r *http.Request) {
	var in metrology.Instrument
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved metrology.Instrument
	if err := s.store.Write(func(register *metrology.Register) error {
		var err error
		saved, err = register.Put(in, metrology.Today())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteInstrument(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which instrument? an id is needed"))
		return
	}
	if err := s.store.Write(func(register *metrology.Register) error {
		if !register.Remove(id) {
			return fmt.Errorf("no instrument on the register has id %q", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

type settingsRequest struct {
	Business *metrology.Business `json:"business"`
	Tiers    *metrology.Tiers    `json:"tiers"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *metrology.Register) error {
		if in.Tiers != nil {
			if err := in.Tiers.Validate(); err != nil {
				return err
			}
			register.Tiers = in.Tiers.Normalise()
		}
		if in.Business != nil {
			register.Business = *in.Business
		}
		register.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type importResponse struct {
	Mode        string           `json:"mode"`
	Instruments int              `json:"instruments"`
	Warnings    []string         `json:"warnings"`
	Counts      metrology.Counts `json:"counts"`
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("that file is too large to import: %w", err))
		return
	}
	imported, warnings, err := metrology.ReadRegisterCSV(strings.NewReader(string(body)))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode == "" {
		mode = "merge"
	}
	out := importResponse{Mode: mode, Warnings: warnings}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}

	switch mode {
	case "replace":
		if err := s.store.ReplaceInstruments(imported); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	case "merge":
		if err := s.store.Write(func(register *metrology.Register) error {
			for _, instrument := range imported {
				if _, err := register.Put(instrument, metrology.Today()); err != nil {
					out.Warnings = append(out.Warnings, err.Error())
				}
			}
			return nil
		}); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("mode %q is not \"merge\" or \"replace\"", mode))
		return
	}

	asOf := metrology.Today()
	s.store.Read(func(register *metrology.Register) {
		out.Instruments = len(register.Instruments)
		out.Counts = metrology.Summarise(register.Board(asOf, "", true))
	})
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to look ahead — "what is due by the end
// of March?" — or back.
func asOfParam(r *http.Request) (metrology.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return metrology.Today(), nil
	}
	parsed, err := metrology.ParseDate(raw)
	if err != nil {
		return metrology.Date{}, err
	}
	if parsed.Zero() {
		return metrology.Today(), nil
	}
	return parsed, nil
}

// clientParam reads the client being asked about. An absent client parameter
// means the whole book; an explicitly empty one is treated the same, since every
// instrument must have a client.
func clientParam(r *http.Request) (client string, all bool) {
	values := r.URL.Query()
	if !values.Has("client") || strings.TrimSpace(values.Get("client")) == "" {
		return "", true
	}
	return strings.TrimSpace(values.Get("client")), false
}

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
