package storage

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/elizelton/b2g-terminal/internal/taxonomy"
)

// RegionalKPIs resume o volume real de licitacoes em uma UF ou macrorregiao.
type RegionalKPIs struct {
	TotalEditais    uint64  `json:"total_editais,string"`
	VolumeEstimado  float64 `json:"volume_estimado"`
	VolumeHomolog   float64 `json:"volume_homologado"`
	MunicipiosAtivo uint64  `json:"municipios_ativos,string"`
	OrgaosAtivos    uint64  `json:"orgaos_ativos,string"`
}

// RegionalTenderRow representa um edital real retornado para o explorador regional.
type RegionalTenderRow struct {
	NumeroControlePNCP   string  `json:"numero_controle_pncp"`
	OrgaoCNPJ            string  `json:"orgao_cnpj"`
	OrgaoRazaoSocial     string  `json:"orgao_razao_social"`
	UF                   string  `json:"uf"`
	CodigoIBGE           string  `json:"codigo_ibge"`
	MunicipioNome        string  `json:"municipio_nome"`
	ModalidadeNome       string  `json:"modalidade_nome"`
	SituacaoNome         string  `json:"situacao_nome"`
	ObjetoCompra         string  `json:"objeto_compra"`
	Nicho                string  `json:"nicho"`
	NichoLabel           string  `json:"nicho_label"`
	ValorTotalEstimado   float64 `json:"valor_total_estimado"`
	ValorTotalHomologado float64 `json:"valor_total_homologado"`
	DataPublicacao       string  `json:"data_publicacao"`
	HasMEEPPBenefit      bool    `json:"has_me_epp_benefit"`
	MEEPPBenefitLabel    string  `json:"me_epp_benefit_label,omitempty"`
	TotalItens           int     `json:"total_itens,omitempty"`
	MEEPPExclusivoItens  int     `json:"me_epp_exclusivo_itens"`
	CotaReservadaItens   int     `json:"cota_reservada_itens"`
	HasOrcamentoSigiloso bool    `json:"has_orcamento_sigiloso"`
	MEEPPAvgItemValue    float64 `json:"me_epp_avg_item_value,omitempty"`
	PrazoEntregaDias     *int    `json:"prazo_entrega_dias,omitempty"`
	AmostraExigida       *bool   `json:"amostra_exigida,omitempty"`
	DisputaTipo          string  `json:"disputa_tipo,omitempty"`
}

// ApplyTenderBenefit aplica a regra de beneficio ME/EPP (LC 123/2006) e sigilo sobre um edital.
func ApplyTenderBenefit(row *RegionalTenderRow, sum EditalBenefitSummary) {
	if row == nil {
		return
	}
	row.TotalItens = sum.TotalItens
	row.MEEPPExclusivoItens = sum.MEEPPExclusivoItens
	row.CotaReservadaItens = sum.CotaReservadaItens
	row.HasOrcamentoSigiloso = sum.HasOrcamentoSigiloso
	row.MEEPPAvgItemValue = sum.MEEPPAvgItemValue
	switch {
	case sum.MEEPPExclusivoItens > 0:
		row.HasMEEPPBenefit = true
		row.MEEPPBenefitLabel = "Exclusivo ME/EPP"
	case sum.CotaReservadaItens > 0:
		row.HasMEEPPBenefit = true
		row.MEEPPBenefitLabel = "Cota ME/EPP"
	case row.ValorTotalEstimado > 0 && row.ValorTotalEstimado <= 80000:
		row.HasMEEPPBenefit = true
		row.MEEPPBenefitLabel = "Faixa ME/EPP (≤ R$ 80k)"
	default:
		row.HasMEEPPBenefit = false
		row.MEEPPBenefitLabel = ""
	}
}

// NicheBreakdownItem agrega contagem e volume estimado por nicho B2B na regiao filtrada.
type NicheBreakdownItem struct {
	Slug           string  `json:"slug"`
	Label          string  `json:"label"`
	Count          uint64  `json:"count"`
	VolumeEstimado float64 `json:"volume_estimado"`
}

// RegionalOverviewParams encapsula filtros de macrorregiao e taxonomia no Radar.
type RegionalOverviewParams struct {
	UF                     string
	IBGECodes              []string
	Search                 string
	Niches                 []string
	MEEPPOnly              bool
	IncludeInexigibilidade bool
	MaxValue               float64
	Limit                  int
}

// RegionalOverviewResult agrupa KPIs, editais classificados, breakdown de nichos e top concorrentes.
type RegionalOverviewResult struct {
	KPIs           RegionalKPIs
	Tenders        []RegionalTenderRow
	TopCompetitors []CompetitorSummary
	NicheBreakdown []NicheBreakdownItem
}

const maxRegionalScanRows = 5000

// QueryRegionalOverview busca KPIs, editais classificados por nicho, breakdown e top vencedores reais.
func (s *ClickHouseStore) QueryRegionalOverview(ctx context.Context, params RegionalOverviewParams) (RegionalOverviewResult, error) {
	limit := params.Limit
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	ufSafe := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(params.UF), "'", ""))
	if ufSafe == "" {
		ufSafe = "PR"
	}
	qSafe := strings.ReplaceAll(strings.TrimSpace(params.Search), "'", "")

	cleanIBGEs := sanitizeStringList(params.IBGECodes)
	nicheFilter := make(map[string]struct{}, len(params.Niches))
	for _, n := range params.Niches {
		n = strings.ToLower(strings.TrimSpace(n))
		if n != "" {
			nicheFilter[n] = struct{}{}
		}
	}

	where := fmt.Sprintf("uf = '%s'", ufSafe)
	if len(cleanIBGEs) == 1 {
		where += fmt.Sprintf(" AND codigo_ibge = '%s'", cleanIBGEs[0])
	} else if len(cleanIBGEs) > 1 {
		where += fmt.Sprintf(" AND codigo_ibge IN (%s)", quotedCSV(cleanIBGEs))
	}
	if qSafe != "" {
		where += fmt.Sprintf(" AND (positionCaseInsensitiveUTF8(objeto_compra, '%s') > 0 OR positionCaseInsensitiveUTF8(orgao_razao_social, '%s') > 0)", qSafe, qSafe)
	}
	if !params.IncludeInexigibilidade {
		where += " AND positionCaseInsensitiveUTF8(modalidade_nome, 'inexigibilidade') = 0"
	}
	if params.MaxValue > 0 {
		where += fmt.Sprintf(" AND valor_total_estimado > 0 AND valor_total_estimado <= %.2f", params.MaxValue)
	}

	// 1. Carrega editais da macrorregiao para classificacao deterministica em Go + breakdown exato
	tendersSQL := fmt.Sprintf(`
		SELECT
			numero_controle_pncp, orgao_cnpj, orgao_razao_social, uf, codigo_ibge,
			municipio_nome, modalidade_nome, situacao_nome, objeto_compra,
			valor_total_estimado, valor_total_homologado,
			toString(data_publicacao) AS data_publicacao
		FROM (
			SELECT
				numero_controle_pncp, orgao_cnpj, orgao_razao_social, uf, codigo_ibge,
				municipio_nome, modalidade_nome, situacao_nome, objeto_compra,
				valor_total_estimado, valor_total_homologado, data_publicacao
			FROM pncp_contratacoes FINAL
			WHERE %s
			ORDER BY ingested_at DESC
			LIMIT 1 BY numero_controle_pncp
		)
		ORDER BY valor_total_estimado DESC, data_publicacao DESC
		LIMIT %d
		FORMAT JSONEachRow`, where, maxRegionalScanRows)

	tendersOut, err := s.Exec(ctx, tendersSQL)
	if err != nil {
		return RegionalOverviewResult{}, err
	}

	breakdownMap := make(map[string]*NicheBreakdownItem, 8)
	eligible := make([]RegionalTenderRow, 0, limit)
	eligibleIDs := make([]string, 0, limit)
	municipiosSet := make(map[string]struct{})
	orgaosSet := make(map[string]struct{})
	seen := make(map[string]struct{})
	var kpis RegionalKPIs

	sc := bufio.NewScanner(strings.NewReader(tendersOut))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var row RegionalTenderRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return RegionalOverviewResult{}, fmt.Errorf("decode tender row: %w", err)
		}
		if nc := strings.TrimSpace(row.NumeroControlePNCP); nc != "" {
			if _, dup := seen[nc]; dup {
				continue
			}
			seen[nc] = struct{}{}
		}

		slug, label := taxonomy.ClassifyWithLabel(row.ObjetoCompra)
		row.Nicho = slug
		row.NichoLabel = label

		// Breakdown agrega toda a macrorregiao (independente do filtro de nicho ativo)
		agg, ok := breakdownMap[slug]
		if !ok {
			agg = &NicheBreakdownItem{Slug: slug, Label: label}
			breakdownMap[slug] = agg
		}
		agg.Count++
		agg.VolumeEstimado += row.ValorTotalEstimado

		// Aplica filtro de nichos selecionados nos KPIs e na tabela
		if len(nicheFilter) > 0 {
			if _, match := nicheFilter[slug]; !match {
				continue
			}
		}

		eligible = append(eligible, row)
		eligibleIDs = append(eligibleIDs, row.NumeroControlePNCP)
	}
	if err := sc.Err(); err != nil {
		return RegionalOverviewResult{}, fmt.Errorf("scan regional tenders: %w", err)
	}

	tenders := make([]RegionalTenderRow, 0, limit)
	if params.MEEPPOnly {
		summaries, err := s.QueryEditalBenefitSummaries(ctx, eligibleIDs)
		if err != nil {
			return RegionalOverviewResult{}, err
		}
		for i := range eligible {
			ApplyTenderBenefit(&eligible[i], summaries[eligible[i].NumeroControlePNCP])
			if !eligible[i].HasMEEPPBenefit {
				continue
			}
			row := eligible[i]
			kpis.TotalEditais++
			kpis.VolumeEstimado += row.ValorTotalEstimado
			kpis.VolumeHomolog += row.ValorTotalHomologado
			if row.CodigoIBGE != "" {
				municipiosSet[row.CodigoIBGE] = struct{}{}
			}
			if row.OrgaoCNPJ != "" {
				orgaosSet[row.OrgaoCNPJ] = struct{}{}
			}
			if len(tenders) < limit {
				tenders = append(tenders, row)
			}
		}
	} else {
		tenderIDs := make([]string, 0, limit)
		for _, row := range eligible {
			kpis.TotalEditais++
			kpis.VolumeEstimado += row.ValorTotalEstimado
			kpis.VolumeHomolog += row.ValorTotalHomologado
			if row.CodigoIBGE != "" {
				municipiosSet[row.CodigoIBGE] = struct{}{}
			}
			if row.OrgaoCNPJ != "" {
				orgaosSet[row.OrgaoCNPJ] = struct{}{}
			}
			if len(tenders) < limit {
				tenders = append(tenders, row)
				tenderIDs = append(tenderIDs, row.NumeroControlePNCP)
			}
		}
		summaries, err := s.QueryEditalBenefitSummaries(ctx, tenderIDs)
		if err != nil {
			return RegionalOverviewResult{}, err
		}
		for i := range tenders {
			ApplyTenderBenefit(&tenders[i], summaries[tenders[i].NumeroControlePNCP])
		}
	}

	kpis.VolumeEstimado = math.Round(kpis.VolumeEstimado*100) / 100
	kpis.VolumeHomolog = math.Round(kpis.VolumeHomolog*100) / 100
	kpis.MunicipiosAtivo = uint64(len(municipiosSet))
	kpis.OrgaosAtivos = uint64(len(orgaosSet))

	breakdown := make([]NicheBreakdownItem, 0, len(breakdownMap))
	for _, item := range breakdownMap {
		item.VolumeEstimado = math.Round(item.VolumeEstimado*100) / 100
		breakdown = append(breakdown, *item)
	}
	sort.Slice(breakdown, func(i, j int) bool {
		if breakdown[i].VolumeEstimado != breakdown[j].VolumeEstimado {
			return breakdown[i].VolumeEstimado > breakdown[j].VolumeEstimado
		}
		if breakdown[i].Count != breakdown[j].Count {
			return breakdown[i].Count > breakdown[j].Count
		}
		return breakdown[i].Slug < breakdown[j].Slug
	})

	// 2. Top vencedores reais na UF/macrorregiao
	compWhere := fmt.Sprintf("uf = '%s'", ufSafe)
	if len(cleanIBGEs) == 1 {
		compWhere += fmt.Sprintf(" AND codigo_ibge = '%s'", cleanIBGEs[0])
	} else if len(cleanIBGEs) > 1 {
		compWhere += fmt.Sprintf(" AND codigo_ibge IN (%s)", quotedCSV(cleanIBGEs))
	}
	topCompSQL := fmt.Sprintf(`
		SELECT
			cnpj_vencedor,
			anyLast(razao_social_vencedor) AS razao_social,
			max(is_me_epp) AS is_me_epp,
			toUInt64(count()) AS itens_ganhos,
			round(sum(valor_total_homologado), 2) AS valor_total,
			toUInt64(uniqExact(uf)) AS ufs_atuacao
		FROM pncp_itens_resultados FINAL
		WHERE %s
		GROUP BY cnpj_vencedor
		ORDER BY valor_total DESC
		LIMIT 8
		FORMAT JSONEachRow`, compWhere)

	topCompOut, err := s.Exec(ctx, topCompSQL)
	if err != nil {
		return RegionalOverviewResult{}, err
	}
	topComp := []CompetitorSummary{}
	sc2 := bufio.NewScanner(strings.NewReader(topCompOut))
	for sc2.Scan() {
		line := strings.TrimSpace(sc2.Text())
		if line == "" {
			continue
		}
		var c CompetitorSummary
		if err := json.Unmarshal([]byte(line), &c); err == nil {
			topComp = append(topComp, c)
		}
	}

	return RegionalOverviewResult{
		KPIs:           kpis,
		Tenders:        tenders,
		TopCompetitors: topComp,
		NicheBreakdown: breakdown,
	}, nil
}

func sanitizeStringList(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		v := strings.ReplaceAll(strings.TrimSpace(raw), "'", "")
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func quotedCSV(items []string) string {
	quoted := make([]string, len(items))
	for i, v := range items {
		quoted[i] = "'" + v + "'"
	}
	return strings.Join(quoted, ", ")
}
