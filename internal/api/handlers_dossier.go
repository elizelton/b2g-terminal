package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/enrichment"
	"github.com/elizelton/b2g-terminal/internal/fiscal"
	"github.com/elizelton/b2g-terminal/internal/pncp"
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

// EnrichedCompetitor representa um vencedor recorrente enriquecido com dados cadastrais, proximidade e QSA.
type EnrichedCompetitor struct {
	CNPJ                string   `json:"cnpj"`
	RazaoSocial         string   `json:"razao_social"`
	Vitorias            uint64   `json:"vitorias"`
	ValorTotal          float64  `json:"valor_total"`
	Porte               string   `json:"porte,omitempty"`
	Municipio           string   `json:"municipio,omitempty"`
	UF                  string   `json:"uf,omitempty"`
	ProximityLevel      string   `json:"proximity_level"`
	ProximityLabel      string   `json:"proximity_label,omitempty"`
	CapitalSocial       float64  `json:"capital_social,omitempty"`
	DataInicioAtividade string   `json:"data_inicio_atividade,omitempty"`
	CNAEPrincipal       string   `json:"cnae_principal,omitempty"`
	SituacaoCadastral   string   `json:"situacao_cadastral,omitempty"`
	SharedPartners      []string `json:"shared_partners,omitempty"`
	IsSanctionedCEIS    bool     `json:"is_sanctioned_ceis"`
	CEISSanctionSummary string   `json:"ceis_sanction_summary,omitempty"`
	Enriched            bool     `json:"enriched"`
}

// SharedPartnerAlert aponta socios em comum entre os principais concorrentes do orgao.
type SharedPartnerAlert struct {
	PartnerName string   `json:"partner_name"`
	CNPJs       []string `json:"cnpjs"`
}

// TenderDossierResponse agrega tudo que o analista precisa para decidir Go/No-Go em 1 chamada.
type TenderDossierResponse struct {
	Tender               storage.RegionalTenderRow    `json:"tender"`
	Items                []storage.EditalItemRow      `json:"items"`
	PriceReferences      []storage.ItemPriceReference `json:"price_references,omitempty"`
	FiscalScore          *storage.FiscalScoreRow      `json:"fiscal_score,omitempty"`
	PaymentExecution     *fiscal.PaymentExecutionRate `json:"payment_execution,omitempty"`
	OrganHistory         storage.OrganHistoryStats    `json:"organ_history"`
	EnrichedWinners      []EnrichedCompetitor         `json:"enriched_winners"`
	SharedPartnersAlerts []SharedPartnerAlert         `json:"shared_partners_alerts,omitempty"`
	Decision             DecisionVerdict              `json:"decision"`
	QueryMS              float64                      `json:"query_ms"`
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

	var priceRefs []storage.ItemPriceReference
	if len(items) > 0 {
		priceRefs, _ = s.ch.QueryItemPriceReferences(r.Context(), tender.UF, items)
	}

	var fiscalScore *storage.FiscalScoreRow
	if strings.TrimSpace(tender.CodigoIBGE) != "" {
		if f, err := s.ch.QueryFiscalScoreByIBGE(r.Context(), tender.CodigoIBGE); err == nil {
			fiscalScore = f
		}
	}

	winnerCriteria := storage.WinnerFilterCriteria{
		Nicho:          tender.Nicho,
		TenderObject:   tender.ObjetoCompra,
		EstimatedValue: tender.ValorTotalEstimado,
		Limit:          8,
	}
	hist, err := s.ch.QueryOrganHistoryMatched(r.Context(), tender.OrgaoCNPJ, tender.UF, winnerCriteria)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if hist.WinnersScope != "same_niche" && strings.TrimSpace(tender.OrgaoCNPJ) != "" && s.ch != nil {
		if cnt, cntErr := s.ch.CountOrganContratos(r.Context(), tender.OrgaoCNPJ); cntErr == nil && cnt == 0 {
			if inserted := s.syncOrganContratosOnDemand(r.Context(), tender.OrgaoCNPJ); inserted > 0 {
				if refreshed, qErr := s.ch.QueryOrganHistoryMatched(r.Context(), tender.OrgaoCNPJ, tender.UF, winnerCriteria); qErr == nil {
					hist = refreshed
				}
			}
		}
	}

	var paymentExec *fiscal.PaymentExecutionRate
	var paymentWG sync.WaitGroup
	paymentWG.Add(1)
	go func() {
		defer paymentWG.Done()
		paymentExec = s.resolvePaymentRate(r.Context(), tender.CodigoIBGE)
	}()

	enrichedWinners, sharedAlerts := s.enrichTopWinners(r.Context(), tender, hist.TopWinners)
	syncOrganHistoryWithEnriched(&hist, enrichedWinners)
	decision := ComputeExplainableVerdict(*tender, items, fiscalScore, hist)
	paymentWG.Wait()
	applyEnrichmentToVerdict(&decision, enrichedWinners, sharedAlerts)
	if paymentExec != nil && paymentExec.DespesasLiquidadas > 0 {
		if paymentExec.PctPagoSobreLiquidado >= 95.0 {
			decision.FatoresPositivos = append(
				decision.FatoresPositivos,
				fmt.Sprintf("Fluxo real SICONFI (%d · %dº bim): %.1f%% das despesas liquidadas foram pagas", paymentExec.Ano, paymentExec.Bimestre, paymentExec.PctPagoSobreLiquidado),
			)
		} else if paymentExec.PctPagoSobreLiquidado < 85.0 {
			decision.Riscos = append(
				decision.Riscos,
				fmt.Sprintf("Atenção no SICONFI (%d · %dº bim): apenas %.1f%% das despesas liquidadas foram pagas", paymentExec.Ano, paymentExec.Bimestre, paymentExec.PctPagoSobreLiquidado),
			)
		}
	}
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0

	writeJSON(w, http.StatusOK, TenderDossierResponse{
		Tender:               *tender,
		Items:                items,
		PriceReferences:      priceRefs,
		FiscalScore:          fiscalScore,
		PaymentExecution:     paymentExec,
		OrganHistory:         hist,
		EnrichedWinners:      enrichedWinners,
		SharedPartnersAlerts: sharedAlerts,
		Decision:             decision,
		QueryMS:              elapsedMS,
	})
}

const (
	supplierCacheTTL         = 30 * 24 * time.Hour
	dossierEnrichTimeout     = 4 * time.Second
	onDemandContratosTimeout = 8 * time.Second
	maxEnrichCandidates      = 6
	maxEnrichedTopWinners    = 3
)

func (s *Server) syncOrganContratosOnDemand(ctx context.Context, orgaoCNPJ string) int {
	if s.ch == nil || strings.TrimSpace(orgaoCNPJ) == "" {
		return 0
	}

	client := s.pncpClient
	if client == nil {
		client = pncp.NewClient()
	}

	syncCtx, cancel := context.WithTimeout(ctx, onDemandContratosTimeout)
	defer cancel()

	now := time.Now().UTC()
	dataInicial := now.AddDate(0, 0, -30).Format("20060102")
	dataFinal := now.Format("20060102")

	page, err := client.FetchContratosByOrgao(syncCtx, orgaoCNPJ, dataInicial, dataFinal, 1, 50)
	if err != nil || len(page.Data) == 0 {
		return 0
	}

	rows := make([]storage.ContratoRow, 0, len(page.Data))
	for _, raw := range page.Data {
		if row, ok := pncp.NormalizeContrato(raw, now); ok {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return 0
	}

	if err := s.ch.InsertContratosBatch(syncCtx, rows); err != nil {
		return 0
	}
	return len(rows)
}

func (s *Server) enrichTopWinners(
	ctx context.Context,
	tender *storage.RegionalTenderRow,
	winners []storage.CompetitorSummary,
) ([]EnrichedCompetitor, []SharedPartnerAlert) {
	if len(winners) == 0 {
		return []EnrichedCompetitor{}, nil
	}

	limit := min(maxEnrichCandidates, len(winners))
	results := make([]EnrichedCompetitor, limit)
	profiles := make([]enrichment.SupplierProfile, limit)
	hasProfile := make([]bool, limit)
	lookupKeys := make([]string, limit)

	var tenderMun, tenderUF, tenderObj string
	if tender != nil {
		tenderMun = tender.MunicipioNome
		tenderUF = tender.UF
		tenderObj = tender.ObjetoCompra
	}

	client := s.cnpjClient
	if client == nil {
		client = enrichment.NewCNPJClient()
	}

	enrichCtx, cancel := context.WithTimeout(ctx, dossierEnrichTimeout)
	defer cancel()

	var wg sync.WaitGroup
	for i := 0; i < limit; i++ {
		w := winners[i]
		normCNPJ, err := contracts.NormalizeCNPJ(w.CNPJVencedor)
		displayCNPJ := strings.TrimSpace(w.CNPJVencedor)
		if err == nil {
			displayCNPJ = normCNPJ
			lookupKeys[i] = normCNPJ
		}
		results[i] = EnrichedCompetitor{
			CNPJ:           displayCNPJ,
			RazaoSocial:    w.RazaoSocial,
			Vitorias:       w.ItensGanhos,
			ValorTotal:     w.ValorTotal,
			ProximityLevel: "unknown",
			Enriched:       false,
		}
		if err != nil {
			continue
		}

		wg.Add(1)
		go func(idx int, cnpj string) {
			defer wg.Done()

			prof, ok := s.loadOrFetchSupplierProfile(enrichCtx, client, cnpj)
			if !ok {
				return
			}

			profiles[idx] = prof
			hasProfile[idx] = true

			if strings.TrimSpace(results[idx].RazaoSocial) == "" && prof.RazaoSocial != "" {
				results[idx].RazaoSocial = prof.RazaoSocial
			}
			results[idx].Porte = prof.Porte
			results[idx].Municipio = prof.Municipio
			results[idx].UF = prof.UF
			results[idx].CapitalSocial = prof.CapitalSocial
			results[idx].DataInicioAtividade = prof.DataInicioAtividade
			results[idx].CNAEPrincipal = prof.CNAEPrincipal
			results[idx].SituacaoCadastral = prof.SituacaoCadastral
			results[idx].Enriched = true

			level, label := enrichment.ClassifyProximity(prof.Municipio, prof.UF, tenderMun, tenderUF)
			results[idx].ProximityLevel = level
			results[idx].ProximityLabel = label
		}(i, normCNPJ)
	}
	wg.Wait()

	type candidateEntry struct {
		comp       EnrichedCompetitor
		profile    enrichment.SupplierProfile
		hasProfile bool
		lookupKey  string
		cnaeScore  int
	}
	compatible := make([]candidateEntry, 0, limit)
	for i := 0; i < limit; i++ {
		cnaeScore, ok := enrichment.ScoreCNAECompatibility(results[i].CNAEPrincipal, tenderObj)
		if !ok {
			continue
		}
		compatible = append(compatible, candidateEntry{
			comp:       results[i],
			profile:    profiles[i],
			hasProfile: hasProfile[i],
			lookupKey:  lookupKeys[i],
			cnaeScore:  cnaeScore,
		})
	}

	sort.SliceStable(compatible, func(i, j int) bool {
		return compatible[i].cnaeScore > compatible[j].cnaeScore
	})

	if len(compatible) > maxEnrichedTopWinners {
		compatible = compatible[:maxEnrichedTopWinners]
	}

	finalLen := len(compatible)
	finalResults := make([]EnrichedCompetitor, finalLen)
	finalLookupKeys := make([]string, finalLen)
	validProfiles := make([]enrichment.SupplierProfile, 0, finalLen)
	for i, c := range compatible {
		finalResults[i] = c.comp
		finalLookupKeys[i] = c.lookupKey
		if c.hasProfile {
			validProfiles = append(validProfiles, c.profile)
		}
	}

	byCNPJ, rawAlerts := enrichment.DetectSharedPartners(validProfiles)
	for i := 0; i < finalLen; i++ {
		if finalLookupKeys[i] == "" {
			continue
		}
		if partners := byCNPJ[finalLookupKeys[i]]; len(partners) > 0 {
			finalResults[i].SharedPartners = partners
		}
	}

	var alerts []SharedPartnerAlert
	if len(rawAlerts) > 0 {
		alerts = make([]SharedPartnerAlert, 0, len(rawAlerts))
		for _, a := range rawAlerts {
			alerts = append(alerts, SharedPartnerAlert{
				PartnerName: a.PartnerName,
				CNPJs:       a.CNPJs,
			})
		}
	}

	if s.pg != nil && finalLen > 0 {
		allCNPJs := make([]string, 0, finalLen)
		for _, k := range finalLookupKeys {
			if k != "" {
				allCNPJs = append(allCNPJs, k)
			}
		}
		if len(allCNPJs) > 0 {
			if ceisByCNPJ, err := s.pg.QueryActiveCEISByCNPJs(ctx, allCNPJs); err == nil && len(ceisByCNPJ) > 0 {
				for i := 0; i < finalLen; i++ {
					if finalLookupKeys[i] == "" {
						continue
					}
					if sanctions := ceisByCNPJ[finalLookupKeys[i]]; len(sanctions) > 0 {
						finalResults[i].IsSanctionedCEIS = true
						finalResults[i].CEISSanctionSummary = formatCEISSanctionSummary(sanctions[0])
					}
				}
			}
		}
	}

	return finalResults, alerts
}

func syncOrganHistoryWithEnriched(hist *storage.OrganHistoryStats, enriched []EnrichedCompetitor) {
	if hist == nil {
		return
	}
	if len(enriched) == 0 {
		hist.TopWinners = []storage.CompetitorSummary{}
		hist.WinnersScope = "none"
		hist.WinnersScopeLabel = ""
		return
	}
	byCNPJ := make(map[string]storage.CompetitorSummary, len(hist.TopWinners))
	for _, w := range hist.TopWinners {
		if norm, err := contracts.NormalizeCNPJ(w.CNPJVencedor); err == nil {
			byCNPJ[norm] = w
		} else {
			byCNPJ[strings.TrimSpace(w.CNPJVencedor)] = w
		}
	}
	synced := make([]storage.CompetitorSummary, 0, len(enriched))
	for _, ew := range enriched {
		if orig, ok := byCNPJ[ew.CNPJ]; ok {
			if strings.TrimSpace(orig.RazaoSocial) == "" && ew.RazaoSocial != "" {
				orig.RazaoSocial = ew.RazaoSocial
			}
			synced = append(synced, orig)
		} else {
			synced = append(synced, storage.CompetitorSummary{
				CNPJVencedor: ew.CNPJ,
				RazaoSocial:  ew.RazaoSocial,
				ItensGanhos:  ew.Vitorias,
				ValorTotal:   ew.ValorTotal,
			})
		}
	}
	hist.TopWinners = synced
}

func (s *Server) loadOrFetchSupplierProfile(
	ctx context.Context,
	client *enrichment.CNPJClient,
	cnpj string,
) (enrichment.SupplierProfile, bool) {
	if s.pg != nil {
		if rec, err := s.pg.GetSupplierProfile(ctx, cnpj); err == nil && rec != nil {
			if time.Since(rec.FetchedAt) < supplierCacheTTL {
				var socios []string
				if len(rec.SociosJSON) > 0 {
					_ = json.Unmarshal(rec.SociosJSON, &socios)
				}
				return enrichment.SupplierProfile{
					CNPJ:                rec.CNPJ,
					RazaoSocial:         rec.RazaoSocial,
					Porte:               rec.Porte,
					Municipio:           rec.Municipio,
					UF:                  rec.UF,
					CapitalSocial:       rec.CapitalSocial,
					DataInicioAtividade: rec.DataInicioAtividade,
					CNAEPrincipal:       rec.CNAEPrincipal,
					SituacaoCadastral:   rec.SituacaoCadastral,
					Socios:              socios,
					Source:              rec.Source,
				}, true
			}
		}
	}

	prof, err := client.Lookup(ctx, cnpj)
	if err != nil {
		return enrichment.SupplierProfile{}, false
	}

	if s.pg != nil {
		sociosJSON, err := json.Marshal(prof.Socios)
		if err != nil || len(prof.Socios) == 0 {
			sociosJSON = []byte("[]")
		}
		_ = s.pg.UpsertSupplierProfile(ctx, storage.SupplierProfileRecord{
			CNPJ:                prof.CNPJ,
			RazaoSocial:         prof.RazaoSocial,
			Porte:               prof.Porte,
			Municipio:           prof.Municipio,
			UF:                  prof.UF,
			CapitalSocial:       prof.CapitalSocial,
			DataInicioAtividade: prof.DataInicioAtividade,
			CNAEPrincipal:       prof.CNAEPrincipal,
			SituacaoCadastral:   prof.SituacaoCadastral,
			SociosJSON:          sociosJSON,
			Source:              prof.Source,
		})
	}
	return prof, true
}

func formatCEISSanctionSummary(rec storage.CEISSanctionRecord) string {
	label := strings.TrimSpace(rec.TipoSancao)
	if label == "" {
		label = "Impedimento"
	}
	orgao := strings.TrimSpace(rec.OrgaoSancionador)
	summary := label
	if orgao != "" {
		summary = fmt.Sprintf("%s (%s)", label, orgao)
	}
	if rec.DataFim != nil {
		summary = fmt.Sprintf("%s — vigência até %s", summary, rec.DataFim.Format("02/01/2006"))
	}
	return summary
}

func applyEnrichmentToVerdict(
	decision *DecisionVerdict,
	winners []EnrichedCompetitor,
	alerts []SharedPartnerAlert,
) {
	if decision == nil {
		return
	}
	addedOtherState := false
	for _, w := range winners {
		if !addedOtherState && w.ProximityLevel == "other_state" {
			decision.FatoresPositivos = append(
				decision.FatoresPositivos,
				"Concorrente habitual vem de outro estado — potencial vantagem logística para PME local",
			)
			addedOtherState = true
		}
		if w.IsSanctionedCEIS {
			name := strings.TrimSpace(w.RazaoSocial)
			if name == "" {
				name = w.CNPJ
			}
			decision.FatoresPositivos = append(
				decision.FatoresPositivos,
				"Espaço competitivo aberto: concorrente habitual ("+name+") consta como impedido no CEIS (CGU)",
			)
		}
	}
	if len(alerts) > 0 {
		decision.Riscos = append(
			decision.Riscos,
			fmt.Sprintf("Alerta QSA: %d sócio(s) em comum detectados entre os principais vencedores deste órgão", len(alerts)),
		)
	}
}
