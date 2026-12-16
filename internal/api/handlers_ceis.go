package api

import (
	"net/http"
	"time"

	"github.com/elizelton/b2g-terminal/internal/enrichment"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

type ceisSyncResponse struct {
	Status      string  `json:"status"`
	DateUsed    string  `json:"date_used"`
	TotalParsed int     `json:"total_parsed"`
	Upserted    int     `json:"upserted"`
	DurationMS  float64 `json:"duration_ms"`
}

func (s *Server) handleAdminCEISSync(w http.ResponseWriter, r *http.Request) {
	if s.pg == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "postgres indisponivel"})
		return
	}

	client := s.ceisClient
	if client == nil {
		client = enrichment.NewCEISClient()
	}

	start := time.Now()
	sanctions, dateUsed, err := client.FetchLatestCEIS(r.Context(), time.Now())
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	records := make([]storage.CEISSanctionRecord, len(sanctions))
	for i, sc := range sanctions {
		records[i] = storage.CEISSanctionRecord{
			CNPJ:             sc.CNPJ,
			TipoSancao:       sc.TipoSancao,
			OrgaoSancionador: sc.OrgaoSancionador,
			DataInicio:       sc.DataInicio,
			DataFim:          sc.DataFim,
		}
	}

	upserted, err := s.pg.UpsertCEISSanctionsBatch(r.Context(), records)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, ceisSyncResponse{
		Status:      "ok",
		DateUsed:    dateUsed,
		TotalParsed: len(sanctions),
		Upserted:    upserted,
		DurationMS:  float64(time.Since(start).Microseconds()) / 1000.0,
	})
}
