package matcher

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/storage"
)

// OpportunityItem representa um item de edital recem-ingerido candidato a matching.
type OpportunityItem struct {
	NumeroControlePNCP string
	NumeroItem         int
	UF                 string
	CodigoIBGE         string
	CodigoCATMAT       string
	Descricao          string
	PrecoReferencia    float64
}

// OrganRiskSnapshot carrega a nota fiscal do municipio para o filtro de risco de calote.
type OrganRiskSnapshot struct {
	ScoreFiscal float64
	FaixaRisco  string
}

// EvaluateOpportunities cruza um item de edital contra o catalogo de SKUs e o score fiscal do orgao.
func EvaluateOpportunities(item OpportunityItem, skus []storage.CatalogSKU, risk OrganRiskSnapshot, now time.Time) []storage.OpportunityAlert {
	if item.PrecoReferencia <= 0 || len(skus) == 0 {
		return nil
	}

	itemDescNorm := NormalizeDescription(item.Descricao)
	itemCATMAT := strings.TrimSpace(item.CodigoCATMAT)

	var alerts []storage.OpportunityAlert
	for _, sku := range skus {
		// 1. Filtro de risco fiscal (protecao de caixa)
		if risk.ScoreFiscal < sku.MinScoreFiscal {
			continue
		}

		// 2. Filtro de margem minima
		if sku.CustoUnitario <= 0 {
			continue
		}
		margemPct := ((item.PrecoReferencia - sku.CustoUnitario) / item.PrecoReferencia) * 100.0
		if margemPct < sku.MargemMinimaPct {
			continue
		}

		// 3. Matching por CATMAT exato ou normalizacao textual deterministica (>= 75% dos tokens do SKU)
		motivo := ""
		skuCATMAT := strings.TrimSpace(sku.CodigoCATMAT)
		if itemCATMAT != "" && skuCATMAT != "" && itemCATMAT == skuCATMAT {
			motivo = "CATMAT_EXATO:" + itemCATMAT
		} else {
			skuDescNorm := NormalizeDescription(sku.DescricaoNorm)
			overlap := TokenOverlapRatio(skuDescNorm, itemDescNorm)
			if overlap >= 0.75 {
				motivo = fmt.Sprintf("TEXTO_NORMALIZADO:%.0f%%", overlap*100)
			}
		}
		if motivo == "" {
			continue
		}

		alertKey := fmt.Sprintf("%s:%s:%d:%s", sku.TenantID, item.NumeroControlePNCP, item.NumeroItem, sku.SKUCode)
		alerts = append(alerts, storage.OpportunityAlert{
			AlertKey:           alertKey,
			TenantID:           sku.TenantID,
			SKUCode:            sku.SKUCode,
			NumeroControlePNCP: item.NumeroControlePNCP,
			NumeroItem:         item.NumeroItem,
			UF:                 strings.ToUpper(strings.TrimSpace(item.UF)),
			CodigoIBGE:         item.CodigoIBGE,
			DescricaoItem:      strings.TrimSpace(item.Descricao),
			PrecoReferencia:    item.PrecoReferencia,
			CustoUnitario:      sku.CustoUnitario,
			MargemEstimadaPct:  math.Round(margemPct*100) / 100,
			ScoreFiscal:        risk.ScoreFiscal,
			FaixaRisco:         risk.FaixaRisco,
			MotivoMatch:        motivo,
			CreatedAt:          now.UTC(),
		})
	}
	return alerts
}
