package matcher

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var (
	reUnitSpace = regexp.MustCompile(`(\d+)\s+(MG|ML|MCG|G|KG|L|UI)\b`)
	reDecimal   = regexp.MustCompile(`(\d+),(\d+)`)
	reNonAlnum  = regexp.MustCompile(`[^A-Z0-9.%]+`)
)

// NormalizeDescription padroniza descricoes sujas de editais (acentos, caixa, virgulas e unidades).
// Ex: "Dipirona Sódica 500 mg - Comprimido" -> "DIPIRONA SODICA 500MG COMPRIMIDO"
func NormalizeDescription(raw string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	clean, _, err := transform.String(t, raw)
	if err != nil {
		clean = raw
	}
	clean = strings.ToUpper(strings.TrimSpace(clean))
	clean = reDecimal.ReplaceAllString(clean, "$1.$2")
	clean = reNonAlnum.ReplaceAllString(clean, " ")
	clean = reUnitSpace.ReplaceAllString(clean, "$1$2")
	return strings.Join(strings.Fields(clean), " ")
}

// TokenOverlapRatio mede a fracao dos tokens do SKU que aparecem na descricao do edital.
func TokenOverlapRatio(skuDescNorm, itemDescNorm string) float64 {
	skuTokens := significantTokens(skuDescNorm)
	if len(skuTokens) == 0 {
		return 0
	}
	itemSet := make(map[string]struct{})
	for _, tok := range significantTokens(itemDescNorm) {
		itemSet[tok] = struct{}{}
	}
	hits := 0
	for _, tok := range skuTokens {
		if _, ok := itemSet[tok]; ok {
			hits++
		}
	}
	return float64(hits) / float64(len(skuTokens))
}

func significantTokens(normStr string) []string {
	var out []string
	for _, tok := range strings.Fields(normStr) {
		if len(tok) >= 2 {
			out = append(out, tok)
		}
	}
	return out
}
