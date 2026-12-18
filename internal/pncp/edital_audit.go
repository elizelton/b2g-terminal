package pncp

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/taxonomy"
	"github.com/ledongthuc/pdf"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

const (
	defaultMaxFileBytes = int64(12 << 20) // 12 MiB
	maxZIPEntriesPDF    = 3
)

// ArquivoRaw espelha o payload de /v1/orgaos/{cnpj}/compras/{ano}/{seq}/arquivos.
type ArquivoRaw struct {
	TipoDocumentoID   int    `json:"tipoDocumentoId"`
	TipoDocumentoNome string `json:"tipoDocumentoNome"`
	Titulo            string `json:"titulo"`
	URI               string `json:"uri"`
	URL               string `json:"url"`
}

// AuditFinding representa um dos 6 itens de Trava-Negocios extraidos do edital/TR.
type AuditFinding struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Found     bool   `json:"found"`
	Page      int    `json:"page,omitempty"`
	Clause    string `json:"clause,omitempty"`
	Highlight string `json:"highlight,omitempty"`
	Snippet   string `json:"snippet,omitempty"`
	RiskLevel string `json:"risk_level"` // "ok" | "attention" | "unknown"
}

// ExtractedItem representa um item de licitacao extraido do Termo de Referencia/Anexo I via LLM.
type ExtractedItem struct {
	NumeroItem    int     `json:"numero_item"`
	Descricao     string  `json:"descricao"`
	UnidadeMedida string  `json:"unidade_medida,omitempty"`
	Quantidade    float64 `json:"quantidade,omitempty"`
	ValorUnitario float64 `json:"valor_unitario,omitempty"`
	ValorTotal    float64 `json:"valor_total,omitempty"`
}

// CategorySignal representa um sinal decisorio especifico da categoria do edital extraido via LLM.
type CategorySignal struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Value  string `json:"value"`
	Status string `json:"status"` // "ok" | "attention" | "blocker" | "unknown"
	Page   int    `json:"page,omitempty"`
	Clause string `json:"clause,omitempty"`
}

// StructuredEditalSummary consolida os dados estruturados extraidos do edital/TR via LLM.
type StructuredEditalSummary struct {
	ObjetoResumido         string           `json:"objeto_resumido,omitempty"`
	PrazoEntregaDias       *int             `json:"prazo_entrega_dias,omitempty"`
	PrazoEntregaTipo       string           `json:"prazo_entrega_tipo,omitempty"` // "dias_uteis" | "dias_corridos" | "imediato" | "outro"
	LocalEntregaEndereco   string           `json:"local_entrega_endereco,omitempty"`
	FreteModalidade        string           `json:"frete_modalidade,omitempty"` // "CIF" | "FOB" | "local" | "nao_informado"
	AmostraExigida         *bool            `json:"amostra_exigida,omitempty"`
	AtestadoTecnicoExigido *bool            `json:"atestado_tecnico_exigido,omitempty"`
	PrazoPagamentoDias     *int             `json:"prazo_pagamento_dias,omitempty"`
	PagamentoCondicao      string           `json:"pagamento_condicao,omitempty"`
	GarantiaMeses          *int             `json:"garantia_meses,omitempty"`
	ValidadeProduto        string           `json:"validade_produto,omitempty"`
	ValidadePropostaDias   *int             `json:"validade_proposta_dias,omitempty"`
	DisputaTipo            string           `json:"disputa_tipo,omitempty"` // "por_item" | "lote_unico" | "global"
	MarcaRegra             string           `json:"marca_regra,omitempty"`
	HabilitacaoResumo      []string         `json:"habilitacao_resumo,omitempty"`
	AlertasCriticos        []string         `json:"alertas_criticos,omitempty"`
	ExtractedItems         []ExtractedItem  `json:"extracted_items,omitempty"`
	CategorySlug           string           `json:"category_slug,omitempty"`
	CategoryLabel          string           `json:"category_label,omitempty"`
	CategorySignals        []CategorySignal `json:"category_signals,omitempty"`
}

// EditalAuditResult consolida o resultado da auditoria automatica de um edital no PNCP.
type EditalAuditResult struct {
	NumeroControlePNCP string                   `json:"numero_controle_pncp"`
	SourceDocType      string                   `json:"source_doc_type"`
	SourceDocTitle     string                   `json:"source_doc_title"`
	SourceURL          string                   `json:"source_url"`
	ContainerType      string                   `json:"container_type"` // "pdf" | "zip" | "none"
	TotalPages         int                      `json:"total_pages"`
	HasTRContent       bool                     `json:"has_tr_content"`
	FoundCount         int                      `json:"found_count"`
	ItemsPopulated     int                      `json:"items_populated,omitempty"`
	Notice             string                   `json:"notice,omitempty"`
	ExtractionEngine   string                   `json:"extraction_engine,omitempty"`
	LLMModel           string                   `json:"llm_model,omitempty"`
	Structured         *StructuredEditalSummary `json:"structured,omitempty"`
	Findings           []AuditFinding           `json:"findings"`
	Cached             bool                     `json:"cached"`
	AuditedAt          string                   `json:"audited_at"`
}

// FetchArquivos lista os arquivos/anexos publicados no PNCP para uma compra especifica.
func (c *Client) FetchArquivos(ctx context.Context, cnpj string, ano, seq int) ([]ArquivoRaw, error) {
	normCNPJ, err := contracts.NormalizeCNPJ(cnpj)
	if err != nil {
		return nil, fmt.Errorf("cnpj invalido: %w", err)
	}
	endpoint := fmt.Sprintf("%s/v1/orgaos/%s/compras/%d/%d/arquivos?pagina=1&tamanhoPagina=20",
		c.itemsBaseURL(), normCNPJ, ano, seq)
	var arquivos []ArquivoRaw
	if err := c.getJSONWithRetry(ctx, endpoint, &arquivos); err != nil {
		return nil, err
	}
	return arquivos, nil
}

// DownloadFileBytes baixa um arquivo binario (PDF/ZIP) respeitando rate-limit, retries e limite de tamanho.
func (c *Client) DownloadFileBytes(ctx context.Context, fileURL string, maxBytes int64) ([]byte, error) {
	fileURL = strings.TrimSpace(fileURL)
	if fileURL == "" {
		return nil, errors.New("url do arquivo vazia")
	}
	if maxBytes <= 0 {
		maxBytes = defaultMaxFileBytes
	}

	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if err := c.limiter.Wait(ctx); err != nil {
			return nil, fmt.Errorf("rate limiter wait: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
		if err != nil {
			return nil, fmt.Errorf("new request: %w", err)
		}
		req.Header.Set("User-Agent", "b2g-terminal/0.1")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
		} else {
			data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
			resp.Body.Close()

			if readErr != nil {
				lastErr = readErr
			} else if resp.StatusCode == http.StatusOK {
				return data, nil
			} else if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				lastErr = fmt.Errorf("download arquivo http %d", resp.StatusCode)
			} else {
				return nil, fmt.Errorf("download arquivo non-retryable http %d", resp.StatusCode)
			}
		}

		if attempt < c.maxRetries {
			backoff := c.baseBackoff << attempt
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
	}
	return nil, fmt.Errorf("download arquivo falhou apos %d tentativas: %w", c.maxRetries+1, lastErr)
}

// ExtractPDFPages extrai o texto pagina por pagina de um PDF em memoria, priorizando pdftotext com fallback Go.
func ExtractPDFPages(raw []byte) ([]string, error) {
	pages, _, err := extractPDFPagesWithEngine(raw)
	return pages, err
}

func extractPDFPagesWithEngine(raw []byte) ([]string, string, error) {
	if len(raw) == 0 {
		return nil, "", errors.New("conteudo PDF vazio")
	}

	if pdftotextPath, err := exec.LookPath("pdftotext"); err == nil && pdftotextPath != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		cmd := exec.CommandContext(ctx, pdftotextPath, "-layout", "-enc", "UTF-8", "-", "-")
		cmd.Stdin = bytes.NewReader(raw)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		if err := cmd.Run(); err == nil {
			rawOut := stdout.String()
			pages := strings.Split(rawOut, "\f")
			if len(pages) > 0 && pages[len(pages)-1] == "" && strings.HasSuffix(rawOut, "\f") {
				pages = pages[:len(pages)-1]
			}
			if len(pages) > 0 {
				return pages, "pdftotext", nil
			}
		}
	}

	pages, err := extractPDFPagesGo(raw)
	return pages, "go_pdf", err
}

func extractPDFPagesGo(raw []byte) (pages []string, err error) {
	if len(raw) == 0 {
		return nil, errors.New("conteudo PDF vazio")
	}

	var r *pdf.Reader
	var numPages int
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				err = fmt.Errorf("pdf malformado: %v", rec)
			}
		}()
		r, err = pdf.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return
		}
		numPages = r.NumPage()
	}()
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, errors.New("leitor PDF nulo")
	}

	pages = make([]string, 0, numPages)
	for p := 1; p <= numPages; p++ {
		text := extractSinglePDFPage(r, p)
		pages = append(pages, text)
	}
	return pages, nil
}

func extractSinglePDFPage(r *pdf.Reader, pageNum int) string {
	var out string
	func() {
		defer func() {
			if recover() != nil {
				out = ""
			}
		}()
		page := r.Page(pageNum)
		if page.V.IsNull() {
			return
		}
		txt, err := page.GetPlainText(nil)
		if err != nil {
			return
		}
		out = txt
	}()
	return out
}

// ExtractPagesFromContainer detecta PDF ou ZIP por magic bytes e retorna o texto das paginas.
func ExtractPagesFromContainer(raw []byte) (string, []string, error) {
	containerType, _, pages, err := ExtractPagesFromContainerWithEngine(raw)
	return containerType, pages, err
}

// ExtractPagesFromContainerWithEngine detecta PDF ou ZIP por magic bytes e retorna tipo, engine de PDF e paginas.
func ExtractPagesFromContainerWithEngine(raw []byte) (containerType string, pdfEngine string, pages []string, err error) {
	if bytes.HasPrefix(raw, []byte("%PDF")) {
		pages, engine, err := extractPDFPagesWithEngine(raw)
		if err != nil {
			return "pdf", engine, nil, err
		}
		return "pdf", engine, pages, nil
	}

	if bytes.HasPrefix(raw, []byte("PK\x03\x04")) {
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return "zip", "", nil, fmt.Errorf("arquivo ZIP invalido ou corrompido: %w", err)
		}

		var allPages []string
		pdfCount := 0
		for _, f := range zr.File {
			if f.FileInfo().IsDir() {
				continue
			}
			if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(f.Name)), ".pdf") {
				continue
			}
			if pdfCount >= maxZIPEntriesPDF {
				break
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			entryBytes, readErr := io.ReadAll(io.LimitReader(rc, defaultMaxFileBytes))
			rc.Close()
			if readErr != nil || len(entryBytes) == 0 {
				continue
			}
			pdfCount++
			if entryPages, eng, err := extractPDFPagesWithEngine(entryBytes); err == nil {
				if pdfEngine == "" || (pdfEngine != "pdftotext" && eng == "pdftotext") {
					pdfEngine = eng
				}
				allPages = append(allPages, entryPages...)
			}
		}

		if pdfCount == 0 {
			return "zip", "", nil, errors.New("nenhum arquivo PDF encontrado dentro do pacote ZIP")
		}
		if len(allPages) == 0 {
			return "zip", pdfEngine, nil, errors.New("nao foi possivel extrair paginas dos PDFs contidos no ZIP")
		}
		return "zip", pdfEngine, allPages, nil
	}

	return "none", "", nil, errors.New("formato de documento nao suportado (esperado PDF ou ZIP contendo PDF)")
}

type auditSpec struct {
	Key   string
	Label string
}

var auditSpecs = []auditSpec{
	{Key: "prazo_entrega", Label: "Prazo de Entrega"},
	{Key: "local_entrega", Label: "Local de Entrega / Frete"},
	{Key: "amostra", Label: "Exigência de Amostra"},
	{Key: "atestado_tecnico", Label: "Atestado Técnico"},
	{Key: "prazo_pagamento", Label: "Prazo de Pagamento"},
	{Key: "garantia_validade", Label: "Garantia / Validade"},
}

func emptyFindings() []AuditFinding {
	out := make([]AuditFinding, len(auditSpecs))
	for i, s := range auditSpecs {
		out[i] = AuditFinding{
			Key:       s.Key,
			Label:     s.Label,
			Found:     false,
			RiskLevel: "unknown",
		}
	}
	return out
}

var (
	tocDotsRe       = regexp.MustCompile(`\.{4,}|(?:\.\s+){4,}`)
	numberedHeadRe  = regexp.MustCompile(`^\s*\d+(?:\.\d+)*[\.\)\-\s]+`)
	multiSpaceRe    = regexp.MustCompile(`\s+`)
	durationRe      = regexp.MustCompile(`(?i)\b(?:em\s+ate\s+|ate\s+|prazo\s+(?:maximo\s+)?de\s+)?(\d+\s*(?:\([^)]+\)\s*)?(?:dias?\s*(?:uteis|corridos)?|horas?|mes(?:es)?|anos?)|imediata(?:mente)?)\b`)
	validadePctRe   = regexp.MustCompile(`(?i)\b(\d+\s*%\s*(?:da|do)\s*validade|\d+\s*(?:mes(?:es)?|anos?)\s*(?:de\s*)?(?:garantia|validade)?)\b`)
	freteTypeRe     = regexp.MustCompile(`(?i)\b(CIF|FOB|almoxarifado[^.,;\n]*|frete\s+incluso)\b`)

	prazoEntregaRe = regexp.MustCompile(`\b(?:prazo\s+(?:de|para)\s+entrega|prazo\s+maximo\s+de\s+entrega|entrega\s+dos\s+(?:bens|materiais|produtos|itens|objetos|equipamentos)|entregues?\s+no\s+prazo|prazo\s+de\s+fornecimento)\b`)
	localEntregaRe = regexp.MustCompile(`\b(?:local\s+(?:de|da)\s+entrega|locais\s+de\s+entrega|endereco\s+(?:de|para)\s+entrega|almoxarifado|frete|cif|fob|despesas\s+de\s+transporte|entregues?\s+na\s+sede|entregues?\s+no\s+)\b`)
	amostraRe      = regexp.MustCompile(`\b(?:amostras?|prova\s+de\s+conceito)\b`)
	atestadoRe     = regexp.MustCompile(`\b(?:atestados?\s+(?:de\s+)?capacidade\s+tecnica|atestados?\s+tecnicos?|qualificacao\s+tecnica|capacidade\s+tecnico[\s-]operacional|comprovacao\s+de\s+aptidao)\b`)
	prazoPgtoRe    = regexp.MustCompile(`\b(?:prazo\s+(?:de|para)\s+pagamento|condicoes\s+de\s+pagamento|pagamento\s+(?:sera(?:\s+(?:efetuado|realizado))?|ocorrera|em\s+ate|no\s+prazo\s+de)|liquidacao\s+e\s+pagamento|atesto\s+da\s+nota\s+fiscal|ordem\s+bancaria)\b`)
	garantiaRe     = regexp.MustCompile(`\b(?:garantia\s+(?:minima|do\s+produto|dos\s+(?:bens|materiais|produtos|itens|equipamentos)|contra\s+defeitos|legal|de\s+fabrica)|prazo\s+de\s+garantia|validade\s+(?:minima|dos\s+produtos|nao\s+inferior)|prazo\s+de\s+validade|vida\s+util)\b`)
)

var garantiaPenaltyBlocklist = []string{
	"multa",
	"sancao",
	"sancoes",
	"penalidade",
	"advertencia",
	"impedimento",
}

// AnalyzeEditalPages extrai os 6 Trava-Negocios em ordem fixa a partir das paginas do edital/TR.
func AnalyzeEditalPages(pages []string) []AuditFinding {
	findings := emptyFindings()
	if len(pages) == 0 {
		return findings
	}

	for pageIdx, rawPage := range pages {
		pageNum := pageIdx + 1
		paragraphs := splitAuditParagraphs(rawPage)
		for _, para := range paragraphs {
			folded := foldASCII(para)
			if folded == "" {
				continue
			}

			for i := range findings {
				if findings[i].Found {
					continue
				}
				if matchFinding(&findings[i], pageNum, para, folded) {
					continue
				}
			}
		}
	}

	return findings
}

func matchFinding(f *AuditFinding, pageNum int, original, folded string) bool {
	switch f.Key {
	case "prazo_entrega":
		loc := prazoEntregaRe.FindStringIndex(folded)
		if loc == nil {
			return false
		}
		f.Found = true
		f.Page = pageNum
		f.RiskLevel = "ok"
		f.Snippet = buildSnippet(original, loc[0])
		if m := durationRe.FindString(folded); m != "" {
			f.Highlight = strings.TrimSpace(m)
		} else {
			f.Highlight = "Prazo definido"
		}
		return true

	case "local_entrega":
		loc := localEntregaRe.FindStringIndex(folded)
		if loc == nil {
			return false
		}
		f.Found = true
		f.Page = pageNum
		f.RiskLevel = "ok"
		f.Snippet = buildSnippet(original, loc[0])
		if m := freteTypeRe.FindString(original); m != "" {
			f.Highlight = strings.TrimSpace(multiSpaceRe.ReplaceAllString(m, " "))
		} else {
			f.Highlight = "Local/Frete especificado"
		}
		return true

	case "amostra":
		loc := amostraRe.FindStringIndex(folded)
		if loc == nil {
			return false
		}
		f.Found = true
		f.Page = pageNum
		f.Snippet = buildSnippet(original, loc[0])
		if isAmostraDispensada(folded) {
			f.RiskLevel = "ok"
			f.Highlight = "Dispensada / Não exigida"
		} else {
			f.RiskLevel = "attention"
			f.Highlight = "Exigência de amostra"
		}
		return true

	case "atestado_tecnico":
		loc := atestadoRe.FindStringIndex(folded)
		if loc == nil {
			return false
		}
		f.Found = true
		f.Page = pageNum
		f.RiskLevel = "attention"
		f.Snippet = buildSnippet(original, loc[0])
		f.Highlight = "Atestado técnico exigido"
		return true

	case "prazo_pagamento":
		loc := prazoPgtoRe.FindStringIndex(folded)
		if loc == nil {
			return false
		}
		f.Found = true
		f.Page = pageNum
		f.RiskLevel = "ok"
		f.Snippet = buildSnippet(original, loc[0])
		if m := durationRe.FindString(folded); m != "" {
			f.Highlight = strings.TrimSpace(m)
		} else {
			f.Highlight = "Condição de pagamento definida"
		}
		return true

	case "garantia_validade":
		for _, blocked := range garantiaPenaltyBlocklist {
			if strings.Contains(folded, blocked) {
				return false
			}
		}
		loc := garantiaRe.FindStringIndex(folded)
		if loc == nil {
			return false
		}
		f.Found = true
		f.Page = pageNum
		f.RiskLevel = "ok"
		f.Snippet = buildSnippet(original, loc[0])
		if m := validadePctRe.FindString(original); m != "" {
			f.Highlight = strings.TrimSpace(multiSpaceRe.ReplaceAllString(m, " "))
		} else if m := durationRe.FindString(folded); m != "" {
			f.Highlight = strings.TrimSpace(m)
		} else {
			f.Highlight = "Garantia / Validade definida"
		}
		return true
	}
	return false
}

func isAmostraDispensada(folded string) bool {
	return strings.Contains(folded, "nao sera exigid") ||
		strings.Contains(folded, "nao serao exigid") ||
		strings.Contains(folded, "dispensad") ||
		strings.Contains(folded, "nao ha exigencia")
}

func splitAuditParagraphs(pageText string) []string {
	normalized := strings.ReplaceAll(pageText, "\r\n", "\n")
	rawLines := strings.Split(normalized, "\n")

	cleanLines := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			cleanLines = append(cleanLines, "")
			continue
		}
		if tocDotsRe.MatchString(trimmed) {
			continue
		}
		cleanLines = append(cleanLines, trimmed)
	}

	var paragraphs []string
	var cur []string
	flush := func() {
		if len(cur) == 0 {
			return
		}
		joined := strings.TrimSpace(multiSpaceRe.ReplaceAllString(strings.Join(cur, " "), " "))
		if joined != "" {
			paragraphs = append(paragraphs, joined)
		}
		cur = cur[:0]
	}

	for _, line := range cleanLines {
		if line == "" {
			flush()
			continue
		}
		if numberedHeadRe.MatchString(line) && len(cur) > 0 {
			flush()
		}
		cur = append(cur, line)
		if len(cur) >= 5 {
			flush()
		}
	}
	flush()

	return paragraphs
}

func buildSnippet(original string, _ int) string {
	clean := strings.TrimSpace(multiSpaceRe.ReplaceAllString(original, " "))
	const maxRunes = 280
	runesList := []rune(clean)
	if len(runesList) <= maxRunes {
		return clean
	}
	return strings.TrimSpace(string(runesList[:maxRunes])) + "..."
}

func foldASCII(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	folded, _, err := transform.String(t, strings.ToLower(s))
	if err != nil {
		return strings.ToLower(s)
	}
	return multiSpaceRe.ReplaceAllString(strings.TrimSpace(folded), " ")
}

// AuditEditalPages executa a auditoria deterministica sobre as paginas extraidas e detecta PDFs escaneados.
func AuditEditalPages(pages []string) EditalAuditResult {
	findings := AnalyzeEditalPages(pages)
	foundCount := 0
	for _, f := range findings {
		if f.Found {
			foundCount++
		}
	}

	hasTRContent := foundCount > 0 || len(pages) > 2
	notice := ""

	if len(pages) > 0 && avgNonSpaceChars(pages) < 40 && foundCount == 0 {
		hasTRContent = false
		notice = "O PDF parece ser um documento escaneado (imagem sem camada de texto). Não foi possível extrair o texto automaticamente; consulte o arquivo original no portal."
	} else if len(pages) <= 2 && foundCount == 0 {
		hasTRContent = false
		notice = "O anexo disponível no PNCP parece ser um ato/aviso resumido sem Termo de Referência completo. Consulte o documento integral no portal do órgão."
	}

	return EditalAuditResult{
		TotalPages:   len(pages),
		HasTRContent: hasTRContent,
		FoundCount:   foundCount,
		Notice:       notice,
		Findings:     findings,
	}
}

func countNonSpaceChars(s string) int {
	n := 0
	for _, r := range s {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

func totalNonSpaceChars(pages []string) int {
	total := 0
	for _, p := range pages {
		total += countNonSpaceChars(p)
	}
	return total
}

func avgNonSpaceChars(pages []string) float64 {
	if len(pages) == 0 {
		return 0
	}
	return float64(totalNonSpaceChars(pages)) / float64(len(pages))
}

func hasSufficientTextForLLM(pages []string) bool {
	if len(pages) == 0 {
		return false
	}
	total := totalNonSpaceChars(pages)
	return avgNonSpaceChars(pages) >= 40 || total >= 200
}

type scoredPage struct {
	idx   int
	score int
}

var (
	anexoIStartRe       = regexp.MustCompile(`\banexo\s*(?:i|1)\b`)
	anexoIHeadingRe     = regexp.MustCompile(`^anexo\s*(?:i|1)(?:\b|[\s\-–—:.])`)
	clausulaHeadingRe   = regexp.MustCompile(`^clausula\s+(?:primeira|segunda|terceira|quarta|quinta|1|2|3|4|5)\b`)
	horizSpacesRe       = regexp.MustCompile(`[ \t]{2,}`)
	multiBlankNewlineRe = regexp.MustCompile(`\n{3,}`)

	llmPageKeywords = []struct {
		term   string
		weight int
	}{
		{"prazo de entrega", 22},
		{"prazo para entrega", 22},
		{"prazo entrega", 22},
		{"prazo maximo de entrega", 22},
		{"local de entrega", 22},
		{"locais de entrega", 22},
		{"local entrega", 22},
		{"endereco de entrega", 20},
		{"endereco", 15},
		{"almoxarifado", 18},
		{"frete", 15},
		{"cif", 12},
		{"fob", 12},
		{"amostra", 20},
		{"prova de conceito", 18},
		{"atestado", 20},
		{"capacidade tecnica", 22},
		{"prazo de pagamento", 20},
		{"condicoes de pagamento", 18},
		{"pagamento", 14},
		{"garantia", 18},
		{"validade", 15},
		{"tabela de itens", 22},
		{"relacao de itens", 20},
		{"planilha de itens", 20},
		{"valor unitario", 15},
		{"valor total", 12},
		{"objeto", 8},
	}

	llmBoilerplatePenalties = []string{
		"infracoes e sancoes",
		"sancoes administrativas",
		"disposicoes gerais",
		"impugnacao",
		"recursos administrativos",
		"dos recursos",
	}
)

func foldNonTOCLines(raw string) string {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || tocDotsRe.MatchString(trimmed) {
			continue
		}
		kept = append(kept, trimmed)
	}
	return foldASCII(strings.Join(kept, " "))
}

func compactLayoutText(raw string) string {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		cleaned := strings.TrimSpace(horizSpacesRe.ReplaceAllString(line, " "))
		out = append(out, cleaned)
	}
	joined := strings.TrimSpace(strings.Join(out, "\n"))
	return multiBlankNewlineRe.ReplaceAllString(joined, "\n\n")
}

// extractTopHeadingLines extrai as primeiras linhas curtas nao-vazias da pagina (ignorando linhas de sumario)
// para detectar inicios reais de secoes/anexos sem confundir com mencoes no meio de paragrafos.
func extractTopHeadingLines(raw string, maxLines int) []string {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	headings := make([]string, 0, maxLines)
	seen := 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(horizSpacesRe.ReplaceAllString(line, " "))
		if trimmed == "" {
			continue
		}
		seen++
		if seen > maxLines {
			break
		}
		if tocDotsRe.MatchString(trimmed) {
			continue
		}
		folded := foldASCII(trimmed)
		if folded != "" && len(folded) <= 110 {
			headings = append(headings, folded)
		}
	}
	return headings
}

func isTRHeading(raw string) bool {
	for _, line := range extractTopHeadingLines(raw, 14) {
		if anexoIHeadingRe.MatchString(line) {
			return true
		}
		if strings.HasPrefix(line, "termo de referencia") ||
			line == "termo de referencia" ||
			(len(line) <= 85 && strings.Contains(line, "termo de referencia") && !strings.Contains(line, "conforme")) {
			return true
		}
		if len(line) <= 75 && (strings.Contains(line, "planilha de itens") || strings.Contains(line, "relacao de itens")) {
			return true
		}
	}
	return false
}

func isMinutaHeading(raw string) bool {
	for _, line := range extractTopHeadingLines(raw, 14) {
		if clausulaHeadingRe.MatchString(line) {
			return true
		}
		for _, term := range []string{
			"minuta de contrato",
			"minuta do contrato",
			"contrato de fornecimento",
			"contrato de prestacao",
			"termo de contrato",
			"que entre si celebram",
			"ata de registro de precos",
		} {
			if strings.Contains(line, term) && !strings.Contains(line, "conforme") && !strings.Contains(line, "constante") {
				return true
			}
		}
	}
	return false
}

func isHabilitacaoHeading(raw string) bool {
	for _, line := range extractTopHeadingLines(raw, 18) {
		for _, term := range []string{
			"da habilitacao",
			"habilitacao tecnica",
			"qualificacao tecnica",
			"documentos de habilitacao",
		} {
			if strings.Contains(line, term) && len(line) <= 85 {
				return true
			}
		}
	}
	return false
}

func isTRSectionStart(nonTOCFold string) bool {
	if nonTOCFold == "" {
		return false
	}
	if anexoIStartRe.MatchString(nonTOCFold) {
		return true
	}
	for _, term := range []string{
		"termo de referencia",
		"especificacao do objeto",
		"relacao de itens",
		"planilha de itens",
		"planilha orcamentaria",
	} {
		if strings.Contains(nonTOCFold, term) {
			return true
		}
	}
	return false
}

func isMinutaSectionStart(nonTOCFold string) bool {
	if nonTOCFold == "" {
		return false
	}
	for _, term := range []string{
		"minuta de contrato",
		"minuta do contrato",
		"contrato de fornecimento",
		"contrato de prestacao",
		"termo de contrato",
		"que entre si celebram",
		"clausula primeira",
		"clausula segunda",
		"clausula terceira",
	} {
		if strings.Contains(nonTOCFold, term) {
			return true
		}
	}
	return false
}

func isHabilitacaoSectionStart(nonTOCFold string) bool {
	if nonTOCFold == "" {
		return false
	}
	for _, term := range []string{
		"da habilitacao",
		"habilitacao tecnica",
		"qualificacao tecnica",
		"documentos de habilitacao",
	} {
		if strings.Contains(nonTOCFold, term) {
			return true
		}
	}
	return false
}

func isEditalCoverPreamble(nonTOCFold string) bool {
	if strings.HasPrefix(nonTOCFold, "termo de referencia") || strings.HasPrefix(nonTOCFold, "anexo i") {
		return false
	}
	return strings.Contains(nonTOCFold, "pregao") ||
		strings.Contains(nonTOCFold, "concorrencia") ||
		strings.Contains(nonTOCFold, "edital") ||
		strings.Contains(nonTOCFold, "aviso de licitacao")
}

func findSectionStartByHeadingOrFallback(rawPages []string, nonTOCFolded []string, headingMatcher func(string) bool, fallbackMatcher func(string) bool) int {
	// 1. Procura cabecalho real no topo da pagina (evitando mencoes no meio de frases do corpo do edital).
	firstHeading := -1
	for i, raw := range rawPages {
		if raw == "" || !headingMatcher(raw) {
			continue
		}
		if firstHeading == -1 {
			firstHeading = i
			if i == 0 && isEditalCoverPreamble(nonTOCFolded[i]) {
				continue
			}
			return i
		}
		return i
	}
	if firstHeading >= 0 {
		return firstHeading
	}
	// 2. Fallback para editais curtos sem cabecalhos isolados.
	firstMatch := -1
	for i, txt := range nonTOCFolded {
		if txt == "" || !fallbackMatcher(txt) {
			continue
		}
		if firstMatch == -1 {
			firstMatch = i
			if i == 0 && isEditalCoverPreamble(txt) {
				continue
			}
			return i
		}
		return i
	}
	return firstMatch
}

// SelectRelevantPagesForLLM seleciona paginas orientadas a secoes operacionais com janela continua,
// compactacao de espacos e alocacao de maxChars por prioridade (TR -> Contrato -> Habilitacao -> Capa -> demais).
func SelectRelevantPagesForLLM(pages []string, maxPages int, maxChars int) string {
	if maxPages <= 0 {
		maxPages = 18
	}
	if maxChars <= 0 {
		maxChars = 48000
	}
	if len(pages) == 0 {
		return ""
	}

	compacted := make([]string, len(pages))
	folded := make([]string, len(pages))
	nonTOCFolded := make([]string, len(pages))
	hasContent := false

	for i, raw := range pages {
		c := compactLayoutText(raw)
		if c == "" {
			continue
		}
		hasContent = true
		compacted[i] = c
		folded[i] = foldASCII(c)
		nonTOCFolded[i] = foldNonTOCLines(c)
	}
	if !hasContent {
		return ""
	}

	inPriority := make([]bool, len(pages))
	inSectionWindow := make([]bool, len(pages))
	priorityOrder := make([]int, 0, maxPages)

	enqueue := func(idx int, isWindow bool) {
		if idx < 0 || idx >= len(pages) || compacted[idx] == "" {
			return
		}
		if isWindow {
			inSectionWindow[idx] = true
		}
		if !inPriority[idx] {
			inPriority[idx] = true
			priorityOrder = append(priorityOrder, idx)
		}
	}

	enqueueWindow := func(startIdx, windowLen int) {
		if startIdx < 0 {
			return
		}
		for offset := 0; offset < windowLen && startIdx+offset < len(pages); offset++ {
			enqueue(startIdx+offset, true)
		}
	}

	// Ordem estrita de prioridade em 2 ondas para o budget de maxChars:
	// Onda 1 (nucleo obrigatorio — garante TR + Contrato + Habilitacao + Capa mesmo com maxChars apertado):
	trStart := findSectionStartByHeadingOrFallback(compacted, nonTOCFolded, isTRHeading, isTRSectionStart)
	minutaStart := findSectionStartByHeadingOrFallback(compacted, nonTOCFolded, isMinutaHeading, isMinutaSectionStart)
	habStart := findSectionStartByHeadingOrFallback(compacted, nonTOCFolded, isHabilitacaoHeading, isHabilitacaoSectionStart)

	enqueueWindow(trStart, 4)     // TR: objeto, tabela inicial de itens, prazos
	enqueueWindow(minutaStart, 3) // Contrato: partes, vigencia, pagamento, frete
	enqueueWindow(habStart, 2)    // Habilitacao / qualificacao tecnica
	enqueue(0, false)             // Capa / preambulo

	// Onda 2 (extensao operacional continua do TR e Contrato):
	if trStart >= 0 {
		enqueueWindow(trStart+4, 3) // completa 7 paginas continuas de TR
	}
	if minutaStart >= 0 {
		enqueueWindow(minutaStart+3, 1) // completa 4 paginas continuas de Contrato
	}

	// 5. Demais paginas ordenadas por score, penalizando fortemente boilerplate puro fora das janelas.
	rest := make([]scoredPage, 0, len(pages))
	for i := range pages {
		if inPriority[i] || compacted[i] == "" {
			continue
		}
		score := 0
		for _, kw := range llmPageKeywords {
			if strings.Contains(folded[i], kw.term) {
				score += kw.weight
			}
		}
		if tocDotsRe.MatchString(compacted[i]) {
			score -= 15
		}
		if countNonSpaceChars(compacted[i]) >= 200 {
			score += 5
		}
		if !inSectionWindow[i] {
			for _, bp := range llmBoilerplatePenalties {
				if strings.Contains(folded[i], bp) {
					score -= 45
				}
			}
		}
		rest = append(rest, scoredPage{idx: i, score: score})
	}

	sort.Slice(rest, func(i, j int) bool {
		if rest[i].score != rest[j].score {
			return rest[i].score > rest[j].score
		}
		return rest[i].idx < rest[j].idx
	})

	const highScoreThreshold = 15
	for _, c := range rest {
		enqueue(c.idx, false)
		if c.score >= highScoreThreshold && c.idx+1 < len(pages) {
			enqueue(c.idx+1, false)
		}
	}

	// Aloca o budget de maxPages e maxChars respeitando a ordem de prioridade (TR e Contrato nunca sao cortados).
	selected := make([]bool, len(pages))
	truncatedLen := make(map[int]int)
	selectedCount := 0
	usedChars := 0
	const footer = "\n\n"

	for _, idx := range priorityOrder {
		if selectedCount >= maxPages || usedChars >= maxChars {
			break
		}
		header := fmt.Sprintf("=== PAGINA %d ===\n", idx+1)
		blockLen := len(header) + len(compacted[idx]) + len(footer)
		if usedChars+blockLen <= maxChars {
			selected[idx] = true
			selectedCount++
			usedChars += blockLen
			continue
		}
		remaining := maxChars - usedChars - len(header) - len(footer)
		if remaining > 0 && (selectedCount == 0 || remaining >= 200) {
			selected[idx] = true
			truncatedLen[idx] = remaining
			selectedCount++
			usedChars = maxChars
		}
	}

	// Monta a string final em ordem crescente de pagina, adicionando overlap de 500 chars se houver folga.
	var sb strings.Builder
	for i := range pages {
		if !selected[i] {
			continue
		}
		header := fmt.Sprintf("=== PAGINA %d ===\n", i+1)
		body := compacted[i]
		if lim, ok := truncatedLen[i]; ok {
			body = truncateUTF8Bytes(body, lim)
		}
		sb.WriteString(header)
		sb.WriteString(body)
		sb.WriteString(footer)

		if i+1 < len(pages) && !selected[i+1] && compacted[i+1] != "" && sb.Len() < maxChars {
			overlapText := firstNRunes(compacted[i+1], 500)
			if overlapText != "" {
				ovHeader := fmt.Sprintf("[CONTINUACAO PAGINA %d (overlap)]\n", i+2)
				ovBlock := ovHeader + overlapText + footer
				if sb.Len()+len(ovBlock) <= maxChars {
					sb.WriteString(ovBlock)
				} else if rem := maxChars - sb.Len() - len(ovHeader) - len(footer); rem >= 80 {
					sb.WriteString(ovHeader)
					sb.WriteString(truncateUTF8Bytes(overlapText, rem))
					sb.WriteString(footer)
				}
			}
		}
	}

	return sb.String()
}

func firstNRunes(s string, n int) string {
	s = strings.TrimSpace(s)
	if s == "" || n <= 0 {
		return ""
	}
	count := 0
	for idx := range s {
		if count == n {
			return strings.TrimSpace(s[:idx])
		}
		count++
	}
	return s
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	var b strings.Builder
	b.Grow(maxBytes)
	for _, r := range s {
		rLen := len(string(r))
		if b.Len()+rLen > maxBytes {
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// DownloadAndAuditEdital busca os anexos no PNCP, baixa o melhor documento (TR/Edital) e audita as clausulas.
func DownloadAndAuditEdital(ctx context.Context, client *Client, numeroControle string) (EditalAuditResult, error) {
	res, err := DownloadAndAuditEditalWithLLM(ctx, client, nil, numeroControle)
	if err != nil {
		return EditalAuditResult{}, err
	}
	if res == nil {
		return EditalAuditResult{}, nil
	}
	return *res, nil
}

func inferCategorySlugFromPages(pages []string) string {
	if len(pages) == 0 {
		return taxonomy.Classify("")
	}
	compacted := make([]string, len(pages))
	nonTOCFolded := make([]string, len(pages))
	for i, raw := range pages {
		c := compactLayoutText(raw)
		if c == "" {
			continue
		}
		compacted[i] = c
		nonTOCFolded[i] = foldNonTOCLines(c)
	}
	var parts []string
	if compacted[0] != "" {
		parts = append(parts, firstNRunes(compacted[0], 3000))
	}
	trStart := findSectionStartByHeadingOrFallback(compacted, nonTOCFolded, isTRHeading, isTRSectionStart)
	if trStart >= 0 && trStart != 0 && compacted[trStart] != "" {
		parts = append(parts, firstNRunes(compacted[trStart], 3000))
	}
	if trStart >= 0 && trStart+1 < len(compacted) && compacted[trStart+1] != "" {
		parts = append(parts, firstNRunes(compacted[trStart+1], 2000))
	}
	return taxonomy.Classify(strings.Join(parts, "\n"))
}

// DownloadAndAuditEditalWithLLM busca os anexos no PNCP, executa auditoria deterministica e enriquece via LLM quando configurado.
func DownloadAndAuditEditalWithLLM(ctx context.Context, client *Client, llmCfg *LLMConfig, numeroControle string) (*EditalAuditResult, error) {
	return DownloadAndAuditEditalWithOptions(ctx, client, llmCfg, numeroControle, "")
}

// DownloadAndAuditEditalWithOptions busca os anexos no PNCP, executa auditoria deterministica e enriquece via LLM para uma categoria especifica.
func DownloadAndAuditEditalWithOptions(ctx context.Context, client *Client, llmCfg *LLMConfig, numeroControle string, categorySlug string) (*EditalAuditResult, error) {
	numeroControle = strings.TrimSpace(numeroControle)
	cnpj, ano, seq, err := ParseNumeroControlePNCP(numeroControle)
	if err != nil {
		return nil, err
	}
	if client == nil {
		client = NewClient()
	}

	arquivos, err := client.FetchArquivos(ctx, cnpj, ano, seq)
	if err != nil {
		return nil, fmt.Errorf("fetch arquivos pncp: %w", err)
	}

	auditedAt := time.Now().UTC().Format(time.RFC3339)
	if len(arquivos) == 0 {
		return &EditalAuditResult{
			NumeroControlePNCP: numeroControle,
			ContainerType:      "none",
			TotalPages:         0,
			HasTRContent:       false,
			FoundCount:         0,
			Notice:             "Nenhum arquivo anexado no PNCP para este edital.",
			Findings:           emptyFindings(),
			Cached:             false,
			AuditedAt:          auditedAt,
		}, nil
	}

	best, ok := selectBestArquivo(arquivos)
	if !ok {
		return &EditalAuditResult{
			NumeroControlePNCP: numeroControle,
			ContainerType:      "none",
			TotalPages:         0,
			HasTRContent:       false,
			FoundCount:         0,
			Notice:             "Nenhum arquivo anexado no PNCP para este edital.",
			Findings:           emptyFindings(),
			Cached:             false,
			AuditedAt:          auditedAt,
		}, nil
	}

	fileURL := resolveArquivoURL(client, best)
	raw, err := client.DownloadFileBytes(ctx, fileURL, defaultMaxFileBytes)
	if err != nil {
		return nil, fmt.Errorf("download arquivo edital: %w", err)
	}

	containerType, pdfEngine, pages, err := ExtractPagesFromContainerWithEngine(raw)
	if err != nil {
		return nil, err
	}

	res := AuditEditalPages(pages)
	res.NumeroControlePNCP = numeroControle
	res.SourceDocType = strings.TrimSpace(best.TipoDocumentoNome)
	res.SourceDocTitle = strings.TrimSpace(best.Titulo)
	res.SourceURL = fileURL
	res.ContainerType = containerType
	res.ExtractionEngine = pdfEngine + "+regex"
	res.Cached = false
	res.AuditedAt = auditedAt

	resolvedCategory := strings.ToLower(strings.TrimSpace(categorySlug))
	if resolvedCategory == "" || !taxonomy.IsValidNiche(resolvedCategory) {
		resolvedCategory = inferCategorySlugFromPages(pages)
	}

	if llmCfg != nil && llmCfg.Enabled() && hasSufficientTextForLLM(pages) {
		if err := EnrichAuditWithLLMForCategory(ctx, llmCfg, &res, pages, resolvedCategory); err == nil {
			res.ExtractionEngine = pdfEngine + "+llm"
			res.LLMModel = effectiveLLMModel(llmCfg)
		}
	}

	return &res, nil
}

func selectBestArquivo(arquivos []ArquivoRaw) (ArquivoRaw, bool) {
	bestPriority := 99
	var best ArquivoRaw
	found := false

	for _, a := range arquivos {
		if strings.TrimSpace(a.URL) == "" && strings.TrimSpace(a.URI) == "" {
			continue
		}
		tipo := foldASCII(a.TipoDocumentoNome)
		priority := 3
		switch {
		case strings.Contains(tipo, "termo"):
			priority = 1
		case strings.Contains(tipo, "edital"):
			priority = 2
		}
		if !found || priority < bestPriority {
			best = a
			bestPriority = priority
			found = true
			if priority == 1 {
				break
			}
		}
	}
	return best, found
}

func resolveArquivoURL(client *Client, a ArquivoRaw) string {
	u := strings.TrimSpace(a.URL)
	if u == "" {
		u = strings.TrimSpace(a.URI)
	}
	if strings.HasPrefix(u, "/") {
		base := strings.TrimRight(client.itemsBaseURL(), "/")
		if client.baseURL == DefaultBaseURL {
			base = "https://pncp.gov.br"
		}
		return base + u
	}
	return u
}
