package saude

import (
	"os"
	"testing"
	"time"
)

func TestParsersCMED_CNES_Contratos_And_PMVG(t *testing.T) {
	now := time.Now().UTC()

	cf, err := os.Open("../../testdata/saude/cmed_sample.csv")
	if err != nil {
		t.Fatalf("abrir cmed fixture: %v", err)
	}
	defer cf.Close()
	cmed, err := ParseCMEDCSV(cf, now)
	if err != nil || len(cmed) != 2 {
		t.Fatalf("ParseCMEDCSV inesperado: len=%d err=%v", len(cmed), err)
	}

	nf, err := os.Open("../../testdata/saude/cnes_sample.csv")
	if err != nil {
		t.Fatalf("abrir cnes fixture: %v", err)
	}
	defer nf.Close()
	cnes, err := ParseCNESCSV(nf, now)
	if err != nil || len(cnes) != 2 || cnes[0].TotalLeitosSUS != 16420 {
		t.Fatalf("ParseCNESCSV inesperado: %+v err=%v", cnes, err)
	}

	contratos, err := LoadContratosJSON("../../testdata/preedital/contratos_sample.json", now)
	if err != nil || len(contratos) != 2 || contratos[0].CNPJFornecedor != "33444555000103" {
		t.Fatalf("LoadContratosJSON inesperado: %+v err=%v", contratos, err)
	}

	folga, ok := CalcFolgaPMVG(0.19, 0.28)
	if !ok || folga < 32.0 {
		t.Fatalf("esperado folga ~32.14%% dentro do teto, obtido=%.2f%% ok=%v", folga, ok)
	}
	folgaBad, okBad := CalcFolgaPMVG(0.35, 0.28)
	if okBad || folgaBad >= 0 {
		t.Fatalf("esperado fora do teto para 0.35 > 0.28, obtido=%.2f%% ok=%v", folgaBad, okBad)
	}
}
