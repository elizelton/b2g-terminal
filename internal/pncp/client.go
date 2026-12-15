package pncp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"golang.org/x/time/rate"
)

const DefaultBaseURL = "https://pncp.gov.br/api/consulta"

// Client consome a API REST do PNCP com rate-limit e retry com backoff exponencial.
type Client struct {
	baseURL     string
	httpClient  *http.Client
	limiter     *rate.Limiter
	maxRetries  int
	baseBackoff time.Duration
}

// ClientOption permite configurar o cliente para testes ou producao.
type ClientOption func(*Client)

func WithBaseURL(baseURL string) ClientOption {
	return func(c *Client) { c.baseURL = baseURL }
}

func WithRateLimit(rps float64, burst int) ClientOption {
	return func(c *Client) { c.limiter = rate.NewLimiter(rate.Limit(rps), burst) }
}

func WithRetry(maxRetries int, baseBackoff time.Duration) ClientOption {
	return func(c *Client) {
		c.maxRetries = maxRetries
		c.baseBackoff = baseBackoff
	}
}

func WithHTTPClient(hc *http.Client) ClientOption {
	return func(c *Client) { c.httpClient = hc }
}

func NewClient(opts ...ClientOption) *Client {
	c := &Client{
		baseURL: DefaultBaseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		limiter:     rate.NewLimiter(rate.Limit(3), 3),
		maxRetries:  4,
		baseBackoff: 500 * time.Millisecond,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// FetchParams define os filtros obrigatorios do endpoint /v1/contratacoes/publicacao.
type FetchParams struct {
	DataInicial   string // YYYYMMDD
	DataFinal     string // YYYYMMDD
	Modalidade    int    // ex: 6 = Pregao Eletronico
	Pagina        int    // 1-indexed
	TamanhoPagina int    // max 50 no PNCP
}

// FetchContratacoes busca uma pagina de contratacoes com controle de taxa e retry.
func (c *Client) FetchContratacoes(ctx context.Context, p FetchParams) (PageResponse, error) {
	if p.Pagina <= 0 {
		p.Pagina = 1
	}
	if p.TamanhoPagina <= 0 || p.TamanhoPagina > 50 {
		p.TamanhoPagina = 50
	}

	u, err := url.Parse(c.baseURL + "/v1/contratacoes/publicacao")
	if err != nil {
		return PageResponse{}, fmt.Errorf("parse url pncp: %w", err)
	}
	q := u.Query()
	q.Set("dataInicial", p.DataInicial)
	q.Set("dataFinal", p.DataFinal)
	if p.Modalidade > 0 {
		q.Set("codigoModalidadeContratacao", strconv.Itoa(p.Modalidade))
	}
	q.Set("pagina", strconv.Itoa(p.Pagina))
	q.Set("tamanhoPagina", strconv.Itoa(p.TamanhoPagina))
	u.RawQuery = q.Encode()

	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if err := c.limiter.Wait(ctx); err != nil {
			return PageResponse{}, fmt.Errorf("rate limiter wait: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return PageResponse{}, fmt.Errorf("new request: %w", err)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "b2g-terminal/0.1")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
		} else {
			body, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()

			if readErr != nil {
				lastErr = readErr
			} else if resp.StatusCode == http.StatusNoContent {
				return PageResponse{Empty: true, NumeroPagina: p.Pagina}, nil
			} else if resp.StatusCode == http.StatusOK {
				var page PageResponse
				if err := json.Unmarshal(body, &page); err != nil {
					return PageResponse{}, fmt.Errorf("decode pncp json: %w", err)
				}
				return page, nil
			} else if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				lastErr = fmt.Errorf("pncp http %d: %s", resp.StatusCode, string(body))
			} else {
				return PageResponse{}, fmt.Errorf("pncp non-retryable http %d: %s", resp.StatusCode, string(body))
			}
		}

		if attempt < c.maxRetries {
			backoff := c.baseBackoff << attempt
			select {
			case <-ctx.Done():
				return PageResponse{}, ctx.Err()
			case <-time.After(backoff):
			}
		}
	}

	return PageResponse{}, fmt.Errorf("pncp fetch falhou apos %d tentativas: %w", c.maxRetries+1, lastErr)
}
