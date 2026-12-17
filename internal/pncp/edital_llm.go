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

const editalLLMSystemPrompt = `Voce e um analista especialista em licitacoes publicas brasileiras (Lei 14.133/2021, Pregao Eletronico e Termo de Referencia).
Analise as paginas fornecidas do edital/TR (marcadas com "=== PAGINA N ===") e extraia EXCLUSIVAMENTE fatos presentes no texto.
Responda APENAS com um objeto JSON valido (sem texto fora do JSON) seguindo exatamente este schema:
{
  "structured": {
    "objeto_resumido": "resumo objetivo em 1 frase do objeto licitado",
    "prazo_entrega_dias": 15,
    "prazo_entrega_tipo": "dias_uteis | dias_corridos | imediato | outro",
    "frete_modalidade": "CIF | FOB | local | nao_informado",
    "amostra_exigida": false,
    "atestado_tecnico_exigido": true,
    "prazo_pagamento_dias": 30,
    "garantia_meses": 12,
    "habilitacao_resumo": ["item objetivo de habilitacao"],
    "alertas_criticos": ["risco ou exigencia restritiva relevante"]
  },
  "findings": {
    "prazo_entrega": {
      "found": true,
      "page": 2,
      "highlight": "15 dias uteis",
      "snippet": "trecho literal curto (<= 240 chars)",
      "risk_level": "ok"
    },
    "local_entrega": { "found": false, "page": 0, "highlight": "", "snippet": "", "risk_level": "unknown" },
    "amostra": { "found": true, "page": 4, "highlight": "Nao exige amostra", "snippet": "...", "risk_level": "ok" },
    "atestado_tecnico": { "found": true, "page": 5, "highlight": "...", "snippet": "...", "risk_level": "attention" },
    "prazo_pagamento": { "found": true, "page": 6, "highlight": "...", "snippet": "...", "risk_level": "ok" },
    "garantia": { "found": true, "page": 7, "highlight": "...", "snippet": "...", "risk_level": "ok" }
  }
}

Regras estritas:
- Use null nos campos numericos/booleanos de "structured" quando nao constarem no texto.
- Distinga negacoes explicitas (ex.: "Nao sera exigida amostra" -> found=true, amostra_exigida=false, highlight="Nao exige amostra", risk_level="ok").
- Se amostra ou atestado tecnico for exigido, use risk_level="attention".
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
	Highlight string `json:"highlight"`
	Snippet   string `json:"snippet"`
	RiskLevel string `json:"risk_level"`
}

// EnrichAuditWithLLM envia um recorte relevante das paginas para o LLM e faz merge seguro na auditoria base.
func EnrichAuditWithLLM(ctx context.Context, cfg *LLMConfig, base *EditalAuditResult, pages []string) error {
	if !cfg.Enabled() {
		return errors.New("llm nao configurado")
	}
	if base == nil {
		return errors.New("resultado base nulo")
	}

	excerpt := SelectRelevantPagesForLLM(pages, 10, 28000)
	if strings.TrimSpace(excerpt) == "" {
		return errors.New("nenhum texto disponivel para analise LLM")
	}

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
			{Role: "user", Content: "Paginas do edital/Termo de Referencia:\n\n" + excerpt},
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
