package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/pncp"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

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
				writeJSON(w, http.StatusOK, pncp.EditalAuditResult{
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
				})
				return
			}
		}
	}

	client := s.pncpClient
	if client == nil {
		client = pncp.NewClient()
	}

	res, err := pncp.DownloadAndAuditEditalWithLLM(r.Context(), client, s.llmCfg, nc)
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

	res.Cached = false
	writeJSON(w, http.StatusOK, res)
}
