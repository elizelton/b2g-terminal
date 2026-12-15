package matcher

import (
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/fiscal"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

func TestNormalizeDescription(t *testing.T) {
	got := NormalizeDescription("Dipirona Sódica 500 mg - Comprimido (0,9%)")
	want := "DIPIRONA SODICA 500MG COMPRIMIDO 0.9%"
	if got != want {
		t.Fatalf("esperado %q, obtido %q", want, got)
	}
}

func TestEvaluateOpportunities_FiltersByMarginAndFiscalRisk(t *testing.T) {
	now := time.Now().UTC()
	skus := []storage.CatalogSKU{
		{
			TenantID:        "demo-farma",
			SKUCode:         "DIP-500",
			CodigoCATMAT:    "267203",
			DescricaoNorm:   "DIPIRONA SODICA 500MG COMPRIMIDO",
			CustoUnitario:   0.16,
			MargemMinimaPct: 20.0,
			MinScoreFiscal:  50.0,
		},
	}

	itemSP := OpportunityItem{
		NumeroControlePNCP: "46395000000139-1-000123/2026",
		NumeroItem:         1,
		UF:                 "SP",
		CodigoIBGE:         "3550308",
		CodigoCATMAT:       "267203",
		Descricao:          "Dipirona Sódica 500 mg comprimido",
		PrecoReferencia:    0.25, // margem = (0.25-0.16)/0.25 = 36%
	}

	t.Run("match_aprovado_em_municipio_saudavel", func(t *testing.T) {
		alerts := EvaluateOpportunities(itemSP, skus, OrganRiskSnapshot{ScoreFiscal: 97.3, FaixaRisco: fiscal.FaixaBaixoRisco}, now)
		if len(alerts) != 1 {
			t.Fatalf("esperado 1 alerta qualificado, obtido=%d", len(alerts))
		}
		if alerts[0].MargemEstimadaPct < 35.9 || alerts[0].MotivoMatch != "CATMAT_EXATO:267203" {
			t.Fatalf("alerta inesperado: %+v", alerts[0])
		}
	})

	t.Run("bloqueado_por_risco_de_calote", func(t *testing.T) {
		alerts := EvaluateOpportunities(itemSP, skus, OrganRiskSnapshot{ScoreFiscal: 3.4, FaixaRisco: fiscal.FaixaAltoRiscoCalote}, now)
		if len(alerts) != 0 {
			t.Fatalf("esperado 0 alertas em municipio de alto risco de calote, obtido=%d", len(alerts))
		}
	})

	t.Run("bloqueado_por_margem_insuficiente", func(t *testing.T) {
		lowPrice := itemSP
		lowPrice.PrecoReferencia = 0.17 // margem ~5.8% < 20%
		alerts := EvaluateOpportunities(lowPrice, skus, OrganRiskSnapshot{ScoreFiscal: 97.3, FaixaRisco: fiscal.FaixaBaixoRisco}, now)
		if len(alerts) != 0 {
			t.Fatalf("esperado 0 alertas para margem baixa, obtido=%d", len(alerts))
		}
	})

	t.Run("match_por_texto_normalizado_sem_catmat", func(t *testing.T) {
		noCatmat := itemSP
		noCatmat.CodigoCATMAT = ""
		alerts := EvaluateOpportunities(noCatmat, skus, OrganRiskSnapshot{ScoreFiscal: 97.3, FaixaRisco: fiscal.FaixaBaixoRisco}, now)
		if len(alerts) != 1 {
			t.Fatalf("esperado 1 alerta por texto normalizado, obtido=%d", len(alerts))
		}
	})
}
