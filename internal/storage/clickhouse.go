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
	"time"
)

// ClickHouseStore encapsula operacoes analiticas via HTTP interface nativa (JSONEachRow).
type ClickHouseStore struct {
	baseURL  string
	database string
	user     string
	password string
	client   *http.Client
}

func NewClickHouseStore(baseURL, database, user, password string) *ClickHouseStore {
	return &ClickHouseStore{
		baseURL:  strings.TrimRight(baseURL, "/"),
		database: database,
		user:     user,
		password: password,
		client:   &http.Client{Timeout: 30 * time.Second},
	}
}

func (s *ClickHouseStore) Exec(ctx context.Context, query string) (string, error) {
	endpoint := fmt.Sprintf("%s/?database=%s", s.baseURL, url.QueryEscape(s.database))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBufferString(query))
	if err != nil {
		return "", fmt.Errorf("clickhouse new request: %w", err)
	}
	req.SetBasicAuth(s.user, s.password)

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("clickhouse http do: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("clickhouse read body: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("clickhouse status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return strings.TrimSpace(string(body)), nil
}

// ContratacaoRow espelha as colunas de pncp_contratacoes no ClickHouse.
type ContratacaoRow struct {
	NumeroControlePNCP   string  `json:"numero_controle_pncp"`
	OrgaoCNPJ            string  `json:"orgao_cnpj"`
	OrgaoRazaoSocial     string  `json:"orgao_razao_social"`
	UF                   string  `json:"uf"`
	CodigoIBGE           string  `json:"codigo_ibge"`
	MunicipioNome        string  `json:"municipio_nome"`
	AnoCompra            int     `json:"ano_compra"`
	ModalidadeID         int     `json:"modalidade_id"`
	ModalidadeNome       string  `json:"modalidade_nome"`
	SituacaoNome         string  `json:"situacao_nome"`
	ObjetoCompra         string  `json:"objeto_compra"`
	ValorTotalEstimado   float64 `json:"valor_total_estimado"`
	ValorTotalHomologado float64 `json:"valor_total_homologado"`
	DataPublicacao       string  `json:"data_publicacao"`
	IngestedAt           string  `json:"ingested_at"`
}

// InsertContratacoesBatch insere um micro-batch em JSONEachRow de forma idempotente (ReplacingMergeTree).
func (s *ClickHouseStore) InsertContratacoesBatch(ctx context.Context, rows []ContratacaoRow) error {
	if len(rows) == 0 {
		return nil
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, row := range rows {
		if err := enc.Encode(row); err != nil {
			return fmt.Errorf("encode clickhouse row: %w", err)
		}
	}

	endpoint := fmt.Sprintf("%s/?database=%s&query=%s",
		s.baseURL,
		url.QueryEscape(s.database),
		url.QueryEscape("INSERT INTO pncp_contratacoes FORMAT JSONEachRow"),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return fmt.Errorf("clickhouse insert request: %w", err)
	}
	req.SetBasicAuth(s.user, s.password)

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("clickhouse insert do: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("clickhouse insert status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// FormatCHTime formata time.Time para DateTime64(3, 'UTC') do ClickHouse.
func FormatCHTime(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05.000")
}
