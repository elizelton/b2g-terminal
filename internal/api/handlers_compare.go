package api

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/auth"
	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/fiscal"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

// CompareTendersRequest recebe de 2 a 4 editais para comparacao lado a lado.
type CompareTendersRequest struct {
	NumeroControles []string `json:"numero_controles"`
}

// ComparedTenderItem consolida evidencias reais + Indice de Aderencia (0-100) para um edital comparado.
type ComparedTenderItem struct {
	Tender           storage.RegionalTenderRow `json:"tender"`
	ItemsCount       int                       `json:"items_count"`
	CatmatItemsCount int                       `json:"catmat_items_count"`
	FiscalScore          *storage.FiscalScoreRow   `json:"fiscal_score,omitempty"`
	PaymentRatePct       *float64                  `json:"payment_rate_pct,omitempty"`
	PaymentRateLabel     string                    `json:"payment_rate_label,omitempty"`
	OrganHistory         storage.OrganHistoryStats `json:"organ_history"`
	Decision             DecisionVerdict           `json:"decision"`
	NicheMatch           bool                      `json:"niche_match"`
	RegionMatch          bool                      `json:"region_match"`
	HasMEEPPBenefit      bool                      `json:"has_me_epp_benefit"`
	MEEPPBenefitLabel    string                    `json:"me_epp_benefit_label"`
	HasOrcamentoSigiloso bool                      `json:"has_orcamento_sigiloso"`
	AdherenceScore       int                       `json:"adherence_score"`
	Highlights           []string                  `json:"highlights"`
}

// CompareHighlights identifica o numero_controle vencedor em cada criterio objetivo.
type CompareHighlights struct {
	BestOverall       string `json:"best_overall"`
	BestPayer         string `json:"best_payer"`
	BestMargin        string `json:"best_margin"`
	LowestCompetition string `json:"lowest_competition"`
}

// CompareTendersResponse retorna os editais comparados ordenados por aderencia + vencedores por criterio.
type CompareTendersResponse struct {
	Count      int                  `json:"count"`
	Items      []ComparedTenderItem `json:"items"`
	Highlights CompareHighlights    `json:"highlights"`
	QueryMS    float64              `json:"query_ms"`
}

// CompareInput agrupa os dados carregados de um edital para o motor puro de comparacao.
type CompareInput struct {
	Tender       storage.RegionalTenderRow
	Items        []storage.EditalItemRow
	FiscalScore  *storage.FiscalScoreRow
	OrganHistory storage.OrganHistoryStats
}

// BuildComparison calcula o Indice de Aderencia (0-100) e destaques objetivos entre 2 e 4 editais.
func BuildComparison(entries []CompareInput, ws storage.TenantWorkspace) CompareTendersResponse {
	nicheSet := make(map[string]struct{}, len(ws.EnabledNiches))
	for _, n := range ws.EnabledNiches {
		nicheSet[strings.ToLower(strings.TrimSpace(n))] = struct{}{}
	}
	ibgeSet := make(map[string]struct{}, len(ws.IBGECodes))
	for _, code := range ws.IBGECodes {
		if c := strings.TrimSpace(code); c != "" {
			ibgeSet[c] = struct{}{}
		}
	}

	out := make([]ComparedTenderItem, 0, len(entries))
	for _, e := range entries {
		tender := e.Tender
		if len(e.Items) > 0 || !tender.HasMEEPPBenefit {
			storage.ApplyTenderBenefit(&tender, storage.SummarizeEditalItemsBenefits(e.Items))
		}
		benefitLabel := tender.MEEPPBenefitLabel
		if !tender.HasMEEPPBenefit && strings.TrimSpace(benefitLabel) == "" {
			benefitLabel = "Ampla concorrência"
		}

		dec := ComputeExplainableVerdict(tender, e.Items, e.FiscalScore, e.OrganHistory)

		catmatCount := 0
		for _, it := range e.Items {
			if strings.TrimSpace(it.CodigoCATMAT) != "" {
				catmatCount++
			}
		}

		nicheMatch := len(nicheSet) == 0
		if !nicheMatch {
			_, nicheMatch = nicheSet[strings.ToLower(strings.TrimSpace(tender.Nicho))]
		}

		regionMatch := strings.EqualFold(strings.TrimSpace(ws.UF), strings.TrimSpace(tender.UF))
		if regionMatch && len(ibgeSet) > 0 {
			_, regionMatch = ibgeSet[strings.TrimSpace(tender.CodigoIBGE)]
		}

		adherence := dec.ScoreTotal
		if nicheMatch {
			adherence += 8
		} else {
			adherence -= 12
		}
		if regionMatch {
			adherence += 4
		}
		if tender.HasMEEPPBenefit {
			adherence += 5
		}
		if adherence < 0 {
			adherence = 0
		}
		if adherence > 100 {
			adherence = 100
		}

		out = append(out, ComparedTenderItem{
			Tender:               tender,
			ItemsCount:           len(e.Items),
			CatmatItemsCount:     catmatCount,
			FiscalScore:          e.FiscalScore,
			OrganHistory:         e.OrganHistory,
			Decision:             dec,
			NicheMatch:           nicheMatch,
			RegionMatch:          regionMatch,
			HasMEEPPBenefit:      tender.HasMEEPPBenefit,
			MEEPPBenefitLabel:    benefitLabel,
			HasOrcamentoSigiloso: tender.HasOrcamentoSigiloso,
			AdherenceScore:       adherence,
			Highlights:           []string{},
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].AdherenceScore != out[j].AdherenceScore {
			return out[i].AdherenceScore > out[j].AdherenceScore
		}
		return out[i].Tender.ValorTotalEstimado > out[j].Tender.ValorTotalEstimado
	})

	var hl CompareHighlights
	if len(out) > 0 {
		hl.BestOverall = out[0].Tender.NumeroControlePNCP
		out[0].Highlights = append(out[0].Highlights, "Maior Aderência")

		bestPayerIdx := 0
		bestMarginIdx := 0
		lowCompIdx := 0
		for i := 1; i < len(out); i++ {
			if out[i].Decision.LiquidityScore > out[bestPayerIdx].Decision.LiquidityScore {
				bestPayerIdx = i
			}
			if out[i].Decision.MarginScore > out[bestMarginIdx].Decision.MarginScore {
				bestMarginIdx = i
			}
			if out[i].Decision.CompetitionScore > out[lowCompIdx].Decision.CompetitionScore {
				lowCompIdx = i
			}
		}

		hl.BestPayer = out[bestPayerIdx].Tender.NumeroControlePNCP
		hl.BestMargin = out[bestMarginIdx].Tender.NumeroControlePNCP
		hl.LowestCompetition = out[lowCompIdx].Tender.NumeroControlePNCP

		out[bestPayerIdx].Highlights = append(out[bestPayerIdx].Highlights, "Melhor Pagador")
		out[bestMarginIdx].Highlights = append(out[bestMarginIdx].Highlights, "Melhor Margem")
		out[lowCompIdx].Highlights = append(out[lowCompIdx].Highlights, "Menor Concorrência")
	}

	return CompareTendersResponse{
		Count:      len(out),
		Items:      out,
		Highlights: hl,
	}
}

func (s *Server) handleCompareTenders(w http.ResponseWriter, r *http.Request) {
	if s.ch == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "clickhouse indisponivel"})
		return
	}

	var req CompareTendersRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "json invalido: " + err.Error()})
		return
	}

	seen := make(map[string]struct{}, len(req.NumeroControles))
	cleanIDs := make([]string, 0, len(req.NumeroControles))
	for _, raw := range req.NumeroControles {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		cleanIDs = append(cleanIDs, id)
	}

	if len(cleanIDs) < 2 || len(cleanIDs) > 4 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "informe entre 2 e 4 editais distintos para comparar",
		})
		return
	}

	start := time.Now()

	// Carrega workspace do tenant autenticado (para aderencia ao nicho e regiao)
	ws := storage.DefaultTenantWorkspace("default")
	if p, ok := auth.PrincipalFromContext(r.Context()); ok && strings.TrimSpace(p.TenantID) != "" {
		if s.pg != nil {
			if loaded, err := s.pg.GetTenantWorkspace(r.Context(), p.TenantID); err == nil {
				ws = loaded
			}
		} else {
			ws = storage.DefaultTenantWorkspace(p.TenantID)
		}
	}

	entries := make([]CompareInput, 0, len(cleanIDs))
	for _, nc := range cleanIDs {
		tender, err := s.ch.QueryTenderByNumeroControle(r.Context(), nc)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if tender == nil {
			continue
		}

		items, err := s.ch.QueryEditalItens(r.Context(), nc)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		var fiscal *storage.FiscalScoreRow
		if strings.TrimSpace(tender.CodigoIBGE) != "" {
			if f, err := s.ch.QueryFiscalScoreByIBGE(r.Context(), tender.CodigoIBGE); err == nil {
				fiscal = f
			}
		}

		hist, err := s.ch.QueryOrganHistory(r.Context(), tender.OrgaoCNPJ)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		entries = append(entries, CompareInput{
			Tender:       *tender,
			Items:        items,
			FiscalScore:  fiscal,
			OrganHistory: hist,
		})
	}

	if len(entries) < 2 {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "menos de 2 editais encontrados na base para comparacao",
		})
		return
	}

	res := BuildComparison(entries, ws)
	paymentCache := make(map[string]*fiscal.PaymentExecutionRate, len(res.Items))
	for i := range res.Items {
		rawIBGE := strings.TrimSpace(res.Items[i].Tender.CodigoIBGE)
		if rawIBGE == "" || rawIBGE == "0000000" {
			continue
		}
		key := rawIBGE
		if norm, err := contracts.NormalizeCodigoIBGE(rawIBGE); err == nil {
			key = norm
		}
		rate, ok := paymentCache[key]
		if !ok {
			rate = s.resolvePaymentRate(r.Context(), key)
			paymentCache[key] = rate
		}
		if rate != nil {
			pct := rate.PctPagoSobreLiquidado
			res.Items[i].PaymentRatePct = &pct
			res.Items[i].PaymentRateLabel = rate.StatusLabel
		}
	}
	res.QueryMS = float64(time.Since(start).Microseconds()) / 1000.0
	writeJSON(w, http.StatusOK, res)
}
