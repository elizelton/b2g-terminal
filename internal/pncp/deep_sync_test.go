package pncp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseNumeroControlePNCP(t *testing.T) {
	cnpj, ano, seq, err := ParseNumeroControlePNCP("76175884000187-1-000042/2026")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if cnpj != "76175884000187" || ano != 2026 || seq != 42 {
		t.Fatalf("parse inesperado: cnpj=%s ano=%d seq=%d", cnpj, ano, seq)
	}

	if _, _, _, err := ParseNumeroControlePNCP("invalido"); err == nil {
		t.Fatalf("esperava erro para formato invalido")
	}
}

func TestFetchContratosAndNormalize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/contratos" {
			t.Fatalf("path inesperado: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": [
				{
					"numeroControlePNCP": "76175884000187-2-000010/2026",
					"orgaoEntidade": {"cnpj": "76.175.884/0001-87", "razaoSocial": "MUNICIPIO DE PONTA GROSSA"},
					"unidadeOrgao": {"ufSigla": "PR", "codigoIbge": "4119905"},
					"niFornecedor": "11.222.333/0001-81",
					"nomeRazaoSocialFornecedor": "ENGENHARIA CAMPOS GERAIS LTDA",
					"objetoContrato": "Pavimentacao asfaltica trecho urbano",
					"valorGlobal": 1250000.50,
					"dataVigenciaInicio": "2026-01-10T00:00:00",
					"dataVigenciaFim": "2027-01-10T00:00:00"
				}
			],
			"totalRegistros": 1,
			"totalPaginas": 1,
			"numeroPagina": 1,
			"paginasRestantes": 0
		}`))
	}))
	defer srv.Close()

	client := NewClient(WithBaseURL(srv.URL), WithRateLimit(50, 50))
	page, err := client.FetchContratos(context.Background(), "20260101", "20260331", 1, 50)
	if err != nil {
		t.Fatalf("FetchContratos erro: %v", err)
	}
	if len(page.Data) != 1 {
		t.Fatalf("esperava 1 contrato, obtido %d", len(page.Data))
	}

	row, ok := NormalizeContrato(page.Data[0], time.Now().UTC())
	if !ok {
		t.Fatalf("NormalizeContrato retornou ok=false")
	}
	if row.OrgaoCNPJ != "76175884000187" || row.CNPJFornecedor != "11222333000181" || row.CodigoIBGE != "4119905" || row.DataVigenciaFim != "2027-01-10" {
		t.Fatalf("contrato normalizado inesperado: %+v", row)
	}
}

func TestFetchContratosByOrgao(t *testing.T) {
	var gotPath string
	var gotCNPJ, gotInicial, gotFinal, gotPagina, gotTam string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		q := r.URL.Query()
		gotCNPJ = q.Get("cnpjOrgao")
		gotInicial = q.Get("dataInicial")
		gotFinal = q.Get("dataFinal")
		gotPagina = q.Get("pagina")
		gotTam = q.Get("tamanhoPagina")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": [
				{
					"numeroControlePNCP": "76175884000187-2-000011/2026",
					"orgaoEntidade": {"cnpj": "76.175.884/0001-87", "razaoSocial": "MUNICIPIO DE PONTA GROSSA"},
					"unidadeOrgao": {"ufSigla": "PR", "codigoIbge": "4119905"},
					"niFornecedor": "22.333.444/0001-55",
					"nomeRazaoSocialFornecedor": "FORNECEDOR ALPHA LTDA",
					"objetoContrato": "Fornecimento de insumos",
					"valorGlobal": 85000.00,
					"dataVigenciaInicio": "2026-02-01T00:00:00",
					"dataVigenciaFim": "2026-12-31T00:00:00"
				}
			],
			"totalRegistros": 1,
			"totalPaginas": 1,
			"numeroPagina": 1,
			"paginasRestantes": 0
		}`))
	}))
	defer srv.Close()

	client := NewClient(WithBaseURL(srv.URL), WithRateLimit(50, 50))
	page, err := client.FetchContratosByOrgao(context.Background(), "76.175.884/0001-87", "20260101", "20260331", 1, 50)
	if err != nil {
		t.Fatalf("FetchContratosByOrgao erro: %v", err)
	}
	if gotPath != "/v1/contratos" {
		t.Fatalf("path inesperado: %s", gotPath)
	}
	if gotCNPJ != "76175884000187" || gotInicial != "20260101" || gotFinal != "20260331" || gotPagina != "1" || gotTam != "50" {
		t.Fatalf("querystring inesperada: cnpjOrgao=%q dataInicial=%q dataFinal=%q pagina=%q tamanhoPagina=%q", gotCNPJ, gotInicial, gotFinal, gotPagina, gotTam)
	}
	if len(page.Data) != 1 || page.Data[0].NumeroControlePNCP != "76175884000187-2-000011/2026" || page.Data[0].ValorGlobal != 85000.00 {
		t.Fatalf("resposta parseada inesperada: %+v", page)
	}

	if _, err := client.FetchContratosByOrgao(context.Background(), "123", "20260101", "20260331", 1, 50); err == nil {
		t.Fatalf("esperava erro para cnpjOrgao invalido")
	}
}
