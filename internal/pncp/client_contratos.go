package pncp

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

// ContratosPageResponse espelha a resposta paginada de /v1/contratos do PNCP.
type ContratosPageResponse struct {
	Data            []ContratoRaw `json:"data"`
	TotalRegistros  int           `json:"totalRegistros"`
	TotalPaginas    int           `json:"totalPaginas"`
	NumeroPagina    int           `json:"numeroPagina"`
	PaginasRestante int           `json:"paginasRestantes"`
}

// ContratoRaw espelha um contrato retornado por /v1/contratos do PNCP.
type ContratoRaw struct {
	NumeroControlePNCP string `json:"numeroControlePNCP"`
	OrgaoEntidade      struct {
		CNPJ        string `json:"cnpj"`
		RazaoSocial string `json:"razaoSocial"`
	} `json:"orgaoEntidade"`
	UnidadeOrgao struct {
		UFSigla    string `json:"ufSigla"`
		CodigoIBGE string `json:"codigoIbge"`
	} `json:"unidadeOrgao"`
	NIFornecedor          string  `json:"niFornecedor"`
	NomeRazaoFornecedor   string  `json:"nomeRazaoSocialFornecedor"`
	ObjetoContrato        string  `json:"objetoContrato"`
	ValorGlobal           float64 `json:"valorGlobal"`
	DataVigenciaInicio    string  `json:"dataVigenciaInicio"`
	DataVigenciaFim       string  `json:"dataVigenciaFim"`
}

// FetchContratos busca uma pagina de contratos publicados no PNCP com rate-limit e retry.
func (c *Client) FetchContratos(ctx context.Context, dataInicial, dataFinal string, pagina, tamanhoPagina int) (ContratosPageResponse, error) {
	return c.fetchContratos(ctx, "", dataInicial, dataFinal, pagina, tamanhoPagina)
}

// FetchContratosByOrgao busca contratos publicados no PNCP filtrados por orgao comprador.
func (c *Client) FetchContratosByOrgao(ctx context.Context, cnpjOrgao, dataInicial, dataFinal string, pagina, tamanhoPagina int) (ContratosPageResponse, error) {
	normCNPJ, err := contracts.NormalizeCNPJ(cnpjOrgao)
	if err != nil {
		return ContratosPageResponse{}, fmt.Errorf("cnpjOrgao invalido: %w", err)
	}
	return c.fetchContratos(ctx, normCNPJ, dataInicial, dataFinal, pagina, tamanhoPagina)
}

func (c *Client) fetchContratos(ctx context.Context, normCNPJ, dataInicial, dataFinal string, pagina, tamanhoPagina int) (ContratosPageResponse, error) {
	if pagina <= 0 {
		pagina = 1
	}
	if tamanhoPagina <= 0 || tamanhoPagina > 50 {
		tamanhoPagina = 50
	}

	u, err := url.Parse(c.baseURL + "/v1/contratos")
	if err != nil {
		return ContratosPageResponse{}, fmt.Errorf("parse url contratos: %w", err)
	}
	q := u.Query()
	q.Set("dataInicial", dataInicial)
	q.Set("dataFinal", dataFinal)
	q.Set("pagina", strconv.Itoa(pagina))
	q.Set("tamanhoPagina", strconv.Itoa(tamanhoPagina))
	if normCNPJ != "" {
		q.Set("cnpjOrgao", normCNPJ)
	}
	u.RawQuery = q.Encode()

	var out ContratosPageResponse
	if err := c.getJSONWithRetry(ctx, u.String(), &out); err != nil {
		return ContratosPageResponse{}, err
	}
	return out, nil
}

// NormalizeContrato converte um ContratoRaw do PNCP para ContratoRow do ClickHouse.
func NormalizeContrato(raw ContratoRaw, now time.Time) (storage.ContratoRow, bool) {
	nc := strings.TrimSpace(raw.NumeroControlePNCP)
	if nc == "" {
		return storage.ContratoRow{}, false
	}
	orgCNPJ, err := contracts.NormalizeCNPJ(raw.OrgaoEntidade.CNPJ)
	if err != nil {
		return storage.ContratoRow{}, false
	}
	fornCNPJ, err := contracts.NormalizeCNPJ(raw.NIFornecedor)
	if err != nil {
		return storage.ContratoRow{}, false
	}
	uf := strings.ToUpper(strings.TrimSpace(raw.UnidadeOrgao.UFSigla))
	if len(uf) != 2 {
		return storage.ContratoRow{}, false
	}
	ibge := "0000000"
	if strings.TrimSpace(raw.UnidadeOrgao.CodigoIBGE) != "" {
		if normIBGE, err := contracts.NormalizeCodigoIBGE(raw.UnidadeOrgao.CodigoIBGE); err == nil {
			ibge = normIBGE
		}
	}

	dtIni := normalizeDateOnly(raw.DataVigenciaInicio)
	dtFim := normalizeDateOnly(raw.DataVigenciaFim)
	if dtIni == "" || dtFim == "" {
		return storage.ContratoRow{}, false
	}

	return storage.ContratoRow{
		NumeroControleContrato: nc,
		OrgaoCNPJ:              orgCNPJ,
		OrgaoRazaoSocial:       strings.TrimSpace(raw.OrgaoEntidade.RazaoSocial),
		UF:                     uf,
		CodigoIBGE:             ibge,
		CNPJFornecedor:         fornCNPJ,
		RazaoSocialFornecedor:  strings.TrimSpace(raw.NomeRazaoFornecedor),
		Objeto:                 strings.TrimSpace(raw.ObjetoContrato),
		ValorGlobal:            raw.ValorGlobal,
		DataVigenciaInicio:     dtIni,
		DataVigenciaFim:        dtFim,
		IngestedAt:             storage.FormatCHTime(now),
	}, true
}

func normalizeDateOnly(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 10 {
		s = s[:10]
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return ""
	}
	return s
}
