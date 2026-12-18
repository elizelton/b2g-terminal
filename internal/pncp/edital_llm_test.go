package pncp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/elizelton/b2g-terminal/internal/taxonomy"
)

func TestEnrichAuditWithLLM_SuccessAndMarkdownFence(t *testing.T) {
	var capturedAuth string
	var capturedReferer string
	var capturedTitle string
	var capturedBody chatCompletionReq

	longSnippet := strings.Repeat("A", 260)

	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/chat/completions" {
			t.Fatalf("requisicao inesperada: %s %s", r.Method, r.URL.Path)
		}
		capturedAuth = r.Header.Get("Authorization")
		capturedReferer = r.Header.Get("HTTP-Referer")
		capturedTitle = r.Header.Get("X-Title")

		if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
			t.Fatalf("decode body: %v", err)
		}

		payload := map[string]any{
			"structured": map[string]any{
				"objeto_resumido":          "Aquisicao de insumos hospitalares",
				"prazo_entrega_dias":       15,
				"prazo_entrega_tipo":       "dias_uteis",
				"frete_modalidade":         "CIF",
				"amostra_exigida":          false,
				"atestado_tecnico_exigido": true,
				"prazo_pagamento_dias":     30,
				"garantia_meses":           12,
				"habilitacao_resumo":       []string{"Atestado de capacidade tecnica"},
				"alertas_criticos":         []string{"Exige atestado compativel com 50% do quantitativo"},
			},
			"findings": map[string]any{
				"prazo_entrega": map[string]any{
					"found":      true,
					"page":       2,
					"highlight":  "15 dias uteis",
					"snippet":    longSnippet,
					"risk_level": "ok",
				},
				"local_entrega": map[string]any{
					"found":      true,
					"page":       2,
					"highlight":  "CIF - Almoxarifado Central",
					"snippet":    "Entrega no Almoxarifado Central com frete CIF.",
					"risk_level": "ok",
				},
				"amostra": map[string]any{
					"found":      true,
					"page":       3,
					"highlight":  "Nao exige amostra",
					"snippet":    "Nao sera exigida amostra para nenhum item.",
					"risk_level": "ok",
				},
				"atestado_tecnico": map[string]any{
					"found":      true,
					"page":       4,
					"highlight":  "Exige atestado tecnico",
					"snippet":    "Sera exigido atestado de capacidade tecnica.",
					"risk_level": "attention",
				},
				// prazo_pagamento veio vazio -> deve preservar o finding deterministico como fallback
				"prazo_pagamento": map[string]any{
					"found":      false,
					"page":       0,
					"highlight":  "",
					"snippet":    "",
					"risk_level": "unknown",
				},
				// chave "garantia" deve ser normalizada para "garantia_validade"
				"garantia": map[string]any{
					"found":      true,
					"page":       5,
					"highlight":  "12 meses de garantia",
					"snippet":    "Garantia minima de 12 meses.",
					"risk_level": "invalid_level_should_normalize",
				},
			},
		}
		rawPayload, _ := json.Marshal(payload)
		fencedContent := "```json\n" + string(rawPayload) + "\n```"

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": fencedContent}},
			},
		})
	}))
	defer llmSrv.Close()

	pages := []string{
		"PREGAO ELETRONICO 01/2026 - Aquisicao de insumos hospitalares.",
		"TERMO DE REFERENCIA: Prazo de entrega de 15 dias uteis no Almoxarifado Central, frete CIF.",
		"DAS AMOSTRAS: Nao sera exigida amostra.",
		"HABILITACAO / QUALIFICACAO TECNICA: Sera exigido atestado de capacidade tecnica. Pagamento em ate 30 dias.",
		"GARANTIA: Garantia minima de 12 meses.",
	}
	base := AuditEditalPages(pages)
	if !base.Findings[4].Found {
		t.Fatalf("esperado finding deterministico para prazo_pagamento como pre-condicao")
	}

	cfg := &LLMConfig{
		BaseURL: llmSrv.URL,
		APIKey:  "sk-test-123",
		Model:   "deepseek/deepseek-chat",
		Timeout: 5 * time.Second,
	}

	if err := EnrichAuditWithLLM(context.Background(), cfg, &base, pages); err != nil {
		t.Fatalf("EnrichAuditWithLLM erro: %v", err)
	}

	if capturedAuth != "Bearer sk-test-123" {
		t.Errorf("Authorization esperado 'Bearer sk-test-123', obtido %q", capturedAuth)
	}
	if capturedReferer != "https://b2g-terminal.local" || capturedTitle != "B2G Intelligence Terminal" {
		t.Errorf("headers OpenRouter inesperados: referer=%q title=%q", capturedReferer, capturedTitle)
	}
	if capturedBody.ResponseFormat["type"] != "json_object" {
		t.Errorf("esperado response_format json_object, obtido %+v", capturedBody.ResponseFormat)
	}
	if len(capturedBody.Messages) != 2 || !strings.Contains(capturedBody.Messages[1].Content, "=== PAGINA 1 ===") {
		t.Errorf("mensagens LLM inesperadas: %+v", capturedBody.Messages)
	}

	if base.Structured == nil || base.Structured.ObjetoResumido != "Aquisicao de insumos hospitalares" {
		t.Fatalf("structured nao populado corretamente: %+v", base.Structured)
	}
	if base.Structured.PrazoEntregaDias == nil || *base.Structured.PrazoEntregaDias != 15 {
		t.Errorf("prazo_entrega_dias inesperado: %+v", base.Structured.PrazoEntregaDias)
	}
	if base.Structured.AmostraExigida == nil || *base.Structured.AmostraExigida {
		t.Errorf("amostra_exigida deveria ser false: %+v", base.Structured.AmostraExigida)
	}

	if len(base.Findings) != 6 {
		t.Fatalf("esperado 6 findings na ordem canonica, obtido %d", len(base.Findings))
	}
	for i, spec := range auditSpecs {
		if base.Findings[i].Key != spec.Key {
			t.Errorf("ordem canonica quebrada no indice %d: esperado %s, obtido %s", i, spec.Key, base.Findings[i].Key)
		}
	}

	if len([]rune(base.Findings[0].Snippet)) > 240 {
		t.Errorf("snippet nao truncado para <= 240 chars: len=%d", len([]rune(base.Findings[0].Snippet)))
	}
	if base.Findings[2].Highlight != "Nao exige amostra" || base.Findings[2].RiskLevel != "ok" {
		t.Errorf("amostra negativa mal mapeada: %+v", base.Findings[2])
	}
	// Fallback deterministico preservado para prazo_pagamento (indice 4)
	if !base.Findings[4].Found || base.Findings[4].Page != 4 {
		t.Errorf("fallback deterministico para prazo_pagamento perdido: %+v", base.Findings[4])
	}
	// Normalizacao da chave garantia -> garantia_validade e risk_level invalido -> "ok"
	if !base.Findings[5].Found || base.Findings[5].RiskLevel != "ok" || base.Findings[5].Page != 5 {
		t.Errorf("garantia_validade mal normalizada: %+v", base.Findings[5])
	}
	if base.FoundCount != 6 {
		t.Errorf("esperado FoundCount=6, obtido %d", base.FoundCount)
	}
}

func TestEnrichAuditWithLLM_FindingsAsArray(t *testing.T) {
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{
							"structured": {"objeto_resumido": "Compra de notebooks", "frete_modalidade": "CIF"},
							"findings": [
								{"key": "prazo_entrega", "found": true, "page": 1, "highlight": "10 dias", "snippet": "Entrega em 10 dias.", "risk_level": "ok"},
								{"key": "garantia", "found": true, "page": 1, "highlight": "24 meses", "snippet": "Garantia 24 meses.", "risk_level": "ok"}
							]
						}`,
					},
				},
			},
		})
	}))
	defer llmSrv.Close()

	pages := []string{"Objeto: Compra de notebooks. Prazo de entrega 10 dias. Garantia 24 meses."}
	base := AuditEditalPages(pages)
	cfg := &LLMConfig{BaseURL: llmSrv.URL, APIKey: "k", Model: "m"}

	if err := EnrichAuditWithLLM(context.Background(), cfg, &base, pages); err != nil {
		t.Fatalf("EnrichAuditWithLLM erro: %v", err)
	}
	if base.Findings[0].Highlight != "10 dias" || base.Findings[5].Highlight != "24 meses" {
		t.Fatalf("array de findings nao foi mergeado corretamente: %+v", base.Findings)
	}
}

func TestEnrichAuditWithLLM_FallbackOnErrorAndInvalidJSON(t *testing.T) {
	pages := []string{
		"Prazo de entrega de 20 dias uteis. Pagamento em ate 30 dias apos atesto.",
	}

	cases := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name: "http_500",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "upstream error", http.StatusInternalServerError)
			},
		},
		{
			name: "json_invalido",
			handler: func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{
						{"message": map[string]any{"content": "nao e json valido {{"}},
					},
				})
			},
		},
		{
			name: "envelope_invalido",
			handler: func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("{corrupted"))
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()

			base := AuditEditalPages(pages)
			origJSON, _ := json.Marshal(base.Findings)
			origFound := base.FoundCount

			cfg := &LLMConfig{BaseURL: srv.URL, APIKey: "sk-test", Model: "deepseek/deepseek-chat"}
			err := EnrichAuditWithLLM(context.Background(), cfg, &base, pages)
			if err == nil {
				t.Fatalf("esperado erro para %s", tc.name)
			}

			afterJSON, _ := json.Marshal(base.Findings)
			if string(origJSON) != string(afterJSON) {
				t.Fatalf("findings deterministicos corrompidos apos falha LLM:\nantes: %s\ndepois: %s", origJSON, afterJSON)
			}
			if base.FoundCount != origFound || base.Structured != nil {
				t.Fatalf("estado base alterado apos falha: found=%d structured=%+v", base.FoundCount, base.Structured)
			}
		})
	}
}

func TestDownloadAndAuditEditalWithLLM_SuccessAndGracefulFallback(t *testing.T) {
	pdfBytes := buildMinimalTestPDF("Termo de Referencia: Prazo de entrega 10 dias uteis. Pagamento em ate 30 dias apos nota fiscal.")

	pncpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/orgaos/76175884000187/compras/2026/55/arquivos":
			_ = json.NewEncoder(w).Encode([]ArquivoRaw{
				{TipoDocumentoID: 4, TipoDocumentoNome: "Termo de Referência", Titulo: "TR.pdf", URL: "/files/tr.pdf"},
			})
		case "/files/tr.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(pdfBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer pncpSrv.Close()

	client := NewClient(WithBaseURL(pncpSrv.URL), WithRateLimit(50, 50))

	t.Run("llm_sucesso", func(t *testing.T) {
		llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{
					{
						"message": map[string]any{
							"content": `{
								"structured": {"objeto_resumido": "Fornecimento de insumos", "prazo_entrega_dias": 10},
								"findings": {
									"prazo_entrega": {"found": true, "page": 1, "highlight": "10 dias uteis", "snippet": "Prazo de entrega 10 dias uteis.", "risk_level": "ok"}
								}
							}`,
						},
					},
				},
			})
		}))
		defer llmSrv.Close()

		res, err := DownloadAndAuditEditalWithLLM(context.Background(), client, &LLMConfig{
			BaseURL: llmSrv.URL,
			APIKey:  "sk-ok",
			Model:   "deepseek/deepseek-chat",
		}, "76175884000187-1-000055/2026")
		if err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
		if !strings.HasSuffix(res.ExtractionEngine, "+llm") {
			t.Errorf("esperado ExtractionEngine com sufixo +llm, obtido %q", res.ExtractionEngine)
		}
		if res.LLMModel != "deepseek/deepseek-chat" {
			t.Errorf("esperado LLMModel='deepseek/deepseek-chat', obtido %q", res.LLMModel)
		}
		if res.Structured == nil || res.Structured.ObjetoResumido != "Fornecimento de insumos" {
			t.Errorf("structured inesperado: %+v", res.Structured)
		}
	})

	t.Run("llm_erro_fallback_regex", func(t *testing.T) {
		llmErrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "boom", http.StatusInternalServerError)
		}))
		defer llmErrSrv.Close()

		res, err := DownloadAndAuditEditalWithLLM(context.Background(), client, &LLMConfig{
			BaseURL: llmErrSrv.URL,
			APIKey:  "sk-fail",
			Model:   "deepseek/deepseek-chat",
		}, "76175884000187-1-000055/2026")
		if err != nil {
			t.Fatalf("nao deveria retornar erro quando LLM falha: %v", err)
		}
		if !strings.HasSuffix(res.ExtractionEngine, "+regex") {
			t.Errorf("esperado ExtractionEngine com sufixo +regex, obtido %q", res.ExtractionEngine)
		}
		if res.LLMModel != "" || res.Structured != nil {
			t.Errorf("nao deveria preencher LLMModel/Structured no fallback: model=%q structured=%+v", res.LLMModel, res.Structured)
		}
		if res.FoundCount < 2 {
			t.Errorf("esperado findings deterministicos preservados (FoundCount>=2), obtido %d", res.FoundCount)
		}
	})
}

func TestSelectRelevantPagesForLLM_ScoringOrderAndLimits(t *testing.T) {
	pages := []string{
		"PREGAO ELETRONICO 99/2026 - Cabecalho do Edital e Objeto.",                          // P1 (sempre incluida)
		"Disposicoes gerais sobre sessao publica e lances.",                                  // P2 (boilerplate)
		"Dos recursos administrativos e impugnacoes.",                                        // P3 (boilerplate)
		"Clausulas padrao de infracoes e sancoes administrativas.",                           // P4 (boilerplate)
		"ANEXO I - TERMO DE REFERENCIA: Prazo de entrega e Local de entrega no Almoxarifado.", // P5 (inicio TR)
		"DA HABILITACAO E QUALIFICACAO TECNICA: Exige Atestado e Amostra.",                   // P6 (TR cont + habilitacao)
		"Do Pagamento e da Garantia contratual dos produtos.",                                // P7 (TR cont)
	}

	out := SelectRelevantPagesForLLM(pages, 4, 28000)
	if !strings.Contains(out, "=== PAGINA 1 ===") {
		t.Fatalf("pagina 1 deve sempre ser incluida")
	}
	if !strings.Contains(out, "=== PAGINA 5 ===") || !strings.Contains(out, "=== PAGINA 6 ===") || !strings.Contains(out, "=== PAGINA 7 ===") {
		t.Fatalf("paginas de TR/habilitacao/pagamento deveriam ser priorizadas:\n%s", out)
	}
	if strings.Contains(out, "=== PAGINA 2 ===") || strings.Contains(out, "=== PAGINA 3 ===") || strings.Contains(out, "=== PAGINA 4 ===") {
		t.Fatalf("paginas de boilerplate nao deveriam entrar quando maxPages=4:\n%s", out)
	}

	// Verifica ordenacao crescente pelo numero original da pagina
	idx1 := strings.Index(out, "=== PAGINA 1 ===")
	idx5 := strings.Index(out, "=== PAGINA 5 ===")
	idx6 := strings.Index(out, "=== PAGINA 6 ===")
	idx7 := strings.Index(out, "=== PAGINA 7 ===")
	if !(idx1 < idx5 && idx5 < idx6 && idx6 < idx7) {
		t.Fatalf("paginas fora de ordem original: idx1=%d idx5=%d idx6=%d idx7=%d", idx1, idx5, idx6, idx7)
	}

	// Verifica respeito ao limite maxChars
	limited := SelectRelevantPagesForLLM(pages, 10, 120)
	if len(limited) > 120 {
		t.Fatalf("esperado len <= 120, obtido %d: %q", len(limited), limited)
	}
}

func TestSelectRelevantPagesForLLM_WindowPriorityOverBoilerplateAndOverlap(t *testing.T) {
	pages := []string{
		"PREGAO ELETRONICO 10/2026 - EDITAL DE LICITACAO. Objeto detalhado no Termo de Referencia.", // P1: capa/preambulo
		"SUMARIO\nANEXO I - TERMO DE REFERENCIA ........ 10\nMINUTA DO CONTRATO ........ 18",        // P2: sumario (deve ser ignorado como inicio de secao)
		"INFRACOES E SANCOES ADMINISTRATIVAS: Multas e penalidades padrao.",                         // P3: boilerplate
		"DAS DISPOSICOES GERAIS E IMPUGNACAO AO EDITAL.",                                            // P4: boilerplate
		"DOS RECURSOS ADMINISTRATIVOS: Prazo de 3 dias uteis.",                                      // P5: boilerplate
		"SANCOES ADMINISTRATIVAS: Advertencia e impedimento.",                                       // P6: boilerplate
		"DA HABILITACAO E QUALIFICACAO TECNICA: Exige atestado tecnico.",                            // P7: janela habilitacao (1/2)
		"DOCUMENTOS DE HABILITACAO FISCAL E TRABALHISTA.",                                           // P8: janela habilitacao (2/2)
		"ANEXO II - MODELO DE DECLARACOES DIVERSAS.",                                                // P9: nao deve casar com 'anexo i'
		"ANEXO I - TERMO DE REFERENCIA: Especificacoes e condicoes.",                                // P10: janela TR (1/7)
		"TR 2. PRAZO DE ENTREGA: 10 dias uteis.",                                                    // P11: janela TR (2/7)
		"TR 3. LOCAL DE ENTREGA: Rua das Flores, 100.",                                              // P12: janela TR (3/7)
		"TR 4. RELACAO DE ITENS E QUANTIDADES.",                                                     // P13: janela TR (4/7)
		"TR 5. AMOSTRAS: Nao exigidas.",                                                             // P14: janela TR (5/7)
		"TR 6. GARANTIA E VALIDADE DOS PRODUTOS.",                                                   // P15: janela TR (6/7)
		"TR 7. OBRIGACOES DA CONTRATADA.",                                                           // P16: janela TR (7/7)
		"ANEXO III - MODELO DE PROPOSTA COMERCIAL.",                                                 // P17: nao selecionada (sera overlap de P16)
		"MINUTA DO CONTRATO: Clausula Primeira - Do Objeto.",                                        // P18: janela Minuta (1/4)
		"Clausula Segunda - Da Vigencia e Precos.",                                                  // P19: janela Minuta (2/4)
		"Clausula Terceira - Do Pagamento em 30 dias.",                                              // P20: janela Minuta (3/4)
		"Clausula Quarta - Da Rescisao.",                                                            // P21: janela Minuta (4/4)
		"DISPOSICOES FINAIS E FORO.",                                                                // P22: fora das janelas (sera overlap de P21)
		"CONTEUDO EXTRA COM PRAZO ENTREGA, FRETE CIF E ENDERECO DE ENTREGA NO ALMOXARIFADO.",        // P23: score alto (puxa P24 por overlap adjacente)
		"CONTINUACAO DO ENDERECO: CEP 80000-000, horario 08h as 17h.",                               // P24: adjacente de P23
		"TEXTO LONGO DE ENCERRAMENTO: " + strings.Repeat("Z", 650),                                  // P25: overlap de continuacao truncado a 500 chars
	}

	// maxPages=16:
	// P1 (1) + P10..P16 (7) + P18..P21 (4) + P7..P8 (2) + P23..P24 (2) = 16 paginas.
	out := SelectRelevantPagesForLLM(pages, 16, 48000)

	// Deve incluir Anexo I (P10..P16), Minuta (P18..P21), Habilitacao (P7..P8) e P23+P24 (overlap adjacente)
	for _, wantPage := range []string{
		"=== PAGINA 1 ===",
		"=== PAGINA 7 ===",
		"=== PAGINA 8 ===",
		"=== PAGINA 10 ===",
		"=== PAGINA 16 ===",
		"=== PAGINA 18 ===",
		"=== PAGINA 21 ===",
		"=== PAGINA 23 ===",
		"=== PAGINA 24 ===",
	} {
		if !strings.Contains(out, wantPage) {
			t.Fatalf("esperado %s na selecao:\n%s", wantPage, out)
		}
	}

	// Boilerplate de sancoes/recursos/sumario deve ficar de fora
	for _, unwanted := range []string{
		"=== PAGINA 2 ===",
		"=== PAGINA 3 ===",
		"=== PAGINA 4 ===",
		"=== PAGINA 5 ===",
		"=== PAGINA 6 ===",
		"=== PAGINA 9 ===",
	} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("nao deveria incluir boilerplate/sumario %s quando ha secoes operacionais:\n%s", unwanted, out)
		}
	}

	// P16 incluida e P17 nao -> deve incluir continuacao overlap de P17
	if !strings.Contains(out, "[CONTINUACAO PAGINA 17 (overlap)]") {
		t.Fatalf("esperado overlap de continuacao para pagina 17:\n%s", out)
	}
	// P24 incluida e P25 nao -> deve incluir continuacao overlap de P25 truncada em <= 500 runes
	ovMarker := "[CONTINUACAO PAGINA 25 (overlap)]\n"
	ovIdx := strings.Index(out, ovMarker)
	if ovIdx < 0 {
		t.Fatalf("esperado overlap de continuacao para pagina 25:\n%s", out)
	}
	ovBody := strings.TrimSpace(out[ovIdx+len(ovMarker):])
	if len([]rune(ovBody)) > 500 {
		t.Fatalf("overlap de continuacao deveria ter no maximo 500 caracteres, obtido %d", len([]rune(ovBody)))
	}
}

func TestEnrichAuditWithLLM_ExtendedFieldsAndItemsSanitization(t *testing.T) {
	manyItems := make([]map[string]any, 0, 55)
	manyItems = append(manyItems, map[string]any{
		"numero_item":    0,
		"descricao":      "   ", // vazia -> deve ser descartada
		"unidade_medida": "UN",
		"quantidade":     10,
	})
	for i := 1; i <= 54; i++ {
		num := i
		if i == 1 {
			num = 0 // <= 0 -> deve receber numero sequencial (1)
		}
		manyItems = append(manyItems, map[string]any{
			"numero_item":    num,
			"descricao":      "Item " + string(rune('A'+(i%26))),
			"unidade_medida": "CX",
			"quantidade":     4,
			"valor_unitario": 12.5,
			"valor_total":    0, // deve calcular 4 * 12.5 = 50
		})
	}

	longClause := strings.Repeat("C", 95)
	validadeProp := 60

	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload := map[string]any{
			"structured": map[string]any{
				"objeto_resumido":          "Aquisicao de materiais medicos",
				"local_entrega_endereco":   "  Av. Brasil, 500, Centro, Curitiba/PR, CEP 80000-000, 08h-17h  ",
				"pagamento_condicao":       "  Ordem bancaria apos atesto da NF com retencao de ISS  ",
				"validade_produto":         "  Minimo 18 meses a partir da entrega  ",
				"validade_proposta_dias":   validadeProp,
				"extracted_items":          manyItems,
			},
			"findings": map[string]any{
				"prazo_entrega": map[string]any{
					"found":      true,
					"page":       2,
					"clause":     longClause,
					"highlight":  "10 dias uteis apos Nota de Empenho",
					"snippet":    "Entrega em 10 dias uteis.",
					"risk_level": "ok",
				},
				"local_entrega": map[string]any{
					"found":      true,
					"page":       2,
					"clause":     "Anexo I - 5.2",
					"highlight":  "Av. Brasil, 500 - CIF",
					"snippet":    "Entrega no almoxarifado.",
					"risk_level": "ok",
				},
			},
		}
		raw, _ := json.Marshal(payload)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": string(raw)}},
			},
		})
	}))
	defer llmSrv.Close()

	pages := []string{
		"PREGAO ELETRONICO 20/2026.",
		"ANEXO I - TERMO DE REFERENCIA: Entrega em 10 dias uteis na Av. Brasil, 500.",
	}
	base := AuditEditalPages(pages)
	cfg := &LLMConfig{BaseURL: llmSrv.URL, APIKey: "sk-test", Model: "deepseek/deepseek-chat"}

	if err := EnrichAuditWithLLM(context.Background(), cfg, &base, pages); err != nil {
		t.Fatalf("EnrichAuditWithLLM erro: %v", err)
	}

	if len([]rune(base.Findings[0].Clause)) != 80 {
		t.Fatalf("clause deveria ser truncada em 80 chars, obtido %d (%q)", len([]rune(base.Findings[0].Clause)), base.Findings[0].Clause)
	}
	if base.Findings[1].Clause != "Anexo I - 5.2" {
		t.Fatalf("clause inesperada em local_entrega: %q", base.Findings[1].Clause)
	}

	if base.Structured == nil {
		t.Fatalf("structured nao deveria ser nil")
	}
	if base.Structured.LocalEntregaEndereco != "Av. Brasil, 500, Centro, Curitiba/PR, CEP 80000-000, 08h-17h" {
		t.Errorf("local_entrega_endereco inesperado: %q", base.Structured.LocalEntregaEndereco)
	}
	if base.Structured.PagamentoCondicao != "Ordem bancaria apos atesto da NF com retencao de ISS" {
		t.Errorf("pagamento_condicao inesperado: %q", base.Structured.PagamentoCondicao)
	}
	if base.Structured.ValidadeProduto != "Minimo 18 meses a partir da entrega" {
		t.Errorf("validade_produto inesperado: %q", base.Structured.ValidadeProduto)
	}
	if base.Structured.ValidadePropostaDias == nil || *base.Structured.ValidadePropostaDias != 60 {
		t.Errorf("validade_proposta_dias inesperado: %+v", base.Structured.ValidadePropostaDias)
	}

	if len(base.Structured.ExtractedItems) != 50 {
		t.Fatalf("esperado limite maximo de 50 itens apos descarte do vazio, obtido %d", len(base.Structured.ExtractedItems))
	}
	first := base.Structured.ExtractedItems[0]
	if first.NumeroItem != 1 {
		t.Errorf("esperado NumeroItem sequencial = 1 quando veio 0, obtido %d", first.NumeroItem)
	}
	if first.ValorTotal != 50 {
		t.Errorf("esperado ValorTotal calculado = 50, obtido %v", first.ValorTotal)
	}
}

func TestAuditEditalPages_ScannedPDFDetection(t *testing.T) {
	pages := []string{"", "   \n ", "p.3"}
	res := AuditEditalPages(pages)

	if res.HasTRContent {
		t.Fatalf("PDF escaneado nao deveria ter HasTRContent=true")
	}
	if res.FoundCount != 0 {
		t.Fatalf("esperado FoundCount=0, obtido %d", res.FoundCount)
	}
	if !strings.Contains(strings.ToLower(res.Notice), "escaneado") {
		t.Fatalf("esperado Notice indicando PDF escaneado, obtido %q", res.Notice)
	}
}

func TestExtractPDFPagesWithEngine_FallbackToGoPDF(t *testing.T) {
	pdfBytes := buildMinimalTestPDF("Prazo de entrega 15 dias uteis.")

	// Forca ausencia de pdftotext via PATH vazio para testar fallback go_pdf
	t.Run("fallback_go_pdf", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		container, engine, pages, err := ExtractPagesFromContainerWithEngine(pdfBytes)
		if err != nil {
			t.Fatalf("erro inesperado no fallback go_pdf: %v", err)
		}
		if container != "pdf" || engine != "go_pdf" || len(pages) != 1 {
			t.Fatalf("esperado pdf/go_pdf/1 pagina, obtido %s/%s/%d", container, engine, len(pages))
		}
		if !strings.Contains(pages[0], "Prazo de entrega") {
			t.Fatalf("texto esperado nao extraido via go_pdf: %q", pages[0])
		}
	})

	if _, err := exec.LookPath("pdftotext"); err == nil {
		t.Run("pdftotext_disponivel", func(t *testing.T) {
			container, engine, pages, err := ExtractPagesFromContainerWithEngine(pdfBytes)
			if err != nil {
				t.Fatalf("erro inesperado com pdftotext: %v", err)
			}
			if container != "pdf" || engine != "pdftotext" || len(pages) != 1 {
				t.Fatalf("esperado pdf/pdftotext/1 pagina, obtido %s/%s/%d", container, engine, len(pages))
			}
			if !strings.Contains(pages[0], "Prazo de entrega") {
				t.Fatalf("texto esperado nao extraido via pdftotext: %q", pages[0])
			}
		})
	}
}

func TestLoadLLMConfigFromEnv(t *testing.T) {
	t.Setenv("LLM_BASE_URL", "")
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("LLM_MODEL", "")
	t.Setenv("LLM_TIMEOUT_SECONDS", "")

	defCfg := LoadLLMConfigFromEnv()
	if defCfg.Enabled() {
		t.Fatalf("esperado Enabled=false sem LLM_API_KEY")
	}
	if defCfg.BaseURL != "https://openrouter.ai/api/v1" || defCfg.Model != "deepseek/deepseek-chat" || defCfg.Timeout != 25*time.Second {
		t.Fatalf("defaults inesperados: %+v", defCfg)
	}

	t.Setenv("LLM_BASE_URL", "https://api.example.com/v1/")
	t.Setenv("LLM_API_KEY", "secret-token")
	t.Setenv("LLM_MODEL", "custom/model")
	t.Setenv("LLM_TIMEOUT_SECONDS", "40")

	customCfg := LoadLLMConfigFromEnv()
	if !customCfg.Enabled() {
		t.Fatalf("esperado Enabled=true")
	}
	if customCfg.BaseURL != "https://api.example.com/v1" || customCfg.Model != "custom/model" || customCfg.Timeout != 40*time.Second {
		t.Fatalf("config customizada inesperada: %+v", customCfg)
	}
}

func TestSelectRelevantPagesForLLM_RealHeadingAndPriorityBudget(t *testing.T) {
	pages := make([]string, 37)
	filler := strings.Repeat("Clausula padrao do edital com     muitos    espacos   duplicados. ", 35)
	for i := range pages {
		pages[i] = filler
	}
	pages[0] = "PREGAO ELETRONICO 69/2026\nAquisicao de Bandeiras Oficiais.\n" + filler
	// P02 menciona "Termo de Referencia (Anexo I)" no meio de um paragrafo (NAO e inicio real do TR).
	pages[1] = "1.10. O fornecimento devera seguir conforme o Termo de Referencia (Anexo I) e a Minuta do Contrato.\n" + filler
	// P09: Habilitacao real
	pages[8] = "7. DA HABILITACAO\n7.1. Regularidade fiscal e trabalhista.\n" + filler
	// P18..P25: Anexo I / Termo de Referencia real com itens na P21
	pages[17] = "ANEXO I\nCONDICOES GERAIS, ESPECIFICACOES E QUANTITATIVOS\nTERMO DE REFERENCIA\nSecretaria de Governo."
	pages[20] = "ITEM 3 - BANDEIRA OFICIAL MUNICIPAL 1,35x1,93m - QTD 50 - R$ 478,41 - TOTAL R$ 23.920,50"
	// P30..P32: Anexo IV / Contrato de Fornecimento (sem a palavra "Minuta")
	pages[29] = "ANEXO IV\nCONTRATO DE FORNECIMENTO QUE ENTRE SI CELEBRAM O MUNICIPIO DE CARAMBEI E A EMPRESA..."
	pages[30] = "CLAUSULA QUINTA - PAGAMENTO\n5.1. O pagamento devera ser efetuado num prazo de 30 dias contados da entrega."
	pages[31] = "6.1.12. Os produtos deverao ser entregues no local indicado, sendo de responsabilidade da contratada o transporte e frete."

	// Budget propositalmente apertado (14k chars): TR (P18..P25) e Contrato (P30..P32) devem ser preservados.
	got := SelectRelevantPagesForLLM(pages, 18, 14000)

	for _, mustHave := range []string{
		"=== PAGINA 18 ===",
		"=== PAGINA 21 ===",
		"BANDEIRA OFICIAL MUNICIPAL",
		"=== PAGINA 30 ===",
		"=== PAGINA 31 ===",
		"prazo de 30 dias",
		"=== PAGINA 32 ===",
		"responsabilidade da contratada o transporte",
	} {
		if !strings.Contains(got, mustHave) {
			t.Fatalf("esperado %q no recorte priorizado; obtido (len=%d):\n%s", mustHave, len(got), got[:min(len(got), 1200)])
		}
	}
	if strings.Contains(got, "     muitos    espacos") {
		t.Fatalf("esperado espacos horizontais compactados no recorte")
	}
}

func TestCategorySignalSpecs_CoversAllCanonicalNichesAndPromptInjection(t *testing.T) {
	allSlugs := taxonomy.AllSlugs()
	if len(allSlugs) != 8 {
		t.Fatalf("esperado 8 nichos canonicos, obtido %d", len(allSlugs))
	}
	for _, slug := range allSlugs {
		specs, ok := categorySignalSpecs[slug]
		if !ok || len(specs) < 3 {
			t.Fatalf("categorySignalSpecs ausente ou insuficiente para nicho %q: %+v", slug, specs)
		}
	}

	cases := []struct {
		name         string
		categorySlug string
		pages        []string
		wantSlug     string
		wantKeys     []string
	}{
		{
			name:         "frota_logistica_explicita",
			categorySlug: taxonomy.NicheFrotaLogistica,
			pages:        []string{"PREGAO ELETRONICO 01/2026 - Manutencao de veiculos da frota municipal."},
			wantSlug:     taxonomy.NicheFrotaLogistica,
			wantKeys:     []string{"raio_oficina", "pecas_genuinas", "tabela_referencia", "guincho_reboque"},
		},
		{
			name:         "saude_explicita",
			categorySlug: taxonomy.NicheSaude,
			pages:        []string{"PREGAO ELETRONICO 02/2026 - Aquisicao de medicamentos e insumos hospitalares."},
			wantSlug:     taxonomy.NicheSaude,
			wantKeys:     []string{"registro_anvisa", "validade_minima_entrega", "afe_alvara_sanitario", "cadeia_fria"},
		},
		{
			name:         "inferencia_automatica_pagina_1_mais_tr",
			categorySlug: "",
			pages: []string{
				"PREGAO ELETRONICO 03/2026 - EDITAL DE LICITACAO.",
				"DISPOSICOES GERAIS.",
				"ANEXO I - TERMO DE REFERENCIA\nContratacao de oficina mecanica para manutencao preventiva e corretiva de veiculos pesados e retroescavadeira da frota.",
			},
			wantSlug: taxonomy.NicheFrotaLogistica,
			wantKeys: []string{"raio_oficina", "pecas_genuinas"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var capturedUserPrompt string
			llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req chatCompletionReq
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatalf("decode body: %v", err)
				}
				if len(req.Messages) >= 2 {
					capturedUserPrompt = req.Messages[1].Content
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{
						{"message": map[string]any{"content": `{"structured":{"objeto_resumido":"Teste"},"findings":{}}`}},
					},
				})
			}))
			defer llmSrv.Close()

			base := AuditEditalPages(tc.pages)
			cfg := &LLMConfig{BaseURL: llmSrv.URL, APIKey: "sk-test", Model: "deepseek/deepseek-chat"}
			if err := EnrichAuditWithLLMForCategory(context.Background(), cfg, &base, tc.pages, tc.categorySlug); err != nil {
				t.Fatalf("EnrichAuditWithLLMForCategory erro: %v", err)
			}

			if !strings.Contains(capturedUserPrompt, tc.wantSlug) {
				t.Errorf("esperado slug %q no prompt do usuario:\n%s", tc.wantSlug, capturedUserPrompt)
			}
			for _, key := range tc.wantKeys {
				if !strings.Contains(capturedUserPrompt, key) {
					t.Errorf("esperada chave %q no prompt do usuario para %s:\n%s", key, tc.wantSlug, capturedUserPrompt)
				}
			}
			if base.Structured == nil || base.Structured.CategorySlug != tc.wantSlug {
				t.Fatalf("CategorySlug inesperado: %+v", base.Structured)
			}
			if base.Structured.CategoryLabel != taxonomy.LabelFor(tc.wantSlug) {
				t.Errorf("CategoryLabel esperado %q, obtido %q", taxonomy.LabelFor(tc.wantSlug), base.Structured.CategoryLabel)
			}
		})
	}
}

func TestEnrichAuditWithLLMForCategory_CategorySignalsSanitization(t *testing.T) {
	longClause := strings.Repeat("X", 95)
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload := map[string]any{
			"structured": map[string]any{
				"objeto_resumido": "Manutencao de frota municipal",
				"category_signals": []map[string]any{
					{
						"key":    "raio_oficina",
						"label":  "Raio máximo da oficina / distância",
						"value":  "Oficina situada a no maximo 30 km da sede",
						"status": "BLOCKER",
						"page":   4,
						"clause": longClause,
					},
					{
						"key":    "pecas_genuinas",
						"label":  "Exigência de peças genuínas/originais",
						"value":  "Pecas originais ou genuinas de primeira linha",
						"status": "attention",
						"page":   5,
						"clause": "TR - 4.2",
					},
					{
						"key":    "tabela_referencia",
						"label":  "Tabela de referência (Audatex/Cilia/Tempária)",
						"value":  "Sistema Audatex / Cilia",
						"status": "ok",
						"page":   6,
						"clause": "TR - 5.1",
					},
					{
						"key":    "sem_label",
						"label":  "   ",
						"value":  "Deve ser removido",
						"status": "ok",
						"page":   2,
					},
					{
						"key":    "sem_value",
						"label":  "Deve ser removido",
						"value":  "",
						"status": "ok",
						"page":   2,
					},
					{
						"key":    "guincho_reboque",
						"label":  "Guincho / reboque incluso",
						"value":  "Nao especificado",
						"status": "status_invalido_xyz",
						"page":   -3,
						"clause": "",
					},
					{
						"key":    "extra_5",
						"label":  "Sinal Extra 5",
						"value":  "Valor 5",
						"status": "ok",
						"page":   7,
					},
					{
						"key":    "extra_6",
						"label":  "Sinal Extra 6",
						"value":  "Valor 6",
						"status": "attention",
						"page":   8,
					},
					{
						"key":    "extra_7_descartado",
						"label":  "Sinal Extra 7",
						"value":  "Deve ser truncado pelo limite de 6",
						"status": "ok",
						"page":   9,
					},
				},
			},
			"findings": map[string]any{},
		}
		raw, _ := json.Marshal(payload)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": string(raw)}},
			},
		})
	}))
	defer llmSrv.Close()

	pages := []string{"PREGAO ELETRONICO - Manutencao de frota de veiculos."}
	base := AuditEditalPages(pages)
	cfg := &LLMConfig{BaseURL: llmSrv.URL, APIKey: "sk-test", Model: "deepseek/deepseek-chat"}

	if err := EnrichAuditWithLLMForCategory(context.Background(), cfg, &base, pages, taxonomy.NicheFrotaLogistica); err != nil {
		t.Fatalf("EnrichAuditWithLLMForCategory erro: %v", err)
	}

	if base.Structured == nil {
		t.Fatalf("structured nao deveria ser nil")
	}
	if base.Structured.CategorySlug != taxonomy.NicheFrotaLogistica {
		t.Errorf("CategorySlug esperado %q, obtido %q", taxonomy.NicheFrotaLogistica, base.Structured.CategorySlug)
	}
	if base.Structured.CategoryLabel != taxonomy.LabelFor(taxonomy.NicheFrotaLogistica) {
		t.Errorf("CategoryLabel esperado %q, obtido %q", taxonomy.LabelFor(taxonomy.NicheFrotaLogistica), base.Structured.CategoryLabel)
	}

	got := base.Structured.CategorySignals
	if len(got) != 6 {
		t.Fatalf("esperado exatamente 6 sinais apos filtro e limite, obtido %d: %+v", len(got), got)
	}

	if got[0].Key != "raio_oficina" || got[0].Status != "blocker" || got[0].Page != 4 || len([]rune(got[0].Clause)) != 80 {
		t.Errorf("sinal 0 sanitizado incorretamente: %+v", got[0])
	}
	if got[1].Key != "pecas_genuinas" || got[1].Status != "attention" || got[1].Page != 5 || got[1].Clause != "TR - 4.2" {
		t.Errorf("sinal 1 sanitizado incorretamente: %+v", got[1])
	}
	if got[2].Key != "tabela_referencia" || got[2].Status != "ok" || got[2].Page != 6 {
		t.Errorf("sinal 2 sanitizado incorretamente: %+v", got[2])
	}
	if got[3].Key != "guincho_reboque" || got[3].Status != "unknown" || got[3].Page != 0 {
		t.Errorf("sinal 3 (status invalido -> unknown, page negativa -> 0) incorreto: %+v", got[3])
	}
	if got[5].Key != "extra_6" {
		t.Errorf("esperado sexto sinal extra_6 antes do corte, obtido %+v", got[5])
	}
}

func TestDownloadAndAuditEditalWithOptions_AutoInferAndExplicitCategory(t *testing.T) {
	pdfBytes := buildMinimalTestPDF("PREGAO ELETRONICO 12/2026 - Aquisicao de medicamentos hospitalares e OPME. Registro ANVISA obrigatorio.")

	pncpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/orgaos/76175884000187/compras/2026/77/arquivos":
			_ = json.NewEncoder(w).Encode([]ArquivoRaw{
				{TipoDocumentoID: 4, TipoDocumentoNome: "Termo de Referência", Titulo: "TR.pdf", URL: "/files/tr.pdf"},
			})
		case "/files/tr.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(pdfBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer pncpSrv.Close()

	var capturedPrompts []string
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatCompletionReq
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.Messages) >= 2 {
			capturedPrompts = append(capturedPrompts, req.Messages[1].Content)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": `{"structured":{"objeto_resumido":"Medicamentos","category_signals":[{"key":"registro_anvisa","label":"Registro ANVISA / MS","value":"Obrigatorio","status":"attention","page":1,"clause":"TR - 1.1"}]},"findings":{}}`}},
			},
		})
	}))
	defer llmSrv.Close()

	client := NewClient(WithBaseURL(pncpSrv.URL), WithRateLimit(50, 50))
	cfg := &LLMConfig{BaseURL: llmSrv.URL, APIKey: "sk-ok", Model: "deepseek/deepseek-chat"}

	// Sem categoria explicita -> deve inferir "saude" a partir do texto do PDF.
	res, err := DownloadAndAuditEditalWithOptions(context.Background(), client, cfg, "76175884000187-1-000077/2026", "")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if res.Structured == nil || res.Structured.CategorySlug != taxonomy.NicheSaude {
		t.Fatalf("esperado CategorySlug=%q via inferencia do PDF, obtido %+v", taxonomy.NicheSaude, res.Structured)
	}
	if len(capturedPrompts) != 1 || !strings.Contains(capturedPrompts[0], "registro_anvisa") {
		t.Fatalf("esperado registro_anvisa no prompt inferido: %+v", capturedPrompts)
	}
}

func TestEnrichAuditWithLLM_DisputaTipoAndMarcaRegraSanitization(t *testing.T) {
	cases := []struct {
		name           string
		rawDisputa     string
		rawMarca       string
		wantDisputa    string
		wantMarca      string
	}{
		{
			name:        "por_item_e_marca_equivalente",
			rawDisputa:  "  Por Item ",
			rawMarca:    "  Marca de referencia X ou equivalente/similar; selo INMETRO obrigatorio  ",
			wantDisputa: "por_item",
			wantMarca:   "Marca de referencia X ou equivalente/similar; selo INMETRO obrigatorio",
		},
		{
			name:        "lote_unico_e_null_literal",
			rawDisputa:  "LOTE_UNICO",
			rawMarca:    "null",
			wantDisputa: "lote_unico",
			wantMarca:   "",
		},
		{
			name:        "global_e_carta_solidariedade",
			rawDisputa:  "global",
			rawMarca:    "Exige carta de solidariedade do fabricante",
			wantDisputa: "global",
			wantMarca:   "Exige carta de solidariedade do fabricante",
		},
		{
			name:        "valor_desconhecido_zerado",
			rawDisputa:  "desconhecido",
			rawMarca:    "Nao especificado",
			wantDisputa: "",
			wantMarca:   "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var capturedSystem string
			llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req chatCompletionReq
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatalf("decode req: %v", err)
				}
				if len(req.Messages) > 0 {
					capturedSystem = req.Messages[0].Content
				}
				payload, _ := json.Marshal(map[string]any{
					"structured": map[string]any{
						"objeto_resumido": "Aquisicao de materiais de expediente",
						"disputa_tipo":    tc.rawDisputa,
						"marca_regra":     tc.rawMarca,
					},
					"findings": map[string]any{},
				})
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{
						{"message": map[string]any{"content": string(payload)}},
					},
				})
			}))
			defer llmSrv.Close()

			pages := []string{"PREGAO ELETRONICO - Aquisicao de materiais de expediente."}
			base := AuditEditalPages(pages)
			cfg := &LLMConfig{BaseURL: llmSrv.URL, APIKey: "sk-test", Model: "deepseek/deepseek-chat"}

			if err := EnrichAuditWithLLM(context.Background(), cfg, &base, pages); err != nil {
				t.Fatalf("EnrichAuditWithLLM erro: %v", err)
			}
			if !strings.Contains(capturedSystem, "disputa_tipo") || !strings.Contains(capturedSystem, "marca_regra") {
				t.Fatalf("prompt do sistema deveria incluir disputa_tipo e marca_regra")
			}
			if base.Structured == nil {
				t.Fatalf("structured nao deveria ser nil")
			}
			if base.Structured.DisputaTipo != tc.wantDisputa {
				t.Errorf("DisputaTipo esperado %q, obtido %q", tc.wantDisputa, base.Structured.DisputaTipo)
			}
			if base.Structured.MarcaRegra != tc.wantMarca {
				t.Errorf("MarcaRegra esperado %q, obtido %q", tc.wantMarca, base.Structured.MarcaRegra)
			}
		})
	}
}
