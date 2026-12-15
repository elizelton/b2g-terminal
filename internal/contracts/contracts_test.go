package contracts

import (
	"encoding/json"
	"testing"
)

func TestNormalizeCanonicalKeys(t *testing.T) {
	t.Run("codigo_ibge", func(t *testing.T) {
		got, err := NormalizeCodigoIBGE("3550308")
		if err != nil || got != "3550308" {
			t.Fatalf("esperado 3550308, obtido=%q err=%v", got, err)
		}
		if _, err := NormalizeCodigoIBGE("35503"); err == nil {
			t.Fatal("esperado erro para codigo_ibge curto")
		}
	})

	t.Run("cnpj", func(t *testing.T) {
		got, err := NormalizeCNPJ("12.345.678/0001-99")
		if err != nil || got != "12345678000199" {
			t.Fatalf("esperado 12345678000199, obtido=%q err=%v", got, err)
		}
		if _, err := NormalizeCNPJ("1234"); err == nil {
			t.Fatal("esperado erro para cnpj invalido")
		}
	})

	t.Run("funcao_orcamentaria", func(t *testing.T) {
		got, err := NormalizeFuncaoOrcamentaria("10")
		if err != nil || got != "10" {
			t.Fatalf("esperado 10, obtido=%q err=%v", got, err)
		}
		got, err = NormalizeFuncaoOrcamentaria("8")
		if err != nil || got != "08" {
			t.Fatalf("esperado 08, obtido=%q err=%v", got, err)
		}
	})

	t.Run("ncm", func(t *testing.T) {
		got, err := NormalizeNCM("3004.90.99")
		if err != nil || got != "30049099" {
			t.Fatalf("esperado 30049099, obtido=%q err=%v", got, err)
		}
	})
}

func TestEnvelopeRoundTripAndDLQ(t *testing.T) {
	if got := DLQTopic(TopicRawPNCPContratacoes); got != "raw.pncp.contratacoes.dlq" {
		t.Fatalf("dlq topic inesperado: %q", got)
	}

	env, err := NewEnvelope(
		"evt-001",
		"pncp",
		"pncp:00000000000191-1-000001/2026",
		map[string]any{"uf": "SP", "valor": 150000.50},
	)
	if err != nil {
		t.Fatalf("erro ao criar envelope: %v", err)
	}

	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("erro marshal envelope: %v", err)
	}

	var decoded Envelope
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("erro unmarshal envelope: %v", err)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatalf("envelope decodificado invalido: %v", err)
	}
	if decoded.SchemaVersion != SchemaVersionV1 {
		t.Fatalf("schema_version inesperado: %q", decoded.SchemaVersion)
	}
}
