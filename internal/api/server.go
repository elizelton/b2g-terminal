package api

import (
	"embed"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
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
	instrumentHTTP(s.mux).ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.Handle("GET /metrics", metricsHandler())
	s.mux.HandleFunc("GET /api/v1/region/tenders", s.handleRegionalTenders)
	s.mux.HandleFunc("GET /api/v1/prices/curve", s.handlePriceCurve)
	s.mux.HandleFunc("GET /api/v1/competitors/{cnpj}", s.handleCompetitor)
	s.mux.HandleFunc("GET /api/v1/organs/{codigo_ibge}/fiscal", s.handleOrganFiscal)
	s.mux.HandleFunc("POST /api/v1/tenants/{tenant_id}/catalog", s.handleUpsertCatalog)
	s.mux.HandleFunc("GET /api/v1/tenants/{tenant_id}/alerts", s.handleListAlerts)
	s.mux.HandleFunc("GET /api/v1/pre-edital/expiring", s.handleExpiringContracts)
	s.mux.HandleFunc("GET /api/v1/saude/intelligence", s.handleSaudeIntelligence)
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

func (s *Server) handleUpsertCatalog(w http.ResponseWriter, r *http.Request) {
	tenantID := strings.TrimSpace(r.PathValue("tenant_id"))
	if tenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id obrigatorio"})
		return
	}
	var skus []storage.CatalogSKU
	if err := json.NewDecoder(r.Body).Decode(&skus); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "json invalido: " + err.Error()})
		return
	}
	for i := range skus {
		skus[i].TenantID = tenantID
		if skus[i].MargemMinimaPct <= 0 {
			skus[i].MargemMinimaPct = 15.0
		}
		if skus[i].MinScoreFiscal <= 0 {
			skus[i].MinScoreFiscal = 50.0
		}
	}
	if err := s.pg.UpsertCatalogSKUsBatch(r.Context(), skus); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenantID, "upserted": len(skus)})
}

type AlertsResponse struct {
	TenantID string                     `json:"tenant_id"`
	Count    int                        `json:"count"`
	Alerts   []storage.OpportunityAlert `json:"alerts"`
	QueryMS  float64                    `json:"query_ms"`
}

func (s *Server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
	tenantID := strings.TrimSpace(r.PathValue("tenant_id"))
	if tenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id obrigatorio"})
		return
	}
	start := time.Now()
	alerts, err := s.pg.ListOpportunityAlerts(r.Context(), tenantID, 50)
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, AlertsResponse{
		TenantID: tenantID,
		Count:    len(alerts),
		Alerts:   alerts,
		QueryMS:  elapsedMS,
	})
}

type EnrichedExpiringContract struct {
	storage.ContratoRow
	ContratoOrfaoCEIS bool    `json:"contrato_orfao_ceis"`
	ScoreFiscal       float64 `json:"score_fiscal"`
	FaixaRisco        string  `json:"faixa_risco"`
}

type ExpiringContractsResponse struct {
	UF        string                     `json:"uf,omitempty"`
	Days      int                        `json:"days"`
	Count     int                        `json:"count"`
	Contracts []EnrichedExpiringContract `json:"contracts"`
	QueryMS   float64                    `json:"query_ms"`
}

func (s *Server) handleExpiringContracts(w http.ResponseWriter, r *http.Request) {
	uf := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("uf")))
	days := 120
	if rawDays := strings.TrimSpace(r.URL.Query().Get("days")); rawDays != "" {
		if d, err := strconv.Atoi(rawDays); err == nil && d > 0 && d <= 365 {
			days = d
		}
	}

	start := time.Now()
	rows, err := s.ch.QueryExpiringContracts(r.Context(), uf, days)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	enriched := make([]EnrichedExpiringContract, 0, len(rows))
	for _, row := range rows {
		item := EnrichedExpiringContract{ContratoRow: row}
		if s.pg != nil {
			if prof, err := s.pg.GetFornecedorProfile(r.Context(), row.CNPJFornecedor); err == nil {
				item.ContratoOrfaoCEIS = prof.TemSancao
			}
		}
		if fsc, err := s.ch.QueryFiscalScoreByIBGE(r.Context(), row.CodigoIBGE); err == nil && fsc != nil {
			item.ScoreFiscal = fsc.Score
			item.FaixaRisco = fsc.FaixaRisco
		}
		enriched = append(enriched, item)
	}
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0

	writeJSON(w, http.StatusOK, ExpiringContractsResponse{
		UF:        uf,
		Days:      days,
		Count:     len(enriched),
		Contracts: enriched,
		QueryMS:   elapsedMS,
	})
}

type SaudeIntelligenceResponse struct {
	CodigoCATMAT  string                   `json:"codigo_catmat"`
	CodigoIBGE    string                   `json:"codigo_ibge"`
	PriceCurve    *storage.PriceCurveStats `json:"price_curve,omitempty"`
	CMED          *storage.CMEDRow         `json:"cmed_teto_anvisa,omitempty"`
	FolgaPMVGPct  *float64                 `json:"folga_pmvg_pct,omitempty"`
	DentroDoTeto  *bool                    `json:"dentro_do_teto,omitempty"`
	CNES          *storage.CNESRow         `json:"cnes_infraestrutura,omitempty"`
	QueryMS       float64                  `json:"query_ms"`
}

func (s *Server) handleSaudeIntelligence(w http.ResponseWriter, r *http.Request) {
	catmat := strings.TrimSpace(r.URL.Query().Get("catmat"))
	rawIBGE := strings.TrimSpace(r.URL.Query().Get("codigo_ibge"))
	if catmat == "" || rawIBGE == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "parametros catmat e codigo_ibge sao obrigatorios"})
		return
	}
	ibge, err := contracts.NormalizeCodigoIBGE(rawIBGE)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	start := time.Now()
	cmed, err := s.ch.QueryCMEDByCATMAT(r.Context(), catmat)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	cnes, err := s.ch.QueryCNESByIBGE(r.Context(), ibge)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	uf := ""
	if cnes != nil {
		uf = cnes.UF
	}
	curve, err := s.ch.QueryPriceCurveByCATMAT(r.Context(), catmat, uf)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0

	resp := SaudeIntelligenceResponse{
		CodigoCATMAT: catmat,
		CodigoIBGE:   ibge,
		CMED:         cmed,
		CNES:         cnes,
		QueryMS:      elapsedMS,
	}
	if curve.Amostras > 0 {
		resp.PriceCurve = &curve
		if cmed != nil && cmed.PMVGTeto > 0 {
			folga := math.Round(((cmed.PMVGTeto-curve.Median)/cmed.PMVGTeto)*10000) / 100
			ok := curve.Median <= cmed.PMVGTeto
			resp.FolgaPMVGPct = &folga
			resp.DentroDoTeto = &ok
		}
	}

	writeJSON(w, http.StatusOK, resp)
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
