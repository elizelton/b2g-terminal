package api

import (
	"embed"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

//go:embed web/index.html
var webFS embed.FS

// Server expoe a API REST do Terminal B2G e a interface web embutida.
type Server struct {
	ch  *storage.ClickHouseStore
	pg  *storage.PostgresStore
	mux *http.ServeMux
}

func NewServer(ch *storage.ClickHouseStore, pg *storage.PostgresStore) *Server {
	s := &Server{
		ch:  ch,
		pg:  pg,
		mux: http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/prices/curve", s.handlePriceCurve)
	s.mux.HandleFunc("GET /api/v1/competitors/{cnpj}", s.handleCompetitor)
	s.mux.HandleFunc("GET /api/v1/organs/{codigo_ibge}/fiscal", s.handleOrganFiscal)
	s.mux.HandleFunc("GET /", s.handleIndex)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	data, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "ui not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

type PriceCurveResponse struct {
	Curve   storage.PriceCurveStats `json:"curve"`
	UF      string                  `json:"uf,omitempty"`
	QueryMS float64                 `json:"query_ms"`
}

func (s *Server) handlePriceCurve(w http.ResponseWriter, r *http.Request) {
	catmat := strings.TrimSpace(r.URL.Query().Get("catmat"))
	if catmat == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "parametro catmat obrigatorio"})
		return
	}
	uf := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("uf")))

	start := time.Now()
	curve, err := s.ch.QueryPriceCurveByCATMAT(r.Context(), catmat, uf)
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, PriceCurveResponse{
		Curve:   curve,
		UF:      uf,
		QueryMS: elapsedMS,
	})
}

type CompetitorResponse struct {
	CNPJ       string                     `json:"cnpj"`
	Historico  storage.CompetitorSummary  `json:"historico_pncp"`
	Perfil     storage.FornecedorProfile  `json:"perfil_receita_ceis"`
	QueryMS    float64                    `json:"query_ms"`
}

func (s *Server) handleCompetitor(w http.ResponseWriter, r *http.Request) {
	rawCNPJ := r.PathValue("cnpj")
	cnpj, err := contracts.NormalizeCNPJ(rawCNPJ)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	start := time.Now()
	hist, err := s.ch.QueryCompetitorByCNPJ(r.Context(), cnpj)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	perfil, err := s.pg.GetFornecedorProfile(r.Context(), cnpj)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0

	writeJSON(w, http.StatusOK, CompetitorResponse{
		CNPJ:      cnpj,
		Historico: hist,
		Perfil:    perfil,
		QueryMS:   elapsedMS,
	})
}

type OrganFiscalResponse struct {
	Found   bool                    `json:"found"`
	Score   *storage.FiscalScoreRow `json:"score,omitempty"`
	Fatores json.RawMessage         `json:"fatores,omitempty"`
	QueryMS float64                 `json:"query_ms"`
}

func (s *Server) handleOrganFiscal(w http.ResponseWriter, r *http.Request) {
	ibge, err := contracts.NormalizeCodigoIBGE(r.PathValue("codigo_ibge"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	start := time.Now()
	row, err := s.ch.QueryFiscalScoreByIBGE(r.Context(), ibge)
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if row == nil {
		writeJSON(w, http.StatusNotFound, OrganFiscalResponse{Found: false, QueryMS: elapsedMS})
		return
	}

	var fatores json.RawMessage
	if json.Valid([]byte(row.FatoresJSON)) {
		fatores = json.RawMessage(row.FatoresJSON)
	}
	writeJSON(w, http.StatusOK, OrganFiscalResponse{
		Found:   true,
		Score:   row,
		Fatores: fatores,
		QueryMS: elapsedMS,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
