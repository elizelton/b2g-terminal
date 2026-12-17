package enrichment

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestCNPJClient_Lookup_BrasilAPISuccess(t *testing.T) {
	var minhaCalled atomic.Int32

	brasilSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/cnpj/v1/11222333000181" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"razao_social": "  DISTRIBUIDORA FARMA LTDA  ",
			"porte": "EPP",
			"municipio": "Ponta Grossa",
			"uf": "pr",
			"capital_social": 250000.5,
			"data_inicio_atividade": "2018-04-12",
			"cnae_fiscal_descricao": "Comércio atacadista de medicamentos",
			"descricao_situacao_cadastral": "ATIVA",
			"qsa": [
				{"nome_socio": "  Maria Silva  "},
				{"nome_socio": "MARIA SILVA"},
				{"nome_socio": ""},
				{"nome_socio": "Joao   Souza"}
			]
		}`))
	}))
	defer brasilSrv.Close()

	minhaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		minhaCalled.Add(1)
		http.Error(w, "should not be called", http.StatusInternalServerError)
	}))
	defer minhaSrv.Close()

	client := NewCNPJClientWithBases(brasilSrv.URL, minhaSrv.URL, brasilSrv.Client())
	prof, err := client.Lookup(context.Background(), "11.222.333/0001-81")
	if err != nil {
		t.Fatalf("Lookup retornou erro inesperado: %v", err)
	}
	if minhaCalled.Load() != 0 {
		t.Fatalf("Minha Receita nao deveria ser chamada quando BrasilAPI responde 200")
	}

	if prof.CNPJ != "11222333000181" ||
		prof.RazaoSocial != "DISTRIBUIDORA FARMA LTDA" ||
		prof.Porte != "EPP" ||
		prof.Municipio != "PONTA GROSSA" ||
		prof.UF != "PR" ||
		prof.CapitalSocial != 250000.5 ||
		prof.DataInicioAtividade != "2018-04-12" ||
		prof.CNAEPrincipal != "Comércio atacadista de medicamentos" ||
		prof.SituacaoCadastral != "ATIVA" ||
		prof.Source != "brasilapi" {
		t.Fatalf("perfil inesperado: %+v", prof)
	}
	wantSocios := []string{"MARIA SILVA", "JOAO SOUZA"}
	if !reflect.DeepEqual(prof.Socios, wantSocios) {
		t.Fatalf("socios inesperados: got=%v want=%v", prof.Socios, wantSocios)
	}
}

func TestCNPJClient_Lookup_FallbackMinhaReceita(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError} {
		brasilSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))

		minhaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/33444555000103" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"razao_social": "SAUDE SUL MEDICAMENTOS",
				"porte": "ME",
				"municipio": "curitiba",
				"uf": "pr",
				"capital_social": 100000,
				"data_inicio_atividade": "2020-01-10",
				"cnae_fiscal_descricao": "Produtos hospitalares",
				"descricao_situacao_cadastral": "ATIVA",
				"qsa": [{"nome_socio": "CARLOS PEREIRA"}]
			}`))
		}))

		client := NewCNPJClientWithBases(brasilSrv.URL, minhaSrv.URL, nil)
		prof, err := client.Lookup(context.Background(), "33444555000103")
		brasilSrv.Close()
		minhaSrv.Close()

		if err != nil {
			t.Fatalf("status=%d fallback falhou: %v", status, err)
		}
		if prof.Source != "minhareceita" || prof.Municipio != "CURITIBA" || prof.UF != "PR" {
			t.Fatalf("status=%d perfil fallback inesperado: %+v", status, prof)
		}
		if !reflect.DeepEqual(prof.Socios, []string{"CARLOS PEREIRA"}) {
			t.Fatalf("status=%d socios fallback inesperados: %v", status, prof.Socios)
		}
	}
}

func TestCNPJClient_Lookup_InvalidOrAllFail(t *testing.T) {
	client := NewCNPJClientWithBases("http://127.0.0.1:1", "http://127.0.0.1:1", nil)
	if _, err := client.Lookup(context.Background(), "123"); err == nil {
		t.Fatalf("esperado erro para CNPJ invalido")
	}

	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer failSrv.Close()

	client2 := NewCNPJClientWithBases(failSrv.URL, failSrv.URL, failSrv.Client())
	if _, err := client2.Lookup(context.Background(), "11222333000181"); err == nil {
		t.Fatalf("esperado erro quando ambas as APIs falham")
	}
}

func TestClassifyProximity(t *testing.T) {
	cases := []struct {
		name      string
		supMun    string
		supUF     string
		tenMun    string
		tenUF     string
		wantLevel string
		wantLabel string
	}{
		{
			name:      "unknown when supplier UF empty",
			supMun:    "Ponta Grossa",
			supUF:     "",
			tenMun:    "Ponta Grossa",
			tenUF:     "PR",
			wantLevel: "unknown",
			wantLabel: "",
		},
		{
			name:      "local exact with accents CARAMBEÍ vs CARAMBEI",
			supMun:    "CARAMBEÍ",
			supUF:     "PR",
			tenMun:    "Carambei",
			tenUF:     "pr",
			wantLevel: "local",
			wantLabel: "Local (mesmo município)",
		},
		{
			name:      "same state different municipality",
			supMun:    "CURITIBA",
			supUF:     "PR",
			tenMun:    "Ponta Grossa",
			tenUF:     "PR",
			wantLevel: "same_state",
			wantLabel: "Mesmo estado (CURITIBA/PR)",
		},
		{
			name:      "other state",
			supMun:    "SAO PAULO",
			supUF:     "SP",
			tenMun:    "Ponta Grossa",
			tenUF:     "PR",
			wantLevel: "other_state",
			wantLabel: "Outro estado (SAO PAULO/SP)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			level, label := ClassifyProximity(tc.supMun, tc.supUF, tc.tenMun, tc.tenUF)
			if level != tc.wantLevel || label != tc.wantLabel {
				t.Fatalf("got (%q, %q), want (%q, %q)", level, label, tc.wantLevel, tc.wantLabel)
			}
		})
	}
}

func TestDetectSharedPartners(t *testing.T) {
	profiles := []SupplierProfile{
		{
			CNPJ:   "33444555000103",
			Socios: []string{"ZECA PAGODINHO", "ANA CLARA", "ABC"},
		},
		{
			CNPJ:   "11222333000181",
			Socios: []string{"ana clara", "SOCIO EXCLUSIVO", "CARLOS ALBERTO", "ABC"},
		},
		{
			CNPJ:   "22333444000199",
			Socios: []string{"ZECA PAGODINHO", "CARLOS ALBERTO"},
		},
	}

	byCNPJ, alerts := DetectSharedPartners(profiles)

	wantAlerts := []SharedPartnerInfo{
		{PartnerName: "ANA CLARA", CNPJs: []string{"11222333000181", "33444555000103"}},
		{PartnerName: "CARLOS ALBERTO", CNPJs: []string{"11222333000181", "22333444000199"}},
		{PartnerName: "ZECA PAGODINHO", CNPJs: []string{"22333444000199", "33444555000103"}},
	}
	if !reflect.DeepEqual(alerts, wantAlerts) {
		t.Fatalf("alerts inesperados:\ngot:  %+v\nwant: %+v", alerts, wantAlerts)
	}

	if !reflect.DeepEqual(byCNPJ["11222333000181"], []string{"ANA CLARA", "CARLOS ALBERTO"}) {
		t.Fatalf("byCNPJ 11222333000181 inesperado: %v", byCNPJ["11222333000181"])
	}
	if !reflect.DeepEqual(byCNPJ["22333444000199"], []string{"CARLOS ALBERTO", "ZECA PAGODINHO"}) {
		t.Fatalf("byCNPJ 22333444000199 inesperado: %v", byCNPJ["22333444000199"])
	}
	if !reflect.DeepEqual(byCNPJ["33444555000103"], []string{"ANA CLARA", "ZECA PAGODINHO"}) {
		t.Fatalf("byCNPJ 33444555000103 inesperado: %v", byCNPJ["33444555000103"])
	}
}

func TestScoreCNAECompatibility(t *testing.T) {
	spinObj := "REVISÃO 60.000 KM - MANUTENÇÃO CORRETIVA E PREVENTIVA - Veículo SPIN"

	cases := []struct {
		name           string
		cnae           string
		tenderObj      string
		wantScore      int
		wantCompatible bool
	}{
		{
			name:           "oficina mecanica em edital de revisao/manutencao",
			cnae:           "Manutenção e reparação mecânica de veículos automotores",
			tenderObj:      spinObj,
			wantScore:      20,
			wantCompatible: true,
		},
		{
			name:           "fabricacao de carrocerias incompativel com revisao",
			cnae:           "Fabricação de cabines, carrocerias e reboques para caminhões",
			tenderObj:      spinObj,
			wantScore:      -20,
			wantCompatible: false,
		},
		{
			name:           "comercio atacadista de automoveis incompativel com revisao",
			cnae:           "Comércio por atacado de automóveis, camionetas e utilitários novos e usados",
			tenderObj:      spinObj,
			wantScore:      -20,
			wantCompatible: false,
		},
		{
			name:           "comercio atacadista de maquinas e tratores incompativel com manutencao",
			cnae:           "Comércio atacadista de máquinas, aparelhos e equipamentos para uso agropecuário; tratores",
			tenderObj:      spinObj,
			wantScore:      -20,
			wantCompatible: false,
		},
		{
			name:           "lanchonete incompativel com revisao e manutencao automotiva",
			cnae:           "Lanchonetes, casas de chá, de sucos e similares",
			tenderObj:      spinObj,
			wantScore:      -20,
			wantCompatible: false,
		},
		{
			name:           "jardinagem nao e bloqueada quando edital nao e automotivo",
			cnae:           "Atividades de jardinagem e paisagismo",
			tenderObj:      "Manutenção de gramados e corte de grama",
			wantScore:      0,
			wantCompatible: true,
		},
		{
			name:           "neutro quando sem cnae ou objeto",
			cnae:           "",
			tenderObj:      spinObj,
			wantScore:      0,
			wantCompatible: true,
		},
		{
			name:           "match tecnico geral por tokens",
			cnae:           "Comércio atacadista de medicamentos e drogas de uso humano",
			tenderObj:      "Aquisição de medicamentos hospitalares",
			wantScore:      5,
			wantCompatible: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			score, compatible := ScoreCNAECompatibility(tc.cnae, tc.tenderObj)
			if score != tc.wantScore || compatible != tc.wantCompatible {
				t.Fatalf("ScoreCNAECompatibility(%q, %q) = (%d, %v), esperado (%d, %v)",
					tc.cnae, tc.tenderObj, score, compatible, tc.wantScore, tc.wantCompatible)
			}
		})
	}
}
