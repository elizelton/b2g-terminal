package api

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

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
	CodigoCATMAT string                   `json:"codigo_catmat"`
	CodigoIBGE   string                   `json:"codigo_ibge"`
	PriceCurve   *storage.PriceCurveStats `json:"price_curve,omitempty"`
	CMED         *storage.CMEDRow         `json:"cmed_teto_anvisa,omitempty"`
	FolgaPMVGPct *float64                 `json:"folga_pmvg_pct,omitempty"`
	DentroDoTeto *bool                    `json:"dentro_do_teto,omitempty"`
	CNES         *storage.CNESRow         `json:"cnes_infraestrutura,omitempty"`
	QueryMS      float64                  `json:"query_ms"`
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
