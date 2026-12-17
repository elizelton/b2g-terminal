package enrichment

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"golang.org/x/text/encoding/charmap"
)

const (
	defaultCEISBaseURL   = "https://portaldatransparencia.gov.br/download-de-dados/ceis"
	defaultCEISTimeout   = 90 * time.Second
	maxCEISDownloadBytes = 60 << 20 // 60 MiB
	ceisLookbackDays     = 4
)

// CEISSanction representa uma sancao registrada no CEIS (Cadastro de Empresas Inidoneas e Suspensas - CGU).
type CEISSanction struct {
	CNPJ             string     `json:"cnpj"`
	TipoSancao       string     `json:"tipo_sancao"`
	OrgaoSancionador string     `json:"orgao_sancionador"`
	DataInicio       time.Time  `json:"data_inicio"`
	DataFim          *time.Time `json:"data_fim,omitempty"`
}

type ceisDedupKey struct {
	cnpj       string
	tipoSancao string
	dataInicio string
}

// ParseCEISCSV faz o parse de um CSV do CEIS (UTF-8 ou ISO-8859-1, delimitado por ';' ou ','),
// filtra apenas CNPJs validos (14 digitos) e deduplica pela chave canonica (cnpj, tipo_sancao, data_inicio).
func ParseCEISCSV(r io.Reader) ([]CEISSanction, error) {
	if r == nil {
		return nil, errors.New("reader CEIS nulo")
	}

	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("ler CSV CEIS: %w", err)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("CSV CEIS vazio")
	}

	if !utf8.Valid(raw) {
		decoded, err := charmap.ISO8859_1.NewDecoder().Bytes(raw)
		if err != nil {
			return nil, fmt.Errorf("decodificar ISO-8859-1: %w", err)
		}
		raw = decoded
	}
	// Remove eventual UTF-8 BOM
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})

	firstLine := string(raw)
	if idx := strings.IndexAny(firstLine, "\r\n"); idx >= 0 {
		firstLine = firstLine[:idx]
	}
	delimiter := ';'
	if strings.Count(firstLine, ",") > strings.Count(firstLine, ";") {
		delimiter = ','
	}

	cr := csv.NewReader(bytes.NewReader(raw))
	cr.Comma = delimiter
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1

	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("ler header CSV CEIS: %w", err)
	}

	cnpjIdx, tipoIdx, orgaoIdx, dataInicioIdx, dataFimIdx := detectCEISColumns(header)
	if cnpjIdx < 0 || tipoIdx < 0 || orgaoIdx < 0 || dataInicioIdx < 0 {
		return nil, fmt.Errorf("header CSV CEIS incompleto: colunas obrigatorias nao encontradas (%v)", header)
	}

	out := make([]CEISSanction, 0)
	seen := make(map[ceisDedupKey]struct{})

	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ler linha CSV CEIS: %w", err)
		}

		cnpj, err := contracts.NormalizeCNPJ(csvCell(row, cnpjIdx))
		if err != nil {
			// Ignora CPFs de 11 digitos e linhas sem CNPJ valido.
			continue
		}

		dataInicio, ok := parseCEISDate(csvCell(row, dataInicioIdx))
		if !ok {
			continue
		}

		var dataFim *time.Time
		if dt, ok := parseCEISDate(csvCell(row, dataFimIdx)); ok {
			dataFim = &dt
		}

		tipoSancao := csvCell(row, tipoIdx)
		orgaoSancionador := csvCell(row, orgaoIdx)

		key := ceisDedupKey{
			cnpj:       cnpj,
			tipoSancao: tipoSancao,
			dataInicio: dataInicio.Format("2006-01-02"),
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}

		out = append(out, CEISSanction{
			CNPJ:             cnpj,
			TipoSancao:       tipoSancao,
			OrgaoSancionador: orgaoSancionador,
			DataInicio:       dataInicio,
			DataFim:          dataFim,
		})
	}

	return out, nil
}

func detectCEISColumns(header []string) (cnpjIdx, tipoIdx, orgaoIdx, dataInicioIdx, dataFimIdx int) {
	cnpjIdx, tipoIdx, orgaoIdx, dataInicioIdx, dataFimIdx = -1, -1, -1, -1, -1

	for i, rawCol := range header {
		h := normalizeCompareText(rawCol)
		if h == "" {
			continue
		}

		if cnpjIdx == -1 && (strings.Contains(h, "CNPJ") || strings.Contains(h, "CPF OU CNPJ")) {
			cnpjIdx = i
		}
		if tipoIdx == -1 && (strings.Contains(h, "TIPO DE SANCAO") || strings.Contains(h, "TIPO_SANCAO") || strings.Contains(h, "TIPO SANCAO") || strings.Contains(h, "CATEGORIA DA SANCAO") || strings.Contains(h, "CATEGORIA SANCAO")) {
			tipoIdx = i
		}
		if h == "ORGAO SANCIONADOR" || h == "ORGAO_SANCIONADOR" {
			orgaoIdx = i
		} else if orgaoIdx == -1 && !strings.HasPrefix(h, "UF ") && !strings.HasPrefix(h, "ESFERA ") &&
			(strings.Contains(h, "ORGAO SANCIONADOR") || strings.Contains(h, "ORGAO_SANCIONADOR")) {
			orgaoIdx = i
		}
		if dataInicioIdx == -1 && (strings.Contains(h, "DATA INICIO") || strings.Contains(h, "DATA_INICIO")) {
			dataInicioIdx = i
		}
		if dataFimIdx == -1 && (strings.Contains(h, "DATA FINAL") || strings.Contains(h, "DATA FIM") || strings.Contains(h, "DATA_FIM")) {
			dataFimIdx = i
		}
	}

	return cnpjIdx, tipoIdx, orgaoIdx, dataInicioIdx, dataFimIdx
}

func csvCell(row []string, idx int) string {
	if idx < 0 || idx >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[idx])
}

func parseCEISDate(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"02/01/2006", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// ExtractCEISFromZip extrai o primeiro CSV de um arquivo ZIP (assinatura PK\x03\x04)
// ou faz o parse direto caso o payload ja seja um CSV plano.
func ExtractCEISFromZip(raw []byte) ([]CEISSanction, error) {
	if len(raw) == 0 {
		return nil, errors.New("payload CEIS vazio")
	}

	if bytes.HasPrefix(raw, []byte("PK\x03\x04")) {
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return nil, fmt.Errorf("abrir zip CEIS: %w", err)
		}
		for _, f := range zr.File {
			if f.FileInfo().IsDir() {
				continue
			}
			if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(f.Name)), ".csv") {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("abrir entrada %s no zip CEIS: %w", f.Name, err)
			}
			sanctions, parseErr := ParseCEISCSV(rc)
			_ = rc.Close()
			return sanctions, parseErr
		}
		return nil, errors.New("nenhum arquivo .csv encontrado dentro do zip CEIS")
	}

	return ParseCEISCSV(bytes.NewReader(raw))
}

// CEISClient baixa os arquivos diarios do CEIS no Portal da Transparencia (CGU).
type CEISClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewCEISClient cria um cliente configurado para o endpoint oficial de download do CEIS da CGU.
func NewCEISClient() *CEISClient {
	return &CEISClient{
		baseURL: defaultCEISBaseURL,
		httpClient: &http.Client{
			Timeout: defaultCEISTimeout,
		},
	}
}

// NewCEISClientWithBase cria um cliente CEIS com baseURL e http.Client customizados (ex.: httptest.Server).
func NewCEISClientWithBase(baseURL string, hc *http.Client) *CEISClient {
	if hc == nil {
		hc = &http.Client{Timeout: defaultCEISTimeout}
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultCEISBaseURL
	}
	return &CEISClient{
		baseURL:    base,
		httpClient: hc,
	}
}

// FetchLatestCEIS tenta baixar o snapshot do CEIS para now ate now-4d ate obter HTTP 200 com ZIP/CSV valido.
func (c *CEISClient) FetchLatestCEIS(ctx context.Context, now time.Time) (sanctions []CEISSanction, dateUsed string, err error) {
	if now.IsZero() {
		now = time.Now()
	}
	hc := c.httpClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultCEISTimeout}
	}
	base := strings.TrimRight(strings.TrimSpace(c.baseURL), "/")
	if base == "" {
		base = defaultCEISBaseURL
	}

	var errs []string
	for offset := 0; offset <= ceisLookbackDays; offset++ {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		candidateDate := now.AddDate(0, 0, -offset).Format("20060102")
		endpoint := base + "/" + candidateDate

		sanc, fetchErr := c.fetchSingleDate(ctx, hc, endpoint)
		if fetchErr == nil {
			return sanc, candidateDate, nil
		}
		errs = append(errs, fmt.Sprintf("%s: %v", candidateDate, fetchErr))
	}

	return nil, "", fmt.Errorf("nenhum arquivo CEIS valido encontrado (%s)", strings.Join(errs, "; "))
}

func (c *CEISClient) fetchSingleDate(ctx context.Context, hc *http.Client, endpoint string) ([]CEISSanction, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "b2g-terminal/1.0")
	req.Header.Set("Accept", "application/zip, text/csv, */*")

	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status HTTP %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxCEISDownloadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("ler resposta: %w", err)
	}
	if len(raw) > maxCEISDownloadBytes {
		return nil, fmt.Errorf("arquivo excede limite de %d bytes", maxCEISDownloadBytes)
	}

	return ExtractCEISFromZip(raw)
}
