package pncp

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAnalyzeEditalPages_AllSixFindingsAndPagination(t *testing.T) {
	pages := []string{
		// Pagina 1: Sumario com pontilhado (deve ser ignorado)
		"SUMARIO\n" +
			"1. Prazo de entrega ............................................. 2\n" +
			"2. Local de entrega ............................................. 3\n" +
			"3. Amostra ...................................................... 4\n" +
			"4. Atestado tecnico ............................................. 5\n" +
			"5. Prazo de pagamento ........................................... 6\n" +
			"6. Garantia e validade .......................................... 7\n",

		// Pagina 2: Prazo de entrega
		"2. DO PRAZO DE ENTREGA\nO prazo de entrega dos materiais sera de ate 15 (quinze) dias uteis contados da ordem de fornecimento.",

		// Pagina 3: Local de entrega / frete
		"3. DO LOCAL DE ENTREGA\nOs produtos deverao ser entregues no Almoxarifado Central da Secretaria de Saude, com frete CIF incluso no preco.",

		// Pagina 4: Amostra exigida
		"4. DAS AMOSTRAS\nO licitante provisoriamente classificado em primeiro lugar devera apresentar amostra fisica no prazo de 3 dias uteis.",

		// Pagina 5: Atestado tecnico
		"5. DA QUALIFICACAO TECNICA\nSera exigido atestado de capacidade tecnica fornecido por pessoa juridica de direito publico ou privado.",

		// Pagina 6: Prazo de pagamento + clausula penal que NAO deve disparar garantia_validade
		"6. DO PAGAMENTO\nO pagamento sera efetuado em ate 30 (trinta) dias apos o atesto da nota fiscal.\n\n" +
			"7. DAS SANCOES ADMINISTRATIVAS\nEm caso de descumprimento da garantia contratual sera aplicada multa de 10%, advertencia, penalidade e impedimento de licitar.",

		// Pagina 7: Garantia / validade real
		"8. DA GARANTIA E VALIDADE\nOs medicamentos deverao possuir prazo de validade minima de 12 meses a contar da entrega e garantia contra defeitos de fabricacao.",
	}

	findings := AnalyzeEditalPages(pages)
	if len(findings) != 6 {
		t.Fatalf("esperado 6 findings, obtido=%d", len(findings))
	}

	expectedOrder := []struct {
		key  string
		page int
		risk string
	}{
		{"prazo_entrega", 2, "ok"},
		{"local_entrega", 3, "ok"},
		{"amostra", 4, "attention"},
		{"atestado_tecnico", 5, "attention"},
		{"prazo_pagamento", 6, "ok"},
		{"garantia_validade", 7, "ok"},
	}

	for i, exp := range expectedOrder {
		f := findings[i]
		if f.Key != exp.key {
			t.Errorf("indice %d: esperado key=%s, obtido=%s", i, exp.key, f.Key)
		}
		if !f.Found {
			t.Errorf("finding %s deveria ter Found=true", f.Key)
		}
		if f.Page != exp.page {
			t.Errorf("finding %s: esperado page=%d, obtido=%d", f.Key, exp.page, f.Page)
		}
		if f.RiskLevel != exp.risk {
			t.Errorf("finding %s: esperado risk=%s, obtido=%s", f.Key, exp.risk, f.RiskLevel)
		}
		if strings.TrimSpace(f.Snippet) == "" {
			t.Errorf("finding %s: snippet vazio", f.Key)
		}
		if strings.Contains(f.Snippet, "....") {
			t.Errorf("finding %s capturou linha de sumario: %q", f.Key, f.Snippet)
		}
	}

	if strings.Contains(strings.ToLower(findings[5].Snippet), "multa") {
		t.Errorf("garantia_validade capturou clausula de multa indevidamente: %q", findings[5].Snippet)
	}
}

func TestAnalyzeEditalPages_AmostraDispensadaVsExigida(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		wantRisk string
	}{
		{
			name:     "nao sera exigida com acento",
			text:     "Não será exigida amostra para os itens deste pregão.",
			wantRisk: "ok",
		},
		{
			name:     "dispensada",
			text:     "Fica dispensada a apresentação de amostra nesta licitação.",
			wantRisk: "ok",
		},
		{
			name:     "nao ha exigencia",
			text:     "Não há exigência de amostra para o objeto licitado.",
			wantRisk: "ok",
		},
		{
			name:     "exigida",
			text:     "A empresa vencedora deverá entregar amostra do item 1 para análise técnica.",
			wantRisk: "attention",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			findings := AnalyzeEditalPages([]string{tc.text})
			var amostra AuditFinding
			for _, f := range findings {
				if f.Key == "amostra" {
					amostra = f
					break
				}
			}
			if !amostra.Found {
				t.Fatalf("esperado amostra Found=true")
			}
			if amostra.RiskLevel != tc.wantRisk {
				t.Fatalf("esperado risk_level=%s, obtido=%s (snippet=%q)", tc.wantRisk, amostra.RiskLevel, amostra.Snippet)
			}
		})
	}
}

func TestAnalyzeEditalPages_GarantiaRejectsPenaltyClauses(t *testing.T) {
	pages := []string{
		"10.1 A garantia de execucao podera sofrer multa e sancao administrativa em caso de atraso.",
		"10.2 A garantia do contrato podera resultar em penalidade, advertencia ou impedimento de contratar.",
	}
	findings := AnalyzeEditalPages(pages)
	var garantia AuditFinding
	for _, f := range findings {
		if f.Key == "garantia_validade" {
			garantia = f
			break
		}
	}
	if garantia.Found {
		t.Fatalf("esperado garantia_validade Found=false quando ha apenas clausulas penais, obtido snippet=%q", garantia.Snippet)
	}
	if garantia.RiskLevel != "unknown" {
		t.Fatalf("esperado risk_level=unknown, obtido=%s", garantia.RiskLevel)
	}
}

func TestExtractPagesFromContainer_InvalidAndEmptyZIP(t *testing.T) {
	t.Run("zip_corrompido", func(t *testing.T) {
		container, pages, err := ExtractPagesFromContainer([]byte("PK\x03\x04corrupted-zip-payload"))
		if err == nil {
			t.Fatalf("esperado erro para ZIP corrompido, obtido pages=%v", pages)
		}
		if container != "zip" {
			t.Fatalf("esperado container=zip, obtido=%s", container)
		}
	})

	t.Run("zip_sem_pdf", func(t *testing.T) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("readme.txt")
		if err != nil {
			t.Fatalf("zip create: %v", err)
		}
		_, _ = w.Write([]byte("apenas texto sem pdf"))
		if err := zw.Close(); err != nil {
			t.Fatalf("zip close: %v", err)
		}

		container, pages, err := ExtractPagesFromContainer(buf.Bytes())
		if err == nil {
			t.Fatalf("esperado erro para ZIP sem PDF, obtido pages=%v", pages)
		}
		if container != "zip" {
			t.Fatalf("esperado container=zip, obtido=%s", container)
		}
	})

	t.Run("zip_vazio_sem_entradas", func(t *testing.T) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		if err := zw.Close(); err != nil {
			t.Fatalf("zip close: %v", err)
		}

		container, _, err := ExtractPagesFromContainer(buf.Bytes())
		if err == nil {
			t.Fatalf("esperado erro para ZIP vazio")
		}
		if container != "none" {
			t.Fatalf("esperado container=none para ZIP sem PK\\x03\\x04, obtido=%s", container)
		}
	})

	t.Run("formato_desconhecido", func(t *testing.T) {
		container, _, err := ExtractPagesFromContainer([]byte("<html>not a pdf</html>"))
		if err == nil {
			t.Fatalf("esperado erro para HTML")
		}
		if container != "none" {
			t.Fatalf("esperado container=none, obtido=%s", container)
		}
	})
}

func TestExtractPagesFromContainer_ValidPDFAndZIP(t *testing.T) {
	pdfBytes := buildMinimalTestPDF("Prazo de entrega de 20 dias uteis no Almoxarifado Central.")

	container, pages, err := ExtractPagesFromContainer(pdfBytes)
	if err != nil {
		t.Fatalf("ExtractPagesFromContainer(pdf) erro: %v", err)
	}
	if container != "pdf" || len(pages) != 1 {
		t.Fatalf("esperado container=pdf com 1 pagina, obtido container=%s pages=%d", container, len(pages))
	}
	if !strings.Contains(pages[0], "Prazo de entrega") {
		t.Fatalf("texto esperado nao extraido do PDF: %q", pages[0])
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 1; i <= 4; i++ {
		w, _ := zw.Create(fmt.Sprintf("doc%d.pdf", i))
		_, _ = w.Write(buildMinimalTestPDF(fmt.Sprintf("Documento %d prazo de pagamento 30 dias.", i)))
	}
	_ = zw.Close()

	containerZip, pagesZip, err := ExtractPagesFromContainer(buf.Bytes())
	if err != nil {
		t.Fatalf("ExtractPagesFromContainer(zip) erro: %v", err)
	}
	if containerZip != "zip" {
		t.Fatalf("esperado container=zip, obtido=%s", containerZip)
	}
	if len(pagesZip) != 3 {
		t.Fatalf("esperado cap de 3 PDFs no ZIP (3 paginas), obtido=%d", len(pagesZip))
	}
}

func TestDownloadAndAuditEdital_PNCPFlow(t *testing.T) {
	pdfTR := buildMinimalTestPDF("Prazo de entrega 10 dias uteis. Pagamento em ate 30 dias.")
	pdfAviso := buildMinimalTestPDF("Aviso de licitacao. Consulte a integra no portal oficial do municipio.")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/orgaos/76175884000187/compras/2026/10/arquivos":
			_ = json.NewEncoder(w).Encode([]ArquivoRaw{})
		case "/v1/orgaos/76175884000187/compras/2026/20/arquivos":
			_ = json.NewEncoder(w).Encode([]ArquivoRaw{
				{TipoDocumentoID: 2, TipoDocumentoNome: "Edital", Titulo: "Edital.pdf", URL: "/files/edital.pdf"},
				{TipoDocumentoID: 4, TipoDocumentoNome: "Termo de Referência", Titulo: "TR_Completo.pdf", URL: "/files/tr.pdf"},
			})
		case "/v1/orgaos/76175884000187/compras/2026/30/arquivos":
			_ = json.NewEncoder(w).Encode([]ArquivoRaw{
				{TipoDocumentoID: 1, TipoDocumentoNome: "Aviso", Titulo: "Aviso.pdf", URL: "/files/aviso.pdf"},
			})
		case "/files/tr.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(pdfTR)
		case "/files/aviso.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(pdfAviso)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(WithBaseURL(srv.URL), WithRateLimit(50, 50))

	t.Run("sem_arquivos", func(t *testing.T) {
		res, err := DownloadAndAuditEdital(context.Background(), client, "76175884000187-1-000010/2026")
		if err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
		if res.ContainerType != "none" || res.HasTRContent || res.Notice == "" || len(res.Findings) != 6 {
			t.Fatalf("resultado inesperado para edital sem anexos: %+v", res)
		}
	})

	t.Run("prioriza_termo_de_referencia", func(t *testing.T) {
		res, err := DownloadAndAuditEdital(context.Background(), client, "76175884000187-1-000020/2026")
		if err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
		if res.SourceDocTitle != "TR_Completo.pdf" || res.ContainerType != "pdf" || res.TotalPages != 1 {
			t.Fatalf("selecao/extracao inesperada: %+v", res)
		}
		if !res.HasTRContent || res.FoundCount != 2 {
			t.Fatalf("esperado HasTRContent=true e FoundCount=2, obtido hasTR=%v found=%d", res.HasTRContent, res.FoundCount)
		}
	})

	t.Run("ato_resumido_sem_tr", func(t *testing.T) {
		res, err := DownloadAndAuditEdital(context.Background(), client, "76175884000187-1-000030/2026")
		if err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
		if res.HasTRContent || res.FoundCount != 0 || !strings.Contains(res.Notice, "ato/aviso resumido") {
			t.Fatalf("esperado aviso de ato resumido sem TR: %+v", res)
		}
	})

	t.Run("pdf_malformado_nao_da_panic", func(t *testing.T) {
		_, err := ExtractPDFPages([]byte("%PDF-1.4\nmalformed-content-without-xref"))
		if err == nil {
			t.Fatalf("esperado erro para PDF malformado")
		}
	})
}

func buildMinimalTestPDF(text string) []byte {
	esc := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`).Replace(text)
	stream := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (%s) Tj ET\n", esc)

	objects := []string{
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n",
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n",
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n",
		fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(stream), stream),
		"5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n",
	}

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = buf.Len()
		buf.WriteString(obj)
	}
	xrefOffset := buf.Len()
	buf.WriteString(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objects)+1))
	for i := 1; i <= len(objects); i++ {
		buf.WriteString(fmt.Sprintf("%010d 00000 n \n", offsets[i]))
	}
	buf.WriteString(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xrefOffset))
	return buf.Bytes()
}
