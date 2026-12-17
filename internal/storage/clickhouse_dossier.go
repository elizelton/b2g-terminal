package storage

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/elizelton/b2g-terminal/internal/contracts"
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
	WinnersScope          string              `json:"winners_scope"` // "same_niche" | "region_same_niche" | "none"
	WinnersScopeLabel     string              `json:"winners_scope_label,omitempty"`
}

// WinnerEvidenceRow representa uma evidencia bruta de item homologado ou contrato para agregacao de vencedores.
type WinnerEvidenceRow struct {
	CNPJ        string  `json:"cnpj"`
	RazaoSocial string  `json:"razao_social"`
	IsMEEPP     uint8   `json:"is_me_epp"`
	Valor       float64 `json:"valor"`
	UF          string  `json:"uf"`
	Texto       string  `json:"texto"`
}

var excludedPublicMonopolies = []string{
	"SANEPAR",
	"COMPANHIA DE SANEAMENTO",
	"COPEL",
	"SABESP",
	"CEDAE",
	"CEMIG",
	"CORREIOS",
	"EMPRESA BRASILEIRA DE CORREIOS",
	"CAIXA ECONOMICA FEDERAL",
	"BANCO DO BRASIL",
}

func isExcludedPublicMonopoly(razaoSocial string) bool {
	upperNorm := strings.ToUpper(taxonomy.NormalizeText(razaoSocial))
	if upperNorm == "" {
		return false
	}
	for _, token := range excludedPublicMonopolies {
		if strings.Contains(upperNorm, token) {
			return true
		}
	}
	return false
}

// WinnerFilterCriteria define os criterios de aderencia para filtragem e ranking de vencedores historicos.
type WinnerFilterCriteria struct {
	Nicho          string
	TenderObject   string
	EstimatedValue float64
	Limit          int // default 8 (para permitir rerank por CNAE antes de cortar Top 3)
}

var procurementStopwords = map[string]struct{}{
	"para": {}, "pela": {}, "pelo": {}, "pelas": {}, "pelos": {}, "sobre": {}, "entre": {},
	"como": {}, "mais": {}, "menos": {}, "outro": {}, "outra": {}, "outros": {}, "outras": {},
	"todos": {}, "todas": {}, "este": {}, "esta": {}, "esse": {}, "essa": {},
	"contratacao": {}, "aquisicao": {}, "fornecimento": {}, "prestacao": {},
	"empresa": {}, "empresas": {}, "servicos": {}, "servico": {},
	"material": {}, "materiais": {}, "itens": {}, "item": {}, "lote": {}, "lotes": {},
	"processo": {}, "prefeitura": {}, "municipio": {}, "municipal": {}, "municipais": {},
	"camara": {}, "publico": {}, "publica": {}, "publicos": {}, "publicas": {},
	"conforme": {}, "termo": {}, "referencia": {}, "edital": {}, "anexo": {}, "anexos": {},
	"valor": {}, "valores": {}, "geral": {}, "gerais": {}, "objeto": {},
	"futura": {}, "eventual": {}, "destinado": {}, "destinada": {}, "atender": {}, "necessidades": {},
	"secretaria": {}, "unidade": {}, "unidades": {}, "especificacoes": {}, "condicoes": {},
	// Termos genericos de acao/licitacao que nao devem gerar match lexical isolado
	"manutencao": {}, "corretiva": {}, "preventiva": {}, "execucao": {}, "locacao": {},
	"instalacao": {}, "substituicao": {}, "reposicao": {}, "adequacao": {}, "atendimento": {},
	"sistema": {}, "sistemas": {}, "equipamento": {}, "equipamentos": {},
	"controle": {}, "gestao": {}, "apoio": {}, "tecnico": {}, "tecnica": {},
	"mensal": {}, "anual": {}, "pontual": {},
}

func extractSignificantTokens(text string) []string {
	norm := taxonomy.NormalizeText(text)
	if norm == "" {
		return nil
	}
	fields := strings.Fields(norm)
	out := make([]string, 0, len(fields))
	seen := make(map[string]struct{}, len(fields))
	for _, tok := range fields {
		if len(tok) < 4 {
			continue
		}
		if _, isStop := procurementStopwords[tok]; isStop {
			continue
		}
		if _, dup := seen[tok]; dup {
			continue
		}
		seen[tok] = struct{}{}
		out = append(out, tok)
	}
	return out
}

func tokensMatch(a, b string) bool {
	if a == b {
		return true
	}
	if a == b+"s" || b == a+"s" {
		return true
	}
	if len(a) >= 5 && len(b) >= 5 && a[:5] == b[:5] {
		return true
	}
	return false
}

func tokenOverlapCount(tenderTokens, rowTokens []string) int {
	if len(tenderTokens) == 0 || len(rowTokens) == 0 {
		return 0
	}
	count := 0
	for _, tt := range tenderTokens {
		for _, rt := range rowTokens {
			if tokensMatch(tt, rt) {
				count++
				break
			}
		}
	}
	return count
}

// AggregateTopWinnersByNiche filtra e agrega evidencias de vencedores por CNPJ para o nicho alvo.
func AggregateTopWinnersByNiche(rows []WinnerEvidenceRow, targetNicho string, limit int) []CompetitorSummary {
	if limit <= 0 {
		limit = 3
	}
	return AggregateTopWinners(rows, WinnerFilterCriteria{
		Nicho: targetNicho,
		Limit: limit,
	})
}

// AggregateTopWinners filtra evidencias por nicho, faixa de ticket e similaridade lexical, ordenando por aderencia e frequencia.
func AggregateTopWinners(rows []WinnerEvidenceRow, criteria WinnerFilterCriteria) []CompetitorSummary {
	limit := criteria.Limit
	if limit <= 0 {
		limit = 8
	}
	target := strings.ToLower(strings.TrimSpace(criteria.Nicho))
	tenderTokens := extractSignificantTokens(criteria.TenderObject)

	type aggEntry struct {
		cnpj        string
		razaoSocial string
		isMEEPP     uint8
		itensGanhos uint64
		valuedCount uint64
		valorTotal  float64
		bestOverlap int
		ufs         map[string]struct{}
	}

	byCNPJ := make(map[string]*aggEntry)
	for _, row := range rows {
		cnpj, err := contracts.NormalizeCNPJ(strings.Trim(row.CNPJ, "\x00 "))
		if err != nil {
			continue
		}
		if target != "" {
			if isExcludedPublicMonopoly(row.RazaoSocial) {
				continue
			}
			if taxonomy.Classify(row.Texto) != target {
				continue
			}
		}

		validVal := !math.IsNaN(row.Valor) && !math.IsInf(row.Valor, 0)
		if criteria.EstimatedValue > 0 && validVal {
			if criteria.EstimatedValue <= 80000 {
				maxTicket := math.Max(criteria.EstimatedValue*6.0, 80000.0)
				if row.Valor > maxTicket {
					continue
				}
			} else {
				minTicket := criteria.EstimatedValue * 0.15
				maxTicket := criteria.EstimatedValue * 5.0
				if row.Valor > 0 && (row.Valor < minTicket || row.Valor > maxTicket) {
					continue
				}
			}
		}

		overlap := 0
		if len(tenderTokens) > 0 {
			rowTokens := extractSignificantTokens(row.Texto)
			overlap = tokenOverlapCount(tenderTokens, rowTokens)
			if len(tenderTokens) >= 2 && overlap < 1 {
				continue
			}
		}

		entry, ok := byCNPJ[cnpj]
		if !ok {
			entry = &aggEntry{
				cnpj: cnpj,
				ufs:  make(map[string]struct{}),
			}
			byCNPJ[cnpj] = entry
		}
		if razao := strings.TrimSpace(row.RazaoSocial); razao != "" {
			entry.razaoSocial = razao
		}
		if row.IsMEEPP > entry.isMEEPP {
			entry.isMEEPP = row.IsMEEPP
		}
		if overlap > entry.bestOverlap {
			entry.bestOverlap = overlap
		}
		entry.itensGanhos++
		if validVal {
			entry.valorTotal += row.Valor
			if row.Valor > 0 {
				entry.valuedCount++
			}
		}
		if uf := strings.ToUpper(strings.TrimSpace(row.UF)); uf != "" {
			entry.ufs[uf] = struct{}{}
		}
	}

	type rankedWinner struct {
		summary     CompetitorSummary
		bestOverlap int
		ticketDiff  float64
	}

	ranked := make([]rankedWinner, 0, len(byCNPJ))
	for _, entry := range byCNPJ {
		ticketDiff := 0.0
		if criteria.EstimatedValue > 0 {
			if entry.valuedCount > 0 {
				avgTicket := entry.valorTotal / float64(entry.valuedCount)
				ticketDiff = math.Abs(avgTicket-criteria.EstimatedValue) / criteria.EstimatedValue
			} else {
				ticketDiff = math.MaxFloat64
			}
		}
		ranked = append(ranked, rankedWinner{
			summary: CompetitorSummary{
				CNPJVencedor: entry.cnpj,
				RazaoSocial:  entry.razaoSocial,
				IsMEEPP:      entry.isMEEPP,
				ItensGanhos:  entry.itensGanhos,
				ValorTotal:   math.Round(entry.valorTotal*100) / 100,
				UFsAtuacao:   uint64(len(entry.ufs)),
			},
			bestOverlap: entry.bestOverlap,
			ticketDiff:  ticketDiff,
		})
	}

	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].bestOverlap != ranked[j].bestOverlap {
			return ranked[i].bestOverlap > ranked[j].bestOverlap
		}
		if ranked[i].summary.ItensGanhos != ranked[j].summary.ItensGanhos {
			return ranked[i].summary.ItensGanhos > ranked[j].summary.ItensGanhos
		}
		if ranked[i].ticketDiff != ranked[j].ticketDiff {
			return ranked[i].ticketDiff < ranked[j].ticketDiff
		}
		if ranked[i].summary.ValorTotal != ranked[j].summary.ValorTotal {
			return ranked[i].summary.ValorTotal > ranked[j].summary.ValorTotal
		}
		return ranked[i].summary.CNPJVencedor < ranked[j].summary.CNPJVencedor
	})

	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	out := make([]CompetitorSummary, len(ranked))
	for i, r := range ranked {
		out[i] = r.summary
	}
	return out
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
		ORDER BY ingested_at DESC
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

// CountOrganContratos retorna o total de contratos armazenados para um orgao no ClickHouse.
func (s *ClickHouseStore) CountOrganContratos(ctx context.Context, orgaoCNPJ string) (uint64, error) {
	cnpjSafe := strings.ReplaceAll(strings.TrimSpace(orgaoCNPJ), "'", "")
	if cnpjSafe == "" {
		return 0, nil
	}
	sql := fmt.Sprintf(
		"SELECT toUInt64(count()) AS c FROM pncp_contratos FINAL WHERE orgao_cnpj = '%s' FORMAT JSONEachRow",
		cnpjSafe,
	)
	out, err := s.Exec(ctx, sql)
	if err != nil {
		return 0, err
	}
	line := strings.TrimSpace(out)
	if line == "" {
		return 0, nil
	}
	var res struct {
		C uint64 `json:"c,string"`
	}
	if err := json.Unmarshal([]byte(line), &res); err != nil {
		return 0, fmt.Errorf("decode count organ contratos: %w", err)
	}
	return res.C, nil
}

// QueryOrganHistory agrega editais publicados, desconto medio real homologado e top 3 vencedores do orgao.
func (s *ClickHouseStore) QueryOrganHistory(ctx context.Context, orgaoCNPJ string) (OrganHistoryStats, error) {
	return s.QueryOrganHistoryForNiche(ctx, orgaoCNPJ, "", "")
}

// QueryOrganHistoryForNiche agrega o historico do orgao filtrando os top 3 vencedores pelo nicho alvo (com fallback regional no mesmo nicho).
func (s *ClickHouseStore) QueryOrganHistoryForNiche(ctx context.Context, orgaoCNPJ, targetNicho, uf string) (OrganHistoryStats, error) {
	return s.QueryOrganHistoryMatched(ctx, orgaoCNPJ, uf, WinnerFilterCriteria{
		Nicho: targetNicho,
		Limit: 3,
	})
}

// QueryOrganHistoryMatched agrega o historico do orgao filtrando vencedores por nicho, faixa de ticket e similaridade lexical.
func (s *ClickHouseStore) QueryOrganHistoryMatched(ctx context.Context, orgaoCNPJ, uf string, criteria WinnerFilterCriteria) (OrganHistoryStats, error) {
	cnpjSafe := strings.ReplaceAll(strings.TrimSpace(orgaoCNPJ), "'", "")
	target := strings.ToLower(strings.TrimSpace(criteria.Nicho))
	criteria.Nicho = target
	if criteria.Limit <= 0 {
		criteria.Limit = 8
	}
	ufSafe := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(uf), "'", ""))
	stats := OrganHistoryStats{
		OrgaoCNPJ:    cnpjSafe,
		TopWinners:   []CompetitorSummary{},
		WinnersScope: "none",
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
		FROM (
			SELECT
				numero_controle_pncp,
				valor_total_estimado,
				valor_total_homologado
			FROM pncp_contratacoes FINAL
			WHERE orgao_cnpj = '%s'
			ORDER BY ingested_at DESC
			LIMIT 1 BY numero_controle_pncp
		)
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

	// 3. Vencedores recorrentes aderentes no nicho/objeto/faixa (orgao -> fallback regional no mesmo nicho)
	organItensSQL := fmt.Sprintf(`
		SELECT
			cnpj_vencedor AS cnpj,
			razao_social_vencedor AS razao_social,
			is_me_epp,
			valor_total_homologado AS valor,
			uf,
			descricao AS texto
		FROM pncp_itens_resultados FINAL
		WHERE orgao_cnpj = '%s'
		ORDER BY data_resultado DESC
		LIMIT 1000
		FORMAT JSONEachRow`, cnpjSafe)

	winners := AggregateTopWinners(s.queryWinnerEvidence(ctx, organItensSQL), criteria)

	if len(winners) == 0 {
		organContratosSQL := fmt.Sprintf(`
			SELECT
				cnpj_fornecedor AS cnpj,
				razao_social_fornecedor AS razao_social,
				toUInt8(0) AS is_me_epp,
				valor_global AS valor,
				uf,
				objeto AS texto
			FROM pncp_contratos FINAL
			WHERE orgao_cnpj = '%s'
				AND length(cnpj_fornecedor) = 14
			ORDER BY data_vigencia_fim DESC
			LIMIT 500
			FORMAT JSONEachRow`, cnpjSafe)
		winners = AggregateTopWinners(s.queryWinnerEvidence(ctx, organContratosSQL), criteria)
	}

	nicheLabel := taxonomy.LabelFor(target)
	if len(winners) > 0 {
		stats.TopWinners = winners
		stats.WinnersScope = "same_niche"
		if target != "" {
			stats.WinnersScopeLabel = fmt.Sprintf("Em %s neste órgão", nicheLabel)
		} else {
			stats.WinnersScopeLabel = "Neste órgão"
		}
		return stats, nil
	}

	if target != "" && ufSafe != "" {
		regionItensSQL := fmt.Sprintf(`
			SELECT
				cnpj_vencedor AS cnpj,
				razao_social_vencedor AS razao_social,
				is_me_epp,
				valor_total_homologado AS valor,
				uf,
				descricao AS texto
			FROM pncp_itens_resultados FINAL
			WHERE uf = '%s'
			ORDER BY data_resultado DESC
			LIMIT 1000
			FORMAT JSONEachRow`, ufSafe)
		regionContratosSQL := fmt.Sprintf(`
			SELECT
				cnpj_fornecedor AS cnpj,
				razao_social_fornecedor AS razao_social,
				toUInt8(0) AS is_me_epp,
				valor_global AS valor,
				uf,
				objeto AS texto
			FROM pncp_contratos FINAL
			WHERE uf = '%s'
				AND length(cnpj_fornecedor) = 14
			ORDER BY data_vigencia_fim DESC
			LIMIT 500
			FORMAT JSONEachRow`, ufSafe)

		regionRows := append(s.queryWinnerEvidence(ctx, regionItensSQL), s.queryWinnerEvidence(ctx, regionContratosSQL)...)
		regionWinners := AggregateTopWinners(regionRows, criteria)
		if len(regionWinners) > 0 {
			stats.TopWinners = regionWinners
			stats.WinnersScope = "region_same_niche"
			stats.WinnersScopeLabel = fmt.Sprintf("Referência em %s (%s) — sem histórico específico neste órgão", nicheLabel, ufSafe)
			return stats, nil
		}
	}

	stats.WinnersScope = "none"
	stats.WinnersScopeLabel = ""
	return stats, nil
}

func (s *ClickHouseStore) queryWinnerEvidence(ctx context.Context, sql string) []WinnerEvidenceRow {
	rows := []WinnerEvidenceRow{}
	out, err := s.Exec(ctx, sql)
	if err != nil {
		return rows
	}
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r WinnerEvidenceRow
		if err := json.Unmarshal([]byte(line), &r); err == nil {
			rows = append(rows, r)
		}
	}
	return rows
}
