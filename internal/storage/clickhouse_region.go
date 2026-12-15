package storage

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// RegionalKPIs resume o volume real de licitacoes em uma UF ou municipio.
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
	ValorTotalEstimado   float64 `json:"valor_total_estimado"`
	ValorTotalHomologado float64 `json:"valor_total_homologado"`
	DataPublicacao       string  `json:"data_publicacao"`
}

// QueryRegionalOverview busca KPIs, editais recentes filtraveis e top vencedores reais de uma regiao.
func (s *ClickHouseStore) QueryRegionalOverview(ctx context.Context, uf, ibge, search string, limit int) (RegionalKPIs, []RegionalTenderRow, []CompetitorSummary, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	ufSafe := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(uf), "'", ""))
	if ufSafe == "" {
		ufSafe = "PR"
	}
	ibgeSafe := strings.ReplaceAll(strings.TrimSpace(ibge), "'", "")
	qSafe := strings.ReplaceAll(strings.TrimSpace(search), "'", "")

	where := fmt.Sprintf("uf = '%s'", ufSafe)
	if ibgeSafe != "" {
		where += fmt.Sprintf(" AND codigo_ibge = '%s'", ibgeSafe)
	}
	if qSafe != "" {
		where += fmt.Sprintf(" AND (positionCaseInsensitiveUTF8(objeto_compra, '%s') > 0 OR positionCaseInsensitiveUTF8(orgao_razao_social, '%s') > 0)", qSafe, qSafe)
	}

	// 1. KPIs agregados
	kpiSQL := fmt.Sprintf(`
		SELECT
			toUInt64(count()) AS total_editais,
			round(sum(valor_total_estimado), 2) AS volume_estimado,
			round(sum(valor_total_homologado), 2) AS volume_homologado,
			toUInt64(uniqExact(codigo_ibge)) AS municipios_ativos,
			toUInt64(uniqExact(orgao_cnpj)) AS orgaos_ativos
		FROM pncp_contratacoes FINAL
		WHERE %s
		FORMAT JSONEachRow`, where)

	kpiOut, err := s.Exec(ctx, kpiSQL)
	if err != nil {
		return RegionalKPIs{}, nil, nil, err
	}
	var kpis RegionalKPIs
	if strings.TrimSpace(kpiOut) != "" {
		if err := json.Unmarshal([]byte(kpiOut), &kpis); err != nil {
			return RegionalKPIs{}, nil, nil, fmt.Errorf("decode regional kpis: %w", err)
		}
	}

	// 2. Editais ordenados por maior valor estimado
	tendersSQL := fmt.Sprintf(`
		SELECT
			numero_controle_pncp, orgao_cnpj, orgao_razao_social, uf, codigo_ibge,
			municipio_nome, modalidade_nome, situacao_nome, objeto_compra,
			valor_total_estimado, valor_total_homologado,
			toString(data_publicacao) AS data_publicacao
		FROM pncp_contratacoes FINAL
		WHERE %s
		ORDER BY valor_total_estimado DESC, data_publicacao DESC
		LIMIT %d
		FORMAT JSONEachRow`, where, limit)

	tendersOut, err := s.Exec(ctx, tendersSQL)
	if err != nil {
		return kpis, nil, nil, err
	}
	tenders := []RegionalTenderRow{}
	sc := bufio.NewScanner(strings.NewReader(tendersOut))
	sc.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var row RegionalTenderRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return kpis, nil, nil, fmt.Errorf("decode tender row: %w", err)
		}
		tenders = append(tenders, row)
	}

	// 3. Top vencedores reais na UF/municipio
	compWhere := fmt.Sprintf("uf = '%s'", ufSafe)
	if ibgeSafe != "" {
		compWhere += fmt.Sprintf(" AND codigo_ibge = '%s'", ibgeSafe)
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
		return kpis, tenders, nil, err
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

	return kpis, tenders, topComp, nil
}
