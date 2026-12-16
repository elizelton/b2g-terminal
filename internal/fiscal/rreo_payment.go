package fiscal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
)

const rreoDefaultTimeout = 4 * time.Second

// PaymentExecutionRate representa a taxa real de pagamento sobre despesas liquidadas (RREO Anexo 01).
type PaymentExecutionRate struct {
	CodigoIBGE            string  `json:"codigo_ibge"`
	Ano                   int     `json:"ano"`
	Bimestre              int     `json:"bimestre"`
	DespesasEmpenhadas    float64 `json:"despesas_empenhadas"`
	DespesasLiquidadas    float64 `json:"despesas_liquidadas"`
	DespesasPagas         float64 `json:"despesas_pagas"`
	PctPagoSobreLiquidado float64 `json:"pct_pago_sobre_liquidado"`
	StatusLabel           string  `json:"status_label"`
}

// ClassifyPaymentRate classifica a taxa de pagamento sobre liquidado em 3 faixas objetivas.
func ClassifyPaymentRate(pct float64) string {
	switch {
	case pct >= 95.0:
		return "Pagamento em dia"
	case pct >= 85.0:
		return "Atenção ao fluxo"
	default:
		return "Risco de retenção"
	}
}

// RREOPaymentClient consulta o SICONFI (extrato_entregas + RREO Anexo 01) para medir o fluxo real de pagamento.
type RREOPaymentClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewRREOPaymentClient cria um cliente RREO apontando para o Data Lake do Tesouro Nacional com timeout de 4s.
func NewRREOPaymentClient() *RREOPaymentClient {
	return &RREOPaymentClient{
		baseURL: DefaultSICONFIBaseURL,
		httpClient: &http.Client{
			Timeout: rreoDefaultTimeout,
		},
	}
}

// NewRREOPaymentClientWithBase cria um cliente RREO com baseURL e http.Client customizados (ex.: httptest.Server).
func NewRREOPaymentClientWithBase(baseURL string, hc *http.Client) *RREOPaymentClient {
	cleanBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if cleanBase == "" {
		cleanBase = DefaultSICONFIBaseURL
	}
	if hc == nil {
		hc = &http.Client{Timeout: rreoDefaultTimeout}
	}
	return &RREOPaymentClient{
		baseURL:    cleanBase,
		httpClient: hc,
	}
}

type extratoEntregaItem struct {
	Exercicio     int    `json:"exercicio"`
	Periodo       int    `json:"periodo"`
	Periodicidade string `json:"periodicidade"`
	Entregavel    string `json:"entregavel"`
}

type extratoEntregasResponse struct {
	Items []extratoEntregaItem `json:"items"`
}

// FetchLatestPaymentRate busca o RREO Anexo 01 mais recente do ente e calcula o percentual pago sobre o liquidado.
func (c *RREOPaymentClient) FetchLatestPaymentRate(ctx context.Context, rawIBGE string, now time.Time) (PaymentExecutionRate, error) {
	ibge, err := contracts.NormalizeCodigoIBGE(rawIBGE)
	if err != nil {
		return PaymentExecutionRate{}, err
	}
	if ibge == "0000000" {
		return PaymentExecutionRate{}, fmt.Errorf("codigo_ibge invalido: %s", ibge)
	}
	if now.IsZero() {
		now = time.Now()
	}

	extratoURL := fmt.Sprintf("%s/extrato_entregas?id_ente=%s&an_exercicio=%d", c.baseURL, ibge, now.Year())
	var extrato extratoEntregasResponse
	if err := c.getJSON(ctx, extratoURL, &extrato); err != nil {
		return PaymentExecutionRate{}, fmt.Errorf("consultar extrato_entregas siconfi: %w", err)
	}

	bestPeriodo := 0
	for _, it := range extrato.Items {
		isBimestral := strings.EqualFold(strings.TrimSpace(it.Periodicidade), "B")
		isRREO := strings.Contains(strings.ToUpper(it.Entregavel), "RREO")
		if !isBimestral && !isRREO {
			continue
		}
		if it.Periodo > bestPeriodo {
			bestPeriodo = it.Periodo
		}
	}

	ano := now.Year()
	bim := bestPeriodo
	if bim <= 0 {
		ano = now.Year() - 1
		bim = 6
	}

	rreoURL := fmt.Sprintf(
		"%s/rreo?an_exercicio=%d&nr_periodo=%d&co_tipo_demonstrativo=RREO&no_anexo=RREO-Anexo%%2001&id_ente=%s",
		c.baseURL,
		ano,
		bim,
		ibge,
	)
	var rreoResp SICONFIResponse
	if err := c.getJSON(ctx, rreoURL, &rreoResp); err != nil {
		return PaymentExecutionRate{}, fmt.Errorf("consultar rreo anexo 01 siconfi: %w", err)
	}

	var empenhadas, liquidadas, pagas float64
	for _, row := range rreoResp.Items {
		conta := strings.ToUpper(row.Conta)
		if !strings.Contains(conta, "TOTAL") || !strings.Contains(conta, "DESPESA") {
			continue
		}
		if strings.Contains(conta, "SUBTOTAL") || strings.Contains(conta, "INTRA") {
			continue
		}

		col := strings.ToUpper(row.Coluna)
		switch {
		case strings.Contains(col, "EMPENHADAS ATÉ") || strings.Contains(col, "EMPENHADAS ATE"):
			empenhadas = row.Valor
		case strings.Contains(col, "LIQUIDADAS ATÉ") || strings.Contains(col, "LIQUIDADAS ATE"):
			liquidadas = row.Valor
		case strings.Contains(col, "PAGAS ATÉ") || strings.Contains(col, "PAGAS ATE"):
			pagas = row.Valor
		}
	}

	if liquidadas <= 0 {
		return PaymentExecutionRate{}, errors.New("sem despesas liquidadas no RREO")
	}

	pct := math.Round((pagas/liquidadas)*10000) / 100
	return PaymentExecutionRate{
		CodigoIBGE:            ibge,
		Ano:                   ano,
		Bimestre:              bim,
		DespesasEmpenhadas:    empenhadas,
		DespesasLiquidadas:    liquidadas,
		DespesasPagas:         pagas,
		PctPagoSobreLiquidado: pct,
		StatusLabel:           ClassifyPaymentRate(pct),
	}, nil
}

func (c *RREOPaymentClient) getJSON(ctx context.Context, rawURL string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("siconfi http %d: %s", resp.StatusCode, string(body))
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("decode siconfi json: %w", err)
	}
	return nil
}
