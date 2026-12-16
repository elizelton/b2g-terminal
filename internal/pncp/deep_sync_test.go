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
