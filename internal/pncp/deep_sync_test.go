package pncp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/storage"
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

func TestSyncRegionDeepData_CollectsResultsForUpToFiveItems(t *testing.T) {
	var mu sync.Mutex
	var requestedResults []string
	var insertedResultadosBody string
	var insertedItemsCount int

	pncpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/orgaos/76175884000187/compras/2026/42/itens":
			_, _ = w.Write([]byte(`[
				{"numeroItem":1,"descricao":"Revisão veículo SPIN","materialOuServico":"S","codigoCatalogo":"1001","unidadeMedida":"SERVICO","quantidade":1,"valorUnitarioEstimado":7000,"valorTotal":7000},
				{"numeroItem":2,"descricao":"Troca de óleo","materialOuServico":"S","codigoCatalogo":"1002","unidadeMedida":"SERVICO","quantidade":1,"valorUnitarioEstimado":500,"valorTotal":500},
				{"numeroItem":3,"descricao":"Filtro de óleo","materialOuServico":"M","codigoCatalogo":"1003","unidadeMedida":"UN","quantidade":2,"valorUnitarioEstimado":100,"valorTotal":200},
				{"numeroItem":4,"descricao":"Alinhamento","materialOuServico":"S","codigoCatalogo":"1004","unidadeMedida":"SERVICO","quantidade":1,"valorUnitarioEstimado":150,"valorTotal":150},
				{"numeroItem":5,"descricao":"Balanceamento","materialOuServico":"S","codigoCatalogo":"1005","unidadeMedida":"SERVICO","quantidade":1,"valorUnitarioEstimado":120,"valorTotal":120},
				{"numeroItem":6,"descricao":"Item excedente 6","materialOuServico":"S","codigoCatalogo":"1006","unidadeMedida":"SERVICO","quantidade":1,"valorUnitarioEstimado":90,"valorTotal":90}
			]`))
		case strings.HasPrefix(r.URL.Path, "/v1/orgaos/76175884000187/compras/2026/42/itens/") && strings.HasSuffix(r.URL.Path, "/resultados"):
			mu.Lock()
			requestedResults = append(requestedResults, r.URL.Path)
			mu.Unlock()
			if strings.Contains(r.URL.Path, "/itens/1/") || strings.Contains(r.URL.Path, "/itens/2/") {
				_, _ = w.Write([]byte(`[{
					"numeroItem": 1,
					"niFornecedor": "11.222.333/0001-81",
					"nomeRazaoSocialFornecedor": "OFICINA MECANICA PONTA GROSSA LTDA",
					"porteFornecedorId": 1,
					"porteFornecedorNome": "ME",
					"quantidadeHomologada": 1,
					"valorUnitarioHomologado": 6500.00,
					"valorTotalHomologado": 6500.00,
					"dataResultado": "2026-03-10T10:00:00"
				}]`))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/v1/contratos":
			_, _ = w.Write([]byte(`{"data":[],"totalRegistros":0,"totalPaginas":0,"numeroPagina":1,"paginasRestantes":0}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer pncpSrv.Close()

	chSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		bodyStr := string(bodyBytes)
		queryParam := r.URL.Query().Get("query")

		switch {
		case strings.Contains(queryParam, "INSERT INTO pncp_edital_itens"):
			mu.Lock()
			insertedItemsCount = len(strings.Split(strings.TrimSpace(bodyStr), "\n"))
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case strings.Contains(queryParam, "INSERT INTO pncp_itens_resultados"):
			mu.Lock()
			insertedResultadosBody = bodyStr
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case strings.Contains(bodyStr, "FROM pncp_contratacoes"):
			_, _ = fmt.Fprintln(w, `{"numero_controle_pncp":"76175884000187-1-000042/2026","orgao_cnpj":"76175884000187","orgao_razao_social":"MUNICIPIO DE PONTA GROSSA","uf":"PR","codigo_ibge":"4119905","municipio_nome":"Ponta Grossa","modalidade_nome":"Dispensa","situacao_nome":"Divulgada no PNCP","objeto_compra":"REVISÃO 60.000 KM - Veículo SPIN","valor_total_estimado":7368.74,"valor_total_homologado":0,"data_publicacao":"2026-03-01 00:00:00"}`)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer chSrv.Close()

	pncpClient := NewClient(WithBaseURL(pncpSrv.URL), WithRateLimit(100, 50))
	chStore := storage.NewClickHouseStore(chSrv.URL, "b2g", "b2g", "pass")

	sum, err := SyncRegionDeepData(context.Background(), pncpClient, chStore, DeepSyncConfig{
		UF:            "PR",
		IBGECodes:     []string{"4119905"},
		MaxTenders:    5,
		ContractDays:  30,
		ContractPages: 1,
	})
	if err != nil {
		t.Fatalf("SyncRegionDeepData erro inesperado: %v", err)
	}
	if sum.TendersScanned != 1 || sum.ItemsIngested != 6 || sum.ResultsIngested != 2 || sum.Errors != 0 {
		t.Fatalf("resumo inesperado: %+v", sum)
	}
	if insertedItemsCount != 6 {
		t.Fatalf("esperado 6 itens inseridos no ClickHouse, obtido %d", insertedItemsCount)
	}
	if len(requestedResults) != 5 {
		t.Fatalf("esperado limite de 5 chamadas de resultados por edital, obtido %d: %v", len(requestedResults), requestedResults)
	}
	for _, p := range requestedResults {
		if strings.Contains(p, "/itens/6/") {
			t.Fatalf("item 6 nao deveria ter resultado consultado: %v", requestedResults)
		}
	}
	if !strings.Contains(insertedResultadosBody, "11222333000181") || !strings.Contains(insertedResultadosBody, "OFICINA MECANICA PONTA GROSSA LTDA") {
		t.Fatalf("resultados inseridos inesperados: %s", insertedResultadosBody)
	}
}

func TestSyncRegionDeepData_BalancedLargeAndMEEPPSelection(t *testing.T) {
	var mu sync.Mutex
	var regionQueries []string
	var scannedItens []string

	pncpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/itens"):
			mu.Lock()
			scannedItens = append(scannedItens, r.URL.Path)
			mu.Unlock()
			_, _ = w.Write([]byte(`[]`))
		case r.URL.Path == "/v1/contratos":
			_, _ = w.Write([]byte(`{"data":[],"totalRegistros":0,"totalPaginas":0,"numeroPagina":1,"paginasRestantes":0}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer pncpSrv.Close()

	chSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		bodyStr := string(bodyBytes)

		if strings.Contains(bodyStr, "FROM pncp_contratacoes") {
			mu.Lock()
			regionQueries = append(regionQueries, bodyStr)
			mu.Unlock()
			if strings.Contains(bodyStr, "valor_total_estimado <= 80000.00") {
				// Retorna um novo edital ME/EPP e um duplicado do lote large para validar deduplicacao
				_, _ = fmt.Fprintln(w, `{"numero_controle_pncp":"76175884000187-1-000010/2026","orgao_cnpj":"76175884000187","uf":"PR","codigo_ibge":"4119905","objeto_compra":"Revisao veiculo","valor_total_estimado":45000}`)
				_, _ = fmt.Fprintln(w, `{"numero_controle_pncp":"76175884000187-1-000001/2026","orgao_cnpj":"76175884000187","uf":"PR","codigo_ibge":"4119905","objeto_compra":"Obra grande","valor_total_estimado":900000}`)
				return
			}
			_, _ = fmt.Fprintln(w, `{"numero_controle_pncp":"76175884000187-1-000001/2026","orgao_cnpj":"76175884000187","uf":"PR","codigo_ibge":"4119905","objeto_compra":"Obra grande","valor_total_estimado":900000}`)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer chSrv.Close()

	pncpClient := NewClient(WithBaseURL(pncpSrv.URL), WithRateLimit(100, 50))
	chStore := storage.NewClickHouseStore(chSrv.URL, "b2g", "b2g", "pass")

	sum, err := SyncRegionDeepData(context.Background(), pncpClient, chStore, DeepSyncConfig{
		UF:            "PR",
		IBGECodes:     []string{"4119905"},
		MaxTenders:    4,
		ContractDays:  30,
		ContractPages: 1,
	})
	if err != nil {
		t.Fatalf("SyncRegionDeepData erro: %v", err)
	}
	if len(regionQueries) != 2 {
		t.Fatalf("esperado 2 consultas regionais (grandes + ME/EPP), obtido %d", len(regionQueries))
	}
	if strings.Contains(regionQueries[0], "valor_total_estimado <= 80000.00") {
		t.Fatalf("primeira consulta nao deveria filtrar MaxValue=80000: %s", regionQueries[0])
	}
	if !strings.Contains(regionQueries[1], "valor_total_estimado <= 80000.00") {
		t.Fatalf("segunda consulta deveria filtrar MaxValue=80000: %s", regionQueries[1])
	}
	for i, q := range regionQueries {
		if !strings.Contains(q, "positionCaseInsensitiveUTF8(modalidade_nome, 'inexigibilidade') = 0") {
			t.Fatalf("consulta #%d deveria excluir inexigibilidade: %s", i, q)
		}
	}
	if sum.TendersScanned != 2 || len(scannedItens) != 2 {
		t.Fatalf("esperado 2 editais unicos escaneados apos deduplicacao, obtido scanned=%d paths=%v", sum.TendersScanned, scannedItens)
	}
}
