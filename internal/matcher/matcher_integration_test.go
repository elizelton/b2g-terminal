//go:build integration

package matcher_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/api"
	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/fiscal"
	"github.com/elizelton/b2g-terminal/internal/matcher"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

func TestMatcherPipelineE2E_Catalog_Margin_FiscalRisk_AlertsMatch(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 1. Aplica migration 003 no Postgres
	pg, err := storage.NewPostgresStore(ctx, "postgres://b2g:b2g_dev_pass@127.0.0.1:5432/b2g?sslmode=disable")
	if err != nil {
		t.Fatalf("conectar postgres: %v", err)
	}
	defer pg.Close()

	mig, err := os.ReadFile("../../migrations/postgres/003_catalog_alerts.sql")
	if err != nil {
		t.Fatalf("ler migration 003 postgres: %v", err)
	}
	if err := pg.Exec(ctx, string(mig)); err != nil {
		t.Fatalf("aplicar migration 003 postgres: %v", err)
	}
	if err := pg.Exec(ctx, "TRUNCATE TABLE tenant_catalog_skus, opportunity_alerts"); err != nil {
		t.Fatalf("truncate catalog/alerts: %v", err)
	}

	// 2. Cadastra catalogo do tenant via API REST
	ts := httptest.NewServer(api.NewServer(nil, pg))
	defer ts.Close()

	catalogPayload, _ := json.Marshal([]storage.CatalogSKU{
		{
			SKUCode:         "DIP-500",
			CodigoCATMAT:    "267203",
			NCM:             "30049099",
			DescricaoNorm:   matcher.NormalizeDescription("Dipirona Sódica 500 mg Comprimido"),
			CustoUnitario:   0.16,
			MargemMinimaPct: 20.0,
			MinScoreFiscal:  50.0,
		},
	})
	resp, err := http.Post(ts.URL+"/api/v1/tenants/demo-farma/catalog", "application/json", bytes.NewReader(catalogPayload))
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("POST catalog falhou: err=%v status=%v", err, resp)
	}
	resp.Body.Close()

	skus, err := pg.ListCatalogSKUs(ctx, "demo-farma")
	if err != nil || len(skus) != 1 {
		t.Fatalf("ListCatalogSKUs inesperado: len=%d err=%v", len(skus), err)
	}

	// 3. Cruza 2 editais: SP (score 97.3 -> passa) vs Municipio Estresse (score 3.4 -> bloqueado!)
	now := time.Now().UTC()
	itemSP := matcher.OpportunityItem{
		NumeroControlePNCP: "46395000000139-1-000123/2026",
		NumeroItem:         1,
		UF:                 "SP",
		CodigoIBGE:         "3550308",
		CodigoCATMAT:       "267203",
		Descricao:          "DIPIRONA SODICA 500 MG COMPRIMIDO",
		PrecoReferencia:    0.25,
	}
	itemStress := matcher.OpportunityItem{
		NumeroControlePNCP: "99999999000199-1-000001/2026",
		NumeroItem:         1,
		UF:                 "BA",
		CodigoIBGE:         "2999999",
		CodigoCATMAT:       "267203",
		Descricao:          "DIPIRONA SODICA 500 MG COMPRIMIDO",
		PrecoReferencia:    0.25,
	}

	alertsSP := matcher.EvaluateOpportunities(itemSP, skus, matcher.OrganRiskSnapshot{ScoreFiscal: 97.3, FaixaRisco: fiscal.FaixaBaixoRisco}, now)
	alertsStress := matcher.EvaluateOpportunities(itemStress, skus, matcher.OrganRiskSnapshot{ScoreFiscal: 3.4, FaixaRisco: fiscal.FaixaAltoRiscoCalote}, now)
	if len(alertsSP) != 1 || len(alertsStress) != 0 {
		t.Fatalf("matching inesperado: SP=%d Stress=%d", len(alertsSP), len(alertsStress))
	}

	// 4. Persiste 2x no Postgres (prova idempotencia) e publica em alerts.match no Redpanda
	ins1, err := pg.InsertOpportunityAlertsBatch(ctx, alertsSP)
	if err != nil || ins1 != 1 {
		t.Fatalf("insert alert #1: ins=%d err=%v", ins1, err)
	}
	ins2, err := pg.InsertOpportunityAlertsBatch(ctx, alertsSP)
	if err != nil || ins2 != 0 {
		t.Fatalf("insert alert #2 deveria ignorar duplicado: ins=%d err=%v", ins2, err)
	}

	broker := "127.0.0.1:19092"
	topic := contracts.TopicAlertsMatch
	kclient, err := kgo.NewClient(
		kgo.SeedBrokers(broker),
		kgo.ConsumeTopics(topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		t.Fatalf("conectar redpanda: %v", err)
	}
	defer kclient.Close()

	admin := kadm.NewClient(kclient)
	_, _ = admin.CreateTopics(ctx, 1, 1, nil, topic)

	pub := matcher.NewAlertPublisher(kclient)
	if err := pub.PublishAlerts(ctx, alertsSP); err != nil {
		t.Fatalf("PublishAlerts erro: %v", err)
	}

	pollCtx, pollCancel := context.WithTimeout(ctx, 5*time.Second)
	defer pollCancel()
	if recs := kclient.PollFetches(pollCtx).Records(); len(recs) < 1 {
		t.Fatalf("esperado >=1 evento em %s", topic)
	}

	// 5. Consulta GET /api/v1/tenants/demo-farma/alerts
	resp2, err := http.Get(ts.URL + "/api/v1/tenants/demo-farma/alerts")
	if err != nil || resp2.StatusCode != http.StatusOK {
		t.Fatalf("GET alerts falhou: err=%v status=%v", err, resp2)
	}
	defer resp2.Body.Close()

	var alertsResp api.AlertsResponse
	if err := json.NewDecoder(resp2.Body).Decode(&alertsResp); err != nil {
		t.Fatalf("decode AlertsResponse: %v", err)
	}
	if alertsResp.Count != 1 || alertsResp.Alerts[0].MargemEstimadaPct < 35.0 || alertsResp.QueryMS > 50 {
		t.Fatalf("AlertsResponse inesperado: %+v", alertsResp)
	}

	t.Logf("[OK] Matcher E2E (3 Pilares) validado: 1 alerta qualificado SP (margem=%.1f%%, score=%.1f, %.2fms), estresse fiscal bloqueado",
		alertsResp.Alerts[0].MargemEstimadaPct, alertsResp.Alerts[0].ScoreFiscal, alertsResp.QueryMS)
}
