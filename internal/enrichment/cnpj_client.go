package enrichment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

const (
	defaultBrasilAPIBase    = "https://brasilapi.com.br"
	defaultMinhaReceitaBase = "https://minhareceita.org"
	defaultHTTPTimeout      = 4 * time.Second
	maxResponseBytes        = 2 << 20
)

// SupplierProfile representa o perfil cadastral e societario (QSA) de um fornecedor por CNPJ.
type SupplierProfile struct {
	CNPJ                string   `json:"cnpj"`
	RazaoSocial         string   `json:"razao_social"`
	Porte               string   `json:"porte"`
	Municipio           string   `json:"municipio"`
	UF                  string   `json:"uf"`
	CapitalSocial       float64  `json:"capital_social"`
	DataInicioAtividade string   `json:"data_inicio_atividade"`
	CNAEPrincipal       string   `json:"cnae_principal"`
	SituacaoCadastral   string   `json:"situacao_cadastral"`
	Socios              []string `json:"socios"`
	Source              string   `json:"source"`
}

// SharedPartnerInfo identifica um socio compartilhado entre dois ou mais CNPJs.
type SharedPartnerInfo struct {
	PartnerName string   `json:"partner_name"`
	CNPJs       []string `json:"cnpjs"`
}

// CNPJClient consulta dados cadastrais e QSA na BrasilAPI com fallback automatico na Minha Receita.
type CNPJClient struct {
	brasilAPIBase    string
	minhaReceitaBase string
	httpClient       *http.Client
}

// NewCNPJClient cria um cliente configurado para BrasilAPI e Minha Receita com timeout de 4s.
func NewCNPJClient() *CNPJClient {
	return &CNPJClient{
		brasilAPIBase:    defaultBrasilAPIBase,
		minhaReceitaBase: defaultMinhaReceitaBase,
		httpClient: &http.Client{
			Timeout: defaultHTTPTimeout,
		},
	}
}

// NewCNPJClientWithBases cria um cliente com URLs e http.Client customizados (ex.: httptest.Server).
func NewCNPJClientWithBases(brasilAPI, minhaReceita string, hc *http.Client) *CNPJClient {
	if hc == nil {
		hc = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return &CNPJClient{
		brasilAPIBase:    strings.TrimRight(strings.TrimSpace(brasilAPI), "/"),
		minhaReceitaBase: strings.TrimRight(strings.TrimSpace(minhaReceita), "/"),
		httpClient:       hc,
	}
}

type receitaAPIPayload struct {
	RazaoSocial                string  `json:"razao_social"`
	Porte                      string  `json:"porte"`
	Municipio                  string  `json:"municipio"`
	UF                         string  `json:"uf"`
	CapitalSocial              float64 `json:"capital_social"`
	DataInicioAtividade        string  `json:"data_inicio_atividade"`
	CNAEFiscalDescricao        string  `json:"cnae_fiscal_descricao"`
	DescricaoSituacaoCadastral string  `json:"descricao_situacao_cadastral"`
	QSA                        []struct {
		NomeSocio string `json:"nome_socio"`
	} `json:"qsa"`
}

// Lookup normaliza o CNPJ (14 digitos) e consulta BrasilAPI, fazendo fallback na Minha Receita.
func (c *CNPJClient) Lookup(ctx context.Context, rawCNPJ string) (SupplierProfile, error) {
	cnpj, err := contracts.NormalizeCNPJ(rawCNPJ)
	if err != nil {
		return SupplierProfile{}, err
	}

	var errs []string
	if c.brasilAPIBase != "" {
		prof, err := c.fetchFrom(ctx, c.brasilAPIBase+"/api/cnpj/v1/"+cnpj, cnpj, "brasilapi")
		if err == nil {
			return prof, nil
		}
		errs = append(errs, fmt.Sprintf("brasilapi: %v", err))
	}

	if c.minhaReceitaBase != "" {
		prof, err := c.fetchFrom(ctx, c.minhaReceitaBase+"/"+cnpj, cnpj, "minhareceita")
		if err == nil {
			return prof, nil
		}
		errs = append(errs, fmt.Sprintf("minhareceita: %v", err))
	}

	if len(errs) == 0 {
		return SupplierProfile{}, errors.New("nenhuma base CNPJ configurada")
	}
	return SupplierProfile{}, errors.New(strings.Join(errs, "; "))
}

func (c *CNPJClient) fetchFrom(ctx context.Context, endpoint, cnpj, source string) (SupplierProfile, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return SupplierProfile{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "b2g-terminal/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return SupplierProfile{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return SupplierProfile{}, fmt.Errorf("status HTTP %d", resp.StatusCode)
	}

	var payload receitaAPIPayload
	dec := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes))
	if err := dec.Decode(&payload); err != nil {
		return SupplierProfile{}, fmt.Errorf("decode payload: %w", err)
	}

	socios := make([]string, 0, len(payload.QSA))
	seen := make(map[string]struct{}, len(payload.QSA))
	for _, s := range payload.QSA {
		name := normalizeUpperTrim(s.NomeSocio)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		socios = append(socios, name)
	}

	return SupplierProfile{
		CNPJ:                cnpj,
		RazaoSocial:         strings.TrimSpace(payload.RazaoSocial),
		Porte:               strings.TrimSpace(payload.Porte),
		Municipio:           normalizeUpperTrim(payload.Municipio),
		UF:                  normalizeUpperTrim(payload.UF),
		CapitalSocial:       payload.CapitalSocial,
		DataInicioAtividade: strings.TrimSpace(payload.DataInicioAtividade),
		CNAEPrincipal:       strings.TrimSpace(payload.CNAEFiscalDescricao),
		SituacaoCadastral:   strings.TrimSpace(payload.DescricaoSituacaoCadastral),
		Socios:              socios,
		Source:              source,
	}, nil
}

// ClassifyProximity classifica a proximidade geografica entre o fornecedor e o orgao do edital.
func ClassifyProximity(supplierMun, supplierUF, tenderMun, tenderUF string) (level string, label string) {
	supMunNorm := normalizeCompareText(supplierMun)
	supUFNorm := normalizeCompareText(supplierUF)
	tenMunNorm := normalizeCompareText(tenderMun)
	tenUFNorm := normalizeCompareText(tenderUF)

	if supUFNorm == "" {
		return "unknown", ""
	}

	supMunDisplay := strings.TrimSpace(supplierMun)
	supUFDisplay := strings.ToUpper(strings.TrimSpace(supplierUF))

	if supUFNorm == tenUFNorm && supMunNorm != "" && supMunNorm == tenMunNorm {
		return "local", "Local (mesmo município)"
	}
	if supUFNorm == tenUFNorm {
		if supMunDisplay == "" {
			return "same_state", fmt.Sprintf("Mesmo estado (%s)", supUFDisplay)
		}
		return "same_state", fmt.Sprintf("Mesmo estado (%s/%s)", supMunDisplay, supUFDisplay)
	}
	if supMunDisplay == "" {
		return "other_state", fmt.Sprintf("Outro estado (%s)", supUFDisplay)
	}
	return "other_state", fmt.Sprintf("Outro estado (%s/%s)", supMunDisplay, supUFDisplay)
}

// DetectSharedPartners identifica socios (len >= 4) presentes em 2 ou mais CNPJs distintos.
func DetectSharedPartners(profiles []SupplierProfile) (byCNPJ map[string][]string, alerts []SharedPartnerInfo) {
	byCNPJ = make(map[string][]string)
	partnerToCNPJs := make(map[string]map[string]struct{})

	for _, p := range profiles {
		cnpj := strings.TrimSpace(p.CNPJ)
		if digits := contracts.DigitsOnly(cnpj); len(digits) == 14 {
			cnpj = digits
		}
		if cnpj == "" {
			continue
		}
		for _, rawSocio := range p.Socios {
			partner := normalizeUpperTrim(rawSocio)
			if len(partner) < 4 {
				continue
			}
			set, ok := partnerToCNPJs[partner]
			if !ok {
				set = make(map[string]struct{})
				partnerToCNPJs[partner] = set
			}
			set[cnpj] = struct{}{}
		}
	}

	sharedNames := make([]string, 0)
	for partner, cnpjSet := range partnerToCNPJs {
		if len(cnpjSet) >= 2 {
			sharedNames = append(sharedNames, partner)
		}
	}
	sort.Strings(sharedNames)

	alerts = make([]SharedPartnerInfo, 0, len(sharedNames))
	for _, partner := range sharedNames {
		cnpjSet := partnerToCNPJs[partner]
		cnpjs := make([]string, 0, len(cnpjSet))
		for cnpj := range cnpjSet {
			cnpjs = append(cnpjs, cnpj)
		}
		sort.Strings(cnpjs)

		alerts = append(alerts, SharedPartnerInfo{
			PartnerName: partner,
			CNPJs:       cnpjs,
		})
		for _, cnpj := range cnpjs {
			byCNPJ[cnpj] = append(byCNPJ[cnpj], partner)
		}
	}

	return byCNPJ, alerts
}

func normalizeUpperTrim(s string) string {
	return strings.Join(strings.Fields(strings.ToUpper(strings.TrimSpace(s))), " ")
}

func normalizeCompareText(s string) string {
	trimmed := strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if trimmed == "" {
		return ""
	}
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	clean, _, err := transform.String(t, trimmed)
	if err != nil {
		clean = trimmed
	}
	return strings.ToUpper(clean)
}

var maintenanceTenderKeywords = []string{
	"manutencao",
	"revisao",
	"conserto",
	"reparo",
	"oficina",
	"mecanica",
	"alinhamento",
	"balanceamento",
	"troca de oleo",
}

var maintenanceCNAEKeywords = []string{
	"manutencao",
	"reparacao",
	"mecanica",
	"oficina",
	"borracharia",
	"retifica",
	"lanternagem",
}

var incompatibleMaintenanceCNAEKeywords = []string{
	"fabricacao de cabines",
	"carrocerias",
	"reboques",
	"comercio por atacado de automoveis",
	"comercio atacadista de maquinas",
	"tratores",
	"implementos agricolas",
}

var automotiveContextKeywords = []string{
	"veiculo",
	"automovel",
	"automoveis",
	"automotivo",
	"automotiva",
	"caminhao",
	"caminhoes",
	"frota",
	"pneu",
	"oleo",
	"freio",
	"suspensao",
	"alinhamento",
	"balanceamento",
	"revisao",
	"motor",
	"oficina",
}

var incompatibleAutomotiveOtherSectorCNAEKeywords = []string{
	"lanchonete",
	"restaurante",
	"alimentacao",
	"padaria",
	"bebida",
	"jardinagem",
	"paisagismo",
	"limpeza",
	"vestuario",
	"papelaria",
	"construcao de edificios",
	"obras de terraplenagem",
	"hospitalar",
	"farmacia",
	"odontolog",
}

var cnaeStopwords = map[string]struct{}{
	"para": {}, "sobre": {}, "entre": {}, "outros": {}, "outras": {},
	"comercio": {}, "servicos": {}, "servico": {}, "contratacao": {}, "aquisicao": {},
	"fornecimento": {}, "empresa": {}, "geral": {}, "gerais": {}, "novos": {}, "usados": {},
	"varejista": {}, "atacadista": {}, "produtos": {}, "artigos": {},
}

// ScoreCNAECompatibility avalia a compatibilidade entre o CNAE principal do fornecedor e o objeto do edital.
func ScoreCNAECompatibility(cnaePrincipal, tenderObject string) (score int, compatible bool) {
	cnaeNorm := normalizeLowerAlphaNum(cnaePrincipal)
	objNorm := normalizeLowerAlphaNum(tenderObject)
	if cnaeNorm == "" || objNorm == "" {
		return 0, true
	}

	if containsAnySubstring(objNorm, maintenanceTenderKeywords...) {
		if containsAnySubstring(cnaeNorm, maintenanceCNAEKeywords...) {
			return 20, true
		}
		if !containsAnySubstring(cnaeNorm, "manutencao", "reparacao") {
			if containsAnySubstring(cnaeNorm, incompatibleMaintenanceCNAEKeywords...) {
				return -20, false
			}
			if containsAnySubstring(objNorm, automotiveContextKeywords...) &&
				containsAnySubstring(cnaeNorm, incompatibleAutomotiveOtherSectorCNAEKeywords...) {
				return -20, false
			}
		}
	}

	cnaeTokens := extractTechnicalTokens(cnaeNorm)
	objTokens := extractTechnicalTokens(objNorm)
	for _, ot := range objTokens {
		for _, ct := range cnaeTokens {
			if ot == ct || (len(ot) >= 5 && len(ct) >= 5 && ot[:5] == ct[:5]) {
				score += 5
				break
			}
		}
		if score >= 15 {
			return 15, true
		}
	}
	return score, true
}

func normalizeLowerAlphaNum(s string) string {
	clean := normalizeCompareText(s)
	if clean == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(clean))
	for _, r := range clean {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func containsAnySubstring(text string, needles ...string) bool {
	for _, n := range needles {
		if strings.Contains(text, n) {
			return true
		}
	}
	return false
}

func extractTechnicalTokens(norm string) []string {
	fields := strings.Fields(norm)
	out := make([]string, 0, len(fields))
	seen := make(map[string]struct{}, len(fields))
	for _, tok := range fields {
		if len(tok) < 5 {
			continue
		}
		if _, isStop := cnaeStopwords[tok]; isStop {
			continue
		}
		if _, dup := seen[tok]; dup {
			continue
		}
		seen[tok] = struct{}{}
		out = append(out, tok)
	}
	return out
}
