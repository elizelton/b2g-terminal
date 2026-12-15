package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// ItemResultadoRow espelha pncp_itens_resultados no ClickHouse.
type ItemResultadoRow struct {
	ItemKey                 string  `json:"item_key"`
	NumeroControlePNCP      string  `json:"numero_controle_pncp"`
	OrgaoCNPJ               string  `json:"orgao_cnpj"`
	UF                      string  `json:"uf"`
	CodigoIBGE              string  `json:"codigo_ibge"`
	NumeroItem              int     `json:"numero_item"`
	CodigoCATMAT            string  `json:"codigo_catmat"`
	Descricao               string  `json:"descricao"`
	UnidadeMedida           string  `json:"unidade_medida"`
	CNPJVencedor            string  `json:"cnpj_vencedor"`
	RazaoSocialVencedor     string  `json:"razao_social_vencedor"`
	PorteVencedor           string  `json:"porte_vencedor"`
	IsMEEPP                 uint8   `json:"is_me_epp"`
	QuantidadeHomologada    float64 `json:"quantidade_homologada"`
	ValorUnitarioEstimado   float64 `json:"valor_unitario_estimado"`
	ValorUnitarioHomologado float64 `json:"valor_unitario_homologado"`
	ValorTotalHomologado    float64 `json:"valor_total_homologado"`
	DataResultado           string  `json:"data_resultado"`
	IngestedAt              string  `json:"ingested_at"`
}

// PriceCurveStats representa a curva estatistica real de precos homologados por CATMAT.
type PriceCurveStats struct {
	CodigoCATMAT string  `json:"codigo_catmat"`
	Amostras     uint64  `json:"amostras,string"`
	MinPrice     float64 `json:"min_price"`
	P25          float64 `json:"p25"`
	Median       float64 `json:"median"`
	P75          float64 `json:"p75"`
	MaxPrice     float64 `json:"max_price"`
	TotalVolume  float64 `json:"total_volume"`
}

// CompetitorSummary agrega o desempenho historico de um concorrente por CNPJ.
type CompetitorSummary struct {
	CNPJVencedor string  `json:"cnpj_vencedor"`
	RazaoSocial  string  `json:"razao_social"`
	IsMEEPP      uint8   `json:"is_me_epp"`
	ItensGanhos  uint64  `json:"itens_ganhos,string"`
	ValorTotal   float64 `json:"valor_total"`
	UFsAtuacao   uint64  `json:"ufs_atuacao,string"`
}

// InsertResultadosBatch insere um micro-batch de resultados homologados no ClickHouse.
func (s *ClickHouseStore) InsertResultadosBatch(ctx context.Context, rows []ItemResultadoRow) error {
	if len(rows) == 0 {
		return nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, row := range rows {
		if err := enc.Encode(row); err != nil {
			return fmt.Errorf("encode resultado row: %w", err)
		}
	}

	endpoint := fmt.Sprintf("%s/?database=%s&query=%s",
		s.baseURL,
		url.QueryEscape(s.database),
		url.QueryEscape("INSERT INTO pncp_itens_resultados FORMAT JSONEachRow"),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return fmt.Errorf("clickhouse insert resultados request: %w", err)
	}
	req.SetBasicAuth(s.user, s.password)

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("clickhouse insert resultados do: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("clickhouse insert resultados status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// QueryPriceCurveByCATMAT calcula percentis reais (p25, mediana, p75) para um codigo CATMAT.
func (s *ClickHouseStore) QueryPriceCurveByCATMAT(ctx context.Context, catmat, uf string) (PriceCurveStats, error) {
	catmatSafe := strings.ReplaceAll(strings.TrimSpace(catmat), "'", "")
	ufFilter := ""
	if strings.TrimSpace(uf) != "" {
		ufSafe := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(uf), "'", ""))
		ufFilter = fmt.Sprintf(" AND uf = '%s'", ufSafe)
	}

	query := fmt.Sprintf(`
		SELECT
			codigo_catmat,
			toUInt64(count()) AS amostras,
			min(valor_unitario_homologado) AS min_price,
			quantileExact(0.25)(valor_unitario_homologado) AS p25,
			quantileExact(0.50)(valor_unitario_homologado) AS median,
			quantileExact(0.75)(valor_unitario_homologado) AS p75,
			max(valor_unitario_homologado) AS max_price,
			sum(valor_total_homologado) AS total_volume
		FROM pncp_itens_resultados FINAL
		WHERE codigo_catmat = '%s'%s
		GROUP BY codigo_catmat
		FORMAT JSONEachRow`, catmatSafe, ufFilter)

	out, err := s.Exec(ctx, query)
	if err != nil {
		return PriceCurveStats{}, err
	}
	if strings.TrimSpace(out) == "" {
		return PriceCurveStats{CodigoCATMAT: catmatSafe}, nil
	}

	var stats PriceCurveStats
	if err := json.Unmarshal([]byte(out), &stats); err != nil {
		return PriceCurveStats{}, fmt.Errorf("decode price curve: %w (raw=%s)", err, out)
	}
	return stats, nil
}

// QueryCompetitorByCNPJ retorna o resumo historico de um concorrente pelo CNPJ (14 digitos).
func (s *ClickHouseStore) QueryCompetitorByCNPJ(ctx context.Context, cnpj string) (CompetitorSummary, error) {
	cnpjSafe := strings.ReplaceAll(strings.TrimSpace(cnpj), "'", "")
	query := fmt.Sprintf(`
		SELECT
			cnpj_vencedor,
			anyLast(razao_social_vencedor) AS razao_social,
			max(is_me_epp) AS is_me_epp,
			toUInt64(count()) AS itens_ganhos,
			sum(valor_total_homologado) AS valor_total,
			toUInt64(uniqExact(uf)) AS ufs_atuacao
		FROM pncp_itens_resultados FINAL
		WHERE cnpj_vencedor = '%s'
		GROUP BY cnpj_vencedor
		FORMAT JSONEachRow`, cnpjSafe)

	out, err := s.Exec(ctx, query)
	if err != nil {
		return CompetitorSummary{}, err
	}
	if strings.TrimSpace(out) == "" {
		return CompetitorSummary{CNPJVencedor: cnpjSafe}, nil
	}

	var summary CompetitorSummary
	if err := json.Unmarshal([]byte(out), &summary); err != nil {
		return CompetitorSummary{}, fmt.Errorf("decode competitor summary: %w (raw=%s)", err, out)
	}
	return summary, nil
}
