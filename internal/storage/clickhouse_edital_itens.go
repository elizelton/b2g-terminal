package storage

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/elizelton/b2g-terminal/internal/taxonomy"
)

// EditalItemRow representa um item oficial de edital PNCP (pncp_edital_itens).
type EditalItemRow struct {
	ItemKey               string  `json:"item_key"`
	NumeroControlePNCP    string  `json:"numero_controle_pncp"`
	NumeroItem            uint32  `json:"numero_item"`
	Descricao             string  `json:"descricao"`
	MaterialOuServico     string  `json:"material_ou_servico"`
	CodigoCATMAT          string  `json:"codigo_catmat"`
	UnidadeMedida         string  `json:"unidade_medida"`
	Quantidade            float64 `json:"quantidade"`
	ValorUnitarioEstimado float64 `json:"valor_unitario_estimado"`
	ValorTotalEstimado    float64 `json:"valor_total_estimado"`
	CriterioJulgamento    string  `json:"criterio_julgamento"`
	TipoBeneficioNome     string  `json:"tipo_beneficio_nome"`
	IsMEEPPExclusivo      uint8   `json:"is_me_epp_exclusivo"`
	IsCotaReservada       uint8   `json:"is_cota_reservada"`
	OrcamentoSigiloso     uint8   `json:"orcamento_sigiloso"`
	UF                    string  `json:"uf"`
	CodigoIBGE            string  `json:"codigo_ibge"`
	IngestedAt            string  `json:"ingested_at"`
}

// EditalBenefitSummary resume os beneficios ME/EPP e orcamento sigiloso dos itens de um edital.
type EditalBenefitSummary struct {
	TotalItens           int     `json:"total_itens"`
	MEEPPExclusivoItens  int     `json:"me_epp_exclusivo_itens"`
	CotaReservadaItens   int     `json:"cota_reservada_itens"`
	HasOrcamentoSigiloso bool    `json:"has_orcamento_sigiloso"`
	MEEPPAvgItemValue    float64 `json:"me_epp_avg_item_value"`
}

// SummarizeEditalItemsBenefits agrega contagens de beneficios ME/EPP e sigilo a partir de itens ja carregados.
func SummarizeEditalItemsBenefits(items []EditalItemRow) EditalBenefitSummary {
	sum := EditalBenefitSummary{TotalItens: len(items)}
	var meeppTotal float64
	for _, it := range items {
		if it.IsMEEPPExclusivo > 0 {
			sum.MEEPPExclusivoItens++
			meeppTotal += it.ValorTotalEstimado
		}
		if it.IsCotaReservada > 0 {
			sum.CotaReservadaItens++
		}
		if it.OrcamentoSigiloso > 0 {
			sum.HasOrcamentoSigiloso = true
		}
	}
	if sum.MEEPPExclusivoItens > 0 {
		sum.MEEPPAvgItemValue = meeppTotal / float64(sum.MEEPPExclusivoItens)
	}
	return sum
}

// TopItemRankingRow resume um item/CATMAT recorrente na macrorregiao para descoberta guiada.
type TopItemRankingRow struct {
	CodigoCATMAT string  `json:"codigo_catmat"`
	Descricao    string  `json:"descricao"`
	Nicho        string  `json:"nicho"`
	NichoLabel   string  `json:"nicho_label"`
	Amostras     uint64  `json:"amostras,string"`
	P25          float64 `json:"p25"`
	Mediana      float64 `json:"mediana"`
	P75          float64 `json:"p75"`
	VolumeTotal  float64 `json:"volume_total"`
	Fonte        string  `json:"fonte"`
}

// RegionalRankingsParams define filtros de macrorregiao e nicho para rankings de descoberta.
type RegionalRankingsParams struct {
	UF        string
	IBGECodes []string
	Niches    []string
	Limit     int
}

// RegionalRankingsResult agrupa os rankings de itens/CATMATs e concorrentes da macrorregiao.
type RegionalRankingsResult struct {
	TopItems       []TopItemRankingRow `json:"top_items"`
	TopCompetitors []CompetitorSummary `json:"top_competitors"`
}

// InsertEditalItensBatch grava itens de editais no ClickHouse de forma idempotente (ReplacingMergeTree).
func (s *ClickHouseStore) InsertEditalItensBatch(ctx context.Context, rows []EditalItemRow) error {
	return s.insertRowsGeneric(ctx, "pncp_edital_itens", func(enc *json.Encoder) error {
		for _, r := range rows {
			if err := enc.Encode(r); err != nil {
				return err
			}
		}
		return nil
	})
}

// QueryEditalItens retorna todos os itens de um edital especifico ordenados por numero_item.
func (s *ClickHouseStore) QueryEditalItens(ctx context.Context, numeroControle string) ([]EditalItemRow, error) {
	ncSafe := strings.ReplaceAll(strings.TrimSpace(numeroControle), "'", "")
	if ncSafe == "" {
		return []EditalItemRow{}, nil
	}

	sql := fmt.Sprintf(`
		SELECT
			item_key, numero_controle_pncp, numero_item, descricao,
			material_ou_servico, codigo_catmat, unidade_medida,
			quantidade, valor_unitario_estimado, valor_total_estimado,
			criterio_julgamento, tipo_beneficio_nome, is_me_epp_exclusivo,
			is_cota_reservada, orcamento_sigiloso,
			uf, codigo_ibge, toString(ingested_at) AS ingested_at
		FROM pncp_edital_itens FINAL
		WHERE numero_controle_pncp = '%s'
		ORDER BY numero_item ASC
		FORMAT JSONEachRow`, ncSafe)

	out, err := s.Exec(ctx, sql)
	if err != nil {
		return nil, err
	}

	items := []EditalItemRow{}
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var row EditalItemRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return nil, fmt.Errorf("decode edital item: %w", err)
		}
		items = append(items, row)
	}
	return items, sc.Err()
}

type flexInt int

func (f *flexInt) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	if strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
		s = strings.Trim(s, `"`)
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	*f = flexInt(v)
	return nil
}

// QueryEditalBenefitSummaries agrega beneficios ME/EPP e sigilo por edital em lote.
func (s *ClickHouseStore) QueryEditalBenefitSummaries(ctx context.Context, numeroControles []string) (map[string]EditalBenefitSummary, error) {
	result := make(map[string]EditalBenefitSummary)
	clean := sanitizeStringList(numeroControles)
	if len(clean) == 0 {
		return result, nil
	}

	const batchSize = 500
	for start := 0; start < len(clean); start += batchSize {
		end := start + batchSize
		if end > len(clean) {
			end = len(clean)
		}
		sql := fmt.Sprintf(`
			SELECT
				numero_controle_pncp,
				toInt64(count()) AS total_itens,
				toInt32(sum(is_me_epp_exclusivo)) AS me_epp_exclusivo_itens,
				toInt32(sum(is_cota_reservada)) AS cota_reservada_itens,
				max(orcamento_sigiloso) AS has_orcamento_sigiloso,
				if(sum(is_me_epp_exclusivo) > 0, sumIf(valor_total_estimado, is_me_epp_exclusivo = 1) / sum(is_me_epp_exclusivo), 0) AS me_epp_avg_item_value
			FROM pncp_edital_itens FINAL
			WHERE numero_controle_pncp IN (%s)
			GROUP BY numero_controle_pncp
			FORMAT JSONEachRow`, quotedCSV(clean[start:end]))

		out, err := s.Exec(ctx, sql)
		if err != nil {
			return nil, err
		}

		sc := bufio.NewScanner(strings.NewReader(out))
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var row struct {
				NumeroControlePNCP   string  `json:"numero_controle_pncp"`
				TotalItens           flexInt `json:"total_itens"`
				MEEPPExclusivoItens  flexInt `json:"me_epp_exclusivo_itens"`
				CotaReservadaItens   flexInt `json:"cota_reservada_itens"`
				HasOrcamentoSigiloso uint8   `json:"has_orcamento_sigiloso"`
				MEEPPAvgItemValue    float64 `json:"me_epp_avg_item_value"`
			}
			if err := json.Unmarshal([]byte(line), &row); err != nil {
				return nil, fmt.Errorf("decode edital benefit summary: %w", err)
			}
			result[row.NumeroControlePNCP] = EditalBenefitSummary{
				TotalItens:           int(row.TotalItens),
				MEEPPExclusivoItens:  int(row.MEEPPExclusivoItens),
				CotaReservadaItens:   int(row.CotaReservadaItens),
				HasOrcamentoSigiloso: row.HasOrcamentoSigiloso > 0,
				MEEPPAvgItemValue:    row.MEEPPAvgItemValue,
			}
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// QueryRegionalRankings retorna Top Itens/CATMATs e Top Concorrentes reais da macrorregiao/nicho.
func (s *ClickHouseStore) QueryRegionalRankings(ctx context.Context, params RegionalRankingsParams) (RegionalRankingsResult, error) {
	limit := params.Limit
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	ufSafe := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(params.UF), "'", ""))
	if ufSafe == "" {
		ufSafe = "PR"
	}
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

	// 1. Top Itens/CATMATs a partir de resultados homologados (curva real)
	itemsSQL := fmt.Sprintf(`
		SELECT
			codigo_catmat,
			anyLast(descricao) AS descricao,
			toUInt64(count()) AS amostras,
			round(quantileExact(0.25)(valor_unitario_homologado), 4) AS p25,
			round(quantileExact(0.5)(valor_unitario_homologado), 4) AS mediana,
			round(quantileExact(0.75)(valor_unitario_homologado), 4) AS p75,
			round(sum(valor_total_homologado), 2) AS volume_total
		FROM pncp_itens_resultados FINAL
		WHERE %s AND codigo_catmat != ''
		GROUP BY codigo_catmat
		ORDER BY volume_total DESC, amostras DESC
		LIMIT 120
		FORMAT JSONEachRow`, where)

	itemsOut, err := s.Exec(ctx, itemsSQL)
	if err != nil {
		return RegionalRankingsResult{}, err
	}

	topItems := make([]TopItemRankingRow, 0, limit)
	sc := bufio.NewScanner(strings.NewReader(itemsOut))
	sc.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r TopItemRankingRow
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return RegionalRankingsResult{}, fmt.Errorf("decode top item ranking: %w", err)
		}
		slug, label := taxonomy.ClassifyWithLabel(r.Descricao)
		r.Nicho = slug
		r.NichoLabel = label
		r.Fonte = "resultados_homologados"
		if len(nicheFilter) > 0 {
			if _, ok := nicheFilter[slug]; !ok {
				continue
			}
		}
		topItems = append(topItems, r)
		if len(topItems) >= limit {
			break
		}
	}

	// 2. Top Concorrentes Vencedores na macrorregiao
	compSQL := fmt.Sprintf(`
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
		LIMIT %d
		FORMAT JSONEachRow`, where, limit)

	compOut, err := s.Exec(ctx, compSQL)
	if err != nil {
		return RegionalRankingsResult{}, err
	}
	topComp := make([]CompetitorSummary, 0, limit)
	sc2 := bufio.NewScanner(strings.NewReader(compOut))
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

	return RegionalRankingsResult{
		TopItems:       topItems,
		TopCompetitors: topComp,
	}, nil
}
