package pncp

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
)

// ItemRaw espelha o payload de /v1/orgaos/{cnpj}/compras/{ano}/{seq}/itens.
type ItemRaw struct {
	NumeroItem            int     `json:"numeroItem"`
	Descricao             string  `json:"descricao"`
	MaterialOuServico      string  `json:"materialOuServico"`
	CodigoCatalogo         string  `json:"codigoCatalogo"`
	CatalogoCodigoItem     string  `json:"catalogoCodigoItem"`
	UnidadeMedida          string  `json:"unidadeMedida"`
	Quantidade            float64 `json:"quantidade"`
	ValorUnitarioEstimado  float64 `json:"valorUnitarioEstimado"`
	ValorTotal             float64 `json:"valorTotal"`
	CriterioJulgamentoNome string  `json:"criterioJulgamentoNome"`
	BeneficioMicroEmpresa  bool    `json:"beneficioMicroEmpresa"`
	TipoBeneficio          int     `json:"tipoBeneficio"`
	TipoBeneficioNome      string  `json:"tipoBeneficioNome"`
	OrcamentoSigiloso      bool    `json:"orcamentoSigiloso"`
}

// ClassifyItemBenefit normaliza e classifica o benefício ME/EPP (LC 123/2006) de um item PNCP.
func ClassifyItemBenefit(item ItemRaw) (label string, isExclusivo uint8, isCota uint8) {
	label = strings.TrimSpace(item.TipoBeneficioNome)
	lower := strings.ToLower(label)

	hasExclusivoText := strings.Contains(lower, "exclusiv") &&
		(strings.Contains(lower, "me") || strings.Contains(lower, "epp") || strings.Contains(lower, "micro"))

	if hasExclusivoText || item.TipoBeneficio == 1 || item.BeneficioMicroEmpresa {
		if label == "" {
			label = "Participação exclusiva para ME/EPP"
		}
		return label, 1, 0
	}

	if strings.Contains(lower, "cota") || item.TipoBeneficio == 3 {
		if label == "" {
			label = "Cota reservada para ME/EPP"
		}
		return label, 0, 1
	}

	return label, 0, 0
}

// ParseNumeroControlePNCP extrai (cnpj, ano, sequencial) do formato "{cnpj}-1-{seq}/{ano}".
func ParseNumeroControlePNCP(nc string) (string, int, int, error) {
	nc = strings.TrimSpace(nc)
	slashParts := strings.Split(nc, "/")
	if len(slashParts) != 2 {
		return "", 0, 0, fmt.Errorf("numeroControlePNCP invalido (esperado cnpj-1-seq/ano): %q", nc)
	}
	ano, err := strconv.Atoi(strings.TrimSpace(slashParts[1]))
	if err != nil || ano < 2000 || ano > 2100 {
		return "", 0, 0, fmt.Errorf("ano invalido em numeroControlePNCP %q", nc)
	}
	dashParts := strings.Split(slashParts[0], "-")
	if len(dashParts) != 3 {
		return "", 0, 0, fmt.Errorf("prefixo invalido em numeroControlePNCP %q", nc)
	}
	cnpj, err := contracts.NormalizeCNPJ(dashParts[0])
	if err != nil {
		return "", 0, 0, fmt.Errorf("cnpj invalido em numeroControlePNCP %q: %w", nc, err)
	}
	seq, err := strconv.Atoi(strings.TrimSpace(dashParts[2]))
	if err != nil || seq <= 0 {
		return "", 0, 0, fmt.Errorf("sequencial invalido em numeroControlePNCP %q", nc)
	}
	return cnpj, ano, seq, nil
}

// ResultadoRaw espelha o payload de .../itens/{numeroItem}/resultados.
type ResultadoRaw struct {
	NumeroItem            int     `json:"numeroItem"`
	NIFornecedor          string  `json:"niFornecedor"`
	NomeRazaoFornecedor   string  `json:"nomeRazaoSocialFornecedor"`
	PorteFornecedorID     int     `json:"porteFornecedorId"`
	PorteFornecedorNome   string  `json:"porteFornecedorNome"`
	QuantidadeHomologada  float64 `json:"quantidadeHomologada"`
	ValorUnitarioHomolog  float64 `json:"valorUnitarioHomologado"`
	ValorTotalHomologado  float64 `json:"valorTotalHomologado"`
	DataResultado         string  `json:"dataResultado"`
	SituacaoResultadoNome string  `json:"situacaoCompraItemResultadoNome"`
}

// ItemContext carrega o contexto da compra mae para enriquecer cada item/resultado.
type ItemContext struct {
	NumeroControlePNCP string
	OrgaoCNPJ          string
	UF                 string
	CodigoIBGE         string
}

// ItemResultadoNormalized e o registro canonico pronto para analise de preco e concorrencia.
type ItemResultadoNormalized struct {
	ItemKey                 string    `json:"item_key"`
	NumeroControlePNCP      string    `json:"numero_controle_pncp"`
	OrgaoCNPJ               string    `json:"orgao_cnpj"`
	UF                      string    `json:"uf"`
	CodigoIBGE              string    `json:"codigo_ibge"`
	NumeroItem              int       `json:"numero_item"`
	CodigoCATMAT            string    `json:"codigo_catmat"`
	Descricao               string    `json:"descricao"`
	UnidadeMedida           string    `json:"unidade_medida"`
	CNPJVencedor            string    `json:"cnpj_vencedor"`
	RazaoSocialVencedor     string    `json:"razao_social_vencedor"`
	PorteVencedor           string    `json:"porte_vencedor"`
	IsMEEPP                 uint8     `json:"is_me_epp"`
	QuantidadeHomologada    float64   `json:"quantidade_homologada"`
	ValorUnitarioEstimado   float64   `json:"valor_unitario_estimado"`
	ValorUnitarioHomologado float64   `json:"valor_unitario_homologado"`
	ValorTotalHomologado    float64   `json:"valor_total_homologado"`
	DataResultado           time.Time `json:"data_resultado"`
	IngestedAt              time.Time `json:"ingested_at"`
}

// NormalizeItemResultado combina item + resultado homologado + contexto da compra validando chaves canonicas.
func NormalizeItemResultado(ctx ItemContext, item ItemRaw, res ResultadoRaw, now time.Time) (ItemResultadoNormalized, error) {
	nc := strings.TrimSpace(ctx.NumeroControlePNCP)
	if nc == "" {
		return ItemResultadoNormalized{}, errors.New("numero_controle_pncp obrigatorio")
	}
	orgCNPJ, err := contracts.NormalizeCNPJ(ctx.OrgaoCNPJ)
	if err != nil {
		return ItemResultadoNormalized{}, fmt.Errorf("orgao_cnpj invalido: %w", err)
	}
	vencedorCNPJ, err := contracts.NormalizeCNPJ(res.NIFornecedor)
	if err != nil {
		return ItemResultadoNormalized{}, fmt.Errorf("niFornecedor invalido (%q): %w", res.NIFornecedor, err)
	}
	if res.ValorUnitarioHomolog <= 0 {
		return ItemResultadoNormalized{}, fmt.Errorf("valorUnitarioHomologado deve ser positivo, obtido %v", res.ValorUnitarioHomolog)
	}

	ibge := "0000000"
	if strings.TrimSpace(ctx.CodigoIBGE) != "" {
		ibge, err = contracts.NormalizeCodigoIBGE(ctx.CodigoIBGE)
		if err != nil {
			return ItemResultadoNormalized{}, fmt.Errorf("codigo_ibge invalido: %w", err)
		}
	}
	uf := strings.ToUpper(strings.TrimSpace(ctx.UF))
	if len(uf) != 2 {
		uf = "BR"
	}

	dt, err := parsePNCPTime(res.DataResultado)
	if err != nil {
		return ItemResultadoNormalized{}, fmt.Errorf("dataResultado invalida: %w", err)
	}

	porte := strings.ToUpper(strings.TrimSpace(res.PorteFornecedorNome))
	var isMEEPP uint8
	if res.PorteFornecedorID == 1 || res.PorteFornecedorID == 2 || porte == "ME" || porte == "EPP" {
		isMEEPP = 1
	}

	numItem := item.NumeroItem
	if numItem <= 0 {
		numItem = res.NumeroItem
	}

	return ItemResultadoNormalized{
		ItemKey:                 fmt.Sprintf("%s#%d#%s", nc, numItem, vencedorCNPJ),
		NumeroControlePNCP:      nc,
		OrgaoCNPJ:               orgCNPJ,
		UF:                      uf,
		CodigoIBGE:              ibge,
		NumeroItem:              numItem,
		CodigoCATMAT:            strings.TrimSpace(item.CodigoCatalogo),
		Descricao:               strings.TrimSpace(item.Descricao),
		UnidadeMedida:           strings.ToUpper(strings.TrimSpace(item.UnidadeMedida)),
		CNPJVencedor:            vencedorCNPJ,
		RazaoSocialVencedor:     strings.TrimSpace(res.NomeRazaoFornecedor),
		PorteVencedor:           porte,
		IsMEEPP:                 isMEEPP,
		QuantidadeHomologada:    res.QuantidadeHomologada,
		ValorUnitarioEstimado:   item.ValorUnitarioEstimado,
		ValorUnitarioHomologado: res.ValorUnitarioHomolog,
		ValorTotalHomologado:    res.ValorTotalHomologado,
		DataResultado:           dt.UTC(),
		IngestedAt:              now.UTC(),
	}, nil
}
