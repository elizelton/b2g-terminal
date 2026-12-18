package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/pncp"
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

type PriceSearchResponse struct {
	Query     string                      `json:"query"`
	UF        string                      `json:"uf"`
	Found     bool                        `json:"found"`
	Reference *storage.ItemPriceReference `json:"reference"`
	QueryMS   float64                     `json:"query_ms"`
}

func (s *Server) handlePriceSearchByText(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) < 3 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "parametro q obrigatorio (minimo 3 caracteres)"})
		return
	}
	if s.ch == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "clickhouse indisponivel"})
		return
	}
	uf := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("uf")))

	start := time.Now()
	ref, err := s.ch.SearchPriceByText(r.Context(), q, uf)
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, PriceSearchResponse{
		Query:     q,
		UF:        uf,
		Found:     ref != nil,
		Reference: ref,
		QueryMS:   elapsedMS,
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
	UF                     string                       `json:"uf"`
	CodigoIBGE             string                       `json:"codigo_ibge,omitempty"`
	IBGECodes              []string                     `json:"ibges,omitempty"`
	Niches                 []string                     `json:"niches,omitempty"`
	MEEPPOnly              bool                         `json:"me_epp_only,omitempty"`
	IncludeInexigibilidade bool                         `json:"include_inexigibilidade"`
	Query                  string                       `json:"q,omitempty"`
	KPIs                   storage.RegionalKPIs         `json:"kpis"`
	NicheBreakdown         []storage.NicheBreakdownItem `json:"niche_breakdown"`
	Tenders                []storage.RegionalTenderRow  `json:"tenders"`
	TopCompetitors         []storage.CompetitorSummary  `json:"top_competitors"`
	QueryMS                float64                      `json:"query_ms"`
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
	meEPPParam := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("me_epp_only")))
	meEPPOnly := meEPPParam == "true" || meEPPParam == "1"
	rawInex := strings.TrimSpace(r.URL.Query().Get("include_inexigibilidade"))
	includeInexigibilidade := strings.EqualFold(rawInex, "true") || rawInex == "1"
	limit := 25
	if rawLim := strings.TrimSpace(r.URL.Query().Get("limit")); rawLim != "" {
		if l, err := strconv.Atoi(rawLim); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}

	start := time.Now()
	res, err := s.ch.QueryRegionalOverview(r.Context(), storage.RegionalOverviewParams{
		UF:                     uf,
		IBGECodes:              ibgeList,
		Search:                 q,
		Niches:                 niches,
		MEEPPOnly:              meEPPOnly,
		IncludeInexigibilidade: includeInexigibilidade,
		Limit:                  limit,
	})
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if s.pg != nil && len(res.Tenders) > 0 {
		ids := make([]string, 0, len(res.Tenders))
		for _, t := range res.Tenders {
			if nc := strings.TrimSpace(t.NumeroControlePNCP); nc != "" {
				ids = append(ids, nc)
			}
		}
		if briefs, err := s.pg.GetEditalAuditBriefs(r.Context(), ids); err == nil && len(briefs) > 0 {
			for i := range res.Tenders {
				if brief, ok := briefs[res.Tenders[i].NumeroControlePNCP]; ok {
					res.Tenders[i].PrazoEntregaDias = brief.PrazoEntregaDias
					res.Tenders[i].AmostraExigida = brief.AmostraExigida
					res.Tenders[i].DisputaTipo = brief.DisputaTipo
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, RegionalTendersResponse{
		UF:                     uf,
		CodigoIBGE:             rawIBGE,
		IBGECodes:              ibgeList,
		Niches:                 niches,
		MEEPPOnly:              meEPPOnly,
		IncludeInexigibilidade: includeInexigibilidade,
		Query:                  q,
		KPIs:                   res.KPIs,
		NicheBreakdown:         res.NicheBreakdown,
		Tenders:                res.Tenders,
		TopCompetitors:         res.TopCompetitors,
		QueryMS:                elapsedMS,
	})
}

type TenderItemsResponse struct {
	NumeroControlePNCP string                  `json:"numero_controle_pncp"`
	Count              int                     `json:"count"`
	Items              []storage.EditalItemRow `json:"items"`
	QueryMS            float64                 `json:"query_ms"`
}

func (s *Server) handleTenderItems(w http.ResponseWriter, r *http.Request) {
	rawNC := strings.TrimSpace(r.PathValue("numero_controle"))
	if rawNC == "" {
		rawNC = strings.TrimSpace(r.URL.Query().Get("numero_controle"))
	} else if unescaped, err := url.PathUnescape(rawNC); err == nil {
		rawNC = strings.TrimSpace(unescaped)
	}
	if rawNC == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "numero_controle obrigatorio"})
		return
	}

	start := time.Now()
	items, err := s.ch.QueryEditalItens(r.Context(), rawNC)
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, TenderItemsResponse{
		NumeroControlePNCP: rawNC,
		Count:              len(items),
		Items:              items,
		QueryMS:            elapsedMS,
	})
}

type RegionalRankingsResponse struct {
	UF             string                      `json:"uf"`
	IBGECodes      []string                    `json:"ibges,omitempty"`
	Niches         []string                    `json:"niches,omitempty"`
	TopItems       []storage.TopItemRankingRow `json:"top_items"`
	TopCompetitors []storage.CompetitorSummary `json:"top_competitors"`
	QueryMS        float64                     `json:"query_ms"`
}

func (s *Server) handleRegionalRankings(w http.ResponseWriter, r *http.Request) {
	uf := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("uf")))
	if uf == "" {
		uf = "PR"
	}

	ibgeList := make([]string, 0)
	if rawIBGE := strings.TrimSpace(r.URL.Query().Get("ibge")); rawIBGE != "" {
		ibgeList = append(ibgeList, rawIBGE)
	}
	if rawIBGEs := strings.TrimSpace(r.URL.Query().Get("ibges")); rawIBGEs != "" {
		for _, part := range strings.Split(rawIBGEs, ",") {
			if p := strings.TrimSpace(part); p != "" {
				ibgeList = append(ibgeList, p)
			}
		}
	}

	nicheInput := make([]string, 0)
	if rawNiche := strings.TrimSpace(r.URL.Query().Get("niche")); rawNiche != "" {
		nicheInput = append(nicheInput, rawNiche)
	}
	if rawNiches := strings.TrimSpace(r.URL.Query().Get("niches")); rawNiches != "" {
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

	limit := 15
	if rawLim := strings.TrimSpace(r.URL.Query().Get("limit")); rawLim != "" {
		if l, err := strconv.Atoi(rawLim); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}

	start := time.Now()
	res, err := s.ch.QueryRegionalRankings(r.Context(), storage.RegionalRankingsParams{
		UF:        uf,
		IBGECodes: ibgeList,
		Niches:    niches,
		Limit:     limit,
	})
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, RegionalRankingsResponse{
		UF:             uf,
		IBGECodes:      ibgeList,
		Niches:         niches,
		TopItems:       res.TopItems,
		TopCompetitors: res.TopCompetitors,
		QueryMS:        elapsedMS,
	})
}

func (s *Server) handleAdminDeepSync(w http.ResponseWriter, r *http.Request) {
	if s.ch == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "clickhouse indisponivel"})
		return
	}
	var cfg pncp.DeepSyncConfig
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&cfg)
	}
	summary, err := pncp.SyncRegionDeepData(r.Context(), pncp.NewClient(), s.ch, cfg)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, summary)
}
