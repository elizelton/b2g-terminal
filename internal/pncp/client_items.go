package pncp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
)

const DefaultPNCPItemsBaseURL = "https://pncp.gov.br/api/pncp"

func (c *Client) itemsBaseURL() string {
	if c.baseURL == DefaultBaseURL {
		return DefaultPNCPItemsBaseURL
	}
	return c.baseURL
}

// FetchItens busca os itens de uma contratacao especifica no PNCP.
func (c *Client) FetchItens(ctx context.Context, cnpjOrgao string, ano, sequencial int) ([]ItemRaw, error) {
	cnpj, err := contracts.NormalizeCNPJ(cnpjOrgao)
	if err != nil {
		return nil, fmt.Errorf("cnpjOrgao invalido: %w", err)
	}
	endpoint := fmt.Sprintf("%s/v1/orgaos/%s/compras/%d/%d/itens?pagina=1&tamanhoPagina=50", c.itemsBaseURL(), cnpj, ano, sequencial)
	var items []ItemRaw
	if err := c.getJSONWithRetry(ctx, endpoint, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// FetchResultadosItem busca os resultados homologados (vencedor e preco unitario) de um item.
func (c *Client) FetchResultadosItem(ctx context.Context, cnpjOrgao string, ano, sequencial, numeroItem int) ([]ResultadoRaw, error) {
	cnpj, err := contracts.NormalizeCNPJ(cnpjOrgao)
	if err != nil {
		return nil, fmt.Errorf("cnpjOrgao invalido: %w", err)
	}
	endpoint := fmt.Sprintf("%s/v1/orgaos/%s/compras/%d/%d/itens/%d/resultados", c.itemsBaseURL(), cnpj, ano, sequencial, numeroItem)
	var resultados []ResultadoRaw
	if err := c.getJSONWithRetry(ctx, endpoint, &resultados); err != nil {
		return nil, err
	}
	return resultados, nil
}

func (c *Client) getJSONWithRetry(ctx context.Context, endpoint string, target any) error {
	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if err := c.limiter.Wait(ctx); err != nil {
			return fmt.Errorf("rate limiter wait: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return fmt.Errorf("new request: %w", err)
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
			} else if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
				return nil
			} else if resp.StatusCode == http.StatusOK {
				if err := json.Unmarshal(body, target); err != nil {
					return fmt.Errorf("decode pncp json: %w", err)
				}
				return nil
			} else if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				lastErr = fmt.Errorf("pncp http %d: %s", resp.StatusCode, string(body))
			} else {
				return fmt.Errorf("pncp non-retryable http %d: %s", resp.StatusCode, string(body))
			}
		}

		if attempt < c.maxRetries {
			backoff := c.baseBackoff << attempt
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}
	}
	return fmt.Errorf("pncp get falhou apos %d tentativas: %w", c.maxRetries+1, lastErr)
}
