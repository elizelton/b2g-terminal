package storage

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type ContratoRow struct {
	NumeroControleContrato string  `json:"numero_controle_contrato"`
	OrgaoCNPJ              string  `json:"orgao_cnpj"`
	OrgaoRazaoSocial       string  `json:"orgao_razao_social"`
	UF                     string  `json:"uf"`
	CodigoIBGE             string  `json:"codigo_ibge"`
	CNPJFornecedor         string  `json:"cnpj_fornecedor"`
	RazaoSocialFornecedor  string  `json:"razao_social_fornecedor"`
	Objeto                 string  `json:"objeto"`
	ValorGlobal            float64 `json:"valor_global"`
	DataVigenciaInicio     string  `json:"data_vigencia_inicio"`
	DataVigenciaFim        string  `json:"data_vigencia_fim"`
	IngestedAt             string  `json:"ingested_at"`
}

type CMEDRow struct {
	CodigoCATMAT   string  `json:"codigo_catmat"`
	PrincipioAtivo string  `json:"principio_ativo"`
	Apresentacao   string  `json:"apresentacao"`
	PMVGTeto       float64 `json:"pmvg_teto"`
	ICMSAliquota   float64 `json:"icms_aliquota"`
	VigenciaMes    string  `json:"vigencia_mes"`
	IngestedAt     string  `json:"ingested_at"`
}

type CNESRow struct {
	CodigoIBGE              string `json:"codigo_ibge"`
	UF                      string `json:"uf"`
	MunicipioNome           string `json:"municipio_nome"`
	TotalEstabelecimentos   uint32 `json:"total_estabelecimentos"`
	TotalLeitosSUS          uint32 `json:"total_leitos_sus"`
	TotalUBS                uint32 `json:"total_ubs"`
	EquipamentosDiagnostico uint32 `json:"equipamentos_diagnostico"`
	Competencia             string `json:"competencia"`
	IngestedAt              string `json:"ingested_at"`
}

func (s *ClickHouseStore) insertRowsGeneric(ctx context.Context, table string, encode func(*json.Encoder) error) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	if err := encode(enc); err != nil {
		return err
	}
	if buf.Len() == 0 {
		return nil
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

func (s *ClickHouseStore) InsertContratosBatch(ctx context.Context, rows []ContratoRow) error {
	return s.insertRowsGeneric(ctx, "pncp_contratos", func(enc *json.Encoder) error {
		for _, r := range rows {
			if err := enc.Encode(r); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *ClickHouseStore) InsertCMEDBatch(ctx context.Context, rows []CMEDRow) error {
	return s.insertRowsGeneric(ctx, "cmed_precos_teto", func(enc *json.Encoder) error {
		for _, r := range rows {
			if err := enc.Encode(r); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *ClickHouseStore) InsertCNESBatch(ctx context.Context, rows []CNESRow) error {
	return s.insertRowsGeneric(ctx, "cnes_infraestrutura", func(enc *json.Encoder) error {
		for _, r := range rows {
			if err := enc.Encode(r); err != nil {
				return err
			}
		}
		return nil
	})
}

// QueryExpiringContracts lista contratos que vencem dentro dos proximos maxDays dias.
func (s *ClickHouseStore) QueryExpiringContracts(ctx context.Context, uf string, maxDays int) ([]ContratoRow, error) {
	if maxDays <= 0 || maxDays > 365 {
		maxDays = 120
	}
	ufFilter := ""
	if strings.TrimSpace(uf) != "" {
		ufSafe := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(uf), "'", ""))
		ufFilter = fmt.Sprintf(" AND uf = '%s'", ufSafe)
	}

	query := fmt.Sprintf(`
		SELECT
			numero_controle_contrato, orgao_cnpj, orgao_razao_social, uf, codigo_ibge,
			cnpj_fornecedor, razao_social_fornecedor, objeto, valor_global,
			toString(data_vigencia_inicio) AS data_vigencia_inicio,
			toString(data_vigencia_fim) AS data_vigencia_fim,
			toString(ingested_at) AS ingested_at
		FROM pncp_contratos FINAL
		WHERE data_vigencia_fim >= today() AND data_vigencia_fim <= addDays(today(), %d)%s
		ORDER BY valor_global DESC, data_vigencia_fim ASC
		LIMIT 50
		FORMAT JSONEachRow`, maxDays, ufFilter)

	out, err := s.Exec(ctx, query)
	if err != nil {
		return nil, err
	}
	rows := []ContratoRow{}
	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var r ContratoRow
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("decode contrato row: %w", err)
		}
		rows = append(rows, r)
	}
	return rows, scanner.Err()
}

func (s *ClickHouseStore) QueryCMEDByCATMAT(ctx context.Context, catmat string) (*CMEDRow, error) {
	safe := strings.ReplaceAll(strings.TrimSpace(catmat), "'", "")
	query := fmt.Sprintf(`
		SELECT codigo_catmat, principio_ativo, apresentacao, pmvg_teto, icms_aliquota, vigencia_mes, toString(ingested_at) AS ingested_at
		FROM cmed_precos_teto FINAL
		WHERE codigo_catmat = '%s'
		ORDER BY vigencia_mes DESC
		LIMIT 1
		FORMAT JSONEachRow`, safe)

	out, err := s.Exec(ctx, query)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(out) == "" {
		return nil, nil
	}
	var r CMEDRow
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		return nil, fmt.Errorf("decode cmed row: %w", err)
	}
	return &r, nil
}

func (s *ClickHouseStore) QueryCNESByIBGE(ctx context.Context, codigoIBGE string) (*CNESRow, error) {
	safe := strings.ReplaceAll(strings.TrimSpace(codigoIBGE), "'", "")
	query := fmt.Sprintf(`
		SELECT codigo_ibge, uf, municipio_nome, total_estabelecimentos, total_leitos_sus, total_ubs, equipamentos_diagnostico, competencia, toString(ingested_at) AS ingested_at
		FROM cnes_infraestrutura FINAL
		WHERE codigo_ibge = '%s'
		ORDER BY competencia DESC
		LIMIT 1
		FORMAT JSONEachRow`, safe)

	out, err := s.Exec(ctx, query)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(out) == "" {
		return nil, nil
	}
	var r CNESRow
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		return nil, fmt.Errorf("decode cnes row: %w", err)
	}
	return &r, nil
}
