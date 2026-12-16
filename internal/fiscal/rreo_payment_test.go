package fiscal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClassifyPaymentRate(t *testing.T) {
	tests := []struct {
		pct  float64
		want string
	}{
		{100.0, "Pagamento em dia"},
		{95.0, "Pagamento em dia"},
		{94.99, "Atenção ao fluxo"},
		{85.0, "Atenção ao fluxo"},
		{84.99, "Risco de retenção"},
		{0.0, "Risco de retenção"},
	}

	for _, tc := range tests {
		if got := ClassifyPaymentRate(tc.pct); got != tc.want {
			t.Errorf("ClassifyPaymentRate(%.2f) = %q, want %q", tc.pct, got, tc.want)
		}
	}
}

func TestFetchLatestPaymentRate_CurrentYearDelivery(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/extrato_entregas":
			if got := r.URL.Query().Get("id_ente"); got != "4119905" {
				t.Fatalf("id_ente = %q, want 4119905", got)
			}
			if got := r.URL.Query().Get("an_exercicio"); got != "2026" {
				t.Fatalf("an_exercicio = %q, want 2026", got)
			}
			_, _ = w.Write([]byte(`{
				"items": [
					{"exercicio": 2026, "periodo": 2, "periodicidade": "B", "entregavel": "Relatorio Resumido"},
					{"exercicio": 2026, "periodo": 4, "periodicidade": "Q", "entregavel": "RGF"},
					{"exercicio": 2026, "periodo": 3, "periodicidade": "S", "entregavel": "RREO Simplificado"},
					{"exercicio": 2026, "periodo": 5, "periodicidade": "Q", "entregavel": "RGF 2"}
				]
			}`))
		case "/rreo":
			if got := r.URL.Query().Get("an_exercicio"); got != "2026" {
				t.Fatalf("an_exercicio = %q, want 2026", got)
			}
			if got := r.URL.Query().Get("nr_periodo"); got != "3" {
				t.Fatalf("nr_periodo = %q, want 3", got)
			}
			if got := r.URL.Query().Get("co_tipo_demonstrativo"); got != "RREO" {
				t.Fatalf("co_tipo_demonstrativo = %q, want RREO", got)
			}
			if !strings.Contains(r.URL.RawQuery, "no_anexo=RREO-Anexo%2001") {
				t.Fatalf("raw query %q missing no_anexo=RREO-Anexo%%2001", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{
				"items": [
					{"conta": "SUBTOTAL DAS DESPESAS (VI)", "coluna": "DESPESAS EMPENHADAS ATÉ O BIMESTRE", "valor": 9999},
					{"conta": "TOTAL DAS DESPESAS INTRA-ORÇAMENTÁRIAS", "coluna": "DESPESAS PAGAS ATÉ O BIMESTRE", "valor": 1},
					{"conta": "TOTAL DAS DESPESAS (VIII) = (VI + VII)", "coluna": "DESPESAS EMPENHADAS ATÉ O BIMESTRE (f)", "valor": 1200000.0},
					{"conta": "TOTAL DAS DESPESAS (VIII) = (VI + VII)", "coluna": "DESPESAS LIQUIDADAS ATÉ O BIMESTRE (h)", "valor": 1000000.0},
					{"conta": "TOTAL DAS DESPESAS (VIII) = (VI + VII)", "coluna": "DESPESAS PAGAS ATÉ O BIMESTRE (j)", "valor": 962345.0}
				]
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewRREOPaymentClientWithBase(srv.URL, srv.Client())
	got, err := client.FetchLatestPaymentRate(context.Background(), "4119905", now)
	if err != nil {
		t.Fatalf("FetchLatestPaymentRate erro: %v", err)
	}

	if got.CodigoIBGE != "4119905" || got.Ano != 2026 || got.Bimestre != 3 {
		t.Fatalf("identificacao inesperada: %+v", got)
	}
	if got.DespesasEmpenhadas != 1200000.0 || got.DespesasLiquidadas != 1000000.0 || got.DespesasPagas != 962345.0 {
		t.Fatalf("valores inesperados: %+v", got)
	}
	if got.PctPagoSobreLiquidado != 96.23 {
		t.Fatalf("PctPagoSobreLiquidado = %.2f, want 96.23", got.PctPagoSobreLiquidado)
	}
	if got.StatusLabel != "Pagamento em dia" {
		t.Fatalf("StatusLabel = %q, want Pagamento em dia", got.StatusLabel)
	}
}

func TestFetchLatestPaymentRate_FallbackPreviousYearB6(t *testing.T) {
	now := time.Date(2026, 2, 15, 10, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/extrato_entregas":
			// Apenas RGF quadrimestral no ano atual -> fallback para 2025 bimestre 6
			_, _ = w.Write([]byte(`{
				"items": [
					{"exercicio": 2026, "periodo": 1, "periodicidade": "Q", "entregavel": "RGF"}
				]
			}`))
		case "/rreo":
			if got := r.URL.Query().Get("an_exercicio"); got != "2025" {
				t.Fatalf("an_exercicio = %q, want 2025", got)
			}
			if got := r.URL.Query().Get("nr_periodo"); got != "6" {
				t.Fatalf("nr_periodo = %q, want 6", got)
			}
			_, _ = w.Write([]byte(`{
				"items": [
					{"conta": "TOTAL DAS DESPESAS", "coluna": "DESPESAS EMPENHADAS ATE O BIMESTRE", "valor": 500000},
					{"conta": "TOTAL DAS DESPESAS", "coluna": "DESPESAS LIQUIDADAS ATE O BIMESTRE", "valor": 400000},
					{"conta": "TOTAL DAS DESPESAS", "coluna": "DESPESAS PAGAS ATE O BIMESTRE", "valor": 320000}
				]
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewRREOPaymentClientWithBase(srv.URL, srv.Client())
	got, err := client.FetchLatestPaymentRate(context.Background(), "3550308", now)
	if err != nil {
		t.Fatalf("FetchLatestPaymentRate fallback erro: %v", err)
	}
	if got.Ano != 2025 || got.Bimestre != 6 {
		t.Fatalf("esperado ano=2025 bim=6, obtido: %+v", got)
	}
	if got.PctPagoSobreLiquidado != 80.0 || got.StatusLabel != "Risco de retenção" {
		t.Fatalf("taxa/label inesperado: %+v", got)
	}
}

func TestFetchLatestPaymentRate_ValidationAndZeroLiquidadas(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/extrato_entregas":
			_, _ = w.Write([]byte(`{"items":[]}`))
		case "/rreo":
			_, _ = w.Write([]byte(`{"items":[]}`))
		}
	}))
	defer srv.Close()

	client := NewRREOPaymentClientWithBase(srv.URL, srv.Client())
	if _, err := client.FetchLatestPaymentRate(context.Background(), "0000000", time.Now()); err == nil {
		t.Fatal("esperado erro para codigo_ibge 0000000")
	}
	if _, err := client.FetchLatestPaymentRate(context.Background(), "123", time.Now()); err == nil {
		t.Fatal("esperado erro para codigo_ibge invalido")
	}
	if _, err := client.FetchLatestPaymentRate(context.Background(), "3550308", time.Now()); err == nil || err.Error() != "sem despesas liquidadas no RREO" {
		t.Fatalf("esperado erro 'sem despesas liquidadas no RREO', obtido: %v", err)
	}
}
