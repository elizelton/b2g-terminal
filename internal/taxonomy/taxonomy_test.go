package taxonomy

import "testing"

func TestClassifyAllEightRealNiches(t *testing.T) {
	cases := []struct {
		name   string
		objeto string
		want   string
	}{
		{
			name:   "saude_opme",
			objeto: "Registro de preços para aquisição de OPME, órteses e próteses cirúrgicas para hospital municipal",
			want:   NicheSaude,
		},
		{
			name:   "saude_medicamentos",
			objeto: "Aquisição de medicamentos da farmácia básica e insumos ambulatoriais para UBS",
			want:   NicheSaude,
		},
		{
			name:   "obras_sinapi_pedra",
			objeto: "Contratação de empresa de engenharia para pavimentação asfáltica com pedra rachão e drenagem conforme tabela SINAPI",
			want:   NicheObrasEngenharia,
		},
		{
			name:   "obras_reforma",
			objeto: "Execução de obra de reforma e ampliação de unidade predial com fornecimento de concreto usinado",
			want:   NicheObrasEngenharia,
		},
		{
			name:   "alimentacao_hotelaria_cozinha",
			objeto: "Aquisição de gêneros alimentícios, hortifrúti e equipamentos de cozinha e hotelaria para preparo de refeições",
			want:   NicheAlimentacao,
		},
		{
			name:   "alimentacao_merenda",
			objeto: "Fornecimento parcelado de merenda escolar e carnes bovinas para a rede pública",
			want:   NicheAlimentacao,
		},
		{
			name:   "frota_maquinas_pesadas",
			objeto: "Locação e manutenção de máquinas pesadas, retroescavadeira e motoniveladora com fornecimento de pneus e óleo diesel",
			want:   NicheFrotaLogistica,
		},
		{
			name:   "frota_combustivel",
			objeto: "Fornecimento de combustíveis (gasolina e óleo diesel) e peças automotivas para frota municipal",
			want:   NicheFrotaLogistica,
		},
		{
			name:   "ti_gestao_publica",
			objeto: "Contratação de software SaaS de gestão pública municipal com licença de uso e computação em nuvem",
			want:   NicheTISoftware,
		},
		{
			name:   "ti_hardware",
			objeto: "Aquisição de computadores, notebooks, firewall e fibra óptica para secretaria",
			want:   NicheTISoftware,
		},
		{
			name:   "educacao_livros_uniformes",
			objeto: "Aquisição de kits de material escolar, livros didáticos e uniformes escolares para alunos do ensino fundamental",
			want:   NicheEducacao,
		},
		{
			name:   "facilities_limpeza_vigilancia",
			objeto: "Contratação de serviços contínuos de limpeza predial, conservação, jardinagem e vigilância patrimonial",
			want:   NicheFacilities,
		},
		{
			name:   "facilities_jardinagem_com_combustiveis",
			objeto: "Contratação pontual de serviços de jardinagem, na modalidade de manutenção de gramados, com corte de grama, incluindo fornecimento de mão de obra, ferramentas, equipamentos, combustíveis e insumos",
			want:   NicheFacilities,
		},
		{
			name:   "suprimentos_fallback",
			objeto: "Aquisição de material de expediente, papelaria e mobiliário corporativo para setores administrativos",
			want:   NicheSuprimentos,
		},
		{
			name:   "saude_exames_24h_emergenciais",
			objeto: "Contratacao de empresa para realizar exames 24h emergenciais",
			want:   NicheSaude,
		},
		{
			name:   "saude_analises_clinicas_servicos_medicos",
			objeto: "Prestação de serviços médicos e análises clínicas com exames laboratoriais",
			want:   NicheSaude,
		},
		{
			name:   "frota_transporte_passageiros",
			objeto: "servicos de transporte de passageiros",
			want:   NicheFrotaLogistica,
		},
		{
			name:   "frota_porteira_adentro_maquinas_pesadas",
			objeto: "maquinas pesadas com operador, no Programa Porteira Adentro",
			want:   NicheFrotaLogistica,
		},
		{
			name:   "facilities_guarda_vidas_salvamento_aquatico",
			objeto: "Servicos de prevencao e salvamento aquatico, com disponibilizacao de guarda-vidas",
			want:   NicheFacilities,
		},
		{
			name:   "facilities_decoracao_natalina_eventos",
			objeto: "Contratação de cenário natalino, decoração natalina e locação de estruturas para organização de eventos",
			want:   NicheFacilities,
		},
		{
			name:   "suprimentos_vazio",
			objeto: "   ",
			want:   NicheSuprimentos,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Classify(tc.objeto)
			if got != tc.want {
				t.Errorf("Classify(%q) = %q, want %q", tc.objeto, got, tc.want)
			}
		})
	}
}

func TestNormalizeSlugs(t *testing.T) {
	got, err := NormalizeSlugs([]string{"Saude", "obras_engenharia", "saude", " "})
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(got) != 2 || got[0] != NicheSaude || got[1] != NicheObrasEngenharia {
		t.Fatalf("resultado inesperado: %+v", got)
	}

	if _, err := NormalizeSlugs([]string{"saude", "nicho_inexistente"}); err == nil {
		t.Fatalf("esperava erro para nicho invalido")
	}
}

func TestAllNichesMetadata(t *testing.T) {
	niches := AllNiches()
	if len(niches) != 8 {
		t.Fatalf("esperava 8 nichos, obtido %d", len(niches))
	}
	for _, n := range niches {
		if n.Slug == "" || n.Label == "" || len(n.Keywords) == 0 {
			t.Errorf("metadados incompletos para nicho %+v", n)
		}
		if n.Slug == NicheSaude && len(n.VerticalModules) == 0 {
			t.Errorf("esperava vertical_modules preenchido para saude")
		}
	}
}
