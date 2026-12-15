package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// TenantRecord representa uma organizacao (cliente B2B) no Postgres.
type TenantRecord struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// UserRecord representa um usuario autenticado vinculado a um tenant e uma role RBAC.
type UserRecord struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	Active       bool      `json:"active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// EnsureTenant garante de forma idempotente que o tenant exista antes de vincular usuarios.
func (s *PostgresStore) EnsureTenant(ctx context.Context, id, name string) error {
	id = strings.TrimSpace(id)
	name = strings.TrimSpace(name)
	if id == "" {
		return errors.New("tenant id obrigatorio")
	}
	if name == "" {
		name = id
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO tenants (id, name, created_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (id) DO NOTHING`, id, name)
	if err != nil {
		return fmt.Errorf("ensure tenant: %w", err)
	}
	return nil
}

// CreateUser insere um novo usuario. Falha se o email ja existir (case-insensitive).
func (s *PostgresStore) CreateUser(ctx context.Context, u UserRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (id, tenant_id, email, password_hash, name, role, active, created_at, updated_at)
		VALUES ($1, $2, LOWER(TRIM($3)), $4, TRIM($5), $6, $7, NOW(), NOW())`,
		u.ID, u.TenantID, u.Email, u.PasswordHash, u.Name, u.Role, u.Active,
	)
	if err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

// UpsertUserByEmail faz seed idempotente de um usuario (ex.: admin inicial no boot).
func (s *PostgresStore) UpsertUserByEmail(ctx context.Context, u UserRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (id, tenant_id, email, password_hash, name, role, active, created_at, updated_at)
		VALUES ($1, $2, LOWER(TRIM($3)), $4, TRIM($5), $6, $7, NOW(), NOW())
		ON CONFLICT ((LOWER(email))) DO UPDATE SET
			tenant_id = EXCLUDED.tenant_id,
			password_hash = EXCLUDED.password_hash,
			name = EXCLUDED.name,
			role = EXCLUDED.role,
			active = EXCLUDED.active,
			updated_at = NOW()`,
		u.ID, u.TenantID, u.Email, u.PasswordHash, u.Name, u.Role, u.Active,
	)
	if err != nil {
		return fmt.Errorf("upsert user by email: %w", err)
	}
	return nil
}

// GetUserByEmail busca um usuario pelo email (case-insensitive). Retorna (nil, nil) se nao encontrado.
func (s *PostgresStore) GetUserByEmail(ctx context.Context, email string) (*UserRecord, error) {
	var u UserRecord
	err := s.pool.QueryRow(ctx, `
		SELECT id, tenant_id, email, password_hash, name, role, active, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER(TRIM($1))`, email,
	).Scan(&u.ID, &u.TenantID, &u.Email, &u.PasswordHash, &u.Name, &u.Role, &u.Active, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get user by email: %w", err)
	}
	return &u, nil
}

// ListUsers retorna usuarios (todos se tenantID vazio, ou filtrados por tenant).
func (s *PostgresStore) ListUsers(ctx context.Context, tenantID string) ([]UserRecord, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if strings.TrimSpace(tenantID) == "" {
		rows, err = s.pool.Query(ctx, `
			SELECT id, tenant_id, email, name, role, active, created_at, updated_at
			FROM users
			ORDER BY created_at DESC`)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT id, tenant_id, email, name, role, active, created_at, updated_at
			FROM users
			WHERE tenant_id = $1
			ORDER BY created_at DESC`, strings.TrimSpace(tenantID))
	}
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	out := make([]UserRecord, 0)
	for rows.Next() {
		var u UserRecord
		if err := rows.Scan(&u.ID, &u.TenantID, &u.Email, &u.Name, &u.Role, &u.Active, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UpdateUser atualiza campos permitidos (name, role, active) de um usuario pelo ID.
func (s *PostgresStore) UpdateUser(ctx context.Context, id string, name *string, role *string, active *bool) (*UserRecord, error) {
	var u UserRecord
	err := s.pool.QueryRow(ctx, `
		UPDATE users
		SET name = COALESCE($2, name),
			role = COALESCE($3, role),
			active = COALESCE($4, active),
			updated_at = NOW()
		WHERE id = $1
		RETURNING id, tenant_id, email, name, role, active, created_at, updated_at`,
		id, name, role, active,
	).Scan(&u.ID, &u.TenantID, &u.Email, &u.Name, &u.Role, &u.Active, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("update user: %w", err)
	}
	return &u, nil
}
