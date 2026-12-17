package storage

import (
	"testing"

	"github.com/elizelton/b2g-terminal/internal/taxonomy"
)

func TestAggregateTopWinnersByNiche_FrotaLogisticaExcludesSaneparAndObras(t *testing.T) {
	editalObjeto := "REVISÃO 60.000 KM - MANUTENÇÃO CORRETIVA E PREVENTIVA - Veículo SPIN"
	targetNicho := taxonomy.Classify(editalObjeto)
	if targetNicho != taxonomy.NicheFrotaLogistica {
		t.Fatalf("esperado nicho %q para edital real, obtido %q", taxonomy.NicheFrotaLogistica, targetNicho)
	}

	rows := []WinnerEvidenceRow{
		{
			CNPJ:        "76484013000145",
			RazaoSocial: "COMPANHIA DE SANEAMENTO DO PARANA SANEPAR",
			IsMEEPP:     0,
			Valor:       950000.00,
			UF:          "PR",
			Texto:       "Prestação de serviços contínuos de saneamento básico e abastecimento de água",
		},
		{
			// Mesmo que um texto mencione veiculo, concessionaria publica nao entra como concorrente PME.
			CNPJ:        "76484013000145",
			RazaoSocial: "SANEPAR - COMPANHIA DE SANEAMENTO",
			IsMEEPP:     0,
			Valor:       120000.00,
			UF:          "PR",
			Texto:       "Ressarcimento de veículo e água",
		},
		{
			CNPJ:        "12345678000190",
			RazaoSocial: "OFICINA MECANICA CAMPOS GERAIS LTDA",
			IsMEEPP:     0,
			Valor:       18500.50,
			UF:          "PR",
			Texto:       "Manutenção corretiva e preventiva de veículo SPIN da frota municipal",
		},
		{
			CNPJ:        "12.345.678/0001-90",
			RazaoSocial: "OFICINA MECANICA CAMPOS GERAIS LTDA",
			IsMEEPP:     1,
			Valor:       11499.50,
			UF:          "SC",
			Texto:       "Fornecimento de peças automotivas e revisão de veículos leves",
		},
		{
			CNPJ:        "98765432000110",
			RazaoSocial: "CONSTRUTORA PAVIMENTA SUL LTDA",
			IsMEEPP:     0,
			Valor:       480000.00,
			UF:          "PR",
			Texto:       "Obra de pavimentação asfáltica com CBUQ e drenagem de vias",
		},
	}

	got := AggregateTopWinnersByNiche(rows, targetNicho, 3)
	if len(got) != 1 {
		t.Fatalf("esperado exatamente 1 vencedor (somente oficina mecanica), obtido %d: %+v", len(got), got)
	}

	winner := got[0]
	if winner.CNPJVencedor != "12345678000190" {
		t.Fatalf("CNPJ inesperado: %s", winner.CNPJVencedor)
	}
	if winner.RazaoSocial != "OFICINA MECANICA CAMPOS GERAIS LTDA" {
		t.Fatalf("razao social inesperada: %s", winner.RazaoSocial)
	}
	if winner.ItensGanhos != 2 {
		t.Fatalf("esperado 2 itens ganhos agregados, obtido %d", winner.ItensGanhos)
	}
	if winner.ValorTotal != 30000.00 {
		t.Fatalf("esperado valor total 30000.00, obtido %.2f", winner.ValorTotal)
	}
	if winner.IsMEEPP != 1 {
		t.Fatalf("esperado max(IsMEEPP)=1, obtido %d", winner.IsMEEPP)
	}
	if winner.UFsAtuacao != 2 {
		t.Fatalf("esperado 2 UFs de atuacao (PR, SC), obtido %d", winner.UFsAtuacao)
	}
}

func TestAggregateTopWinnersByNiche_NoMatchReturnsEmptyAndBlocksMonopolies(t *testing.T) {
	rows := []WinnerEvidenceRow{
		{
			CNPJ:        "76484013000145",
			RazaoSocial: "SANEPAR",
			Valor:       500000,
			UF:          "PR",
			Texto:       "Serviços de saneamento e esgoto",
		},
		{
			CNPJ:        "04368898000106",
			RazaoSocial: "COPEL DISTRIBUICAO S.A.",
			Valor:       300000,
			UF:          "PR",
			Texto:       "Manutenção de frota e veículo utilitário",
		},
		{
			CNPJ:        "34028316000103",
			RazaoSocial: "EMPRESA BRASILEIRA DE CORREIOS E TELEGRAFOS",
			Valor:       150000,
			UF:          "PR",
			Texto:       "Transporte e logística de encomendas e veículos",
		},
		{
			CNPJ:        "00360305000104",
			RazaoSocial: "Caixa Econômica Federal",
			Valor:       200000,
			UF:          "PR",
			Texto:       "Gestão de frota e veículos",
		},
		{
			CNPJ:        "00000000000191",
			RazaoSocial: "BANCO DO BRASIL S.A.",
			Valor:       180000,
			UF:          "PR",
			Texto:       "Locação de veículo",
		},
		{
			CNPJ:        "11222333000181",
			RazaoSocial: "DISTRIBUIDORA MEDICA PARANA LTDA",
			Valor:       90000,
			UF:          "PR",
			Texto:       "Aquisição de medicamentos hospitalares e OPME",
		},
	}

	got := AggregateTopWinnersByNiche(rows, taxonomy.NicheFrotaLogistica, 3)
	if len(got) != 0 {
		t.Fatalf("esperado slice vazio quando nao ha match no nicho e apenas monopolios/outros nichos existem, obtido: %+v", got)
	}
}

func TestAggregateTopWinnersByNiche_OrderAndLimit(t *testing.T) {
	rows := []WinnerEvidenceRow{
		{CNPJ: "44444444000144", RazaoSocial: "D AUTO PECAS", Valor: 1000, UF: "PR", Texto: "Peças automotivas para veículo"},
		{CNPJ: "22222222000122", RazaoSocial: "B AUTO PECAS", Valor: 5000, UF: "PR", Texto: "Manutenção de veículo"},
		{CNPJ: "33333333000133", RazaoSocial: "C AUTO PECAS", Valor: 5000, UF: "PR", Texto: "Pneus para caminhão"},
		{CNPJ: "33333333000133", RazaoSocial: "C AUTO PECAS", Valor: 0, UF: "PR", Texto: "Troca de óleo de veículo"},
		{CNPJ: "11111111000111", RazaoSocial: "A AUTO PECAS", Valor: 9000, UF: "PR", Texto: "Locação de veículo"},
	}

	got := AggregateTopWinnersByNiche(rows, taxonomy.NicheFrotaLogistica, 0)
	if len(got) != 3 {
		t.Fatalf("esperado limite default 3, obtido %d", len(got))
	}
	if got[0].CNPJVencedor != "33333333000133" || got[1].CNPJVencedor != "11111111000111" || got[2].CNPJVencedor != "22222222000122" {
		t.Fatalf("ordenacao inesperada: %+v", got)
	}
}

func TestAggregateTopWinners_SpinScenarioFiltersOutMillionContratosAndRanksMechanicFirst(t *testing.T) {
	editalObjeto := "REVISÃO 60.000 KM - MANUTENÇÃO CORRETIVA E PREVENTIVA - Veículo SPIN"
	criteria := WinnerFilterCriteria{
		Nicho:          taxonomy.NicheFrotaLogistica,
		TenderObject:   editalObjeto,
		EstimatedValue: 7368.74,
		Limit:          8,
	}

	rows := []WinnerEvidenceRow{
		{
			CNPJ:        "10101010000110",
			RazaoSocial: "AGRO MAQUINAS TRATORES SA",
			Valor:       2000000.00,
			UF:          "PR",
			Texto:       "Aquisição de trator agrícola de esteira para obras",
		},
		{
			CNPJ:        "20202020000120",
			RazaoSocial: "IMPLEMENTOS E CARROCERIAS SUL LTDA",
			Valor:       365000.00,
			UF:          "PR",
			Texto:       "Fornecimento de carroceria metálica para caminhão",
		},
		{
			CNPJ:        "30303030000130",
			RazaoSocial: "CONCESSIONARIA AUTOMOVEIS PARANA LTDA",
			Valor:       205000.00,
			UF:          "PR",
			Texto:       "Aquisição de automóveis zero quilômetro para secretaria",
		},
		{
			CNPJ:        "40404040000140",
			RazaoSocial: "PNEUS EXPRESS LTDA",
			IsMEEPP:     1,
			Valor:       18000.00,
			UF:          "PR",
			Texto:       "Fornecimento de pneus para caminhão pesado",
		},
		{
			CNPJ:        "50505050000150",
			RazaoSocial: "OFICINA MECANICA PONTA GROSSA LTDA",
			IsMEEPP:     1,
			Valor:       6500.00,
			UF:          "PR",
			Texto:       "Manutenção preventiva e corretiva de veículo leve",
		},
		{
			CNPJ:        "50505050000150",
			RazaoSocial: "OFICINA MECANICA PONTA GROSSA LTDA",
			IsMEEPP:     1,
			Valor:       6500.00,
			UF:          "PR",
			Texto:       "Revisão periódica e manutenção de veículos da frota",
		},
		{
			CNPJ:        "50505050000150",
			RazaoSocial: "OFICINA MECANICA PONTA GROSSA LTDA",
			IsMEEPP:     1,
			Valor:       6500.00,
			UF:          "PR",
			Texto:       "Serviço de manutenção corretiva de veículo oficial",
		},
		{
			CNPJ:        "60606060000160",
			RazaoSocial: "AUTO ELETRICA CENTRO LTDA",
			IsMEEPP:     1,
			Valor:       7200.00,
			UF:          "PR",
			Texto:       "Manutenção de veículo utilitário",
		},
	}

	got := AggregateTopWinners(rows, criteria)
	if len(got) != 2 {
		t.Fatalf("esperado exatamente 2 vencedores aderentes (trator/carroceria/automoveis/pneus excluidos), obtido %d: %+v", len(got), got)
	}
	if got[0].CNPJVencedor != "50505050000150" || got[0].ItensGanhos != 3 {
		t.Fatalf("esperado oficina mecanica (3 vitorias) em #1, obtido: %+v", got[0])
	}
	if got[1].CNPJVencedor != "60606060000160" {
		t.Fatalf("esperado auto eletrica em #2, obtido: %+v", got[1])
	}
}

func TestAggregateTopWinners_HighTicketRangeAndPluralPrefixMatch(t *testing.T) {
	criteria := WinnerFilterCriteria{
		Nicho:          taxonomy.NicheFrotaLogistica,
		TenderObject:   "Aquisição de pneu e manutenção de frota pesada",
		EstimatedValue: 200000.00, // faixa [30000, 1000000]
		Limit:          8,
	}

	rows := []WinnerEvidenceRow{
		{
			CNPJ:        "11111111000111",
			RazaoSocial: "MICRO PECAS LTDA",
			Valor:       5000.00, // abaixo de 0.15 * 200k = 30k -> excluido
			UF:          "PR",
			Texto:       "Fornecimento de pneus para caminhão",
		},
		{
			CNPJ:        "22222222000122",
			RazaoSocial: "MEGA FROTA SA",
			Valor:       1500000.00, // acima de 5.0 * 200k = 1M -> excluido
			UF:          "PR",
			Texto:       "Manutenção de frota pesada",
		},
		{
			CNPJ:        "33333333000133",
			RazaoSocial: "BORRACHARIA E PNEUS SUL LTDA",
			Valor:       190000.00,
			UF:          "PR",
			Texto:       "Fornecimento de pneus para veículos da frota", // pneu/pneus + frota
		},
	}

	got := AggregateTopWinners(rows, criteria)
	if len(got) != 1 || got[0].CNPJVencedor != "33333333000133" {
		t.Fatalf("esperado apenas 33333333000133 na faixa [30k, 1M] com match pneu/pneus+frota, obtido: %+v", got)
	}
}

func TestAggregateTopWinners_GardeningMaintenanceDoesNotMatchSpinVehicleByGenericWord(t *testing.T) {
	spinObj := "REVISÃO 60.000 KM - MANUTENÇÃO CORRETIVA E PREVENTIVA - Veículo SPIN"
	gardeningText := "Contratação pontual de serviços de jardinagem, na modalidade de manutenção de gramados, corte de grama, incluindo fornecimento de mão de obra, ferramentas, equipamentos, combustíveis"

	rows := []WinnerEvidenceRow{
		{
			CNPJ:        "77888999000100",
			RazaoSocial: "LANCHONETE E JARDINAGEM EXEMPLO ME",
			IsMEEPP:     1,
			Valor:       5400.00,
			UF:          "PR",
			Texto:       gardeningText,
		},
	}

	// Mesmo sem filtro de nicho, a similaridade lexical nao deve casar apenas por "manutencao".
	gotLexicalOnly := AggregateTopWinners(rows, WinnerFilterCriteria{
		Nicho:          "",
		TenderObject:   spinObj,
		EstimatedValue: 7368.74,
		Limit:          8,
	})
	if len(gotLexicalOnly) != 0 {
		t.Fatalf("jardinagem/manutencao de gramados nao deve dar match lexical com edital SPIN: %+v", gotLexicalOnly)
	}

	// Com filtro de nicho frota_logistica, tambem deve ser excluido.
	gotWithNiche := AggregateTopWinners(rows, WinnerFilterCriteria{
		Nicho:          taxonomy.NicheFrotaLogistica,
		TenderObject:   spinObj,
		EstimatedValue: 7368.74,
		Limit:          8,
	})
	if len(gotWithNiche) != 0 {
		t.Fatalf("jardinagem com combustiveis nao deve entrar em frota_logistica para edital SPIN: %+v", gotWithNiche)
	}
}
