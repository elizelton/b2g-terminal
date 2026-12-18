package api

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"

	"github.com/elizelton/b2g-terminal/internal/contracts"
	"github.com/elizelton/b2g-terminal/internal/storage"
	"github.com/elizelton/b2g-terminal/internal/taxonomy"
)

type TaxonomyNichesResponse struct {
	Count  int                        `json:"count"`
	Niches []taxonomy.NicheDefinition `json:"niches"`
}

func (s *Server) handleListTaxonomyNiches(w http.ResponseWriter, r *http.Request) {
	niches := taxonomy.AllNiches()
	writeJSON(w, http.StatusOK, TaxonomyNichesResponse{
		Count:  len(niches),
		Niches: niches,
	})
}

type WorkspaceUpsertRequest struct {
	RegionName    string   `json:"region_name"`
	UF            string   `json:"uf"`
	IBGECodes     []string `json:"ibge_codes"`
	EnabledNiches []string `json:"enabled_niches"`
	TaxRatePct    *float64 `json:"tax_rate_pct,omitempty"`
}

func (s *Server) handleGetTenantWorkspace(w http.ResponseWriter, r *http.Request) {
	tenantID := strings.TrimSpace(r.PathValue("tenant_id"))
	if tenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id obrigatorio"})
		return
	}
	if s.pg == nil {
		writeJSON(w, http.StatusOK, storage.DefaultTenantWorkspace(tenantID))
		return
	}

	ws, err := s.pg.GetTenantWorkspace(r.Context(), tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, ws)
}

func (s *Server) handlePutTenantWorkspace(w http.ResponseWriter, r *http.Request) {
	tenantID := strings.TrimSpace(r.PathValue("tenant_id"))
	if tenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id obrigatorio"})
		return
	}
	if s.pg == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "postgres indisponivel"})
		return
	}

	var req WorkspaceUpsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "json invalido: " + err.Error()})
		return
	}

	uf := strings.ToUpper(strings.TrimSpace(req.UF))
	if len(uf) != 2 || uf[0] < 'A' || uf[0] > 'Z' || uf[1] < 'A' || uf[1] > 'Z' {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "uf invalida: informe 2 letras (ex: PR, SP, SC)"})
		return
	}

	seenIBGE := make(map[string]struct{}, len(req.IBGECodes))
	cleanIBGEs := make([]string, 0, len(req.IBGECodes))
	for _, raw := range req.IBGECodes {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		code, err := contracts.NormalizeCodigoIBGE(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "codigo IBGE invalido: " + err.Error()})
			return
		}
		if _, ok := seenIBGE[code]; ok {
			continue
		}
		seenIBGE[code] = struct{}{}
		cleanIBGEs = append(cleanIBGEs, code)
	}

	cleanNiches, err := taxonomy.NormalizeSlugs(req.EnabledNiches)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if len(cleanNiches) == 0 {
		cleanNiches = taxonomy.AllSlugs()
	}

	taxRate := 6.0
	if req.TaxRatePct != nil {
		if math.IsNaN(*req.TaxRatePct) || math.IsInf(*req.TaxRatePct, 0) || *req.TaxRatePct < 0 || *req.TaxRatePct > 40 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tax_rate_pct deve estar entre 0 e 40"})
			return
		}
		taxRate = *req.TaxRatePct
	} else if existing, err := s.pg.GetTenantWorkspace(r.Context(), tenantID); err == nil && existing.TaxRatePct > 0 {
		taxRate = existing.TaxRatePct
	}

	saved, err := s.pg.UpsertTenantWorkspace(r.Context(), storage.TenantWorkspace{
		TenantID:      tenantID,
		RegionName:    strings.TrimSpace(req.RegionName),
		UF:            uf,
		IBGECodes:     cleanIBGEs,
		EnabledNiches: cleanNiches,
		TaxRatePct:    taxRate,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, saved)
}
