package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"github.com/elizelton/b2g-terminal/internal/taxonomy"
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
	UF             string                       `json:"uf"`
	CodigoIBGE     string                       `json:"codigo_ibge,omitempty"`
	IBGECodes      []string                     `json:"ibges,omitempty"`
	Niches         []string                     `json:"niches,omitempty"`
	Query          string                       `json:"q,omitempty"`
	KPIs           storage.RegionalKPIs         `json:"kpis"`
	NicheBreakdown []storage.NicheBreakdownItem `json:"niche_breakdown"`
	Tenders        []storage.RegionalTenderRow  `json:"tenders"`
	TopCompetitors []storage.CompetitorSummary  `json:"top_competitors"`
	QueryMS        float64                      `json:"query_ms"`
}

func (s *Server) handleRegionalTenders(w http.ResponseWriter, r *http.Request) {
	uf := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("uf")))
	if uf == "" {
		uf = "PR"
	}

	rawIBGE := strings.TrimSpace(r.URL.Query().Get("ibge"))
	rawIBGEs := strings.TrimSpace(r.URL.Query().Get("ibges"))
	ibgeList := make([]string, 0)
	if rawIBGE != "" {
		ibgeList = append(ibgeList, rawIBGE)
	}
	if rawIBGEs != "" {
		for _, part := range strings.Split(rawIBGEs, ",") {
			if p := strings.TrimSpace(part); p != "" {
				ibgeList = append(ibgeList, p)
			}
		}
	}

	rawNiche := strings.TrimSpace(r.URL.Query().Get("niche"))
	rawNiches := strings.TrimSpace(r.URL.Query().Get("niches"))
	nicheInput := make([]string, 0)
	if rawNiche != "" {
		nicheInput = append(nicheInput, rawNiche)
	}
	if rawNiches != "" {
		for _, part := range strings.Split(rawNiches, ",") {
			if p := strings.TrimSpace(part); p != "" {
				nicheInput = append(nicheInput, p)
			}
		}
	}
	niches, err := taxonomy.NormalizeSlugs(nicheInput)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := 25
	if rawLim := strings.TrimSpace(r.URL.Query().Get("limit")); rawLim != "" {
		if l, err := strconv.Atoi(rawLim); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}

	start := time.Now()
	res, err := s.ch.QueryRegionalOverview(r.Context(), storage.RegionalOverviewParams{
		UF:        uf,
		IBGECodes: ibgeList,
		Search:    q,
		Niches:    niches,
		Limit:     limit,
	})
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, RegionalTendersResponse{
		UF:             uf,
		CodigoIBGE:     rawIBGE,
		IBGECodes:      ibgeList,
		Niches:         niches,
		Query:          q,
		KPIs:           res.KPIs,
		NicheBreakdown: res.NicheBreakdown,
		Tenders:        res.Tenders,
		TopCompetitors: res.TopCompetitors,
		QueryMS:        elapsedMS,
	})
}
