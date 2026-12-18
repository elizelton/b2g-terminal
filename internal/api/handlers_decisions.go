package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/auth"
	"github.com/elizelton/b2g-terminal/internal/storage"
)

type ListDecisionsResponse struct {
	TenantID  string                         `json:"tenant_id"`
	Count     int                            `json:"count"`
	Decisions []storage.TenderDecisionRecord `json:"decisions"`
	QueryMS   float64                        `json:"query_ms"`
}

type DecisionUpsertRequest struct {
	NumeroControlePNCP string          `json:"numero_controle_pncp"`
	Status             string          `json:"status"`
	TargetBidValue     float64         `json:"target_bid_value"`
	Notes              string          `json:"notes"`
	Simulation         json.RawMessage `json:"simulation,omitempty"`
	Checklist          json.RawMessage `json:"checklist,omitempty"`
}

func validateDecisionUpsertRequest(req DecisionUpsertRequest, pathNC string) (string, string) {
	nc := strings.TrimSpace(req.NumeroControlePNCP)
	if rawPathNC := strings.TrimSpace(pathNC); rawPathNC != "" {
		if unescaped, err := url.PathUnescape(rawPathNC); err == nil {
			nc = strings.TrimSpace(unescaped)
		} else {
			nc = rawPathNC
		}
	}
	if nc == "" {
		return "", "numero_controle_pncp obrigatorio"
	}
	if !storage.IsValidDecisionStatus(req.Status) {
		return "", "status invalido (use watching, bidding, won ou discarded)"
	}
	if len(req.Simulation) > 0 && !json.Valid(req.Simulation) {
		return "", "simulation deve ser um JSON valido"
	}
	if len(req.Checklist) > 0 && !json.Valid(req.Checklist) {
		return "", "checklist deve ser um JSON valido"
	}
	return nc, ""
}

func (s *Server) handleListTenantDecisions(w http.ResponseWriter, r *http.Request) {
	tenantID := strings.TrimSpace(r.PathValue("tenant_id"))
	if tenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id obrigatorio"})
		return
	}
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	if statusFilter != "" && !storage.IsValidDecisionStatus(statusFilter) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "status invalido"})
		return
	}
	if s.pg == nil {
		writeJSON(w, http.StatusOK, ListDecisionsResponse{
			TenantID:  tenantID,
			Count:     0,
			Decisions: []storage.TenderDecisionRecord{},
		})
		return
	}

	start := time.Now()
	items, err := s.pg.ListTenderDecisions(r.Context(), tenantID, statusFilter)
	elapsedMS := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, ListDecisionsResponse{
		TenantID:  tenantID,
		Count:     len(items),
		Decisions: items,
		QueryMS:   elapsedMS,
	})
}

func (s *Server) handlePutTenantDecision(w http.ResponseWriter, r *http.Request) {
	tenantID := strings.TrimSpace(r.PathValue("tenant_id"))
	if tenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id obrigatorio"})
		return
	}

	var req DecisionUpsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "json invalido: " + err.Error()})
		return
	}

	nc, errMsg := validateDecisionUpsertRequest(req, r.PathValue("numero_controle"))
	if errMsg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": errMsg})
		return
	}
	if s.pg == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "postgres indisponivel"})
		return
	}

	updatedBy := "system"
	if p, ok := auth.PrincipalFromContext(r.Context()); ok {
		if strings.TrimSpace(p.Email) != "" {
			updatedBy = p.Email
		} else if strings.TrimSpace(p.Name) != "" {
			updatedBy = p.Name
		}
	}

	saved, err := s.pg.UpsertTenderDecision(r.Context(), storage.TenderDecisionRecord{
		TenantID:           tenantID,
		NumeroControlePNCP: nc,
		Status:             req.Status,
		TargetBidValue:     req.TargetBidValue,
		Notes:              req.Notes,
		Simulation:         req.Simulation,
		Checklist:          req.Checklist,
		UpdatedBy:          updatedBy,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, saved)
}
