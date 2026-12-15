//go:build smoke

package pncp

import (
	"context"
	"testing"
	"time"
)

func TestSmokeLivePNCP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client := NewClient()
	yesterday := time.Now().AddDate(0, 0, -2).Format("20060102")
	page, err := client.FetchContratacoes(ctx, FetchParams{
		DataInicial:   yesterday,
		DataFinal:     yesterday,
		Modalidade:    6,
		Pagina:        1,
		TamanhoPagina: 10,
	})
	if err != nil {
		t.Fatalf("smoke live PNCP falhou: %v", err)
	}
	t.Logf("PNCP live OK: pagina=%d registros=%d total=%d", page.NumeroPagina, len(page.Data), page.TotalRegistros)
}
