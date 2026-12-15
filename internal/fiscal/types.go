package fiscal

import (
	"fmt"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
)

const (
	FormulaVersionV1 = "v1.0"

	FaixaBaixoRisco      = "BAIXO_RISCO"
	FaixaRiscoModerado   = "RISCO_MODERADO"
	FaixaAltoRiscoCalote = "ALTO_RISCO_CALOTE"
)

// IndicadorMunicipal representa o consolidado SICONFI + CAPAG + IBGE de um municipio.
type IndicadorMunicipal struct {
	CodigoIBGE                  string    `json:"codigo_ibge"`
	UF                          string    `json:"uf"`
	MunicipioNome               string    `json:"municipio_nome"`
	Exercicio                   int       `json:"exercicio"`
	Periodo                     int       `json:"periodo"`
	ReceitaCorrenteLiquida      float64   `json:"receita_corrente_liquida"`
	RestosAPagarProcessados     float64   `json:"restos_a_pagar_processados"`
	DisponibilidadeCaixaLiquida float64   `json:"disponibilidade_caixa_liquida"`
	DespesaPessoalPct           float64   `json:"despesa_pessoal_pct"`
	CAPAGNota                   string    `json:"capag_nota"`
	Populacao                   uint64    `json:"populacao"`
	PIBPerCapita                float64   `json:"pib_per_capita"`
	IngestedAt                  time.Time `json:"ingested_at,omitempty"`
}

// Normalize valida o codigo_ibge (7 digitos) e padroniza campos textuais.
func (in IndicadorMunicipal) Normalize(now time.Time) (IndicadorMunicipal, error) {
	ibge, err := contracts.NormalizeCodigoIBGE(in.CodigoIBGE)
	if err != nil {
		return IndicadorMunicipal{}, fmt.Errorf("codigo_ibge invalido (%q): %w", in.CodigoIBGE, err)
	}
	in.CodigoIBGE = ibge
	in.UF = strings.ToUpper(strings.TrimSpace(in.UF))
	if len(in.UF) != 2 {
		in.UF = "BR"
	}
	in.MunicipioNome = strings.TrimSpace(in.MunicipioNome)
	capag := strings.ToUpper(strings.TrimSpace(in.CAPAGNota))
	switch capag {
	case "A", "B", "C", "D":
		in.CAPAGNota = capag
	default:
		in.CAPAGNota = "ND"
	}
	if in.IngestedAt.IsZero() {
		in.IngestedAt = now.UTC()
	}
	return in, nil
}

// ScoreFactor explica o peso e a contribuicao individual de cada indicador no score final.
type ScoreFactor struct {
	Nome         string  `json:"nome"`
	Peso         float64 `json:"peso"`
	ValorMedido  string  `json:"valor_medido"`
	SubScore     float64 `json:"sub_score"`
	Contribuicao float64 `json:"contribuicao"`
	Fonte        string  `json:"fonte"`
}

// LiquidityScore e o resultado deterministico e auditavel do motor fiscal.
type LiquidityScore struct {
	CodigoIBGE        string        `json:"codigo_ibge"`
	UF                string        `json:"uf"`
	MunicipioNome     string        `json:"municipio_nome"`
	Exercicio         int           `json:"exercicio"`
	Periodo           int           `json:"periodo"`
	FormulaVersion    string        `json:"formula_version"`
	Score             float64       `json:"score"`
	FaixaRisco        string        `json:"faixa_risco"`
	CAPAGNota         string        `json:"capag_nota"`
	RAPSobreRCLPct    float64       `json:"rap_sobre_rcl_pct"`
	CoberturaCaixa    float64       `json:"cobertura_caixa"`
	DespesaPessoalPct float64       `json:"despesa_pessoal_pct"`
	Populacao         uint64        `json:"populacao"`
	PIBPerCapita      float64       `json:"pib_per_capita"`
	Fatores           []ScoreFactor `json:"fatores"`
	CalculatedAt      time.Time     `json:"calculated_at"`
}
