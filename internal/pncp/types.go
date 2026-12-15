package pncp

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
)

// PageResponse representa o envelope de paginacao oficial da API do PNCP.
type PageResponse struct {
	Data             []ContratacaoRaw `json:"data"`
	TotalRegistros   int              `json:"totalRegistros"`
	TotalPaginas     int              `json:"totalPaginas"`
	NumeroPagina     int              `json:"numeroPagina"`
	PaginasRestantes int              `json:"paginasRestantes"`
	Empty            bool             `json:"empty"`
}

// ContratacaoRaw espelha o payload retornado por /v1/contratacoes/publicacao.
type ContratacaoRaw struct {
	NumeroControlePNCP       string          `json:"numeroControlePNCP"`
	AnoCompra                int             `json:"anoCompra"`
	SequencialCompra         int             `json:"sequencialCompra"`
	NumeroCompra             string          `json:"numeroCompra"`
	Processo                 string          `json:"processo"`
	ObjetoCompra             string          `json:"objetoCompra"`
	ModalidadeID             int             `json:"modalidadeId"`
	ModalidadeNome           string          `json:"modalidadeNome"`
	SituacaoCompraID         int             `json:"situacaoCompraId"`
	SituacaoCompraNome       string          `json:"situacaoCompraNome"`
	ValorTotalEstimado       *float64        `json:"valorTotalEstimado"`
	ValorTotalHomologado     *float64        `json:"valorTotalHomologado"`
	DataPublicacaoPNCP       string          `json:"dataPublicacaoPncp"`
	DataAberturaProposta     string          `json:"dataAberturaProposta"`
	DataEncerramentoProposta string          `json:"dataEncerramentoProposta"`
	OrgaoEntidade            OrgaoEntidade   `json:"orgaoEntidade"`
	UnidadeOrgao             UnidadeOrgaoRaw `json:"unidadeOrgao"`
}

type OrgaoEntidade struct {
	CNPJ        string `json:"cnpj"`
	RazaoSocial string `json:"razaoSocial"`
	PoderID     string `json:"poderId"`
	EsferaID    string `json:"esferaId"`
}

type UnidadeOrgaoRaw struct {
	UFSigla       string `json:"ufSigla"`
	UFNome        string `json:"ufNome"`
	CodigoIBGE    string `json:"codigoIbge"`
	MunicipioNome string `json:"municipioNome"`
	CodigoUnidade string `json:"codigoUnidade"`
	NomeUnidade   string `json:"nomeUnidade"`
}

// ContratacaoNormalized e o modelo canonico pronto para persistencia analitica e OLTP.
type ContratacaoNormalized struct {
	NumeroControlePNCP   string    `json:"numero_controle_pncp"`
	OrgaoCNPJ            string    `json:"orgao_cnpj"`
	OrgaoRazaoSocial     string    `json:"orgao_razao_social"`
	UF                   string    `json:"uf"`
	CodigoIBGE           string    `json:"codigo_ibge"`
	MunicipioNome        string    `json:"municipio_nome"`
	AnoCompra            int       `json:"ano_compra"`
	ModalidadeID         int       `json:"modalidade_id"`
	ModalidadeNome       string    `json:"modalidade_nome"`
	SituacaoNome         string    `json:"situacao_nome"`
	ObjetoCompra         string    `json:"objeto_compra"`
	ValorTotalEstimado   float64   `json:"valor_total_estimado"`
	ValorTotalHomologado float64   `json:"valor_total_homologado"`
	DataPublicacao       time.Time `json:"data_publicacao"`
	IngestedAt           time.Time `json:"ingested_at"`
}

// Normalize valida chaves canonicas e converte o payload bruto do PNCP.
func (r ContratacaoRaw) Normalize(now time.Time) (ContratacaoNormalized, error) {
	nc := strings.TrimSpace(r.NumeroControlePNCP)
	if nc == "" {
		return ContratacaoNormalized{}, errors.New("numeroControlePNCP obrigatorio")
	}

	cnpj, err := contracts.NormalizeCNPJ(r.OrgaoEntidade.CNPJ)
	if err != nil {
		return ContratacaoNormalized{}, fmt.Errorf("orgaoEntidade.cnpj invalido (%q): %w", r.OrgaoEntidade.CNPJ, err)
	}

	ibge := "0000000"
	if strings.TrimSpace(r.UnidadeOrgao.CodigoIBGE) != "" {
		normIBGE, err := contracts.NormalizeCodigoIBGE(r.UnidadeOrgao.CodigoIBGE)
		if err != nil {
			return ContratacaoNormalized{}, fmt.Errorf("unidadeOrgao.codigoIbge invalido (%q): %w", r.UnidadeOrgao.CodigoIBGE, err)
		}
		ibge = normIBGE
	}

	uf := strings.ToUpper(strings.TrimSpace(r.UnidadeOrgao.UFSigla))
	if len(uf) != 2 {
		uf = "BR"
	}

	pubDate, err := parsePNCPTime(r.DataPublicacaoPNCP)
	if err != nil {
		return ContratacaoNormalized{}, fmt.Errorf("dataPublicacaoPncp invalida (%q): %w", r.DataPublicacaoPNCP, err)
	}

	var est, hom float64
	if r.ValorTotalEstimado != nil {
		est = *r.ValorTotalEstimado
	}
	if r.ValorTotalHomologado != nil {
		hom = *r.ValorTotalHomologado
	}

	return ContratacaoNormalized{
		NumeroControlePNCP:   nc,
		OrgaoCNPJ:            cnpj,
		OrgaoRazaoSocial:     strings.TrimSpace(r.OrgaoEntidade.RazaoSocial),
		UF:                   uf,
		CodigoIBGE:           ibge,
		MunicipioNome:        strings.TrimSpace(r.UnidadeOrgao.MunicipioNome),
		AnoCompra:            r.AnoCompra,
		ModalidadeID:         r.ModalidadeID,
		ModalidadeNome:       strings.TrimSpace(r.ModalidadeNome),
		SituacaoNome:         strings.TrimSpace(r.SituacaoCompraNome),
		ObjetoCompra:         strings.TrimSpace(r.ObjetoCompra),
		ValorTotalEstimado:   est,
		ValorTotalHomologado: hom,
		DataPublicacao:       pubDate.UTC(),
		IngestedAt:           now.UTC(),
	}, nil
}

func parsePNCPTime(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, errors.New("data vazia")
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("formato de data nao reconhecido: %q", s)
}
