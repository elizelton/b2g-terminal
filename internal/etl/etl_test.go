package etl

import (
	"os"
	"testing"
)

func TestParseFornecedoresAndCEISFixtures(t *testing.T) {
	rf, err := os.Open("../../testdata/receita/fornecedores_sample.csv")
	if err != nil {
		t.Fatalf("abrir fixture receita: %v", err)
	}
	defer rf.Close()

	forns, err := ParseFornecedoresCSV(rf)
	if err != nil {
		t.Fatalf("ParseFornecedoresCSV erro: %v", err)
	}
	if len(forns) != 3 {
		t.Fatalf("esperado 3 fornecedores, obtido=%d", len(forns))
	}
	if forns[0].CNPJ != "11222333000181" || forns[0].Porte != "ME" {
		t.Fatalf("fornecedor 0 inesperado: %+v", forns[0])
	}

	cf, err := os.Open("../../testdata/ceis/ceis_sample.csv")
	if err != nil {
		t.Fatalf("abrir fixture ceis: %v", err)
	}
	defer cf.Close()

	sancoes, err := ParseSancoesCEISCSV(cf)
	if err != nil {
		t.Fatalf("ParseSancoesCEISCSV erro: %v", err)
	}
	if len(sancoes) != 1 || sancoes[0].CNPJ != "33444555000103" {
		t.Fatalf("sancoes inesperadas: %+v", sancoes)
	}
}
