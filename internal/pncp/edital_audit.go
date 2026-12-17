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
	Highlight string `json:"highlight,omitempty"`
	Snippet   string `json:"snippet,omitempty"`
	RiskLevel string `json:"risk_level"` // "ok" | "attention" | "unknown"
}

// StructuredEditalSummary consolida os dados estruturados extraidos do edital/TR via LLM.
type StructuredEditalSummary struct {
	ObjetoResumido         string   `json:"objeto_resumido,omitempty"`
	PrazoEntregaDias       *int     `json:"prazo_entrega_dias,omitempty"`
	PrazoEntregaTipo       string   `json:"prazo_entrega_tipo,omitempty"` // "dias_uteis" | "dias_corridos" | "imediato" | "outro"
	FreteModalidade        string   `json:"frete_modalidade,omitempty"`   // "CIF" | "FOB" | "local" | "nao_informado"
	AmostraExigida         *bool    `json:"amostra_exigida,omitempty"`
	AtestadoTecnicoExigido *bool    `json:"atestado_tecnico_exigido,omitempty"`
	PrazoPagamentoDias     *int     `json:"prazo_pagamento_dias,omitempty"`
	GarantiaMeses          *int     `json:"garantia_meses,omitempty"`
	HabilitacaoResumo      []string `json:"habilitacao_resumo,omitempty"`
	AlertasCriticos        []string `json:"alertas_criticos,omitempty"`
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
	pageNum int
	text    string
	score   int
}

var llmPageKeywords = []struct {
	term   string
	weight int
}{
	{"termo de referencia", 30},
	{"anexo i", 25},
	{"anexo 1", 25},
	{"habilitacao", 22},
	{"qualificacao tecnica", 25},
	{"prazo de entrega", 22},
	{"prazo para entrega", 22},
	{"prazo maximo de entrega", 22},
	{"local de entrega", 22},
	{"locais de entrega", 22},
	{"endereco de entrega", 20},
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
	{"pagamento", 12},
	{"garantia", 18},
	{"validade", 15},
	{"objeto", 8},
}

// SelectRelevantPagesForLLM pontua e seleciona as paginas mais relevantes do edital/TR dentro do limite de paginas e caracteres.
func SelectRelevantPagesForLLM(pages []string, maxPages int, maxChars int) string {
	if maxPages <= 0 {
		maxPages = 10
	}
	if maxChars <= 0 {
		maxChars = 28000
	}
	if len(pages) == 0 {
		return ""
	}

	candidates := make([]scoredPage, 0, len(pages))
	for i, raw := range pages {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		folded := foldASCII(trimmed)
		score := 0
		for _, kw := range llmPageKeywords {
			if strings.Contains(folded, kw.term) {
				score += kw.weight
			}
		}
		if tocDotsRe.MatchString(trimmed) {
			score -= 15
		}
		if nonSpace := countNonSpaceChars(trimmed); nonSpace >= 200 {
			score += 5
		}
		candidates = append(candidates, scoredPage{
			pageNum: i + 1,
			text:    trimmed,
			score:   score,
		})
	}
	if len(candidates) == 0 {
		return ""
	}

	var selected []scoredPage
	selectedSet := make(map[int]bool, maxPages)

	// Sempre inclui a pagina 1 (cabecalho/objeto) se nao vazia.
	if candidates[0].pageNum == 1 {
		selected = append(selected, candidates[0])
		selectedSet[1] = true
	}

	rest := make([]scoredPage, 0, len(candidates))
	for _, c := range candidates {
		if !selectedSet[c.pageNum] {
			rest = append(rest, c)
		}
	}
	sort.Slice(rest, func(i, j int) bool {
		if rest[i].score != rest[j].score {
			return rest[i].score > rest[j].score
		}
		return rest[i].pageNum < rest[j].pageNum
	})

	for _, c := range rest {
		if len(selected) >= maxPages {
			break
		}
		selected = append(selected, c)
	}

	// Ordena pelo numero original da pagina.
	sort.Slice(selected, func(i, j int) bool {
		return selected[i].pageNum < selected[j].pageNum
	})

	var sb strings.Builder
	for _, p := range selected {
		header := fmt.Sprintf("=== PAGINA %d ===\n", p.pageNum)
		footer := "\n\n"
		block := header + p.text + footer
		if sb.Len()+len(block) <= maxChars {
			sb.WriteString(block)
			continue
		}
		remaining := maxChars - sb.Len() - len(header) - len(footer)
		if remaining > 0 && (sb.Len() == 0 || remaining >= 200) {
			sb.WriteString(header)
			sb.WriteString(truncateUTF8Bytes(p.text, remaining))
			sb.WriteString(footer)
		}
		break
	}

	return sb.String()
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

// DownloadAndAuditEditalWithLLM busca os anexos no PNCP, executa auditoria deterministica e enriquece via LLM quando configurado.
func DownloadAndAuditEditalWithLLM(ctx context.Context, client *Client, llmCfg *LLMConfig, numeroControle string) (*EditalAuditResult, error) {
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

	if llmCfg != nil && llmCfg.Enabled() && hasSufficientTextForLLM(pages) {
		if err := EnrichAuditWithLLM(ctx, llmCfg, &res, pages); err == nil {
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
