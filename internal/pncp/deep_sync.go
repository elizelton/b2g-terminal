package pncp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/storage"
)

// DeepSyncConfig controla a coleta profunda de itens de editais e contratos reais para uma macrorregiao.
type DeepSyncConfig struct {
	UF            string   `json:"uf"`
	IBGECodes     []string `json:"ibge_codes"`
	MaxTenders    int      `json:"max_tenders"`
	ContractDays  int      `json:"contract_days"`
	ContractPages int      `json:"contract_pages"`
}

// DeepSyncSummary resume o resultado de uma execucao de coleta profunda PNCP.
type DeepSyncSummary struct {
	UF                string `json:"uf"`
	TendersScanned    int    `json:"tenders_scanned"`
	ItemsIngested     int    `json:"items_ingested"`
	ResultsIngested   int    `json:"results_ingested"`
	ContractsIngested int    `json:"contracts_ingested"`
	Errors            int    `json:"errors"`
}

const maxResultsItemsPerTender = 5

func toItemResultadoRow(item ItemResultadoNormalized) storage.ItemResultadoRow {
	return storage.ItemResultadoRow{
		ItemKey:                 item.ItemKey,
		NumeroControlePNCP:      item.NumeroControlePNCP,
		OrgaoCNPJ:               item.OrgaoCNPJ,
		UF:                      item.UF,
		CodigoIBGE:              item.CodigoIBGE,
		NumeroItem:              item.NumeroItem,
		CodigoCATMAT:            item.CodigoCATMAT,
		Descricao:               item.Descricao,
		UnidadeMedida:           item.UnidadeMedida,
		CNPJVencedor:            item.CNPJVencedor,
		RazaoSocialVencedor:     item.RazaoSocialVencedor,
		PorteVencedor:           item.PorteVencedor,
		IsMEEPP:                 item.IsMEEPP,
		QuantidadeHomologada:    item.QuantidadeHomologada,
		ValorUnitarioEstimado:   item.ValorUnitarioEstimado,
		ValorUnitarioHomologado: item.ValorUnitarioHomologado,
		ValorTotalHomologado:    item.ValorTotalHomologado,
		DataResultado:           storage.FormatCHTime(item.DataResultado),
		IngestedAt:              storage.FormatCHTime(item.IngestedAt),
	}
}

// SyncRegionDeepData busca itens reais dos editais da macrorregiao e contratos vigentes no PNCP.
func SyncRegionDeepData(ctx context.Context, client *Client, ch *storage.ClickHouseStore, cfg DeepSyncConfig) (DeepSyncSummary, error) {
	if client == nil || ch == nil {
		return DeepSyncSummary{}, fmt.Errorf("client e clickhouse store sao obrigatorios")
	}
	uf := strings.ToUpper(strings.TrimSpace(cfg.UF))
	if uf == "" {
		uf = "PR"
	}
	if cfg.MaxTenders <= 0 || cfg.MaxTenders > 100 {
		cfg.MaxTenders = 20
	}
	if cfg.ContractDays <= 0 || cfg.ContractDays > 365 {
		cfg.ContractDays = 90
	}
	if cfg.ContractPages <= 0 || cfg.ContractPages > 20 {
		cfg.ContractPages = 3
	}

	summary := DeepSyncSummary{UF: uf}
	now := time.Now().UTC()
	nowStr := storage.FormatCHTime(now)

	// 1. Coleta itens dos principais editais ja presentes na macrorregiao (balanceado: grandes + faixa ME/EPP <= 80k)
	maxTenders := cfg.MaxTenders
	largeLimit := maxTenders / 2
	if largeLimit < 1 {
		largeLimit = maxTenders
	}
	meEppLimit := maxTenders - largeLimit

	largeOverview, err := ch.QueryRegionalOverview(ctx, storage.RegionalOverviewParams{
		UF:                     uf,
		IBGECodes:              cfg.IBGECodes,
		IncludeInexigibilidade: false,
		Limit:                  largeLimit,
	})
	if err != nil {
		return summary, fmt.Errorf("listar editais da macrorregiao: %w", err)
	}

	seenTenders := make(map[string]struct{}, maxTenders)
	tenders := make([]storage.RegionalTenderRow, 0, maxTenders)
	appendUnique := func(rows []storage.RegionalTenderRow) {
		for _, row := range rows {
			if nc := strings.TrimSpace(row.NumeroControlePNCP); nc != "" {
				if _, dup := seenTenders[nc]; dup {
					continue
				}
				seenTenders[nc] = struct{}{}
			}
			tenders = append(tenders, row)
		}
	}
	appendUnique(largeOverview.Tenders)

	if meEppLimit > 0 {
		meEppOverview, err := ch.QueryRegionalOverview(ctx, storage.RegionalOverviewParams{
			UF:                     uf,
			IBGECodes:              cfg.IBGECodes,
			IncludeInexigibilidade: false,
			MaxValue:               80000,
			Limit:                  meEppLimit,
		})
		if err != nil {
			return summary, fmt.Errorf("listar editais ME/EPP da macrorregiao: %w", err)
		}
		appendUnique(meEppOverview.Tenders)
	}

	for _, t := range tenders {
		cnpj, ano, seq, parseErr := ParseNumeroControlePNCP(t.NumeroControlePNCP)
		if parseErr != nil {
			summary.Errors++
			continue
		}
		summary.TendersScanned++

		rawItems, fetchErr := client.FetchItens(ctx, cnpj, ano, seq)
		if fetchErr != nil {
			summary.Errors++
			continue
		}
		if len(rawItems) == 0 {
			continue
		}

		rows := make([]storage.EditalItemRow, 0, len(rawItems))
		for _, it := range rawItems {
			if it.NumeroItem <= 0 {
				continue
			}
			valTotal := it.ValorTotal
			if valTotal <= 0 && it.Quantidade > 0 && it.ValorUnitarioEstimado > 0 {
				valTotal = it.Quantidade * it.ValorUnitarioEstimado
			}
			catCode := strings.TrimSpace(it.CodigoCatalogo)
			if catCode == "" {
				catCode = strings.TrimSpace(it.CatalogoCodigoItem)
			}
			benefitLabel, isExclusivo, isCota := ClassifyItemBenefit(it)
			var sigiloso uint8
			if it.OrcamentoSigiloso {
				sigiloso = 1
			}
			rows = append(rows, storage.EditalItemRow{
				ItemKey:               fmt.Sprintf("%s#%d", t.NumeroControlePNCP, it.NumeroItem),
				NumeroControlePNCP:    t.NumeroControlePNCP,
				NumeroItem:            uint32(it.NumeroItem),
				Descricao:             strings.TrimSpace(it.Descricao),
				MaterialOuServico:     strings.TrimSpace(it.MaterialOuServico),
				CodigoCATMAT:          catCode,
				UnidadeMedida:         strings.TrimSpace(it.UnidadeMedida),
				Quantidade:            it.Quantidade,
				ValorUnitarioEstimado: it.ValorUnitarioEstimado,
				ValorTotalEstimado:    valTotal,
				CriterioJulgamento:    strings.TrimSpace(it.CriterioJulgamentoNome),
				TipoBeneficioNome:     benefitLabel,
				IsMEEPPExclusivo:      isExclusivo,
				IsCotaReservada:       isCota,
				OrcamentoSigiloso:     sigiloso,
				UF:                    t.UF,
				CodigoIBGE:            t.CodigoIBGE,
				IngestedAt:            nowStr,
			})
		}

		if len(rows) > 0 {
			if insErr := ch.InsertEditalItensBatch(ctx, rows); insErr != nil {
				summary.Errors++
				continue
			}
			summary.ItemsIngested += len(rows)
		}

		// Coleta resultados homologados para os primeiros ate 5 itens de cada edital
		itemCtx := ItemContext{
			NumeroControlePNCP: t.NumeroControlePNCP,
			OrgaoCNPJ:          t.OrgaoCNPJ,
			UF:                 t.UF,
			CodigoIBGE:         t.CodigoIBGE,
		}
		if strings.TrimSpace(itemCtx.OrgaoCNPJ) == "" {
			itemCtx.OrgaoCNPJ = cnpj
		}
		var resultRows []storage.ItemResultadoRow
		checkedItems := 0
		for _, it := range rawItems {
			if it.NumeroItem <= 0 {
				continue
			}
			if checkedItems >= maxResultsItemsPerTender {
				break
			}
			checkedItems++

			resultados, resErr := client.FetchResultadosItem(ctx, cnpj, ano, seq, it.NumeroItem)
			if resErr != nil {
				summary.Errors++
				continue
			}
			if len(resultados) == 0 {
				continue
			}
			itemForNorm := it
			if strings.TrimSpace(itemForNorm.CodigoCatalogo) == "" {
				itemForNorm.CodigoCatalogo = strings.TrimSpace(it.CatalogoCodigoItem)
			}
			for _, res := range resultados {
				norm, normErr := NormalizeItemResultado(itemCtx, itemForNorm, res, now)
				if normErr != nil {
					continue
				}
				resultRows = append(resultRows, toItemResultadoRow(norm))
			}
		}
		if len(resultRows) > 0 {
			if insErr := ch.InsertResultadosBatch(ctx, resultRows); insErr != nil {
				summary.Errors++
			} else {
				summary.ResultsIngested += len(resultRows)
			}
		}
	}

	// 2. Coleta contratos vigentes reais na janela configurada filtrando pela macrorregiao
	ibgeSet := make(map[string]struct{}, len(cfg.IBGECodes))
	for _, code := range cfg.IBGECodes {
		if c := strings.TrimSpace(code); c != "" {
			ibgeSet[c] = struct{}{}
		}
	}

	dataFinal := now.Format("20060102")
	dataInicial := now.AddDate(0, 0, -cfg.ContractDays).Format("20060102")

	for page := 1; page <= cfg.ContractPages; page++ {
		resp, fetchErr := client.FetchContratos(ctx, dataInicial, dataFinal, page, 50)
		if fetchErr != nil {
			summary.Errors++
			break
		}
		if len(resp.Data) == 0 {
			break
		}

		batch := make([]storage.ContratoRow, 0, len(resp.Data))
		for _, raw := range resp.Data {
			row, ok := NormalizeContrato(raw, now)
			if !ok {
				continue
			}
			if row.UF != uf {
				continue
			}
			if len(ibgeSet) > 0 {
				if _, match := ibgeSet[row.CodigoIBGE]; !match {
					continue
				}
			}
			batch = append(batch, row)
		}

		if len(batch) > 0 {
			if insErr := ch.InsertContratosBatch(ctx, batch); insErr != nil {
				summary.Errors++
			} else {
				summary.ContractsIngested += len(batch)
			}
		}

		if resp.PaginasRestante <= 0 {
			break
		}
	}

	return summary, nil
}
