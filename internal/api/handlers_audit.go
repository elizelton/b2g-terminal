package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/pncp"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"github.com/elizelton/b2g-terminal/internal/taxonomy"
)

func populateEmptyItemsFromAudit(ctx context.Context, ch *storage.ClickHouseStore, nc string, res *pncp.EditalAuditResult) int {
	if ch == nil || res == nil || res.Structured == nil || len(res.Structured.ExtractedItems) == 0 {
		return 0
	}

	existing, err := ch.QueryEditalItens(ctx, nc)
	if err != nil || len(existing) > 0 {
		return 0
	}

	uf := ""
	codigoIBGE := "0000000"
	if tender, err := ch.QueryTenderByNumeroControle(ctx, nc); err == nil && tender != nil {
		if trimmedUF := strings.TrimSpace(tender.UF); trimmedUF != "" {
			uf = trimmedUF
		}
		if trimmedIBGE := strings.TrimSpace(tender.CodigoIBGE); trimmedIBGE != "" {
			codigoIBGE = trimmedIBGE
		}
	}

	nowStr := storage.FormatCHTime(time.Now().UTC())
	rows := make([]storage.EditalItemRow, 0, len(res.Structured.ExtractedItems))
	for i, item := range res.Structured.ExtractedItems {
		desc := strings.TrimSpace(item.Descricao)
		if desc == "" {
			continue
		}
		num := item.NumeroItem
		if num <= 0 {
			num = i + 1
		}
		valTotal := item.ValorTotal
		if valTotal == 0 && item.Quantidade > 0 && item.ValorUnitario > 0 {
			valTotal = item.Quantidade * item.ValorUnitario
		}
		rows = append(rows, storage.EditalItemRow{
			ItemKey:               fmt.Sprintf("%s#pdf-%d", nc, num),
			NumeroControlePNCP:    nc,
			NumeroItem:            uint32(num),
			Descricao:             desc,
			MaterialOuServico:     "PDF",
			UnidadeMedida:         strings.TrimSpace(item.UnidadeMedida),
			Quantidade:            item.Quantidade,
			ValorUnitarioEstimado: item.ValorUnitario,
			ValorTotalEstimado:    valTotal,
			CriterioJulgamento:    "Extraido do PDF",
			UF:                    uf,
			CodigoIBGE:            codigoIBGE,
			IngestedAt:            nowStr,
		})
	}
	if len(rows) == 0 {
		return 0
	}

	if err := ch.InsertEditalItensBatch(ctx, rows); err != nil {
		return 0
	}
	return len(rows)
}

func (s *Server) handleTenderAudit(w http.ResponseWriter, r *http.Request) {
	nc := strings.TrimSpace(r.URL.Query().Get("numero_controle"))
	if nc == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "numero_controle obrigatorio"})
		return
	}
	if _, _, _, err := pncp.ParseNumeroControlePNCP(nc); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	rawRefresh := strings.TrimSpace(r.URL.Query().Get("refresh"))
	refresh := strings.EqualFold(rawRefresh, "true") || rawRefresh == "1"

	if s.pg != nil && !refresh {
		if rec, err := s.pg.GetEditalAudit(r.Context(), nc); err == nil && rec != nil {
			var findings []pncp.AuditFinding
			if err := json.Unmarshal(rec.FindingsJSON, &findings); err == nil {
				var structured *pncp.StructuredEditalSummary
				if rawStruct := strings.TrimSpace(string(rec.StructuredJSON)); rawStruct != "" && rawStruct != "null" {
					_ = json.Unmarshal(rec.StructuredJSON, &structured)
				}
				res := &pncp.EditalAuditResult{
					NumeroControlePNCP: rec.NumeroControlePNCP,
					SourceDocType:      rec.SourceDocType,
					SourceDocTitle:     rec.SourceDocTitle,
					SourceURL:          rec.SourceURL,
					ContainerType:      rec.ContainerType,
					TotalPages:         rec.TotalPages,
					HasTRContent:       rec.HasTRContent,
					FoundCount:         rec.FoundCount,
					Notice:             rec.Notice,
					ExtractionEngine:   rec.ExtractionEngine,
					LLMModel:           rec.LLMModel,
					Structured:         structured,
					Findings:           findings,
					Cached:             true,
					AuditedAt:          rec.AuditedAt.UTC().Format(time.RFC3339),
				}
				res.ItemsPopulated = populateEmptyItemsFromAudit(r.Context(), s.ch, nc, res)
				writeJSON(w, http.StatusOK, res)
				return
			}
		}
	}

	client := s.pncpClient
	if client == nil {
		client = pncp.NewClient()
	}

	categorySlug := ""
	if s.ch != nil {
		if tender, err := s.ch.QueryTenderByNumeroControle(r.Context(), nc); err == nil && tender != nil {
			if obj := strings.TrimSpace(tender.ObjetoCompra); obj != "" {
				categorySlug = taxonomy.Classify(obj)
			}
		}
	}

	res, err := pncp.DownloadAndAuditEditalWithOptions(r.Context(), client, s.llmCfg, nc, categorySlug)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	if s.pg != nil {
		if rawFindings, err := json.Marshal(res.Findings); err == nil {
			var rawStructured []byte
			if res.Structured != nil {
				rawStructured, _ = json.Marshal(res.Structured)
			}
			_ = s.pg.UpsertEditalAudit(r.Context(), storage.EditalAuditRecord{
				NumeroControlePNCP: res.NumeroControlePNCP,
				SourceDocType:      res.SourceDocType,
				SourceDocTitle:     res.SourceDocTitle,
				SourceURL:          res.SourceURL,
				ContainerType:      res.ContainerType,
				TotalPages:         res.TotalPages,
				HasTRContent:       res.HasTRContent,
				FoundCount:         res.FoundCount,
				Notice:             res.Notice,
				FindingsJSON:       rawFindings,
				ExtractionEngine:   res.ExtractionEngine,
				LLMModel:           res.LLMModel,
				StructuredJSON:     rawStructured,
			})
		}
	}

	res.ItemsPopulated = populateEmptyItemsFromAudit(r.Context(), s.ch, nc, res)
	res.Cached = false
	writeJSON(w, http.StatusOK, res)
}
