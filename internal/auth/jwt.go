package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Role define o papel RBAC de um usuario no B2G Intelligence Terminal.
type Role string

const (
	RoleAdmin   Role = "admin"
	RoleAnalyst Role = "analyst"
	RoleViewer  Role = "viewer"
)

// ValidRole verifica se a string corresponde a uma role suportada.
func ValidRole(r string) bool {
	switch Role(r) {
	case RoleAdmin, RoleAnalyst, RoleViewer:
		return true
	default:
		return false
	}
}

// Principal representa a identidade autenticada injetada no context.Context.
type Principal struct {
	UserID   string `json:"user_id"`
	TenantID string `json:"tenant_id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     Role   `json:"role"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type jwtClaims struct {
	Sub      string `json:"sub"`
	TenantID string `json:"tid"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     Role   `json:"role"`
	Iat      int64  `json:"iat"`
	Exp      int64  `json:"exp"`
}

var (
	ErrInvalidToken = errors.New("token invalido")
	ErrExpiredToken = errors.New("token expirado")
)

// SignToken emite um JWT HS256 assinado com o segredo fornecido.
func SignToken(secret []byte, p Principal, ttl time.Duration, now time.Time) (string, error) {
	if len(secret) < 16 {
		return "", errors.New("segredo JWT deve ter ao menos 16 bytes")
	}
	if !ValidRole(string(p.Role)) {
		return "", fmt.Errorf("role invalida: %s", p.Role)
	}
	headerJSON, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}
	claimsJSON, err := json.Marshal(jwtClaims{
		Sub:      p.UserID,
		TenantID: p.TenantID,
		Email:    p.Email,
		Name:     p.Name,
		Role:     p.Role,
		Iat:      now.UTC().Unix(),
		Exp:      now.UTC().Add(ttl).Unix(),
	})
	if err != nil {
		return "", err
	}

	hEnc := base64.RawURLEncoding.EncodeToString(headerJSON)
	cEnc := base64.RawURLEncoding.EncodeToString(claimsJSON)
	signingInput := hEnc + "." + cEnc

	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sig, nil
}

// VerifyToken valida assinatura HS256, algoritmo e expiracao de um JWT.
func VerifyToken(secret []byte, token string, now time.Time) (Principal, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Principal{}, ErrInvalidToken
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Principal{}, ErrInvalidToken
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil || hdr.Alg != "HS256" {
		return Principal{}, ErrInvalidToken
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Principal{}, ErrInvalidToken
	}
	signingInput := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(signingInput))
	expectedSig := mac.Sum(nil)
	if !hmac.Equal(sigBytes, expectedSig) {
		return Principal{}, ErrInvalidToken
	}

	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Principal{}, ErrInvalidToken
	}
	var c jwtClaims
	if err := json.Unmarshal(claimsBytes, &c); err != nil {
		return Principal{}, ErrInvalidToken
	}
	if now.UTC().Unix() >= c.Exp {
		return Principal{}, ErrExpiredToken
	}
	if c.Sub == "" || c.TenantID == "" || !ValidRole(string(c.Role)) {
		return Principal{}, ErrInvalidToken
	}

	return Principal{
		UserID:   c.Sub,
		TenantID: c.TenantID,
		Email:    c.Email,
		Name:     c.Name,
		Role:     c.Role,
	}, nil
}
