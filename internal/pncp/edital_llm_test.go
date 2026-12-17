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
		"Disposicoes gerais sobre sessao publica e lances.",                                  // P2 (irrelevante)
		"Dos recursos administrativos e impugnacoes.",                                        // P3 (irrelevante)
		"ANEXO I - TERMO DE REFERENCIA: Prazo de entrega e Local de entrega no Almoxarifado.", // P4 (muito relevante)
		"Clausulas padrao de penalidades administrativas.",                                   // P5 (irrelevante)
		"DA HABILITACAO E QUALIFICACAO TECNICA: Exige Atestado e Amostra.",                   // P6 (muito relevante)
		"Do Pagamento e da Garantia contratual dos produtos.",                                // P7 (relevante)
	}

	out := SelectRelevantPagesForLLM(pages, 4, 28000)
	if !strings.Contains(out, "=== PAGINA 1 ===") {
		t.Fatalf("pagina 1 deve sempre ser incluida")
	}
	if !strings.Contains(out, "=== PAGINA 4 ===") || !strings.Contains(out, "=== PAGINA 6 ===") || !strings.Contains(out, "=== PAGINA 7 ===") {
		t.Fatalf("paginas de TR/habilitacao/pagamento deveriam ser priorizadas:\n%s", out)
	}
	if strings.Contains(out, "=== PAGINA 2 ===") || strings.Contains(out, "=== PAGINA 3 ===") {
		t.Fatalf("paginas irrelevantes nao deveriam entrar quando maxPages=4:\n%s", out)
	}

	// Verifica ordenacao crescente pelo numero original da pagina
	idx1 := strings.Index(out, "=== PAGINA 1 ===")
	idx4 := strings.Index(out, "=== PAGINA 4 ===")
	idx6 := strings.Index(out, "=== PAGINA 6 ===")
	idx7 := strings.Index(out, "=== PAGINA 7 ===")
	if !(idx1 < idx4 && idx4 < idx6 && idx6 < idx7) {
		t.Fatalf("paginas fora de ordem original: idx1=%d idx4=%d idx6=%d idx7=%d", idx1, idx4, idx6, idx7)
	}

	// Verifica respeito ao limite maxChars
	limited := SelectRelevantPagesForLLM(pages, 10, 120)
	if len(limited) > 120 {
		t.Fatalf("esperado len <= 120, obtido %d: %q", len(limited), limited)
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
