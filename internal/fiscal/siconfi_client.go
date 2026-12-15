package fiscal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"golang.org/x/time/rate"
)

const DefaultSICONFIBaseURL = "https://apidatalake.tesouro.gov.br/ords/siconfi/tt"

// SICONFIRow representa um registro generico retornado pelos endpoints RREO/RGF do Tesouro Nacional.
type SICONFIRow struct {
	Exercicio int     `json:"exercicio"`
	Periodo   int     `json:"periodo"`
	CodIBGE   int     `json:"cod_ibge"`
	UF        string  `json:"uf"`
	Conta     string  `json:"conta"`
	Coluna    string  `json:"coluna"`
	Valor     float64 `json:"valor"`
}

type SICONFIResponse struct {
	Items []SICONFIRow `json:"items"`
}

// SICONFIClient consome a API oficial do SICONFI com rate-limit e retry exponencial.
type SICONFIClient struct {
	baseURL     string
	httpClient  *http.Client
	limiter     *rate.Limiter
	maxRetries  int
	baseBackoff time.Duration
}

type ClientOption func(*SICONFIClient)

func WithBaseURL(u string) ClientOption {
	return func(c *SICONFIClient) { c.baseURL = u }
}

func WithRateLimit(rps float64, burst int) ClientOption {
	return func(c *SICONFIClient) { c.limiter = rate.NewLimiter(rate.Limit(rps), burst) }
}

func WithRetry(maxRetries int, baseBackoff time.Duration) ClientOption {
	return func(c *SICONFIClient) {
		c.maxRetries = maxRetries
		c.baseBackoff = baseBackoff
	}
}

func NewSICONFIClient(opts ...ClientOption) *SICONFIClient {
	c := &SICONFIClient{
		baseURL:     DefaultSICONFIBaseURL,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
		limiter:     rate.NewLimiter(rate.Limit(2), 2),
		maxRetries:  3,
		baseBackoff: 500 * time.Millisecond,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// FetchRREO consulta o Relatorio Resumido da Execucao Orcamentaria (RREO) de um municipio.
func (c *SICONFIClient) FetchRREO(ctx context.Context, codigoIBGE string, exercicio, periodo int) ([]SICONFIRow, error) {
	ibge, err := contracts.NormalizeCodigoIBGE(codigoIBGE)
	if err != nil {
		return nil, err
	}

	u, err := url.Parse(c.baseURL + "/rreo")
	if err != nil {
		return nil, fmt.Errorf("parse url siconfi: %w", err)
	}
	q := u.Query()
	q.Set("an_exercicio", strconv.Itoa(exercicio))
	q.Set("nr_periodo", strconv.Itoa(periodo))
	q.Set("co_tipo_demonstrativo", "RREO")
	q.Set("id_ente", ibge)
	u.RawQuery = q.Encode()

	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if err := c.limiter.Wait(ctx); err != nil {
			return nil, fmt.Errorf("siconfi rate limit wait: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
		} else {
			body, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()

			if readErr != nil {
				lastErr = readErr
			} else if resp.StatusCode == http.StatusOK {
				var out SICONFIResponse
				if err := json.Unmarshal(body, &out); err != nil {
					return nil, fmt.Errorf("decode siconfi json: %w", err)
				}
				return out.Items, nil
			} else if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				lastErr = fmt.Errorf("siconfi http %d: %s", resp.StatusCode, string(body))
			} else {
				return nil, fmt.Errorf("siconfi non-retryable http %d: %s", resp.StatusCode, string(body))
			}
		}

		if attempt < c.maxRetries {
			backoff := c.baseBackoff << attempt
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
	}
	return nil, fmt.Errorf("siconfi fetch falhou apos %d tentativas: %w", c.maxRetries+1, lastErr)
}

// LoadIndicadoresFixture carrega e normaliza um arquivo JSON de indicadores municipais.
func LoadIndicadoresFixture(path string, now time.Time) ([]IndicadorMunicipal, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ler fixture siconfi: %w", err)
	}
	var raw []IndicadorMunicipal
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("decode fixture siconfi: %w", err)
	}
	out := make([]IndicadorMunicipal, 0, len(raw))
	for _, r := range raw {
		norm, err := r.Normalize(now)
		if err != nil {
			return nil, err
		}
		out = append(out, norm)
	}
	return out, nil
}
