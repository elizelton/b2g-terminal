package fiscal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCalculateScoreV1_DeterministicAndThreeRiskBands(t *testing.T) {
	now := time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC)
	items, err := LoadIndicadoresFixture("../../testdata/siconfi/indicadores_sample.json", now)
	if err != nil {
		t.Fatalf("LoadIndicadoresFixture erro: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("esperado 3 municipios na fixture, obtido=%d", len(items))
	}

	// Sao Paulo (CAPAG A, caixa forte, RAP baixo) -> BAIXO_RISCO
	sp1 := CalculateScoreV1(items[0], now)
	sp2 := CalculateScoreV1(items[0], now)
	if sp1.Score != sp2.Score {
		t.Fatalf("formula nao deterministica: %v != %v", sp1.Score, sp2.Score)
	}
	if sp1.FaixaRisco != FaixaBaixoRisco || sp1.Score < 85 {
		t.Fatalf("esperado SP BAIXO_RISCO (>=85), obtido: score=%.2f faixa=%s", sp1.Score, sp1.FaixaRisco)
	}
	if len(sp1.Fatores) != 4 {
		t.Fatalf("esperado 4 fatores explicaveis, obtido=%d", len(sp1.Fatores))
	}

	// Belo Horizonte (CAPAG B, RAP ~9%, LRF 49.2%) -> RISCO_MODERADO ou BAIXO_RISCO
	bh := CalculateScoreV1(items[1], now)
	if bh.Score <= 50 || bh.Score >= sp1.Score {
		t.Fatalf("esperado BH intermediario abaixo de SP, obtido: %.2f (SP=%.2f)", bh.Score, sp1.Score)
	}

	// Municipio Estresse Fiscal (CAPAG D, caixa negativo, RAP 24%, LRF 58.7%) -> ALTO_RISCO_CALOTE
	stress := CalculateScoreV1(items[2], now)
	if stress.FaixaRisco != FaixaAltoRiscoCalote || stress.Score >= 20 {
		t.Fatalf("esperado ALTO_RISCO_CALOTE (<20), obtido: score=%.2f faixa=%s", stress.Score, stress.FaixaRisco)
	}
}

func TestSICONFIClient_RetryOn503(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[{"exercicio":2026,"periodo":4,"cod_ibge":3550308,"uf":"SP","conta":"RCL","valor":92000000000}]}`))
	}))
	defer srv.Close()

	client := NewSICONFIClient(WithBaseURL(srv.URL), WithRateLimit(50, 5), WithRetry(2, 5*time.Millisecond))
	rows, err := client.FetchRREO(context.Background(), "3550308", 2026, 4)
	if err != nil {
		t.Fatalf("FetchRREO erro: %v", err)
	}
	if calls.Load() != 2 || len(rows) != 1 {
		t.Fatalf("esperado 2 chamadas e 1 linha, obtido calls=%d rows=%d", calls.Load(), len(rows))
	}
}
