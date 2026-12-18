package pncp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/taxonomy"
)

const (
	defaultLLMBaseURL = "https://openrouter.ai/api/v1"
	defaultLLMModel   = "deepseek/deepseek-chat"
	defaultLLMTimeout = 25 * time.Second
	maxLLMRespBytes   = 2 << 20
)

// LLMConfig configura o provedor OpenAI-compatible (ex.: OpenRouter/DeepSeek) para auditoria estruturada.
type LLMConfig struct {
	BaseURL    string
	APIKey     string
	Model      string
	Timeout    time.Duration
	HTTPClient *http.Client
}

// Enabled informa se a integracao LLM possui API key configurada.
func (c *LLMConfig) Enabled() bool {
	return c != nil && strings.TrimSpace(c.APIKey) != ""
}

// LoadLLMConfigFromEnv carrega a configuracao LLM das variaveis de ambiente com defaults seguros.
func LoadLLMConfigFromEnv() *LLMConfig {
	baseURL := strings.TrimSpace(os.Getenv("LLM_BASE_URL"))
	if baseURL == "" {
		baseURL = defaultLLMBaseURL
	}
	model := strings.TrimSpace(os.Getenv("LLM_MODEL"))
	if model == "" {
		model = defaultLLMModel
	}
	timeout := defaultLLMTimeout
	if rawSecs := strings.TrimSpace(os.Getenv("LLM_TIMEOUT_SECONDS")); rawSecs != "" {
		if secs, err := strconv.Atoi(rawSecs); err == nil && secs > 0 {
			timeout = time.Duration(secs) * time.Second
		}
	}

	return &LLMConfig{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  strings.TrimSpace(os.Getenv("LLM_API_KEY")),
		Model:   model,
		Timeout: timeout,
	}
}

func effectiveLLMModel(cfg *LLMConfig) string {
	if cfg == nil {
		return defaultLLMModel
	}
	if m := strings.TrimSpace(cfg.Model); m != "" {
		return m
	}
	return defaultLLMModel
}

const editalLLMSystemPrompt = `Voce e um analista especialista em licitacoes publicas brasileiras (Lei 14.133/2021, Pregao Eletronico, Termo de Referencia e Minuta de Contrato).
Analise as paginas fornecidas do edital/TR (marcadas com "=== PAGINA N ===" e eventuais "[CONTINUACAO PAGINA N (overlap)]") e extraia EXCLUSIVAMENTE fatos explicitos no texto.
Responda APENAS com um objeto JSON valido (sem texto fora do JSON) seguindo exatamente este schema:
{
  "structured": {
    "objeto_resumido": "resumo objetivo em 1 frase do objeto licitado",
    "prazo_entrega_dias": 15,
    "prazo_entrega_tipo": "dias_uteis | dias_corridos | imediato | outro",
    "local_entrega_endereco": "Rua/Av, numero, bairro, cidade/UF, CEP e horario de recebimento ou null",
    "frete_modalidade": "CIF | FOB | local | nao_informado",
    "amostra_exigida": false,
    "atestado_tecnico_exigido": true,
    "prazo_pagamento_dias": 30,
    "pagamento_condicao": "regras/meio de pagamento (deposito/ordem bancaria, retencoes, NF com erro) ou null",
    "garantia_meses": 12,
    "validade_produto": "prazo/percentual de validade do produto se perecivel/aplicavel ou null",
    "validade_proposta_dias": 60,
    "disputa_tipo": "por_item | lote_unico | global | null",
    "marca_regra": "regra de marca de referencia/equivalencia, certificacao obrigatoria ou carta de solidariedade, ou null",
    "habilitacao_resumo": ["item objetivo de habilitacao"],
    "alertas_criticos": ["risco ou exigencia restritiva relevante"],
    "extracted_items": [
      {
        "numero_item": 1,
        "descricao": "Descricao completa do item conforme tabela/lista do TR",
        "unidade_medida": "UN",
        "quantidade": 10,
        "valor_unitario": 25.50,
        "valor_total": 255.00
      }
    ]
  },
  "findings": {
    "prazo_entrega": {
      "found": true,
      "page": 2,
      "clause": "Item/Clausula (ex: Anexo I - 4.2, Clausula 6.1)",
      "highlight": "15 dias uteis apos recebimento da Nota de Empenho",
      "snippet": "trecho literal curto (<= 240 chars)",
      "risk_level": "ok"
    },
    "local_entrega": { "found": false, "page": 0, "clause": "", "highlight": "Nao especificado", "snippet": "", "risk_level": "unknown" },
    "amostra": { "found": true, "page": 4, "clause": "Anexo I - 5.1", "highlight": "Nao exige amostra", "snippet": "...", "risk_level": "ok" },
    "atestado_tecnico": { "found": true, "page": 5, "clause": "Edital - 9.4", "highlight": "...", "snippet": "...", "risk_level": "attention" },
    "prazo_pagamento": { "found": true, "page": 6, "clause": "Clausula 7.1", "highlight": "...", "snippet": "...", "risk_level": "ok" },
    "garantia": { "found": true, "page": 7, "clause": "Anexo I - 8.2", "highlight": "...", "snippet": "...", "risk_level": "ok" }
  }
}

Regras rigorosas:
- ZERO INFERENCIA: extraia apenas fatos explicitamente escritos no texto. Quando ausente, use null nos campos estruturados (ou [] em listas) e "Nao especificado" no highlight se found=false.
- PROIBIDO RETORNAR APENAS TITULOS: sempre inclua o conteudo concreto do item/subitem (inclusive linhas imediatamente abaixo do titulo) com numeros, unidades, endereco completo ou regra literal.
- IGNORE BOILERPLATE: nao considere mencoes hipoteticas em "Infracoes e Sancoes", "Disposicoes Gerais" ou "Criterios de Julgamento" (ex.: "caso sejam solicitadas amostras" ou "quando solicitado, aceitar da matriz ou filial"). Exigencias so valem quando constam em Habilitacao, Proposta, Termo de Referencia (Anexo I) ou Minuta do Contrato.
- PRIORIZE ANEXOS OPERACIONAIS: busque dados reais prioritariamente no Termo de Referencia / Anexo I e na Minuta do Contrato.
- DISTINCOES OBRIGATORIAS:
  1. Prazo de Entrega: prazo em dias/horas apos Nota de Empenho ou Ordem de Compra/Fornecimento. NAO confundir com prazo de vigencia/execucao do contrato (ex.: 12 meses); se so houver vigencia contratual no texto, informar explicitamente no highlight (ex.: "Apenas vigencia contratual de 12 meses; prazo de entrega nao especificado").
  2. Local de Entrega / Frete: extrair endereco completo em "local_entrega_endereco" (rua, numero, bairro, cidade, CEP, horario) e quem paga frete/carga/descarga em "frete_modalidade" e no highlight.
  3. Amostra: so marcar "amostra_exigida": true e "risk_level": "attention" se houver obrigacao expressa com itens/prazos/local; mencao hipotetica em sancoes => "amostra_exigida": false ou null e "risk_level": "ok" ou "unknown".
  4. Atestado Tecnico: so marcar "atestado_tecnico_exigido": true e "risk_level": "attention" se houver pedido explicito na Habilitacao ou TR; mencoes genericas de matriz/filial => false.
  5. Prazo e Condicao de Pagamento: prazo exato em "prazo_pagamento_dias" + marco inicial no highlight (ex.: "30 dias apos atesto da NF") + regras/meio em "pagamento_condicao" (deposito, ordem bancaria, retencoes, NF com erro).
  6. Garantia vs Validade: separar "garantia_meses" (garantia do objeto/produto), "validade_produto" (se perecivel/aplicavel) e "validade_proposta_dias" (ex.: 60 dias). NUNCA colocar validade da proposta como garantia do objeto.
  7. Itens da Licitacao ("extracted_items" dentro de "structured"): se houver tabela ou lista clara de itens no Termo de Referencia/Anexo I, extrair ate 40 itens com "numero_item", "descricao", "unidade_medida", "quantidade", "valor_unitario", "valor_total". Se nao houver lista de itens no texto, retornar [] (NUNCA inventar itens).
  8. Criterio de Disputa e Marca/Certificacao (foco revenda): em "disputa_tipo", informar exatamente "por_item", "lote_unico" ou "global" (ou null se nao explicito). Em "marca_regra", resumir objetivamente regras de marca de referencia/equivalencia ("equivalente/similar"), certificacao obrigatoria (INMETRO/ABNT/ANVISA) ou carta de solidariedade do fabricante (ou null se nao houver mencao).
- Cada finding deve incluir "clause": "Item/Clausula (ex: Anexo I - 4.2, Clausula 6.1)" (vazio se nao encontrado).
- Distinga negacoes explicitas (ex.: "Nao sera exigida amostra" -> found=true, amostra_exigida=false, highlight="Nao exige amostra", risk_level="ok").
- Em "page", informe o numero exato da pagina "=== PAGINA N ===" onde a clausula aparece (0 se nao encontrado).
- Em "snippet", copie trecho literal curto do documento com no maximo 240 caracteres.
- Valores validos de risk_level: "ok", "attention", "unknown".`

type chatCompletionReq struct {
	Model          string            `json:"model"`
	Temperature    float64           `json:"temperature"`
	ResponseFormat map[string]string `json:"response_format"`
	Messages       []chatMessage     `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionResp struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

type llmAuditPayload struct {
	Structured *StructuredEditalSummary `json:"structured"`
	Findings   json.RawMessage          `json:"findings"`
}

type llmFindingItem struct {
	Key       string `json:"key"`
	Found     bool   `json:"found"`
	Page      int    `json:"page"`
	Clause    string `json:"clause"`
	Highlight string `json:"highlight"`
	Snippet   string `json:"snippet"`
	RiskLevel string `json:"risk_level"`
}

type categorySignalSpec struct {
	Key   string
	Label string
}

var categorySignalSpecs = map[string][]categorySignalSpec{
	taxonomy.NicheSaude: {
		{Key: "registro_anvisa", Label: "Registro ANVISA / MS"},
		{Key: "validade_minima_entrega", Label: "Validade mínima na entrega"},
		{Key: "afe_alvara_sanitario", Label: "AFE / Alvará Sanitário"},
		{Key: "cadeia_fria", Label: "Armazenamento / Cadeia fria"},
	},
	taxonomy.NicheFrotaLogistica: {
		{Key: "raio_oficina", Label: "Raio máximo da oficina / distância"},
		{Key: "pecas_genuinas", Label: "Exigência de peças genuínas/originais"},
		{Key: "tabela_referencia", Label: "Tabela de referência (Audatex/Cilia/Tempária)"},
		{Key: "guincho_reboque", Label: "Guincho / reboque incluso"},
	},
	taxonomy.NicheAlimentacao: {
		{Key: "entrega_parcelada", Label: "Frequência de entrega (semanal/parcelada)"},
		{Key: "sif_alvara_sanitario", Label: "SIF / SIE / SIM / Alvará Sanitário"},
		{Key: "transporte_refrigerado", Label: "Transporte refrigerado / isotérmico"},
		{Key: "validade_pereciveis", Label: "Validade mínima de perecíveis"},
	},
	taxonomy.NicheObrasEngenharia: {
		{Key: "crea_cau_cat", Label: "CREA / CAU e Acervo Técnico (CAT)"},
		{Key: "visita_tecnica", Label: "Visita técnica (obrigatória ou facultativa)"},
		{Key: "garantia_contratual", Label: "Garantia contratual / caução"},
		{Key: "planilha_bdi", Label: "Planilha SINAPI / BDI obrigatória"},
	},
	taxonomy.NicheTISoftware: {
		{Key: "prova_conceito", Label: "Prova de Conceito (PoC)"},
		{Key: "sla_atendimento", Label: "SLA / Atendimento in-loco"},
		{Key: "carta_solidariedade", Label: "Carta de solidariedade / revenda autorizada"},
		{Key: "implantacao_migracao", Label: "Implantação / migração / treinamento"},
	},
	taxonomy.NicheFacilities: {
		{Key: "dedicacao_exclusiva", Label: "Dedicação exclusiva de mão de obra / CCT"},
		{Key: "vistoria_previa", Label: "Vistoria prévia obrigatória"},
		{Key: "atestado_postos", Label: "Atestado mínimo de postos / m²"},
		{Key: "insumos_equipamentos", Label: "Fornecimento de insumos / equipamentos"},
	},
	taxonomy.NicheEducacao: {
		{Key: "entrega_multiplos_locais", Label: "Entrega em múltiplas escolas / unidades"},
		{Key: "amostra_padrao", Label: "Amostra / aprovação de modelo ou arte"},
		{Key: "selo_inmetro_abnt", Label: "Certificação INMETRO / ABNT"},
	},
	taxonomy.NicheSuprimentos: {
		{Key: "entrega_multiplos_locais", Label: "Entrega em múltiplos endereços"},
		{Key: "marca_referencia", Label: "Marca de referência / similaridade"},
		{Key: "montagem_instalacao", Label: "Montagem / instalação inclusa"},
		{Key: "norma_tecnica", Label: "Norma técnica (ABNT / INMETRO)"},
	},
}

func resolveCategorySlugForAudit(categorySlug string, pages []string) string {
	slug := strings.ToLower(strings.TrimSpace(categorySlug))
	if taxonomy.IsValidNiche(slug) {
		return slug
	}
	inferred := inferCategorySlugFromPages(pages)
	if taxonomy.IsValidNiche(inferred) {
		return inferred
	}
	return taxonomy.NicheSuprimentos
}

func buildCategorySignalsPrompt(categorySlug string) string {
	specs, ok := categorySignalSpecs[categorySlug]
	if !ok {
		categorySlug = taxonomy.NicheSuprimentos
		specs = categorySignalSpecs[taxonomy.NicheSuprimentos]
	}
	label := taxonomy.LabelFor(categorySlug)

	var b strings.Builder
	fmt.Fprintf(&b, "Categoria do edital: %s (%s)\n", categorySlug, label)
	b.WriteString("Preencha tambem dentro de \"structured\" o campo \"category_signals\" (array de objetos) avaliando os seguintes sinais decisorios especificos desta categoria:\n")
	for _, spec := range specs {
		fmt.Fprintf(&b, "- key=%q, label=%q\n", spec.Key, spec.Label)
	}
	b.WriteString(`Formato de cada sinal em "structured.category_signals":
{ "key": "...", "label": "...", "value": "valor concreto ou Nao especificado", "status": "ok | attention | blocker | unknown", "page": N, "clause": "..." }
Regras de "status" em category_signals:
- "blocker": trava geografica/regulatoria forte (ex.: oficina a ate X km, visita tecnica obrigatoria sem alternativa, carta de solidariedade exclusiva, registro especifico impeditivo).
- "attention": exigencia operacional relevante (ex.: ANVISA, CREA/CAT, PoC, entrega semanal/multiplos locais, transporte refrigerado, garantia contratual 5%).
- "ok": explicitamente dispensado/facultativo/padrao simples.
- "unknown": nao especificado no texto (zero inferencia!).

`)
	return b.String()
}

// EnrichAuditWithLLM envia um recorte relevante das paginas para o LLM e faz merge seguro na auditoria base.
func EnrichAuditWithLLM(ctx context.Context, cfg *LLMConfig, base *EditalAuditResult, pages []string) error {
	return EnrichAuditWithLLMForCategory(ctx, cfg, base, pages, "")
}

// EnrichAuditWithLLMForCategory envia um recorte relevante das paginas para o LLM com sinais decisorios da categoria.
func EnrichAuditWithLLMForCategory(ctx context.Context, cfg *LLMConfig, base *EditalAuditResult, pages []string, categorySlug string) error {
	if !cfg.Enabled() {
		return errors.New("llm nao configurado")
	}
	if base == nil {
		return errors.New("resultado base nulo")
	}

	excerpt := SelectRelevantPagesForLLM(pages, 18, 48000)
	if strings.TrimSpace(excerpt) == "" {
		return errors.New("nenhum texto disponivel para analise LLM")
	}

	resolvedSlug := resolveCategorySlugForAudit(categorySlug, pages)
	userPrompt := buildCategorySignalsPrompt(resolvedSlug) + "Paginas do edital/Termo de Referencia:\n\n" + excerpt

	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultLLMBaseURL
	}
	model := effectiveLLMModel(cfg)
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultLLMTimeout
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}

	reqBody := chatCompletionReq{
		Model:          model,
		Temperature:    0.1,
		ResponseFormat: map[string]string{"type": "json_object"},
		Messages: []chatMessage{
			{Role: "system", Content: editalLLMSystemPrompt},
			{Role: "user", Content: userPrompt},
		},
	}

	rawReq, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal llm request: %w", err)
	}

	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(rawReq))
	if err != nil {
		return fmt.Errorf("new llm request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.APIKey))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HTTP-Referer", "https://b2g-terminal.local")
	req.Header.Set("X-Title", "B2G Intelligence Terminal")

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("llm http call: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxLLMRespBytes))
	if err != nil {
		return fmt.Errorf("read llm response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("llm status %d", resp.StatusCode)
	}

	var completion chatCompletionResp
	if err := json.Unmarshal(respBytes, &completion); err != nil {
		return fmt.Errorf("decode llm envelope: %w", err)
	}
	if len(completion.Choices) == 0 {
		return errors.New("llm sem choices na resposta")
	}

	contentJSON := extractJSONFromLLMContent(completion.Choices[0].Message.Content)
	if contentJSON == "" {
		return errors.New("conteudo JSON vazio na resposta LLM")
	}

	var parsed llmAuditPayload
	if err := json.Unmarshal([]byte(contentJSON), &parsed); err != nil {
		return fmt.Errorf("decode llm payload json: %w", err)
	}

	parsedFindings, err := parseLLMFindings(parsed.Findings)
	if err != nil {
		return fmt.Errorf("decode llm findings: %w", err)
	}

	mergeLLMFindings(base, parsedFindings)
	if parsed.Structured != nil {
		sanitizeStructuredSummary(parsed.Structured, resolvedSlug)
		base.Structured = parsed.Structured
	}
	if base.FoundCount > 0 {
		base.HasTRContent = true
		base.Notice = ""
	}
	return nil
}

func extractJSONFromLLMContent(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}

	if strings.Contains(s, "```") {
		startFence := strings.Index(s, "```")
		afterFence := s[startFence+3:]
		if nl := strings.IndexByte(afterFence, '\n'); nl >= 0 {
			afterFence = afterFence[nl+1:]
		}
		if endFence := strings.Index(afterFence, "```"); endFence >= 0 {
			s = strings.TrimSpace(afterFence[:endFence])
		}
	}

	firstBrace := strings.IndexByte(s, '{')
	lastBrace := strings.LastIndexByte(s, '}')
	if firstBrace >= 0 && lastBrace > firstBrace {
		return strings.TrimSpace(s[firstBrace : lastBrace+1])
	}
	return s
}

func normalizeFindingKey(k string) string {
	k = strings.TrimSpace(strings.ToLower(k))
	if k == "garantia" {
		return "garantia_validade"
	}
	return k
}

func parseLLMFindings(raw json.RawMessage) (map[string]llmFindingItem, error) {
	trimmed := strings.TrimSpace(string(raw))
	out := make(map[string]llmFindingItem)
	if trimmed == "" || trimmed == "null" {
		return out, nil
	}

	if strings.HasPrefix(trimmed, "{") {
		var byMap map[string]llmFindingItem
		if err := json.Unmarshal(raw, &byMap); err != nil {
			return nil, err
		}
		for k, item := range byMap {
			nk := normalizeFindingKey(k)
			item.Key = nk
			out[nk] = item
		}
		return out, nil
	}

	if strings.HasPrefix(trimmed, "[") {
		var bySlice []llmFindingItem
		if err := json.Unmarshal(raw, &bySlice); err != nil {
			return nil, err
		}
		for _, item := range bySlice {
			nk := normalizeFindingKey(item.Key)
			if nk == "" {
				continue
			}
			item.Key = nk
			out[nk] = item
		}
		return out, nil
	}

	return nil, errors.New("formato de findings invalido")
}

func mergeLLMFindings(base *EditalAuditResult, llmMap map[string]llmFindingItem) {
	existingByKey := make(map[string]AuditFinding, len(base.Findings))
	for _, f := range base.Findings {
		existingByKey[f.Key] = f
	}

	merged := make([]AuditFinding, len(auditSpecs))
	foundCount := 0
	for i, spec := range auditSpecs {
		cur, hasCur := existingByKey[spec.Key]
		if !hasCur {
			cur = AuditFinding{
				Key:       spec.Key,
				Label:     spec.Label,
				Found:     false,
				RiskLevel: "unknown",
			}
		} else {
			cur.Key = spec.Key
			cur.Label = spec.Label
			if !isValidRiskLevel(cur.RiskLevel) {
				cur.RiskLevel = "unknown"
			}
		}

		if llmItem, ok := llmMap[spec.Key]; ok && !isEmptyLLMFinding(llmItem) {
			cur.Found = llmItem.Found
			if llmItem.Page > 0 {
				cur.Page = llmItem.Page
			} else if !llmItem.Found {
				cur.Page = 0
			}
			cur.Clause = truncateClause80(strings.TrimSpace(llmItem.Clause))
			cur.Highlight = strings.TrimSpace(llmItem.Highlight)
			cur.Snippet = truncateSnippet240(strings.TrimSpace(llmItem.Snippet))
			cur.RiskLevel = sanitizeRiskLevel(llmItem.RiskLevel, llmItem.Found)
		}

		if cur.Found {
			foundCount++
		}
		merged[i] = cur
	}

	base.Findings = merged
	base.FoundCount = foundCount
}

func isEmptyLLMFinding(item llmFindingItem) bool {
	return !item.Found &&
		strings.TrimSpace(item.Highlight) == "" &&
		strings.TrimSpace(item.Snippet) == ""
}

func isValidRiskLevel(risk string) bool {
	return risk == "ok" || risk == "attention" || risk == "unknown"
}

func sanitizeRiskLevel(risk string, found bool) string {
	r := strings.ToLower(strings.TrimSpace(risk))
	if isValidRiskLevel(r) {
		return r
	}
	if found {
		return "ok"
	}
	return "unknown"
}

func truncateSnippet240(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) <= 240 {
		return s
	}
	return strings.TrimSpace(string(r[:237])) + "..."
}

func truncateClause80(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) <= 80 {
		return s
	}
	return strings.TrimSpace(string(r[:80]))
}

func isValidSignalStatus(status string) bool {
	return status == "ok" || status == "attention" || status == "blocker" || status == "unknown"
}

func sanitizeSignalStatus(status string) string {
	s := strings.ToLower(strings.TrimSpace(status))
	if isValidSignalStatus(s) {
		return s
	}
	return "unknown"
}

func sanitizeDisputaTipo(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	v = strings.ReplaceAll(v, "-", "_")
	v = strings.ReplaceAll(v, " ", "_")
	switch v {
	case "por_item", "item", "por_itens", "itens":
		return "por_item"
	case "lote_unico", "lote_único", "por_lote", "lote", "grupo":
		return "lote_unico"
	case "global", "preco_global", "preço_global", "valor_global":
		return "global"
	default:
		return ""
	}
}

func sanitizeStructuredSummary(s *StructuredEditalSummary, categorySlug string) {
	if s == nil {
		return
	}
	s.ObjetoResumido = strings.TrimSpace(s.ObjetoResumido)
	s.LocalEntregaEndereco = strings.TrimSpace(s.LocalEntregaEndereco)
	s.PagamentoCondicao = strings.TrimSpace(s.PagamentoCondicao)
	s.ValidadeProduto = strings.TrimSpace(s.ValidadeProduto)
	s.DisputaTipo = sanitizeDisputaTipo(s.DisputaTipo)
	s.MarcaRegra = strings.TrimSpace(s.MarcaRegra)
	if strings.EqualFold(s.MarcaRegra, "null") || strings.EqualFold(s.MarcaRegra, "nao especificado") || strings.EqualFold(s.MarcaRegra, "não especificado") {
		s.MarcaRegra = ""
	}

	slug := strings.ToLower(strings.TrimSpace(categorySlug))
	if !taxonomy.IsValidNiche(slug) {
		candidate := strings.ToLower(strings.TrimSpace(s.CategorySlug))
		if taxonomy.IsValidNiche(candidate) {
			slug = candidate
		} else {
			slug = taxonomy.NicheSuprimentos
		}
	}
	s.CategorySlug = slug
	s.CategoryLabel = taxonomy.LabelFor(slug)

	if len(s.CategorySignals) > 0 {
		cleanSignals := make([]CategorySignal, 0, min(len(s.CategorySignals), 6))
		for _, sig := range s.CategorySignals {
			if len(cleanSignals) >= 6 {
				break
			}
			label := strings.TrimSpace(sig.Label)
			value := strings.TrimSpace(sig.Value)
			if label == "" || value == "" {
				continue
			}
			page := sig.Page
			if page < 0 {
				page = 0
			}
			cleanSignals = append(cleanSignals, CategorySignal{
				Key:    strings.TrimSpace(sig.Key),
				Label:  label,
				Value:  value,
				Status: sanitizeSignalStatus(sig.Status),
				Page:   page,
				Clause: truncateClause80(strings.TrimSpace(sig.Clause)),
			})
		}
		if len(cleanSignals) == 0 {
			s.CategorySignals = nil
		} else {
			s.CategorySignals = cleanSignals
		}
	}

	if len(s.ExtractedItems) == 0 {
		return
	}
	sanitized := make([]ExtractedItem, 0, min(len(s.ExtractedItems), 50))
	for _, item := range s.ExtractedItems {
		if len(sanitized) >= 50 {
			break
		}
		desc := strings.TrimSpace(item.Descricao)
		if desc == "" {
			continue
		}
		num := item.NumeroItem
		if num <= 0 {
			num = len(sanitized) + 1
		}
		valTotal := item.ValorTotal
		if valTotal == 0 && item.Quantidade > 0 && item.ValorUnitario > 0 {
			valTotal = item.Quantidade * item.ValorUnitario
		}
		sanitized = append(sanitized, ExtractedItem{
			NumeroItem:    num,
			Descricao:     desc,
			UnidadeMedida: strings.TrimSpace(item.UnidadeMedida),
			Quantidade:    item.Quantidade,
			ValorUnitario: item.ValorUnitario,
			ValorTotal:    valTotal,
		})
	}
	s.ExtractedItems = sanitized
}
