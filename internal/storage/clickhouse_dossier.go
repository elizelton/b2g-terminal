package storage

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/elizelton/b2g-terminal/internal/taxonomy"
)

// OrganHistoryStats resume o historico real de compras e competitividade de um orgao comprador.
type OrganHistoryStats struct {
	OrgaoCNPJ             string              `json:"orgao_cnpj"`
	TotalEditais          uint64              `json:"total_editais,string"`
	VolumeEstimadoTotal   float64             `json:"volume_estimado_total"`
	VolumeHomologadoTotal float64             `json:"volume_homologado_total"`
	DescontoMedioPct      float64             `json:"desconto_medio_pct"`
	AmostrasDesconto      uint64              `json:"amostras_desconto,string"`
	TopWinners            []CompetitorSummary `json:"top_winners"`
}

// QueryTenderByNumeroControle busca um edital especifico no ClickHouse e aplica classificacao de nicho.
func (s *ClickHouseStore) QueryTenderByNumeroControle(ctx context.Context, numeroControle string) (*RegionalTenderRow, error) {
	ncSafe := strings.ReplaceAll(strings.TrimSpace(numeroControle), "'", "")
	if ncSafe == "" {
		return nil, nil
	}

	sql := fmt.Sprintf(`
		SELECT
			numero_controle_pncp, orgao_cnpj, orgao_razao_social, uf, codigo_ibge,
			municipio_nome, modalidade_nome, situacao_nome, objeto_compra,
			valor_total_estimado, valor_total_homologado,
			toString(data_publicacao) AS data_publicacao
		FROM pncp_contratacoes FINAL
		WHERE numero_controle_pncp = '%s'
		LIMIT 1
		FORMAT JSONEachRow`, ncSafe)

	out, err := s.Exec(ctx, sql)
	if err != nil {
		return nil, err
	}
	line := strings.TrimSpace(out)
	if line == "" {
		return nil, nil
	}
	var row RegionalTenderRow
	if err := json.Unmarshal([]byte(line), &row); err != nil {
		return nil, fmt.Errorf("decode tender by numero_controle: %w", err)
	}
	slug, label := taxonomy.ClassifyWithLabel(row.ObjetoCompra)
	row.Nicho = slug
	row.NichoLabel = label
	return &row, nil
}

// QueryOrganHistory agrega editais publicados, desconto medio real homologado e top 3 vencedores do orgao.
func (s *ClickHouseStore) QueryOrganHistory(ctx context.Context, orgaoCNPJ string) (OrganHistoryStats, error) {
	cnpjSafe := strings.ReplaceAll(strings.TrimSpace(orgaoCNPJ), "'", "")
	stats := OrganHistoryStats{
		OrgaoCNPJ:  cnpjSafe,
		TopWinners: []CompetitorSummary{},
	}
	if cnpjSafe == "" {
		return stats, nil
	}

	// 1. Volume e contagem de editais do orgao
	tendersSQL := fmt.Sprintf(`
		SELECT
			toUInt64(count()) AS total_editais,
			round(sum(valor_total_estimado), 2) AS volume_estimado_total,
			round(sum(valor_total_homologado), 2) AS volume_homologado_total
		FROM pncp_contratacoes FINAL
		WHERE orgao_cnpj = '%s'
		FORMAT JSONEachRow`, cnpjSafe)

	if out, err := s.Exec(ctx, tendersSQL); err == nil && strings.TrimSpace(out) != "" {
		var agg struct {
			TotalEditais          uint64  `json:"total_editais,string"`
			VolumeEstimadoTotal   float64 `json:"volume_estimado_total"`
			VolumeHomologadoTotal float64 `json:"volume_homologado_total"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &agg); err == nil {
			stats.TotalEditais = agg.TotalEditais
			stats.VolumeEstimadoTotal = agg.VolumeEstimadoTotal
			stats.VolumeHomologadoTotal = agg.VolumeHomologadoTotal
		}
	} else if err != nil {
		return stats, err
	}

	// 2. Desconto medio real em resultados homologados do orgao
	discountSQL := fmt.Sprintf(`
		SELECT
			toUInt64(count()) AS amostras,
			round(avg((valor_unitario_estimado - valor_unitario_homologado) / valor_unitario_estimado * 100.0), 2) AS desconto_medio_pct
		FROM pncp_itens_resultados FINAL
		WHERE orgao_cnpj = '%s'
			AND valor_unitario_estimado > 0
			AND valor_unitario_homologado > 0
			AND valor_unitario_homologado <= valor_unitario_estimado
		FORMAT JSONEachRow`, cnpjSafe)

	if out, err := s.Exec(ctx, discountSQL); err == nil && strings.TrimSpace(out) != "" {
		var disc struct {
			Amostras         uint64  `json:"amostras,string"`
			DescontoMedioPct float64 `json:"desconto_medio_pct"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &disc); err == nil && disc.Amostras > 0 {
			stats.AmostrasDesconto = disc.Amostras
			if !math.IsNaN(disc.DescontoMedioPct) && !math.IsInf(disc.DescontoMedioPct, 0) {
				stats.DescontoMedioPct = disc.DescontoMedioPct
			}
		}
	}

	// 3. Top 3 vencedores recorrentes nesse orgao
	winnersSQL := fmt.Sprintf(`
		SELECT
			cnpj_vencedor,
			anyLast(razao_social_vencedor) AS razao_social,
			max(is_me_epp) AS is_me_epp,
			toUInt64(count()) AS itens_ganhos,
			round(sum(valor_total_homologado), 2) AS valor_total,
			toUInt64(uniqExact(uf)) AS ufs_atuacao
		FROM pncp_itens_resultados FINAL
		WHERE orgao_cnpj = '%s'
		GROUP BY cnpj_vencedor
		ORDER BY valor_total DESC, itens_ganhos DESC
		LIMIT 3
		FORMAT JSONEachRow`, cnpjSafe)

	stats.TopWinners = s.queryTopWinners(ctx, winnersSQL)

	if len(stats.TopWinners) == 0 {
		contratosSQL := fmt.Sprintf(`
			SELECT
				cnpj_fornecedor AS cnpj_vencedor,
				anyLast(razao_social_fornecedor) AS razao_social,
				toUInt8(0) AS is_me_epp,
				toUInt64(count()) AS itens_ganhos,
				round(sum(valor_global), 2) AS valor_total,
				toUInt64(uniqExact(uf)) AS ufs_atuacao
			FROM pncp_contratos FINAL
			WHERE orgao_cnpj = '%s'
				AND length(cnpj_fornecedor) = 14
			GROUP BY cnpj_fornecedor
			ORDER BY valor_total DESC, itens_ganhos DESC
			LIMIT 3
			FORMAT JSONEachRow`, cnpjSafe)
		stats.TopWinners = s.queryTopWinners(ctx, contratosSQL)
	}

	return stats, nil
}

func (s *ClickHouseStore) queryTopWinners(ctx context.Context, sql string) []CompetitorSummary {
	winners := []CompetitorSummary{}
	out, err := s.Exec(ctx, sql)
	if err != nil {
		return winners
	}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var c CompetitorSummary
		if err := json.Unmarshal([]byte(line), &c); err == nil {
			winners = append(winners, c)
		}
	}
	return winners
}
