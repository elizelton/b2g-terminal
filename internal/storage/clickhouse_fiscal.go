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

// FiscalIndicadorRow espelha fiscal_indicadores_municipais no ClickHouse.
type FiscalIndicadorRow struct {
	CodigoIBGE                  string  `json:"codigo_ibge"`
	UF                          string  `json:"uf"`
	MunicipioNome               string  `json:"municipio_nome"`
	Exercicio                   int     `json:"exercicio"`
	Periodo                     int     `json:"periodo"`
	ReceitaCorrenteLiquida      float64 `json:"receita_corrente_liquida"`
	RestosAPagarProcessados     float64 `json:"restos_a_pagar_processados"`
	DisponibilidadeCaixaLiquida float64 `json:"disponibilidade_caixa_liquida"`
	DespesaPessoalPct           float64 `json:"despesa_pessoal_pct"`
	CAPAGNota                   string  `json:"capag_nota"`
	Populacao                   uint64  `json:"populacao"`
	PIBPerCapita                float64 `json:"pib_per_capita"`
	IngestedAt                  string  `json:"ingested_at"`
}

// FiscalScoreRow espelha orgaos_score_fiscal no ClickHouse.
type FiscalScoreRow struct {
	CodigoIBGE        string  `json:"codigo_ibge"`
	UF                string  `json:"uf"`
	MunicipioNome     string  `json:"municipio_nome"`
	Exercicio         int     `json:"exercicio"`
	Periodo           int     `json:"periodo"`
	FormulaVersion    string  `json:"formula_version"`
	Score             float64 `json:"score"`
	FaixaRisco        string  `json:"faixa_risco"`
	CAPAGNota         string  `json:"capag_nota"`
	RAPSobreRCLPct    float64 `json:"rap_sobre_rcl_pct"`
	CoberturaCaixa    float64 `json:"cobertura_caixa"`
	DespesaPessoalPct float64 `json:"despesa_pessoal_pct"`
	Populacao         uint64  `json:"populacao,string"`
	PIBPerCapita      float64 `json:"pib_per_capita"`
	FatoresJSON       string  `json:"fatores_json"`
	CalculatedAt      string  `json:"calculated_at"`
}

func (s *ClickHouseStore) insertJSONEachRow(ctx context.Context, table string, items any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)

	switch v := items.(type) {
	case []FiscalIndicadorRow:
		if len(v) == 0 {
			return nil
		}
		for _, r := range v {
			if err := enc.Encode(r); err != nil {
				return err
			}
		}
	case []FiscalScoreRow:
		if len(v) == 0 {
			return nil
		}
		for _, r := range v {
			if err := enc.Encode(r); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("tipo nao suportado para insertJSONEachRow: %T", items)
	}

	endpoint := fmt.Sprintf("%s/?database=%s&query=%s",
		s.baseURL,
		url.QueryEscape(s.database),
		url.QueryEscape(fmt.Sprintf("INSERT INTO %s FORMAT JSONEachRow", table)),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return err
	}
	req.SetBasicAuth(s.user, s.password)

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("clickhouse insert %s status %d: %s", table, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func (s *ClickHouseStore) InsertFiscalIndicadoresBatch(ctx context.Context, rows []FiscalIndicadorRow) error {
	return s.insertJSONEachRow(ctx, "fiscal_indicadores_municipais", rows)
}

func (s *ClickHouseStore) InsertFiscalScoresBatch(ctx context.Context, rows []FiscalScoreRow) error {
	return s.insertJSONEachRow(ctx, "orgaos_score_fiscal", rows)
}

// QueryFiscalScoreByIBGE busca o score de liquidez mais recente de um municipio no ClickHouse.
func (s *ClickHouseStore) QueryFiscalScoreByIBGE(ctx context.Context, codigoIBGE string) (*FiscalScoreRow, error) {
	ibgeSafe := strings.ReplaceAll(strings.TrimSpace(codigoIBGE), "'", "")
	query := fmt.Sprintf(`
		SELECT
			codigo_ibge, uf, municipio_nome, exercicio, periodo, formula_version,
			score, faixa_risco, capag_nota, rap_sobre_rcl_pct, cobertura_caixa,
			despesa_pessoal_pct, populacao, pib_per_capita, fatores_json,
			toString(calculated_at) AS calculated_at
		FROM orgaos_score_fiscal FINAL
		WHERE codigo_ibge = '%s'
		ORDER BY calculated_at DESC
		LIMIT 1
		FORMAT JSONEachRow`, ibgeSafe)

	out, err := s.Exec(ctx, query)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(out) == "" {
		return nil, nil
	}

	var row FiscalScoreRow
	if err := json.Unmarshal([]byte(out), &row); err != nil {
		return nil, fmt.Errorf("decode fiscal score: %w (raw=%s)", err, out)
	}
	return &row, nil
}
