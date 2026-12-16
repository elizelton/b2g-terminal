package enrichment

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/charmap"
)

func TestParseCEISCSV_Latin1SemicolonFilterAndDedup(t *testing.T) {
	utf8CSV := strings.Join([]string{
		"CPF OU CNPJ DO SANCIONADO;TIPO DE SANÇÃO;ÓRGÃO SANCIONADOR;UF ÓRGÃO SANCIONADOR;DATA INÍCIO SANÇÃO;DATA FINAL SANÇÃO",
		"11.222.333/0001-81;Impedimento de Licitar;Prefeitura de São Paulo;SP;01/03/2025;31/12/2027",
		"123.456.789-01;Suspensão;Órgão Federal;DF;10/01/2025;10/01/2026",
		"11222333000181;Impedimento de Licitar;Prefeitura de São Paulo;SP;01/03/2025;31/12/2027",
		"22.333.444/0001-99;Inidoneidade;Controladoria-Geral da União;DF;2024-06-15;Sem Informação",
		"33.444.555/0001-03;Advertência;Secretaria Estadual;PR;data-invalida;31/12/2026",
	}, "\n")

	latin1Bytes, err := charmap.ISO8859_1.NewEncoder().Bytes([]byte(utf8CSV))
	if err != nil {
		t.Fatalf("encode latin1: %v", err)
	}

	sanctions, err := ParseCEISCSV(bytes.NewReader(latin1Bytes))
	if err != nil {
		t.Fatalf("ParseCEISCSV erro: %v", err)
	}

	if len(sanctions) != 2 {
		t.Fatalf("esperado 2 sancoes (apos filtrar CPF, data invalida e duplicata), obtido %d: %+v", len(sanctions), sanctions)
	}

	first := sanctions[0]
	if first.CNPJ != "11222333000181" {
		t.Fatalf("CNPJ esperado 11222333000181, obtido %s", first.CNPJ)
	}
	if first.TipoSancao != "Impedimento de Licitar" {
		t.Fatalf("TipoSancao inesperado: %q", first.TipoSancao)
	}
	if first.OrgaoSancionador != "Prefeitura de São Paulo" {
		t.Fatalf("OrgaoSancionador deveria ser decodificado de Latin-1 e nao sobrescrito por UF: %q", first.OrgaoSancionador)
	}
	if first.DataInicio.Format("2006-01-02") != "2025-03-01" {
		t.Fatalf("DataInicio inesperada: %v", first.DataInicio)
	}
	if first.DataFim == nil || first.DataFim.Format("2006-01-02") != "2027-12-31" {
		t.Fatalf("DataFim inesperada: %v", first.DataFim)
	}

	second := sanctions[1]
	if second.CNPJ != "22333444000199" || second.DataInicio.Format("2006-01-02") != "2024-06-15" || second.DataFim != nil {
		t.Fatalf("segunda sancao inesperada: %+v", second)
	}
}

func TestParseCEISCSV_UTF8Comma(t *testing.T) {
	csvText := strings.Join([]string{
		"cnpj,tipo_sancao,orgao_sancionador,data_inicio,data_fim",
		"44.555.666/0001-12,Declaração de Inidoneidade,Ministério da Saúde,2026-01-10,2028-01-10",
	}, "\n")

	sanctions, err := ParseCEISCSV(strings.NewReader(csvText))
	if err != nil {
		t.Fatalf("ParseCEISCSV comma erro: %v", err)
	}
	if len(sanctions) != 1 {
		t.Fatalf("esperado 1 sancao, obtido %d", len(sanctions))
	}
	if sanctions[0].CNPJ != "44555666000112" || sanctions[0].OrgaoSancionador != "Ministério da Saúde" {
		t.Fatalf("sancao inesperada: %+v", sanctions[0])
	}
}

func TestExtractCEISFromZip(t *testing.T) {
	csvBody := strings.Join([]string{
		"CPF OU CNPJ DO SANCIONADO;TIPO DE SANÇÃO;ÓRGÃO SANCIONADOR;DATA INÍCIO SANÇÃO;DATA FINAL SANÇÃO",
		"11.222.333/0001-81;Impedimento;Tribunal de Contas da União;15/02/2026;15/02/2029",
	}, "\n")

	zipBytes := buildTestZIP(t, map[string]string{
		"leiame.txt":        "arquivo auxiliar",
		"20261215_CEIS.csv": csvBody,
	})

	sanctions, err := ExtractCEISFromZip(zipBytes)
	if err != nil {
		t.Fatalf("ExtractCEISFromZip erro: %v", err)
	}
	if len(sanctions) != 1 || sanctions[0].CNPJ != "11222333000181" {
		t.Fatalf("sancoes extraidas inesperadas: %+v", sanctions)
	}

	// Tambem aceita CSV plano sem ZIP
	plainSanctions, err := ExtractCEISFromZip([]byte(csvBody))
	if err != nil || len(plainSanctions) != 1 {
		t.Fatalf("ExtractCEISFromZip fallback CSV falhou: len=%d err=%v", len(plainSanctions), err)
	}
}

func TestCEISClient_FetchLatestCEIS_DateFallback(t *testing.T) {
	csvBody := strings.Join([]string{
		"CPF OU CNPJ DO SANCIONADO;TIPO DE SANÇÃO;ÓRGÃO SANCIONADOR;DATA INÍCIO SANÇÃO;DATA FINAL SANÇÃO",
		"99.888.777/0001-66;Suspensão Temporária;Governo do Paraná;01/05/2026;01/05/2028",
	}, "\n")
	zipPayload := buildTestZIP(t, map[string]string{"20261215_CEIS.csv": csvBody})

	var requestedPaths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedPaths = append(requestedPaths, r.URL.Path)
		switch r.URL.Path {
		case "/20261216":
			http.NotFound(w, r)
		case "/20261215":
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(zipPayload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewCEISClientWithBase(srv.URL, srv.Client())
	now := time.Date(2026, 12, 16, 14, 0, 0, 0, time.UTC)

	sanctions, dateUsed, err := client.FetchLatestCEIS(context.Background(), now)
	if err != nil {
		t.Fatalf("FetchLatestCEIS erro: %v", err)
	}
	if dateUsed != "20261215" {
		t.Fatalf("esperado fallback para 20261215, obtido %s", dateUsed)
	}
	if len(sanctions) != 1 || sanctions[0].CNPJ != "99888777000166" {
		t.Fatalf("sancoes inesperadas: %+v", sanctions)
	}
	if len(requestedPaths) != 2 || requestedPaths[0] != "/20261216" || requestedPaths[1] != "/20261215" {
		t.Fatalf("sequencia de tentativas inesperada: %v", requestedPaths)
	}
}

func buildTestZIP(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		fw, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}
