package pncp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientFetchItensAndResultados_WithFixtureAndRetry(t *testing.T) {
	itensFixture, err := os.ReadFile("../../testdata/pncp/itens_sample.json")
	if err != nil {
		t.Fatalf("ler itens fixture: %v", err)
	}
	resFixture, err := os.ReadFile("../../testdata/pncp/resultados_sample.json")
	if err != nil {
		t.Fatalf("ler resultados fixture: %v", err)
	}

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/itens") {
			if attempts.Add(1) == 1 {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(itensFixture)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/resultados") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(resFixture)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := NewClient(
		WithBaseURL(srv.URL),
		WithRateLimit(100, 10),
		WithRetry(3, 5*time.Millisecond),
	)

	itens, err := client.FetchItens(context.Background(), "46.395.000/0001-39", 2026, 123)
	if err != nil {
		t.Fatalf("FetchItens erro: %v", err)
	}
	if len(itens) != 3 {
		t.Fatalf("esperado 3 itens, obtido=%d", len(itens))
	}

	resultados, err := client.FetchResultadosItem(context.Background(), "46.395.000/0001-39", 2026, 123, 1)
	if err != nil {
		t.Fatalf("FetchResultadosItem erro: %v", err)
	}
	if len(resultados) != 3 {
		t.Fatalf("esperado 3 resultados na fixture, obtido=%d", len(resultados))
	}

	ctxInfo := ItemContext{
		NumeroControlePNCP: "46395000000139-1-000123/2026",
		OrgaoCNPJ:          "46395000000139",
		UF:                 "SP",
		CodigoIBGE:         "3550308",
	}
	norm, err := NormalizeItemResultado(ctxInfo, itens[0], resultados[0], time.Now().UTC())
	if err != nil {
		t.Fatalf("NormalizeItemResultado erro: %v", err)
	}
	if norm.CNPJVencedor != "11222333000181" || norm.IsMEEPP != 1 || norm.CodigoCATMAT != "267203" {
		t.Fatalf("resultado normalizado inesperado: %+v", norm)
	}
}

func TestNormalizeItemResultado_InvalidPriceRejected(t *testing.T) {
	var itens []ItemRaw
	b, _ := os.ReadFile("../../testdata/pncp/itens_sample.json")
	_ = json.Unmarshal(b, &itens)

	_, err := NormalizeItemResultado(
		ItemContext{NumeroControlePNCP: "nc-1", OrgaoCNPJ: "46395000000139", UF: "SP", CodigoIBGE: "3550308"},
		itens[0],
		ResultadoRaw{NumeroItem: 1, NIFornecedor: "11222333000181", ValorUnitarioHomolog: 0, DataResultado: "2026-12-11T16:00:00"},
		time.Now().UTC(),
	)
	if err == nil {
		t.Fatal("esperado erro para valorUnitarioHomologado <= 0")
	}
}
