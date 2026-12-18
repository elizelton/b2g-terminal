package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestQueryRegionalOverview_SQLFiltersAndDeduplication(t *testing.T) {
	var mu sync.Mutex
	var capturedSQL []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		q := string(body)
		mu.Lock()
		capturedSQL = append(capturedSQL, q)
		mu.Unlock()

		if strings.Contains(q, "FROM (") && strings.Contains(q, "FROM pncp_contratacoes FINAL") {
			// Emula retorno duplicado para validar defesa em profundidade em Go
			_, _ = fmt.Fprintln(w, `{"numero_controle_pncp":"76175884000187-1-000001/2026","orgao_cnpj":"76175884000187","uf":"PR","codigo_ibge":"4119905","modalidade_nome":"Pregão - Eletrônico","objeto_compra":"Aquisição de medicamentos","valor_total_estimado":50000,"valor_total_homologado":0,"data_publicacao":"2026-03-01 00:00:00"}`)
			_, _ = fmt.Fprintln(w, `{"numero_controle_pncp":"76175884000187-1-000001/2026","orgao_cnpj":"76175884000187","uf":"PR","codigo_ibge":"4119905","modalidade_nome":"Pregão - Eletrônico","objeto_compra":"Aquisição de medicamentos","valor_total_estimado":50000,"valor_total_homologado":0,"data_publicacao":"2026-03-01 00:00:00"}`)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	store := NewClickHouseStore(srv.URL, "b2g", "b2g", "pass")

	res, err := store.QueryRegionalOverview(context.Background(), RegionalOverviewParams{
		UF:                     "PR",
		IBGECodes:              []string{"4119905"},
		IncludeInexigibilidade: false,
		MaxValue:               80000,
		Limit:                  10,
	})
	if err != nil {
		t.Fatalf("QueryRegionalOverview erro: %v", err)
	}
	if res.KPIs.TotalEditais != 1 || len(res.Tenders) != 1 {
		t.Fatalf("esperado 1 edital apos deduplicacao Go, obtido kpis=%+v tenders=%d", res.KPIs, len(res.Tenders))
	}

	mu.Lock()
	sql := capturedSQL[0]
	mu.Unlock()
	if !strings.Contains(sql, "positionCaseInsensitiveUTF8(modalidade_nome, 'inexigibilidade') = 0") {
		t.Fatalf("esperado filtro anti-inexigibilidade no SQL: %s", sql)
	}
	if !strings.Contains(sql, "valor_total_estimado > 0 AND valor_total_estimado <= 80000.00") {
		t.Fatalf("esperado filtro MaxValue no SQL: %s", sql)
	}
	if !strings.Contains(sql, "ORDER BY ingested_at DESC") || !strings.Contains(sql, "LIMIT 1 BY numero_controle_pncp") {
		t.Fatalf("esperado deduplicacao por numero_controle_pncp na subquery: %s", sql)
	}

	// Quando IncludeInexigibilidade=true e MaxValue=0, nenhum dos dois filtros deve ser aplicado
	mu.Lock()
	capturedSQL = nil
	mu.Unlock()
	_, err = store.QueryRegionalOverview(context.Background(), RegionalOverviewParams{
		UF:                     "PR",
		IncludeInexigibilidade: true,
	})
	if err != nil {
		t.Fatalf("QueryRegionalOverview include_inexigibilidade=true erro: %v", err)
	}
	mu.Lock()
	sql2 := capturedSQL[0]
	mu.Unlock()
	if strings.Contains(sql2, "inexigibilidade") {
		t.Fatalf("nao deveria filtrar inexigibilidade quando IncludeInexigibilidade=true: %s", sql2)
	}
	if strings.Contains(sql2, "valor_total_estimado <=") {
		t.Fatalf("nao deveria filtrar MaxValue quando MaxValue<=0: %s", sql2)
	}
}

func TestClickHouseDossier_DeduplicationQueries(t *testing.T) {
	var mu sync.Mutex
	var queries []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		q := string(body)
		mu.Lock()
		queries = append(queries, q)
		mu.Unlock()

		switch {
		case strings.Contains(q, "WHERE numero_controle_pncp ="):
			_, _ = fmt.Fprintln(w, `{"numero_controle_pncp":"76175884000187-1-000001/2026","orgao_cnpj":"76175884000187","uf":"PR","codigo_ibge":"4119905","objeto_compra":"Medicamentos","valor_total_estimado":1000,"valor_total_homologado":0,"data_publicacao":"2026-03-01"}`)
		case strings.Contains(q, "AS total_editais"):
			_, _ = fmt.Fprintln(w, `{"total_editais":"1","volume_estimado_total":1000,"volume_homologado_total":0}`)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	store := NewClickHouseStore(srv.URL, "b2g", "b2g", "pass")

	if _, err := store.QueryTenderByNumeroControle(context.Background(), "76175884000187-1-000001/2026"); err != nil {
		t.Fatalf("QueryTenderByNumeroControle erro: %v", err)
	}
	if _, err := store.QueryOrganHistoryMatched(context.Background(), "76175884000187", "PR", WinnerFilterCriteria{Nicho: "saude"}); err != nil {
		t.Fatalf("QueryOrganHistoryMatched erro: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(queries) < 2 {
		t.Fatalf("esperado ao menos 2 queries, obtido %d", len(queries))
	}
	if !strings.Contains(queries[0], "ORDER BY ingested_at DESC") || !strings.Contains(queries[0], "LIMIT 1") {
		t.Fatalf("QueryTenderByNumeroControle deveria ordenar por ingested_at DESC LIMIT 1: %s", queries[0])
	}
	if !strings.Contains(queries[1], "LIMIT 1 BY numero_controle_pncp") || !strings.Contains(queries[1], "ORDER BY ingested_at DESC") {
		t.Fatalf("QueryOrganHistoryMatched deveria deduplicar pncp_contratacoes via LIMIT 1 BY numero_controle_pncp: %s", queries[1])
	}
}

func TestQueryEditalBenefitSummaries_AndApplyTenderBenefit(t *testing.T) {
	var capturedSQL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		capturedSQL = string(body)
		_, _ = fmt.Fprintln(w, `{"numero_controle_pncp":"nc-1","total_itens":"12","me_epp_exclusivo_itens":4,"cota_reservada_itens":1,"has_orcamento_sigiloso":1,"me_epp_avg_item_value":3450.75}`)
	}))
	defer srv.Close()

	store := NewClickHouseStore(srv.URL, "b2g", "b2g", "pass")
	summaries, err := store.QueryEditalBenefitSummaries(context.Background(), []string{"nc-1"})
	if err != nil {
		t.Fatalf("QueryEditalBenefitSummaries erro: %v", err)
	}
	if !strings.Contains(capturedSQL, "toInt64(count()) AS total_itens") {
		t.Fatalf("esperado toInt64(count()) AS total_itens na query SQL: %s", capturedSQL)
	}
	if !strings.Contains(capturedSQL, "AS me_epp_avg_item_value") {
		t.Fatalf("esperado me_epp_avg_item_value na query SQL: %s", capturedSQL)
	}

	sum, ok := summaries["nc-1"]
	if !ok {
		t.Fatalf("resumo nc-1 nao retornado")
	}
	if sum.TotalItens != 12 || sum.MEEPPExclusivoItens != 4 || sum.CotaReservadaItens != 1 || !sum.HasOrcamentoSigiloso || sum.MEEPPAvgItemValue != 3450.75 {
		t.Fatalf("EditalBenefitSummary inesperado: %+v", sum)
	}

	var row RegionalTenderRow
	ApplyTenderBenefit(&row, sum)
	if row.TotalItens != 12 || row.MEEPPAvgItemValue != 3450.75 || !row.HasMEEPPBenefit || row.MEEPPBenefitLabel != "Exclusivo ME/EPP" {
		t.Fatalf("ApplyTenderBenefit nao populou campos esperados: %+v", row)
	}
}
