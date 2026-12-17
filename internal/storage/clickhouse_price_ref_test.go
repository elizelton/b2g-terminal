package storage

import (
	"context"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestComputeItemPriceReferences_CATMATPriorityOverText(t *testing.T) {
	items := []EditalItemRow{
		{
			NumeroItem:            1,
			CodigoCATMAT:          "445566",
			Descricao:             "Papel sulfite A4 75g branco",
			ValorUnitarioEstimado: 25.00,
		},
		{
			NumeroItem:            2,
			CodigoCATMAT:          "0", // tratado como sem CATMAT -> fallback textual
			Descricao:             "Bandeira oficial municipal poliester",
			ValorUnitarioEstimado: 150.00,
		},
	}

	candidates := []priceCandidateRow{
		// Mesmo CATMAT do item 1, mesmo com descricao bem diferente -> deve vencer por CATMAT
		{CodigoCATMAT: "445566", Descricao: "Resma papel branco", ValorUnitarioHomologado: 20.00, UF: "PR"},
		{CodigoCATMAT: "445566", Descricao: "Folha A4 alcalina", ValorUnitarioHomologado: 22.00, UF: "PR"},
		// Outro CATMAT mas texto identico ao item 1 -> ignorado porque CATMAT 445566 ja teve amostras
		{CodigoCATMAT: "999999", Descricao: "Papel sulfite A4 75g branco", ValorUnitarioHomologado: 50.00, UF: "PR"},
		// Historico para item 2 (sem CATMAT) -> fallback textual ("bandeira", "oficial", "poliester")
		{CodigoCATMAT: "", Descricao: "Bandeira oficial do Estado em poliester", ValorUnitarioHomologado: 120.00, UF: "PR"},
		{CodigoCATMAT: "111222", Descricao: "Confeccao de bandeira poliester oficial", ValorUnitarioHomologado: 140.00, UF: "SC"},
	}

	refs := ComputeItemPriceReferences(items, candidates)
	if len(refs) != 2 {
		t.Fatalf("esperado 2 referencias, obtido %d: %+v", len(refs), refs)
	}

	if refs[0].NumeroItem != 1 || refs[0].MatchSource != "catmat" || refs[0].SampleCount != 2 {
		t.Fatalf("esperado match catmat com 2 amostras no item 1, obtido %+v", refs[0])
	}
	if refs[0].Median != 21.00 {
		t.Fatalf("esperado mediana 21.00 no item 1, obtido %.2f", refs[0].Median)
	}
	if len(refs[0].MatchedTerms) != 0 {
		t.Fatalf("match catmat nao deve preencher matched_terms, obtido %+v", refs[0].MatchedTerms)
	}

	if refs[1].NumeroItem != 2 || refs[1].MatchSource != "text_similarity" || refs[1].SampleCount != 2 {
		t.Fatalf("esperado match text_similarity com 2 amostras no item 2, obtido %+v", refs[1])
	}
	if refs[1].Median != 130.00 {
		t.Fatalf("esperado mediana 130.00 no item 2, obtido %.2f", refs[1].Median)
	}
	if len(refs[1].MatchedTerms) < 2 || len(refs[1].MatchedTerms) > 4 {
		t.Fatalf("matched_terms inesperado: %+v", refs[1].MatchedTerms)
	}
}

func TestComputeItemPriceReferences_TextSimilaritySingleTokenAndEmpty(t *testing.T) {
	items := []EditalItemRow{
		{
			NumeroItem:            1,
			Descricao:             "Item 01", // sem tokens significativos (len < 4 / stopword)
			ValorUnitarioEstimado: 100.00,
		},
		{
			NumeroItem:            2,
			Descricao:             "Estetoscopio", // apenas 1 token -> minOverlap = 1
			ValorUnitarioEstimado: 200.00,
		},
		{
			NumeroItem:            3,
			Descricao:             "Bandeira oficial municipal poliester bordada dupla face",
			ValorUnitarioEstimado: 180.00,
		},
	}

	candidates := []priceCandidateRow{
		{Descricao: "Estetoscopio adulto cardiologico", ValorUnitarioHomologado: 180.00},
		{Descricao: "Bandeira oficial confeccionada em poliester bordada dupla face reforçada", ValorUnitarioHomologado: 160.00},
		{Descricao: "Cadeira giratoria escritorio", ValorUnitarioHomologado: 500.00},
	}

	refs := ComputeItemPriceReferences(items, candidates)
	if len(refs) != 2 {
		t.Fatalf("esperado 2 referencias (item 1 ignorado), obtido %d: %+v", len(refs), refs)
	}

	if refs[0].NumeroItem != 2 || refs[0].MatchSource != "text_similarity" || refs[0].SampleCount != 1 {
		t.Fatalf("esperado fallback single-token no item 2, obtido %+v", refs[0])
	}
	if refs[1].NumeroItem != 3 || len(refs[1].MatchedTerms) > 4 {
		t.Fatalf("esperado no maximo 4 matched_terms no item 3, obtido %+v", refs[1].MatchedTerms)
	}
}

func TestComputeItemPriceReferences_OutlierFilter(t *testing.T) {
	items := []EditalItemRow{
		{
			NumeroItem:            1,
			CodigoCATMAT:          "500100",
			Descricao:             "Caneta esferografica azul",
			ValorUnitarioEstimado: 2.00, // faixa valida: [0.20, 10.00]
		},
		{
			NumeroItem:            2,
			Descricao:             "Bandeira oficial poliester",
			ValorUnitarioEstimado: 100.00, // faixa valida: [10.00, 500.00]
		},
	}

	candidates := []priceCandidateRow{
		// CATMAT: inclui caixa fechada 10x+ acima (R$ 50.00) e centavo irrisorio 10x+ abaixo (R$ 0.10)
		{CodigoCATMAT: "500100", Descricao: "Caneta unidade", ValorUnitarioHomologado: 1.50},
		{CodigoCATMAT: "500100", Descricao: "Caneta unidade", ValorUnitarioHomologado: 1.80},
		{CodigoCATMAT: "500100", Descricao: "Caneta caixa c/ 50", ValorUnitarioHomologado: 50.00},
		{CodigoCATMAT: "500100", Descricao: "Caneta erro digitacao", ValorUnitarioHomologado: 0.10},
		// Texto: inclui lote 12x acima (R$ 1200.00) e R$ 5.00 abaixo de 0.1x
		{Descricao: "Bandeira oficial poliester lote 10un", ValorUnitarioHomologado: 1200.00},
		{Descricao: "Bandeira oficial poliester miniatura", ValorUnitarioHomologado: 5.00},
		{Descricao: "Bandeira oficial poliester padrao", ValorUnitarioHomologado: 85.00},
		{Descricao: "Bandeira oficial poliester mastreada", ValorUnitarioHomologado: 95.00},
	}

	refs := ComputeItemPriceReferences(items, candidates)
	if len(refs) != 2 {
		t.Fatalf("esperado 2 referencias, obtido %d: %+v", len(refs), refs)
	}

	if refs[0].SampleCount != 2 || refs[0].MinPrice != 1.50 || refs[0].MaxPrice != 1.80 {
		t.Fatalf("outliers deveriam ter sido filtrados no item 1: %+v", refs[0])
	}
	if refs[1].SampleCount != 2 || refs[1].MinPrice != 85.00 || refs[1].MaxPrice != 95.00 {
		t.Fatalf("outliers deveriam ter sido filtrados no item 2: %+v", refs[1])
	}
}

func TestComputeItemPriceReferences_PercentilesAndDelta(t *testing.T) {
	items := []EditalItemRow{
		{
			NumeroItem:            1,
			CodigoCATMAT:          "777",
			Descricao:             "Luva procedimento",
			ValorUnitarioEstimado: 50.00,
		},
		{
			NumeroItem:            2,
			CodigoCATMAT:          "888",
			Descricao:             "Mascara cirurgica",
			ValorUnitarioEstimado: 0, // sem estimado -> delta 0
		},
	}

	// Amostras ordenadas para item 1: [10.12, 20.34, 30.56, 40.78]
	// pos(0.25) = 0.75 -> 10.12 + 0.75*(20.34-10.12) = 17.785 -> 17.79
	// pos(0.50) = 1.50 -> 20.34 + 0.50*(30.56-20.34) = 25.45
	// pos(0.75) = 2.25 -> 30.56 + 0.25*(40.78-30.56) = 33.115 -> 33.12
	// delta = ((50.00 - 25.45) / 50.00) * 100 = 49.1%
	candidates := []priceCandidateRow{
		{CodigoCATMAT: "777", ValorUnitarioHomologado: 40.78},
		{CodigoCATMAT: "777", ValorUnitarioHomologado: 10.12},
		{CodigoCATMAT: "777", ValorUnitarioHomologado: 30.56},
		{CodigoCATMAT: "777", ValorUnitarioHomologado: 20.34},
		{CodigoCATMAT: "888", ValorUnitarioHomologado: 12.00},
		{CodigoCATMAT: "888", ValorUnitarioHomologado: 18.00},
		{CodigoCATMAT: "888", ValorUnitarioHomologado: 24.00},
	}

	refs := ComputeItemPriceReferences(items, candidates)
	if len(refs) != 2 {
		t.Fatalf("esperado 2 referencias, obtido %d", len(refs))
	}

	r1 := refs[0]
	if r1.SampleCount != 4 || r1.MinPrice != 10.12 || r1.MaxPrice != 40.78 {
		t.Fatalf("min/max/count incorretos: %+v", r1)
	}
	if math.Abs(r1.P25-17.79) > 0.001 || math.Abs(r1.Median-25.45) > 0.001 || math.Abs(r1.P75-33.12) > 0.001 {
		t.Fatalf("percentis incorretos: p25=%.2f median=%.2f p75=%.2f", r1.P25, r1.Median, r1.P75)
	}
	if math.Abs(r1.DeltaVsEstimatedPct-49.1) > 0.001 {
		t.Fatalf("delta esperado 49.1, obtido %.2f", r1.DeltaVsEstimatedPct)
	}

	r2 := refs[1]
	if r2.P25 != 15.00 || r2.Median != 18.00 || r2.P75 != 21.00 || r2.DeltaVsEstimatedPct != 0 {
		t.Fatalf("metricas item 2 incorretas: %+v", r2)
	}
}

func TestClickHouseStore_QueryItemPriceReferencesAndSearchByText(t *testing.T) {
	var capturedSQL string
	chSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		capturedSQL = string(body)
		_, _ = w.Write([]byte(
			`{"codigo_catmat":"","descricao":"Bandeira oficial do municipio em poliester","unidade_medida":"UN","valor_unitario_homologado":110.5,"uf":"PR"}` + "\n" +
				`{"codigo_catmat":"","descricao":"Bandeira oficial poliester dupla face","unidade_medida":"UN","valor_unitario_homologado":130.5,"uf":"PR"}` + "\n",
		))
	}))
	defer chSrv.Close()

	store := NewClickHouseStore(chSrv.URL, "b2g", "default", "")
	ref, err := store.SearchPriceByText(context.Background(), "Bandeira oficial municipal poliester", "pr")
	if err != nil {
		t.Fatalf("SearchPriceByText erro: %v", err)
	}
	if !strings.Contains(capturedSQL, "FROM pncp_itens_resultados FINAL") ||
		!strings.Contains(capturedSQL, "uf = 'PR'") ||
		!strings.Contains(capturedSQL, "LIMIT 2000") {
		t.Fatalf("SQL inesperado: %s", capturedSQL)
	}
	if ref == nil {
		t.Fatal("esperado referencia nao-nula")
	}
	if ref.MatchSource != "text_similarity" || ref.SampleCount != 2 || ref.Median != 120.50 {
		t.Fatalf("referencia inesperada: %+v", ref)
	}

	emptyRefs, err := store.QueryItemPriceReferences(context.Background(), "PR", nil)
	if err != nil || emptyRefs != nil {
		t.Fatalf("esperado nil, nil para items vazios; obtido refs=%+v err=%v", emptyRefs, err)
	}
}
