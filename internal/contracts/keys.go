package contracts

import (
	"errors"
	"strings"
	"unicode"
)

var (
	ErrInvalidCodigoIBGE         = errors.New("codigo_ibge deve conter exatamente 7 digitos numericos")
	ErrInvalidCNPJ               = errors.New("cnpj deve conter exatamente 14 digitos numericos")
	ErrInvalidFuncaoOrcamentaria = errors.New("funcao_orcamentaria deve conter exatamente 2 digitos numericos")
	ErrInvalidNCM                = errors.New("ncm deve conter exatamente 8 digitos numericos")
)

// DigitsOnly remove caracteres nao numericos de uma string.
func DigitsOnly(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// NormalizeCodigoIBGE valida e normaliza o codigo IBGE municipal (7 digitos).
func NormalizeCodigoIBGE(raw string) (string, error) {
	d := DigitsOnly(raw)
	if len(d) != 7 {
		return "", ErrInvalidCodigoIBGE
	}
	return d, nil
}

// NormalizeCNPJ valida e normaliza o CNPJ (14 digitos sem mascara).
func NormalizeCNPJ(raw string) (string, error) {
	d := DigitsOnly(raw)
	if len(d) != 14 {
		return "", ErrInvalidCNPJ
	}
	return d, nil
}

// NormalizeFuncaoOrcamentaria valida e normaliza a funcao orcamentaria (2 digitos, ex: "10" Saude).
func NormalizeFuncaoOrcamentaria(raw string) (string, error) {
	d := DigitsOnly(raw)
	if len(d) == 1 {
		d = "0" + d
	}
	if len(d) != 2 {
		return "", ErrInvalidFuncaoOrcamentaria
	}
	return d, nil
}

// NormalizeNCM valida e normaliza o codigo NCM (8 digitos sem pontos).
func NormalizeNCM(raw string) (string, error) {
	d := DigitsOnly(raw)
	if len(d) != 8 {
		return "", ErrInvalidNCM
	}
	return d, nil
}
