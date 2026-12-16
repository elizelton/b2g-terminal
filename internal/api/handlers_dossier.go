package api

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/storage"
)

// DecisionVerdict representa o veredito Go/No-Go explicavel calculado sobre evidencias reais.
type DecisionVerdict struct {
	Verdict          string   `json:"verdict"`
	ScoreTotal       int      `json:"score_total"`
	LiquidityScore   int      `json:"liquidity_score"`
	MarginScore      int      `json:"margin_score"`
	CompetitionScore int      `json:"competition_score"`
	Resumo           string   `json:"resumo"`
	FatoresPositivos []string `json:"fatores_positivos"`
	Riscos           []string `json:"riscos"`
}

// TenderDossierResponse agrega tudo que o analista precisa para decidir Go/No-Go em 1 chamada.
type TenderDossierResponse struct {
	Tender       storage.RegionalTenderRow `json:"tender"`
	Items        []storage.EditalItemRow   `json:"items"`
	FiscalScore  *storage.FiscalScoreRow   `json:"fiscal_score,omitempty"`
	OrganHistory storage.OrganHistoryStats `json:"organ_history"`
	Decision     DecisionVerdict           `json:"decision"`
	QueryMS      float64                   `json:"query_ms"`
}

// ComputeExplainableVerdict calcula o score Go/No-Go e os motivos objetivos sem heuristicas opacas.
func ComputeExplainableVerdict(
	tender storage.RegionalTenderRow,
	items []storage.EditalItemRow,
	fiscal *storage.FiscalScoreRow,
	hist storage.OrganHistoryStats,
) DecisionVerdict {
	positivos := make([]string, 0, 5)
	riscos := make([]string, 0, 5)
	resumoParts := make([]string, 0, 3)

	// 1. Liquidez Fiscal (peso 45%)
	liquidityScore := 50
	if fiscal != nil {
		liquidityScore = int(math.Round(fiscal.Score))
		if liquidityScore < 0 {
			liquidityScore = 0
		}
		if liquidityScore > 100 {
			liquidityScore = 100
		}
		capag := fiscal.CAPAGNota
		if capag == "" {
			capag = "N/D"
		}
		resumoParts = append(resumoParts, fmt.Sprintf("CAPAG %s (Liquidez %d)", capag, liquidityScore))
		if liquidityScore >= 70 {
			positivos = append(positivos, fmt.Sprintf("Órgão com boa saúde fiscal (Score %d/100 · CAPAG %s)", liquidityScore, capag))
		} else if liquidityScore >= 50 {
			riscos = append(riscos, fmt.Sprintf("Liquidez fiscal moderada (Score %d/100 · CAPAG %s) — monitorar prazo de pagamento", liquidityScore, capag))
		} else {
			riscos = append(riscos, fmt.Sprintf("Alto risco de atraso fiscal (Score %d/100 · CAPAG %s)", liquidityScore, capag))
		}
	} else {
		resumoParts = append(resumoParts, "Liquidez N/D")
		riscos = append(riscos, fmt.Sprintf("Score fiscal SICONFI ainda não calculado para IBGE %s", tender.CodigoIBGE))
	}

	// 2. Margem & Desconto Real do Orgao (peso 30%)
	marginScore := 60
	if hist.AmostrasDesconto > 0 {
		resumoParts = append(resumoParts, fmt.Sprintf("Desconto médio %.1f%%", hist.DescontoMedioPct))
		switch {
		case hist.DescontoMedioPct <= 12.0:
			marginScore = 84
			positivos = append(positivos, fmt.Sprintf("Histórico de margem preservada no órgão (desconto médio de %.1f%% em %d itens)", hist.DescontoMedioPct, hist.AmostrasDesconto))
		case hist.DescontoMedioPct <= 25.0:
			marginScore = 66
			positivos = append(positivos, fmt.Sprintf("Desconto histórico competitivo no órgão (%.1f%% em %d itens)", hist.DescontoMedioPct, hist.AmostrasDesconto))
		default:
			marginScore = 40
			riscos = append(riscos, fmt.Sprintf("Órgão com forte compressão de preço (desconto médio de %.1f%% em %d itens)", hist.DescontoMedioPct, hist.AmostrasDesconto))
		}
	} else if tender.ValorTotalHomologado > 0 && tender.ValorTotalEstimado > 0 {
		disc := ((tender.ValorTotalEstimado - tender.ValorTotalHomologado) / tender.ValorTotalEstimado) * 100
		if disc >= 0 && disc <= 15 {
			marginScore = 76
			positivos = append(positivos, fmt.Sprintf("Referência homologada com %.1f%% de deságio", disc))
		} else if disc > 25 {
			marginScore = 45
			riscos = append(riscos, fmt.Sprintf("Edital com deságio elevado (%.1f%%)", disc))
		}
	} else {
		riscos = append(riscos, "Sem histórico de desconto homologado do órgão — validar preço via Curva CATMAT")
	}

	// 3. Competitividade & Transparencia de Itens (peso 25%)
	competitionScore := 65
	winnersCount := len(hist.TopWinners)
	if winnersCount > 0 {
		resumoParts = append(resumoParts, fmt.Sprintf("%d vencedores habituais", winnersCount))
		if winnersCount <= 2 {
			competitionScore = 72
			positivos = append(positivos, fmt.Sprintf("Baixa dispersão no órgão (%d vencedores recorrentes mapeados)", winnersCount))
		} else {
			competitionScore = 60
			riscos = append(riscos, fmt.Sprintf("Concorrência consolidada (%d vencedores habituais recorrentes no órgão)", winnersCount))
		}
	} else {
		resumoParts = append(resumoParts, "Sem vencedores mapeados")
	}

	catmatItems := 0
	exclusivoCount := 0
	cotaCount := 0
	sigilosoCount := 0
	for _, it := range items {
		if strings.TrimSpace(it.CodigoCATMAT) != "" {
			catmatItems++
		}
		if it.IsMEEPPExclusivo > 0 {
			exclusivoCount++
		}
		if it.IsCotaReservada > 0 {
			cotaCount++
		}
		if it.OrcamentoSigiloso > 0 {
			sigilosoCount++
		}
	}
	if len(items) > 0 {
		competitionScore = min(100, competitionScore+8)
		positivos = append(positivos, fmt.Sprintf("%d itens detalhados coletados (%d com código CATMAT para simulação)", len(items), catmatItems))
	} else {
		riscos = append(riscos, "Itens detalhados do edital ainda não coletados — rode a sincronização profunda PNCP")
	}

	if exclusivoCount > 0 || cotaCount > 0 {
		competitionScore = min(100, competitionScore+6)
		positivos = append(positivos, fmt.Sprintf("Vantagem legal ME/EPP (LC 123/2006): %d itens exclusivos e %d em cota reservada", exclusivoCount, cotaCount))
	} else if tender.ValorTotalEstimado > 0 && tender.ValorTotalEstimado <= 80000 {
		competitionScore = min(100, competitionScore+4)
		positivos = append(positivos, "Valor estimado até R$ 80 mil — faixa elegível a exclusividade ME/EPP (LC 123/2006)")
	}
	if sigilosoCount > 0 {
		riscos = append(riscos, fmt.Sprintf("Orçamento sigiloso em %d itens — exige cotação própria antes do lance", sigilosoCount))
	}

	scoreTotal := int(math.Round(float64(liquidityScore)*0.45 + float64(marginScore)*0.30 + float64(competitionScore)*0.25))
	verdict := "NO-GO"
	if scoreTotal >= 70 && liquidityScore >= 55 {
		verdict = "GO"
	} else if scoreTotal >= 52 {
		verdict = "AVALIAR"
	}

	return DecisionVerdict{
		Verdict:          verdict,
		ScoreTotal:       scoreTotal,
		LiquidityScore:   liquidityScore,
		MarginScore:      marginScore,
		CompetitionScore: competitionScore,
		Resumo:           strings.Join(resumoParts, " · "),
		FatoresPositivos: positivos,
		Riscos:           riscos,
	}
}

func (s *Server) handleTenderDossier(w http.ResponseWriter, r *http.Request) {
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
	tender, err := s.ch.QueryTenderByNumeroControle(r.Context(), rawNC)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if tender == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "edital nao encontrado"})
		return
	}

	items, err := s.ch.QueryEditalItens(r.Context(), rawNC)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	storage.ApplyTenderBenefit(tender, storage.SummarizeEditalItemsBenefits(items))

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

	decision := ComputeExplainableVerdict(*tender, items, fiscal, hist)
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0

	writeJSON(w, http.StatusOK, TenderDossierResponse{
		Tender:       *tender,
		Items:        items,
		FiscalScore:  fiscal,
		OrganHistory: hist,
		Decision:     decision,
		QueryMS:      elapsedMS,
	})
}
