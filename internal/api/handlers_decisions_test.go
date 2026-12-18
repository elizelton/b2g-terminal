package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateDecisionUpsertRequest(t *testing.T) {
	tests := []struct {
		name    string
		req     DecisionUpsertRequest
		pathNC  string
		wantNC  string
		wantErr string
	}{
		{
			name: "valido_com_simulation_e_checklist",
			req: DecisionUpsertRequest{
				NumeroControlePNCP: "76175884000187-1-000042/2026",
				Status:             "bidding",
				TargetBidValue:     150000,
				Notes:              "Margem conferida",
				Simulation:         json.RawMessage(`{"cost":100000,"margin_pct":15}`),
				Checklist:          json.RawMessage(`[{"id":"cnd","label":"CND Federal","done":true}]`),
			},
			wantNC: "76175884000187-1-000042/2026",
		},
		{
			name: "valido_sem_simulation_e_checklist",
			req: DecisionUpsertRequest{
				Status: "watching",
			},
			pathNC: "76175884000187-1-000042%2F2026",
			wantNC: "76175884000187-1-000042/2026",
		},
		{
			name: "erro_sem_numero_controle",
			req: DecisionUpsertRequest{
				Status: "watching",
			},
			wantErr: "numero_controle_pncp obrigatorio",
		},
		{
			name: "erro_status_invalido",
			req: DecisionUpsertRequest{
				NumeroControlePNCP: "nc-1",
				Status:             "archived",
			},
			wantErr: "status invalido",
		},
		{
			name: "erro_simulation_json_invalido",
			req: DecisionUpsertRequest{
				NumeroControlePNCP: "nc-1",
				Status:             "bidding",
				Simulation:         json.RawMessage(`{"cost":`),
			},
			wantErr: "simulation deve ser um JSON valido",
		},
		{
			name: "erro_checklist_json_invalido",
			req: DecisionUpsertRequest{
				NumeroControlePNCP: "nc-1",
				Status:             "bidding",
				Checklist:          json.RawMessage(`[{"id":1`),
			},
			wantErr: "checklist deve ser um JSON valido",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotNC, errMsg := validateDecisionUpsertRequest(tc.req, tc.pathNC)
			if tc.wantErr != "" {
				if !strings.Contains(errMsg, tc.wantErr) {
					t.Fatalf("esperado erro contendo %q, obtido %q", tc.wantErr, errMsg)
				}
				return
			}
			if errMsg != "" {
				t.Fatalf("erro inesperado: %s", errMsg)
			}
			if gotNC != tc.wantNC {
				t.Fatalf("esperado nc=%q, obtido %q", tc.wantNC, gotNC)
			}
		})
	}
}

func TestHandlePutTenantDecision_Validation(t *testing.T) {
	srv := NewServer(nil, nil)

	t.Run("rejeita_json_malformado_400", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodPut,
			"/api/v1/tenants/tenant-1/decisions",
			strings.NewReader(`{"numero_controle_pncp":"nc-1","status":"bidding","simulation":{invalido}`),
		)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("esperado 400, obtido %d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("aceita_payload_valido_com_simulation_e_checklist_e_chega_ao_store_503", func(t *testing.T) {
		body := `{
			"numero_controle_pncp": "nc-1",
			"status": "bidding",
			"target_bid_value": 120000,
			"notes": "Pronto para lance",
			"simulation": {"cost": 90000, "tax_pct": 12},
			"checklist": [{"id": "fgts", "label": "CRF FGTS", "done": true}]
		}`
		req := httptest.NewRequest(http.MethodPut, "/api/v1/tenants/tenant-1/decisions", strings.NewReader(body))
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("esperado 503 sem postgres apos validacao ok, obtido %d body=%s", rec.Code, rec.Body.String())
		}
	})
}
