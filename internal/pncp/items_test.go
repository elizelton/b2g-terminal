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

func TestClassifyItemBenefit(t *testing.T) {
	tests := []struct {
		name         string
		item         ItemRaw
		wantLabel    string
		wantExcl     uint8
		wantCota     uint8
	}{
		{
			name:      "exclusivo_por_texto",
			item:      ItemRaw{TipoBeneficioNome: "  Participação exclusiva para ME/EPP  "},
			wantLabel: "Participação exclusiva para ME/EPP",
			wantExcl:  1,
			wantCota:  0,
		},
		{
			name:      "exclusivo_por_tipo_sem_nome",
			item:      ItemRaw{TipoBeneficio: 1},
			wantLabel: "Participação exclusiva para ME/EPP",
			wantExcl:  1,
			wantCota:  0,
		},
		{
			name:      "exclusivo_por_flag_microempresa",
			item:      ItemRaw{BeneficioMicroEmpresa: true},
			wantLabel: "Participação exclusiva para ME/EPP",
			wantExcl:  1,
			wantCota:  0,
		},
		{
			name:      "cota_reservada_por_texto",
			item:      ItemRaw{TipoBeneficioNome: "Cota reservada 25%"},
			wantLabel: "Cota reservada 25%",
			wantExcl:  0,
			wantCota:  1,
		},
		{
			name:      "cota_reservada_por_tipo_sem_nome",
			item:      ItemRaw{TipoBeneficio: 3},
			wantLabel: "Cota reservada para ME/EPP",
			wantExcl:  0,
			wantCota:  1,
		},
		{
			name:      "exclusivo_precede_cota",
			item:      ItemRaw{TipoBeneficio: 1, TipoBeneficioNome: "Cota exclusiva ME/EPP"},
			wantLabel: "Cota exclusiva ME/EPP",
			wantExcl:  1,
			wantCota:  0,
		},
		{
			name:      "ampla_concorrencia",
			item:      ItemRaw{TipoBeneficio: 5, TipoBeneficioNome: "Não se aplica"},
			wantLabel: "Não se aplica",
			wantExcl:  0,
			wantCota:  0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			label, excl, cota := ClassifyItemBenefit(tc.item)
			if label != tc.wantLabel || excl != tc.wantExcl || cota != tc.wantCota {
				t.Fatalf("ClassifyItemBenefit(%+v) = (%q, %d, %d), esperado (%q, %d, %d)",
					tc.item, label, excl, cota, tc.wantLabel, tc.wantExcl, tc.wantCota)
			}
		})
	}
}
