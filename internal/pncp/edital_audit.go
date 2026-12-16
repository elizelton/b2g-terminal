package pncp

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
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

// EditalAuditResult consolida o resultado da auditoria automatica de um edital no PNCP.
type EditalAuditResult struct {
	NumeroControlePNCP string         `json:"numero_controle_pncp"`
	SourceDocType      string         `json:"source_doc_type"`
	SourceDocTitle     string         `json:"source_doc_title"`
	SourceURL          string         `json:"source_url"`
	ContainerType      string         `json:"container_type"` // "pdf" | "zip" | "none"
	TotalPages         int            `json:"total_pages"`
	HasTRContent       bool           `json:"has_tr_content"`
	FoundCount         int            `json:"found_count"`
	Notice             string         `json:"notice,omitempty"`
	Findings           []AuditFinding `json:"findings"`
	Cached             bool           `json:"cached"`
	AuditedAt          string         `json:"audited_at"`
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

// ExtractPDFPages extrai o texto pagina por pagina de um PDF em memoria, com protecao contra panic.
func ExtractPDFPages(raw []byte) (pages []string, err error) {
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
	if bytes.HasPrefix(raw, []byte("%PDF")) {
		pages, err := ExtractPDFPages(raw)
		if err != nil {
			return "pdf", nil, err
		}
		return "pdf", pages, nil
	}

	if bytes.HasPrefix(raw, []byte("PK\x03\x04")) {
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return "zip", nil, fmt.Errorf("arquivo ZIP invalido ou corrompido: %w", err)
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
			if pages, err := ExtractPDFPages(entryBytes); err == nil {
				allPages = append(allPages, pages...)
			}
		}

		if pdfCount == 0 {
			return "zip", nil, errors.New("nenhum arquivo PDF encontrado dentro do pacote ZIP")
		}
		if len(allPages) == 0 {
			return "zip", nil, errors.New("nao foi possivel extrair paginas dos PDFs contidos no ZIP")
		}
		return "zip", allPages, nil
	}

	return "none", nil, errors.New("formato de documento nao suportado (esperado PDF ou ZIP contendo PDF)")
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

// DownloadAndAuditEdital busca os anexos no PNCP, baixa o melhor documento (TR/Edital) e audita as clausulas.
func DownloadAndAuditEdital(ctx context.Context, client *Client, numeroControle string) (EditalAuditResult, error) {
	numeroControle = strings.TrimSpace(numeroControle)
	cnpj, ano, seq, err := ParseNumeroControlePNCP(numeroControle)
	if err != nil {
		return EditalAuditResult{}, err
	}
	if client == nil {
		client = NewClient()
	}

	arquivos, err := client.FetchArquivos(ctx, cnpj, ano, seq)
	if err != nil {
		return EditalAuditResult{}, fmt.Errorf("fetch arquivos pncp: %w", err)
	}

	auditedAt := time.Now().UTC().Format(time.RFC3339)
	if len(arquivos) == 0 {
		return EditalAuditResult{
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
		return EditalAuditResult{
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
		return EditalAuditResult{}, fmt.Errorf("download arquivo edital: %w", err)
	}

	containerType, pages, err := ExtractPagesFromContainer(raw)
	if err != nil {
		return EditalAuditResult{}, err
	}

	findings := AnalyzeEditalPages(pages)
	foundCount := 0
	for _, f := range findings {
		if f.Found {
			foundCount++
		}
	}

	hasTRContent := foundCount > 0 || len(pages) > 2
	notice := ""
	if len(pages) <= 2 && foundCount == 0 {
		hasTRContent = false
		notice = "O anexo disponível no PNCP parece ser um ato/aviso resumido sem Termo de Referência completo. Consulte o documento integral no portal do órgão."
	}

	return EditalAuditResult{
		NumeroControlePNCP: numeroControle,
		SourceDocType:      strings.TrimSpace(best.TipoDocumentoNome),
		SourceDocTitle:     strings.TrimSpace(best.Titulo),
		SourceURL:          fileURL,
		ContainerType:      containerType,
		TotalPages:         len(pages),
		HasTRContent:       hasTRContent,
		FoundCount:         foundCount,
		Notice:             notice,
		Findings:           findings,
		Cached:             false,
		AuditedAt:          auditedAt,
	}, nil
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
