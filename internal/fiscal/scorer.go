package fiscal

import (
	"fmt"
	"math"
	"time"
)

// CalculateScoreV1 aplica a formula deterministica e auditavel v1.0 de Score de Liquidez Municipal (0-100).
// Pesos: 35% Restos a Pagar/RCL + 25% Cobertura de Caixa + 20% CAPAG + 20% Despesa Pessoal (LRF).
func CalculateScoreV1(in IndicadorMunicipal, now time.Time) LiquidityScore {
	// 1. Razao Restos a Pagar Processados / RCL (peso 35%)
	var rapPct float64
	if in.ReceitaCorrenteLiquida > 0 {
		rapPct = (in.RestosAPagarProcessados / in.ReceitaCorrenteLiquida) * 100.0
	} else if in.RestosAPagarProcessados > 0 {
		rapPct = 100.0
	}
	subRAP := clamp(100.0-(rapPct*4.0), 0, 100) // 0% -> 100, 10% -> 60, >=25% -> 0

	// 2. Cobertura de Caixa = Disponibilidade de Caixa Liquida / Restos a Pagar Processados (peso 25%)
	var cobertura float64
	if in.RestosAPagarProcessados <= 0 {
		if in.DisponibilidadeCaixaLiquida >= 0 {
			cobertura = 2.0
		}
	} else {
		cobertura = in.DisponibilidadeCaixaLiquida / in.RestosAPagarProcessados
	}
	var subCaixa float64
	switch {
	case cobertura <= 0:
		subCaixa = 0
	case cobertura >= 2.0:
		subCaixa = 100
	default:
		subCaixa = (cobertura / 2.0) * 100.0
	}

	// 3. Nota oficial CAPAG do Tesouro Nacional (peso 20%)
	var subCAPAG float64
	switch in.CAPAGNota {
	case "A":
		subCAPAG = 100
	case "B":
		subCAPAG = 75
	case "C":
		subCAPAG = 40
	case "D":
		subCAPAG = 10
	default:
		subCAPAG = 50
	}

	// 4. Folga na Lei de Responsabilidade Fiscal — Despesa com Pessoal % RCL (peso 20%)
	// Limite de alerta executivo municipal: 48.6% | Limite maximo: 54.0%
	var subLRF float64
	switch {
	case in.DespesaPessoalPct <= 48.6:
		subLRF = 100
	case in.DespesaPessoalPct >= 58.0:
		subLRF = 0
	default:
		subLRF = clamp(100.0-((in.DespesaPessoalPct-48.6)/(58.0-48.6))*100.0, 0, 100)
	}

	fatores := []ScoreFactor{
		{
			Nome:         "Restos a Pagar Processados / RCL",
			Peso:         0.35,
			ValorMedido:  fmt.Sprintf("%.2f%%", rapPct),
			SubScore:     round2(subRAP),
			Contribuicao: round2(subRAP * 0.35),
			Fonte:        "SICONFI (MSC/RREO)",
		},
		{
			Nome:         "Cobertura de Caixa (Caixa Liquido / RAP)",
			Peso:         0.25,
			ValorMedido:  fmt.Sprintf("%.2fx", cobertura),
			SubScore:     round2(subCaixa),
			Contribuicao: round2(subCaixa * 0.25),
			Fonte:        "SICONFI (RGF)",
		},
		{
			Nome:         "Nota CAPAG (Capacidade de Pagamento)",
			Peso:         0.20,
			ValorMedido:  in.CAPAGNota,
			SubScore:     round2(subCAPAG),
			Contribuicao: round2(subCAPAG * 0.20),
			Fonte:        "Tesouro Nacional (CAPAG)",
		},
		{
			Nome:         "Comprometimento com Pessoal (LRF)",
			Peso:         0.20,
			ValorMedido:  fmt.Sprintf("%.2f%% RCL", in.DespesaPessoalPct),
			SubScore:     round2(subLRF),
			Contribuicao: round2(subLRF * 0.20),
			Fonte:        "SICONFI (RGF/LRF)",
		},
	}

	total := round2(subRAP*0.35 + subCaixa*0.25 + subCAPAG*0.20 + subLRF*0.20)
	faixa := FaixaAltoRiscoCalote
	switch {
	case total >= 70.0:
		faixa = FaixaBaixoRisco
	case total >= 45.0:
		faixa = FaixaRiscoModerado
	}

	return LiquidityScore{
		CodigoIBGE:        in.CodigoIBGE,
		UF:                in.UF,
		MunicipioNome:     in.MunicipioNome,
		Exercicio:         in.Exercicio,
		Periodo:           in.Periodo,
		FormulaVersion:    FormulaVersionV1,
		Score:             total,
		FaixaRisco:        faixa,
		CAPAGNota:         in.CAPAGNota,
		RAPSobreRCLPct:    round2(rapPct),
		CoberturaCaixa:    round2(cobertura),
		DespesaPessoalPct: round2(in.DespesaPessoalPct),
		Populacao:         in.Populacao,
		PIBPerCapita:      round2(in.PIBPerCapita),
		Fatores:           fatores,
		CalculatedAt:      now.UTC(),
	}
}

func clamp(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
