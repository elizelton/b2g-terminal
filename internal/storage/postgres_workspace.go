package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/elizelton/b2g-terminal/internal/taxonomy"
	"github.com/jackc/pgx/v5"
)

// TenantWorkspace armazena a macrorregiao e os nichos B2B ativos de um tenant.
type TenantWorkspace struct {
	TenantID      string    `json:"tenant_id"`
	RegionName    string    `json:"region_name"`
	UF            string    `json:"uf"`
	IBGECodes     []string  `json:"ibge_codes"`
	EnabledNiches []string  `json:"enabled_niches"`
	IsDefault     bool      `json:"is_default"`
	UpdatedAt     time.Time `json:"updated_at,omitempty"`
}

// DefaultTenantWorkspace retorna a configuracao padrao inteligente quando o tenant ainda nao personalizou o workspace.
func DefaultTenantWorkspace(tenantID string) TenantWorkspace {
	return TenantWorkspace{
		TenantID:      strings.TrimSpace(tenantID),
		RegionName:    "Campos Gerais · PR",
		UF:            "PR",
		IBGECodes:     []string{},
		EnabledNiches: taxonomy.AllSlugs(),
		IsDefault:     true,
	}
}

// GetTenantWorkspace busca a configuracao de workspace do tenant ou devolve o default inteligente.
func (s *PostgresStore) GetTenantWorkspace(ctx context.Context, tenantID string) (TenantWorkspace, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return TenantWorkspace{}, errors.New("tenant_id obrigatorio")
	}

	var ws TenantWorkspace
	err := s.pool.QueryRow(ctx, `
		SELECT tenant_id, region_name, uf, ibge_codes, enabled_niches, updated_at
		FROM tenant_workspaces
		WHERE tenant_id = $1`, tenantID,
	).Scan(&ws.TenantID, &ws.RegionName, &ws.UF, &ws.IBGECodes, &ws.EnabledNiches, &ws.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return DefaultTenantWorkspace(tenantID), nil
	}
	if err != nil {
		return TenantWorkspace{}, fmt.Errorf("get tenant workspace: %w", err)
	}

	if ws.IBGECodes == nil {
		ws.IBGECodes = []string{}
	}
	if len(ws.EnabledNiches) == 0 {
		ws.EnabledNiches = taxonomy.AllSlugs()
	}
	ws.IsDefault = false
	return ws, nil
}

// UpsertTenantWorkspace cria ou atualiza a macrorregiao e os nichos habilitados de um tenant.
func (s *PostgresStore) UpsertTenantWorkspace(ctx context.Context, ws TenantWorkspace) (TenantWorkspace, error) {
	ws.TenantID = strings.TrimSpace(ws.TenantID)
	if ws.TenantID == "" {
		return TenantWorkspace{}, errors.New("tenant_id obrigatorio")
	}
	ws.UF = strings.ToUpper(strings.TrimSpace(ws.UF))
	if len(ws.UF) != 2 {
		return TenantWorkspace{}, errors.New("uf deve ter 2 letras")
	}
	ws.RegionName = strings.TrimSpace(ws.RegionName)
	if ws.RegionName == "" {
		ws.RegionName = fmt.Sprintf("Macrorregião · %s", ws.UF)
	}
	if ws.IBGECodes == nil {
		ws.IBGECodes = []string{}
	}
	if len(ws.EnabledNiches) == 0 {
		ws.EnabledNiches = taxonomy.AllSlugs()
	}

	if err := s.EnsureTenant(ctx, ws.TenantID, ws.TenantID); err != nil {
		return TenantWorkspace{}, err
	}

	err := s.pool.QueryRow(ctx, `
		INSERT INTO tenant_workspaces (tenant_id, region_name, uf, ibge_codes, enabled_niches, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (tenant_id) DO UPDATE SET
			region_name    = EXCLUDED.region_name,
			uf             = EXCLUDED.uf,
			ibge_codes     = EXCLUDED.ibge_codes,
			enabled_niches = EXCLUDED.enabled_niches,
			updated_at     = NOW()
		RETURNING updated_at`,
		ws.TenantID, ws.RegionName, ws.UF, ws.IBGECodes, ws.EnabledNiches,
	).Scan(&ws.UpdatedAt)
	if err != nil {
		return TenantWorkspace{}, fmt.Errorf("upsert tenant workspace: %w", err)
	}

	ws.IsDefault = false
	return ws, nil
}
