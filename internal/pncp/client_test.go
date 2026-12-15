package pncp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientFetchContratacoes_WithRetryAndFixture(t *testing.T) {
	fixture, err := os.ReadFile("../../testdata/pncp/contratacoes_sample.json")
	if err != nil {
		t.Fatalf("erro ao ler fixture pncp: %v", err)
	}

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("rate limited"))
			return
		}
		if n == 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("gov api unavailable"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(fixture)
	}))
	defer srv.Close()

	client := NewClient(
		WithBaseURL(srv.URL),
		WithRateLimit(100, 10),
		WithRetry(3, 10*time.Millisecond),
	)

	page, err := client.FetchContratacoes(context.Background(), FetchParams{
		DataInicial: "20261210",
		DataFinal:   "20261210",
		Modalidade:  6,
		Pagina:      1,
	})
	if err != nil {
		t.Fatalf("esperado sucesso apos retries, erro: %v", err)
	}
	if calls.Load() != 3 {
		t.Fatalf("esperado 3 tentativas (429 -> 503 -> 200), obtido=%d", calls.Load())
	}
	if len(page.Data) != 2 {
		t.Fatalf("esperado 2 contratacoes na fixture, obtido=%d", len(page.Data))
	}

	norm, err := page.Data[0].Normalize(time.Now().UTC())
	if err != nil {
		t.Fatalf("erro ao normalizar primeira contratacao: %v", err)
	}
	if norm.OrgaoCNPJ != "46395000000139" || norm.CodigoIBGE != "3550308" || norm.UF != "SP" {
		t.Fatalf("chaves canonicas inesperadas: %+v", norm)
	}
}

func TestNormalize_InvalidPayloadReturnsErrorForDLQ(t *testing.T) {
	bad := ContratacaoRaw{
		NumeroControlePNCP: "bad-1",
		OrgaoEntidade:      OrgaoEntidade{CNPJ: "123"},
		DataPublicacaoPNCP: "2026-12-10T10:00:00",
	}
	if _, err := bad.Normalize(time.Now().UTC()); err == nil {
		t.Fatal("esperado erro de normalizacao para CNPJ invalido")
	}
}
