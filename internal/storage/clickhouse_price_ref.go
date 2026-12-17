package storage

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

// ItemPriceReference representa a referencia historica de preco de um item de edital
// obtida por codigo CATMAT exato ou por similaridade textual.
type ItemPriceReference struct {
	NumeroItem          uint32   `json:"numero_item"`
	MatchSource         string   `json:"match_source"` // "catmat" | "text_similarity"
	SampleCount         int      `json:"sample_count"`
	MinPrice            float64  `json:"min_price"`
	P25                 float64  `json:"p25"`
	Median              float64  `json:"median"`
	P75                 float64  `json:"p75"`
	MaxPrice            float64  `json:"max_price"`
	DeltaVsEstimatedPct float64  `json:"delta_vs_estimated_pct"` // ((est - median) / est) * 100; positivo = estimado acima do historico
	MatchedTerms        []string `json:"matched_terms,omitempty"`
}

type priceCandidateRow struct {
	CodigoCATMAT            string  `json:"codigo_catmat"`
	Descricao               string  `json:"descricao"`
	UnidadeMedida           string  `json:"unidade_medida"`
	ValorUnitarioHomologado float64 `json:"valor_unitario_homologado"`
	UF                      string  `json:"uf"`
}

// ComputeItemPriceReferences calcula referencias de preco historico para cada item,
// priorizando match exato de CATMAT e fazendo fallback para similaridade textual.
func ComputeItemPriceReferences(items []EditalItemRow, candidates []priceCandidateRow) []ItemPriceReference {
	if len(items) == 0 || len(candidates) == 0 {
		return nil
	}

	type tokenizedCandidate struct {
		catmat string
		price  float64
		tokens []string
	}

	tokenized := make([]tokenizedCandidate, 0, len(candidates))
	for _, c := range candidates {
		if math.IsNaN(c.ValorUnitarioHomologado) || math.IsInf(c.ValorUnitarioHomologado, 0) || c.ValorUnitarioHomologado <= 0 {
			continue
		}
		tokenized = append(tokenized, tokenizedCandidate{
			catmat: strings.TrimSpace(c.CodigoCATMAT),
			price:  c.ValorUnitarioHomologado,
			tokens: extractSignificantTokens(c.Descricao),
		})
	}
	if len(tokenized) == 0 {
		return nil
	}

	refs := make([]ItemPriceReference, 0, len(items))
	for _, item := range items {
		est := item.ValorUnitarioEstimado

		// Prioridade 1 — CATMAT exato
		if cat := strings.TrimSpace(item.CodigoCATMAT); cat != "" && cat != "0" {
			prices := make([]float64, 0, 16)
			for _, cand := range tokenized {
				if cand.catmat == cat && withinPriceOutlierBounds(cand.price, est) {
					prices = append(prices, cand.price)
				}
			}
			if len(prices) > 0 {
				refs = append(refs, buildItemPriceReference(item.NumeroItem, "catmat", est, prices, nil))
				continue
			}
		}

		// Prioridade 2 — Fallback por Similaridade Textual
		itemTokens := extractSignificantTokens(item.Descricao)
		if len(itemTokens) == 0 {
			continue
		}
		minOverlap := 2
		if len(itemTokens) == 1 {
			minOverlap = 1
		}

		prices := make([]float64, 0, 16)
		termHits := make(map[string]int, len(itemTokens))
		for _, cand := range tokenized {
			if !withinPriceOutlierBounds(cand.price, est) {
				continue
			}
			overlap := tokenOverlapCount(itemTokens, cand.tokens)
			if overlap < minOverlap {
				continue
			}
			prices = append(prices, cand.price)
			for _, tt := range itemTokens {
				for _, rt := range cand.tokens {
					if tokensMatch(tt, rt) {
						termHits[tt]++
						break
					}
				}
			}
		}
		if len(prices) == 0 {
			continue
		}

		matchedTerms := topMatchedTerms(itemTokens, termHits, 4)
		refs = append(refs, buildItemPriceReference(item.NumeroItem, "text_similarity", est, prices, matchedTerms))
	}

	if len(refs) == 0 {
		return nil
	}
	return refs
}

func withinPriceOutlierBounds(price, estimated float64) bool {
	if math.IsNaN(price) || math.IsInf(price, 0) || price <= 0 {
		return false
	}
	if math.IsNaN(estimated) || math.IsInf(estimated, 0) || estimated <= 0 {
		return true
	}
	return price >= 0.1*estimated && price <= 5.0*estimated
}

func topMatchedTerms(itemTokens []string, hits map[string]int, maxTerms int) []string {
	if len(hits) == 0 || maxTerms <= 0 {
		return nil
	}
	type termCount struct {
		term  string
		order int
		hits  int
	}
	list := make([]termCount, 0, len(hits))
	for i, tok := range itemTokens {
		if h := hits[tok]; h > 0 {
			list = append(list, termCount{term: tok, order: i, hits: h})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].hits != list[j].hits {
			return list[i].hits > list[j].hits
		}
		return list[i].order < list[j].order
	})
	if len(list) > maxTerms {
		list = list[:maxTerms]
	}
	out := make([]string, len(list))
	for i, item := range list {
		out[i] = item.term
	}
	return out
}

func buildItemPriceReference(numeroItem uint32, source string, estimated float64, prices []float64, matchedTerms []string) ItemPriceReference {
	sorted := make([]float64, len(prices))
	copy(sorted, prices)
	sort.Float64s(sorted)

	minPrice := round2(sorted[0])
	p25 := round2(linearPercentile(sorted, 0.25))
	median := round2(linearPercentile(sorted, 0.50))
	p75 := round2(linearPercentile(sorted, 0.75))
	maxPrice := round2(sorted[len(sorted)-1])

	deltaPct := 0.0
	if !math.IsNaN(estimated) && !math.IsInf(estimated, 0) && estimated > 0 {
		deltaPct = round1(((estimated - median) / estimated) * 100.0)
	}

	return ItemPriceReference{
		NumeroItem:          numeroItem,
		MatchSource:         source,
		SampleCount:         len(sorted),
		MinPrice:            minPrice,
		P25:                 p25,
		Median:              median,
		P75:                 p75,
		MaxPrice:            maxPrice,
		DeltaVsEstimatedPct: deltaPct,
		MatchedTerms:        matchedTerms,
	}
}

func linearPercentile(sorted []float64, q float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	pos := q * float64(n-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	frac := pos - float64(lo)
	return sorted[lo] + frac*(sorted[hi]-sorted[lo])
}

func round2(v float64) float64 {
	r := math.Round(v*100.0) / 100.0
	if r == 0 {
		return 0
	}
	return r
}

func round1(v float64) float64 {
	r := math.Round(v*10.0) / 10.0
	if r == 0 {
		return 0
	}
	return r
}

// QueryItemPriceReferences busca historico recente de itens homologados no ClickHouse
// e calcula referencias de preco (CATMAT exato + fallback por similaridade textual).
func (s *ClickHouseStore) QueryItemPriceReferences(ctx context.Context, uf string, items []EditalItemRow) ([]ItemPriceReference, error) {
	if len(items) == 0 {
		return nil, nil
	}

	ufFilter := ""
	if ufSafe := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(uf), "'", "")); ufSafe != "" {
		ufFilter = fmt.Sprintf(" AND uf = '%s'", ufSafe)
	}

	query := fmt.Sprintf(`
		SELECT
			codigo_catmat,
			descricao,
			unidade_medida,
			valor_unitario_homologado,
			uf
		FROM pncp_itens_resultados FINAL
		WHERE valor_unitario_homologado > 0%s
		ORDER BY data_resultado DESC
		LIMIT 2000
		FORMAT JSONEachRow`, ufFilter)

	out, err := s.Exec(ctx, query)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(out) == "" {
		return nil, nil
	}

	candidates := make([]priceCandidateRow, 0, 256)
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var c priceCandidateRow
		if err := json.Unmarshal([]byte(line), &c); err == nil {
			candidates = append(candidates, c)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan price candidates: %w", err)
	}

	return ComputeItemPriceReferences(items, candidates), nil
}

// SearchPriceByText busca referencia de preco historico por similaridade textual para uma descricao livre.
func (s *ClickHouseStore) SearchPriceByText(ctx context.Context, query string, uf string) (*ItemPriceReference, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	refs, err := s.QueryItemPriceReferences(ctx, uf, []EditalItemRow{
		{
			NumeroItem: 1,
			Descricao:  q,
		},
	})
	if err != nil {
		return nil, err
	}
	if len(refs) == 0 {
		return nil, nil
	}
	ref := refs[0]
	return &ref, nil
}
