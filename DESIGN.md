# DESIGN.md — Light Editorial: Mesa de Decisão (B2G Intelligence)

> **Constituição Visual da Mesa de Decisão B2G.**
> Todo código frontend em `web/` (Next.js App Router + Tailwind CSS v4 + shadcn/ui) **DEVE** seguir os tokens, hierarquia tipográfica, navegação horizontal e estados definidos neste documento.

---

## 1. Filosofia Visual: Light Editorial (Estilo GOV.UK)

O **B2G Intelligence · Mesa de Decisão** é uma mesa de decisão comercial e jurídica para licitações públicas brasileiras (B2G).
Sua estética adota o paradigma **Light Editorial (GOV.UK + jornalismo de dados institucional)**:

- **Fundo Branco de Alta Legibilidade:** leitura confortável por longas sessões de análise de editais, com hierarquia criada por tipografia forte (`#0B0C0C`), linhas estruturais de `1px` (`#CECECE`), superfícies de destaque azul suave (`#F4F8FB`) e bordas de foco nítidas (`#0B0C0C`).
- **Jornada Linear em 4 Passos:** navegação superior horizontal limpa conectando `01 Triagem` → `02 Revisão do edital` → `03 Simulação de preço` → `04 Decisão`, sem sidebars pesadas ou ruído visual.
- **Precisão Numérica Absoluta:** todo dado quantitativo (R$, CNPJ, CATMAT, IBGE, percentis, scores, datas) usa `JetBrains Mono` com `font-variant-numeric: tabular-nums` (`.font-mono-num`) e alinhamento à direita em tabelas.
- **Cor Exclusivamente Semântica:** zero gradientes decorativos ou sombras pesadas. Verde (`#00703C`) reserva-se à ação primária de avanço/confirmação e veredito favorável; Azul (`#1D70B8`) indica links, aba/etapa ativa e seleção; Âmbar (`#625100`) indica atenção; Vermelho (`#9E1C28`) indica risco crítico/impedimento.

---

## 2. Stack Frontend Travada

| Camada | Tecnologia | Restrição |
| :--- | :--- | :--- |
| Framework | **Next.js (App Router) + TypeScript strict** | `output: 'export'` obrigatório (Static Export, zero Node.js em runtime) |
| Estilização | **Tailwind CSS v4** | Tokens mapeados em `web/src/app/globals.css` (`@theme inline`) |
| Componentes Base | **shadcn/ui** (Radix UI) | Código-fonte versionado em `web/src/components/ui/` |
| Server State | **TanStack Query v5** | Consome `/api/v1/*` da API Go; zero mock hardcoded |
| Gráficos | **Recharts** | Paleta semântica Light Editorial com `tabular-nums` |
| Ícones | **Lucide React** | Stroke `1.5` (`size={16}` em controles, `size={14}` inline) |

---

## 3. Tokens de Cor (Light Editorial)

### 3.1 Superfícies e Bordas

| Token CSS | Hex | Uso |
| :--- | :--- | :--- |
| `--bg-canvas` | `#FFFFFF` | Fundo principal da aplicação |
| `--bg-surface` | `#FFFFFF` | Cards, painéis, top bar e tabelas |
| `--bg-elevated` | `#F4F8FB` | Superfície azul suave de destaque/seleção (linha selecionada, card de recomendação) |
| `--bg-subtle` | `#F3F3F3` | Rodapé fixo de ação, cabeçalhos sutis e chips neutros |
| `--bg-callout-warn` | `#FFFDF2` | Callout creme de atenção |
| `--border-default` | `#CECECE` | Bordas hairline `1px` de cards, tabelas e divisores |
| `--border-strong` | `#0B0C0C` | Borda de input (`border-2`) e foco de alto contraste |
| `--border-info` | `#8EB8DC` | Borda inferior da top bar e cards informativos/recomendação |

### 3.2 Texto

| Token CSS | Hex | Uso |
| :--- | :--- | :--- |
| `--text-primary` | `#0B0C0C` | Títulos H1, valores financeiros, objeto da contratação |
| `--text-secondary` | `#484949` | Subtítulos, metadados de órgão, descrições de apoio |
| `--text-muted` | `#505A5F` | Placeholders, rótulos secundários, contadores |

### 3.3 Semântica de Negócio

| Token / Papel | Texto / Principal | Fundo Badge / Hover | Significado na Mesa de Decisão |
| :--- | :--- | :--- | :--- |
| `--semantic-action` | `#1D70B8` (escuro `#1A65A6`) | Seleção `#F4F8FB` | Links, passo ativo no stepper, valores simulados |
| `--semantic-positive` | `#00703C` (hover `#005A30`) | Badge `#CCE2D8` (texto `#005A30`) | CTA primário verde, entrada recomendada (`● ENTRAR · GO`), margem saudável |
| `--semantic-warning` | `#625100` | Badge `#FFF7BF` (texto `#594D00`) | Avaliação necessária (`◐ AVALIAR`), atenção de fluxo/exigência |
| `--semantic-critical` | `#9E1C28` | Badge `#FADBD8` | Risco alto / impedimento (`✕ NO-GO`), CEIS/CNEP, bloqueio |

---

## 4. Tipografia & Formatação Numérica

- **UI / Texto:** `Inter` (`--font-inter`). H1 editorial entre `32px` e `42px` (`font-bold tracking-tight text-[#0B0C0C]`).
- **Dados / Números / Códigos:** `JetBrains Mono` (`--font-jetbrains-mono`), sempre com `.font-mono-num` (`tabular-nums`).
- **Convenções PT-BR (`web/src/lib/format.ts`):** moeda `R$ 1.234.567,89`, CNPJ `00.000.000/0000-00` (14 dígitos limpos na API), percentuais `12,4%`, datas `dd/mm/aaaa`.

---

## 5. Layout, Navegação & Estados Obrigatórios

- **Top Bar Horizontal (`64px`):** fundo `#FFFFFF`, borda inferior `1px solid #8EB8DC`. Marca à esquerda (`B2G INTELLIGENCE` / `MESA DE DECISÃO`), stepper de 4 etapas ao centro nas rotas da mesa (`/` e `/analyze`), menu discreto de workspace + `⌘K` + indicador health `●` + Sair à direita.
- **Action Footer Fixo (`72px`):** fundo `#F3F3F3`, borda superior `1px solid #CECECE`, resumo do edital à esquerda e CTA primário verde (`#00703C`) à direita.
- **Atalhos de Teclado:** `Cmd+K` / `Ctrl+K` (Command Palette), `/` (foca busca), `j` / `k` (navega linhas), `Enter` (avança para `/analyze/?id=...`).
- **4 Estados Obrigatórios:** toda tela/widget deve tratar **Loading** (skeleton estrutural), **Empty** (mensagem clara + ação "Limpar filtros"), **Error** (alerta inline + "Tentar novamente") e **Data**.
