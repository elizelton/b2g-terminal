package taxonomy

import (
	"fmt"
	"strings"
)

// Slugs canonicos dos 8 nichos B2B suportados pelo B2G Intelligence Terminal.
const (
	NicheSaude           = "saude"
	NicheObrasEngenharia = "obras_engenharia"
	NicheAlimentacao     = "alimentacao"
	NicheFrotaLogistica  = "frota_logistica"
	NicheTISoftware      = "ti_software"
	NicheEducacao        = "educacao"
	NicheFacilities      = "facilities"
	NicheSuprimentos     = "suprimentos"
)

// NicheDefinition descreve metadados de um nicho B2B para API e UI adaptativa.
type NicheDefinition struct {
	Slug            string   `json:"slug"`
	Label           string   `json:"label"`
	ShortLabel      string   `json:"short_label"`
	Description     string   `json:"description"`
	VerticalModules []string `json:"vertical_modules"`
	Keywords        []string `json:"keywords"`
}

type weightedRule struct {
	slug    string
	terms   []weightedTerm
	order   int
}

type weightedTerm struct {
	needle string
	weight int
}

var catalog = []NicheDefinition{
	{
		Slug:            NicheSaude,
		Label:           "Saúde, Medicamentos & OPME",
		ShortLabel:      "Saúde & OPME",
		Description:     "Medicamentos, insumos hospitalares, OPME, equipamentos médicos, odontologia e exames laboratoriais.",
		VerticalModules: []string{"/saude"},
		Keywords:        []string{"opme", "medicamento", "hospitalar", "ambulatorial", "odonto", "laboratorial", "farmac", "ubs", "hemodialise", "cirurgic"},
	},
	{
		Slug:            NicheObrasEngenharia,
		Label:           "Obras, Engenharia & Infraestrutura",
		ShortLabel:      "Obras & Engenharia",
		Description:     "Pavimentação, drenagem, reformas, construções civis, projetos de engenharia e insumos SINAPI.",
		VerticalModules: []string{},
		Keywords:        []string{"sinapi", "pavimentacao", "engenharia", "obra", "asfalto", "drenagem", "construcao", "reforma", "pedra", "concreto"},
	},
	{
		Slug:            NicheAlimentacao,
		Label:           "Alimentação, Merenda & Hotelaria",
		ShortLabel:      "Alimentação",
		Description:     "Gêneros alimentícios, merenda escolar, refeições prontas, hortifrúti, panificação e cozinha industrial.",
		VerticalModules: []string{},
		Keywords:        []string{"alimentacao", "alimenticio", "merenda", "cozinha", "hotelaria", "hortifruti", "refeicao", "cesta basica", "panificacao", "carne"},
	},
	{
		Slug:            NicheFrotaLogistica,
		Label:           "Frota, Máquinas Pesadas & Logística",
		ShortLabel:      "Frota & Máquinas",
		Description:     "Veículos, máquinas pesadas, manutenção automotiva, peças, pneus, combustíveis e locação de frota.",
		VerticalModules: []string{},
		Keywords:        []string{"maquina pesada", "retroescavadeira", "motoniveladora", "caminhao", "veiculo", "combustivel", "pneu", "frota", "oficina mecanica", "locacao de veiculo"},
	},
	{
		Slug:            NicheTISoftware,
		Label:           "TI, Software & Gestão Pública",
		ShortLabel:      "TI & Software",
		Description:     "Sistemas de gestão pública, ERP, licenças de software, computação em nuvem, hardware e conectividade.",
		VerticalModules: []string{},
		Keywords:        []string{"gestao publica", "software", "sistema informatizado", "licenca", "computador", "notebook", "servidor", "nuvem", "informatica", "telecom"},
	},
	{
		Slug:            NicheEducacao,
		Label:           "Educação, Escolas & Cultura",
		ShortLabel:      "Educação",
		Description:     "Material didático, livros, uniformes escolares, mobiliário escolar, creches e kits pedagógicos.",
		VerticalModules: []string{},
		Keywords:        []string{"material escolar", "uniforme escolar", "livro didatico", "pedagogic", "creche", "escola", "educacao", "biblioteca", "brinquedoteca", "ensino"},
	},
	{
		Slug:            NicheFacilities,
		Label:           "Facilities, Limpeza & Segurança",
		ShortLabel:      "Facilities",
		Description:     "Limpeza predial, conservação, vigilância patrimonial, portaria, jardinagem, dedetização e coleta.",
		VerticalModules: []string{},
		Keywords:        []string{"limpeza predial", "conservacao predial", "vigilancia", "portaria", "jardinagem", "dedetizacao", "zeladoria", "higienizacao", "seguranca patrimonial", "roçada"},
	},
	{
		Slug:            NicheSuprimentos,
		Label:           "Suprimentos & Serviços Gerais",
		ShortLabel:      "Suprimentos Gerais",
		Description:     "Material de expediente, papelaria, mobiliário corporativo, eventos e demais compras transversais.",
		VerticalModules: []string{},
		Keywords:        []string{"expediente", "papelaria", "mobiliario", "suprimento", "consumo", "evento", "grafica", "servicos gerais"},
	},
}

var rules = []weightedRule{
	{
		slug:  NicheSaude,
		order: 1,
		terms: []weightedTerm{
			{"opme", 5},
			{"ortese", 4},
			{"protese", 4},
			{"medicamento", 4},
			{"farmac", 4},
			{"hospitalar", 4},
			{"ambulatorial", 4},
			{"cirurgic", 4},
			{"odontolog", 4},
			{"laboratorial", 3},
			{"reagente", 3},
			{"hemodialise", 4},
			{"oxigenio medicinal", 5},
			{"insumo de saude", 4},
			{"equipamento medico", 4},
			{"material medico", 4},
			{"enfermagem", 3},
			{"vacina", 3},
			{"ubs", 3},
			{"upa", 3},
			{"posto de saude", 4},
			{"saude", 2},
			{"exame", 2},
			{"clinica", 2},
			{"fralda geriatrica", 3},
			{"seringa", 3},
			{"curativo", 3},
			{"exames 24h", 6},
			{"exame emergencial", 6},
			{"exames emergenciais", 6},
			{"exames laboratoriais", 6},
			{"analises clinicas", 6},
			{"servicos medicos", 5},
			{"atendimento medico", 5},
		},
	},
	{
		slug:  NicheObrasEngenharia,
		order: 2,
		terms: []weightedTerm{
			{"sinapi", 5},
			{"pavimentacao", 4},
			{"recapeamento", 4},
			{"asfaltic", 4},
			{"asfalto", 4},
			{"drenagem", 4},
			{"terraplanagem", 4},
			{"terraplenagem", 4},
			{"pedra rachao", 4},
			{"pedra britada", 4},
			{"brita", 3},
			{"cascalho", 3},
			{"cbuq", 4},
			{"concreto usinado", 4},
			{"engenharia", 4},
			{"construcao civil", 4},
			{"obra de", 4},
			{"obras de", 4},
			{"execucao de obra", 4},
			{"reforma", 3},
			{"ampliacao", 3},
			{"edificacao", 3},
			{"iluminacao publica", 4},
			{"sinalizacao viaria", 4},
			{"material de construcao", 4},
			{"construcao", 2},
			{"calcada", 2},
			{"ponte", 2},
			{"saneamento", 3},
			{"esgoto", 3},
		},
	},
	{
		slug:  NicheAlimentacao,
		order: 3,
		terms: []weightedTerm{
			{"merenda escolar", 5},
			{"alimentacao escolar", 5},
			{"generos alimenticios", 5},
			{"genero alimenticio", 5},
			{"cozinha industrial", 4},
			{"cozinha", 3},
			{"hotelaria", 4},
			{"hortifruti", 4},
			{"cesta basica", 4},
			{"refeicao", 4},
			{"refeicoes", 4},
			{"marmitex", 4},
			{"panificacao", 4},
			{"alimenticio", 4},
			{"alimentacao", 3},
			{"alimento", 3},
			{"merenda", 4},
			{"carne bovina", 4},
			{"frango", 2},
			{"leite", 2},
			{"coffee break", 3},
			{"lanche", 2},
			{"agua mineral", 2},
			{"gas de cozinha", 3},
			{"glp", 2},
		},
	},
	{
		slug:  NicheFrotaLogistica,
		order: 4,
		terms: []weightedTerm{
			{"maquina pesada", 5},
			{"maquinas pesadas", 6},
			{"retroescavadeira", 5},
			{"motoniveladora", 5},
			{"pa carregadeira", 5},
			{"escavadeira", 4},
			{"rolo compactador", 4},
			{"trator", 4},
			{"caminhao", 4},
			{"onibus", 4},
			{"ambulancia", 3},
			{"veiculo", 3},
			{"veiculos", 3},
			{"frota", 4},
			{"combustivel", 4},
			{"combustiveis", 4},
			{"oleo diesel", 4},
			{"gasolina", 4},
			{"lubrificante", 3},
			{"pneu", 4},
			{"pneus", 4},
			{"recapagem", 4},
			{"pecas automotivas", 4},
			{"manutencao de veiculo", 4},
			{"manutencao preventiva e corretiva de veiculo", 5},
			{"oficina mecanica", 4},
			{"locacao de veiculo", 4},
			{"transporte rodoviario", 5},
			{"transporte de passageiros", 6},
			{"transporte de materiais", 5},
			{"transporte escolar", 5},
			{"porteira adentro", 5},
			{"cascalho", 4},
			{"frete e transporte", 5},
			{"frete", 2},
			{"logistica", 3},
		},
	},
	{
		slug:  NicheTISoftware,
		order: 5,
		terms: []weightedTerm{
			{"gestao publica", 5},
			{"sistema de gestao", 4},
			{"sistema informatizado", 4},
			{"software", 4},
			{"saas", 4},
			{"erp", 4},
			{"licenca de uso", 4},
			{"licenciamento", 3},
			{"tecnologia da informacao", 5},
			{"datacenter", 4},
			{"data center", 4},
			{"computacao em nuvem", 4},
			{"cloud", 3},
			{"notebook", 4},
			{"computador", 4},
			{"estacao de trabalho", 3},
			{"servidor de rede", 4},
			{"switch", 3},
			{"firewall", 4},
			{"fibra optica", 4},
			{"link de internet", 4},
			{"conectividade", 3},
			{"informatica", 3},
			{"impressora", 2},
			{"outsourcing de impressao", 4},
			{"telefonia", 3},
			{"certificado digital", 4},
		},
	},
	{
		slug:  NicheEducacao,
		order: 6,
		terms: []weightedTerm{
			{"material escolar", 5},
			{"kit escolar", 5},
			{"uniforme escolar", 5},
			{"livro didatico", 5},
			{"livros didaticos", 5},
			{"sistema de ensino", 5},
			{"transporte escolar", 5},
			{"mobiliario escolar", 4},
			{"pedagogic", 4},
			{"creche", 3},
			{"escola municipal", 4},
			{"escolas municipais", 4},
			{"rede municipal de ensino", 4},
			{"educacao infantil", 4},
			{"educacao", 3},
			{"ensino fundamental", 4},
			{"brinquedoteca", 4},
			{"biblioteca", 3},
			{"aluno", 2},
			{"alunos", 2},
			{"docente", 3},
			{"escolar", 2},
		},
	},
	{
		slug:  NicheFacilities,
		order: 7,
		terms: []weightedTerm{
			{"limpeza predial", 5},
			{"conservacao predial", 5},
			{"limpeza e conservacao", 5},
			{"vigilancia patrimonial", 5},
			{"seguranca patrimonial", 5},
			{"vigilancia armada", 5},
			{"monitoramento eletronico", 4},
			{"cftv", 4},
			{"portaria", 4},
			{"zeladoria", 4},
			{"jardinagem", 5},
			{"corte de grama", 5},
			{"gramado", 5},
			{"gramados", 5},
			{"jardineiro", 5},
			{"paisagismo", 4},
			{"rocada", 4},
			{"poda", 4},
			{"poda de arvore", 4},
			{"dedetizacao", 4},
			{"desinsetizacao", 4},
			{"controle de pragas", 4},
			{"coleta de residuos", 4},
			{"residuos solidos", 4},
			{"limpeza urbana", 4},
			{"material de limpeza", 4},
			{"higienizacao", 3},
			{"limpeza", 2},
			{"lavanderia", 3},
			{"vigilancia", 3},
			{"guarda vidas", 6},
			{"salvamento aquatico", 6},
			{"prevencao e salvamento", 5},
			{"cenario natalino", 5},
			{"decoracao natalina", 5},
			{"locacao de estruturas", 4},
			{"organizacao de eventos", 4},
		},
	},
}

var catalogBySlug = func() map[string]NicheDefinition {
	m := make(map[string]NicheDefinition, len(catalog))
	for _, n := range catalog {
		m[n.Slug] = n
	}
	return m
}()

// AllNiches retorna uma copia dos 8 nichos B2B suportados.
func AllNiches() []NicheDefinition {
	out := make([]NicheDefinition, len(catalog))
	for i, n := range catalog {
		cp := n
		cp.VerticalModules = append([]string{}, n.VerticalModules...)
		cp.Keywords = append([]string{}, n.Keywords...)
		out[i] = cp
	}
	return out
}

// AllSlugs retorna os 8 slugs canonicos em ordem deterministica.
func AllSlugs() []string {
	out := make([]string, len(catalog))
	for i, n := range catalog {
		out[i] = n.Slug
	}
	return out
}

// IsValidNiche verifica se o slug pertence a taxonomia canonica.
func IsValidNiche(slug string) bool {
	_, ok := catalogBySlug[strings.ToLower(strings.TrimSpace(slug))]
	return ok
}

// LabelFor retorna o nome amigavel do nicho (ou do fallback suprimentos).
func LabelFor(slug string) string {
	if def, ok := catalogBySlug[strings.ToLower(strings.TrimSpace(slug))]; ok {
		return def.Label
	}
	return catalogBySlug[NicheSuprimentos].Label
}

// NormalizeSlugs valida e deduplica uma lista de slugs de nicho.
func NormalizeSlugs(raw []string) ([]string, error) {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		slug := strings.ToLower(strings.TrimSpace(s))
		if slug == "" {
			continue
		}
		if !IsValidNiche(slug) {
			return nil, fmt.Errorf("nicho invalido: %q", s)
		}
		if _, ok := seen[slug]; ok {
			continue
		}
		seen[slug] = struct{}{}
		out = append(out, slug)
	}
	return out, nil
}

// Classify classifica deterministicamente o objeto_compra em um dos 8 nichos B2B.
func Classify(objetoCompra string) string {
	norm := NormalizeText(objetoCompra)
	if norm == "" {
		return NicheSuprimentos
	}

	bestSlug := NicheSuprimentos
	bestScore := 0
	bestOrder := 999

	for _, r := range rules {
		score := 0
		for _, t := range r.terms {
			if strings.Contains(norm, t.needle) {
				score += t.weight
			}
		}
		if score > bestScore || (score > 0 && score == bestScore && r.order < bestOrder) {
			bestScore = score
			bestSlug = r.slug
			bestOrder = r.order
		}
	}

	return bestSlug
}

// ClassifyWithLabel retorna slug e label amigavel para o objeto_compra.
func ClassifyWithLabel(objetoCompra string) (string, string) {
	slug := Classify(objetoCompra)
	return slug, LabelFor(slug)
}

// NormalizeText remove acentos comuns do portugues e converte para lowercase ASCII.
func NormalizeText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case 'á', 'à', 'â', 'ã', 'ä':
			b.WriteByte('a')
		case 'é', 'è', 'ê', 'ë':
			b.WriteByte('e')
		case 'í', 'ì', 'î', 'ï':
			b.WriteByte('i')
		case 'ó', 'ò', 'ô', 'õ', 'ö':
			b.WriteByte('o')
		case 'ú', 'ù', 'û', 'ü':
			b.WriteByte('u')
		case 'ç':
			b.WriteByte('c')
		case 'ñ':
			b.WriteByte('n')
		default:
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == ' ' {
				b.WriteRune(r)
			} else {
				b.WriteByte(' ')
			}
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
