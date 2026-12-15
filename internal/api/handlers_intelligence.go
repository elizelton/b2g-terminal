package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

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
	CNPJ      string                    `json:"cnpj"`
	Historico storage.CompetitorSummary `json:"historico_pncp"`
	Perfil    storage.FornecedorProfile `json:"perfil_receita_ceis"`
	QueryMS   float64                   `json:"query_ms"`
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

type RegionalTendersResponse struct {
	UF             string                      `json:"uf"`
	CodigoIBGE     string                      `json:"codigo_ibge,omitempty"`
	Query          string                      `json:"q,omitempty"`
	KPIs           storage.RegionalKPIs        `json:"kpis"`
	Tenders        []storage.RegionalTenderRow `json:"tenders"`
	TopCompetitors []storage.CompetitorSummary `json:"top_competitors"`
	QueryMS        float64                     `json:"query_ms"`
}

func (s *Server) handleRegionalTenders(w http.ResponseWriter, r *http.Request) {
	uf := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("uf")))
	if uf == "" {
		uf = "PR"
	}
	ibge := strings.TrimSpace(r.URL.Query().Get("ibge"))
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := 25
	if rawLim := strings.TrimSpace(r.URL.Query().Get("limit")); rawLim != "" {
		if l, err := strconv.Atoi(rawLim); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}

	start := time.Now()
	kpis, tenders, topComp, err := s.ch.QueryRegionalOverview(r.Context(), uf, ibge, q, limit)
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, RegionalTendersResponse{
		UF:             uf,
		CodigoIBGE:     ibge,
		Query:          q,
		KPIs:           kpis,
		Tenders:        tenders,
		TopCompetitors: topComp,
		QueryMS:        elapsedMS,
	})
}
