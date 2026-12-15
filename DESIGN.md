# DESIGN.md — Precision Terminal Styleguide (B2G Intelligence Terminal)

> **Constituição Visual da Fábrica Autônoma.**
> Todo código frontend em `web/` (Next.js App Router + Tailwind CSS v4 + shadcn/ui) **DEVE** seguir rigorosamente os tokens, regras de densidade, tipografia e semântica definidos neste documento.

---

## 1. Filosofia Visual: Precision Terminal

O **B2G Intelligence Terminal** é uma mesa de decisão financeira e comercial para licitações públicas brasileiras (B2G).
Sua estética segue a linhagem **Linear + Ramp + Bloomberg moderno**:

- **Dark-First Institucional:** superfícies em grafite profundo com hierarquia criada por elevação sutil e bordas hairline de `1px` — nunca por sombras pesadas ou gradientes chamativos.
- **Zero Ruído Decorativo:** nenhuma ilustração genérica, nenhum card com borda colorida "arco-íris", nenhum gradiente neon. A cor existe **exclusivamente** para comunicar risco, liquidez, margem ou ação primária.
- **Precisão Numérica Absoluta:** todo dado quantitativo (R$, CNPJ, CATMAT, IBGE, percentis, scores, datas, latência `query_ms`) usa fonte monospace com `font-variant-numeric: tabular-nums` e alinhamento à direita em tabelas.
- **Clareza Didática sem Perder Densidade:** quem opera a ferramenta pode não dominar o jargão B2G. Termos técnicos (`PNCP`, `CATMAT`, `CEIS`, `CAPAG`, `PMVG`, `Pré-Edital`) sempre oferecem explicação objetiva via `<DomainTooltip />` sem poluir o grid.

---

## 2. Stack Frontend Travada

| Camada | Tecnologia | Restrição |
| :--- | :--- | :--- |
| Framework | **Next.js (App Router) + TypeScript strict** | `output: 'export'` obrigatório (Static Export, **zero Node.js em runtime na VPS**) |
| Estilização | **Tailwind CSS v4** | Tokens mapeados em `globals.css` (`@theme`) |
| Componentes Base | **shadcn/ui** (Radix UI) | Código-fonte versionado em `web/src/components/ui/` |
| Tabelas | **TanStack Table v8** | Ordenação, filtros via URL, navegação por teclado (`j`/`k`/`Enter`) |
| Server State | **TanStack Query v5** | Consome `/api/v1/*` da API Go; zero mock hardcoded |
| Gráficos | **Recharts** | Paleta semântica travada; tooltips escuros com `tabular-nums` |
| Ícones | **Lucide React** | Stroke `1.5` (`size={16}` em controles, `size={14}` inline) |

---

## 3. Tokens de Cor (Dark-First)

### 3.1 Superfícies e Bordas (Neutros — Zinc/Grafite)

| Token CSS | Hex | Uso |
| :--- | :--- | :--- |
| `--bg-canvas` | `#09090B` | Fundo principal da aplicação |
| `--bg-surface` | `#111113` | Cards, painéis, sidebar, cabeçalhos de tabela |
| `--bg-elevated` | `#18181B` | Drawers (`Sheet`), modais, popovers, Command Palette (`Cmd+K`), hover de linhas |
| `--bg-subtle` | `#222226` | Inputs, badges neutros, botões secundários |
| `--border-default` | `#27272A` | Bordas hairline `1px` de cards, tabelas e divisores |
| `--border-strong` | `#3F3F46` | Hover de inputs, foco neutro, separadores estruturais |

### 3.2 Texto

| Token CSS | Hex | Uso |
| :--- | :--- | :--- |
| `--text-primary` | `#FAFAFA` | Títulos, valores KPI, texto principal de objeto |
| `--text-secondary` | `#A1A1AA` | Labels de coluna, descrições, metadados de órgão |
| `--text-muted` | `#71717A` | Placeholders, timestamps secundários, badges de latência (`query_ms`) |

### 3.3 Semântica de Negócio (Uso Estrito)

> **Regra:** nunca use cores semânticas por estética. Cada cor tem significado fixo em todo o terminal.

| Papel | Texto / Ícone | Fundo Badge (10-15%) | Borda Badge (25-30%) | Significado no B2G Terminal |
| :--- | :--- | :--- | :--- | :--- |
| **Action / Primary** | `#38BDF8` (Sky 400) | `rgba(56, 189, 248, 0.12)` | `rgba(56, 189, 248, 0.28)` | Ação primária, item ativo na sidebar, foco de teclado, Score B |
| **Positive / Liquid** | `#34D399` (Emerald 400) | `rgba(52, 211, 153, 0.12)` | `rgba(52, 211, 153, 0.28)` | Score Fiscal A (alta liquidez), margem saudável, lance competitivo (`p25–p50`), API online |
| **Warning / Attention** | `#FBBF24` (Amber 400) | `rgba(251, 191, 36, 0.12)` | `rgba(251, 191, 36, 0.28)` | Score Fiscal C, contrato vencendo (pré-edital), margem apertada, preço próximo ao teto |
| **Critical / Risk** | `#FB7185` (Rose 400) | `rgba(251, 113, 133, 0.14)` | `rgba(251, 113, 133, 0.30)` | Sanção **CEIS/CNEP**, `contrato_orfao_ceis` (oportunidade crítica), Score Fiscal D, acima do PMVG |

---

## 4. Tipografia & Formatação Numérica

- **UI / Texto:** `Inter` (carregada via `next/font/google`, variável `--font-inter`).
- **Dados / Números / Códigos:** `JetBrains Mono` (carregada via `next/font/google`, variável `--font-jetbrains-mono`), sempre com classe utilitária `.font-mono-num` (`font-variant-numeric: tabular-nums;`).

### Escala Tipográfica

| Elemento | Tamanho | Peso | Line-Height | Tracking | Fonte |
| :--- | :--- | :--- | :--- | :--- | :--- |
| Título de Página | `20px` (`text-xl`) | `600` | `1.25` | `-0.02em` | Sans |
| Valor KPI | `24px` (`text-2xl`) | `600` | `1.1` | `-0.02em` | Mono (`tabular-nums`) |
| Título de Card / Seção | `14px` (`text-sm`) | `600` | `1.3` | `-0.01em` | Sans |
| Corpo / Célula de Tabela | `13px` (`text-[13px]`) | `400` | `1.45` | `0` | Sans (Mono para números) |
| Cabeçalho de Tabela / Label KPI | `11px` (`text-[11px]`) | `500` | `1.2` | `+0.05em` (`uppercase`) | Sans |
| Metadado / Badge / Latência | `11px` (`text-[11px]`) | `500` | `1.2` | `0` | Mono (`tabular-nums`) |

### Convenções de Formatação PT-BR (`web/src/lib/format.ts`)
- **Moeda:** `R$ 1.234.567,89` (em KPIs acima de 1M, pode abreviar como `R$ 192,6M` com valor completo no `title`/tooltip).
- **CNPJ:** sempre exibir formatado `00.000.000/0000-00` na UI; sempre enviar **14 dígitos sem máscara** para a API Go.
- **Código IBGE:** exibir 7 dígitos em monospace (`4119905`).
- **Percentuais:** `12,4%` (1 casa decimal, sinal `+` ou `-` quando variação).
- **Datas:** `15/12/2026` (ou relativo `há 3d` com data completa no tooltip).

---

## 5. Layout, Densidade & Geometria

- **Raio de Borda (`border-radius`):** contido e preciso — `6px` (`rounded-md`) para cards, inputs e botões; `4px` (`rounded`) para badges e tags. Evitar `rounded-2xl` / `rounded-full` em cards.
- **Grid de Espaçamento:** múltiplos de `4px`. Padding interno de card: `16px` (`p-4`). Gap entre cards de KPI: `12px` (`gap-3`).
- **App Shell:**
  - **Sidebar esquerda:** `224px` aberta (`56px` colapsada), fundo `--bg-surface`, borda direita `1px` `--border-default`.
  - **Topbar:** altura fixa `48px`, breadcrumb à esquerda, gatilho `Cmd+K` central/direito e status live da API (`● API OK · 12ms`).
  - **Área principal:** max-width fluido (`max-w-[1600px]`), padding `20px` (`p-5`).
- **Tabelas de Alta Densidade:**
  - Altura de linha compacta (`40px`–`44px`), cabeçalho sticky em `--bg-surface`, linha selecionada destacada com borda esquerda `2px` `--action` e fundo `--bg-elevated`.
  - Alinhamento: texto à esquerda, **números/moeda/score à direita**.
- **Master-Detail (Drawer Lateral):**
  - Largura `520px`–`560px` (`max-w-[92vw]` em mobile), abre à direita sobre a tabela sem resetar paginação ou scroll.

---

## 6. Interação, Atalhos & Estados Obrigatórios

### Atalhos de Teclado (Primeira Classe)
- `Cmd+K` / `Ctrl+K`: abre Command Palette (navegar rotas + busca direta de CNPJ, CATMAT ou IBGE).
- `j` / `k`: move foco para próxima/anterior linha na tabela ativa (quando fora de inputs).
- `Enter`: abre o Drawer de inspeção da linha focada.
- `Esc`: fecha Drawer ou Command Palette.
- `/`: foca o campo de busca principal da tela.

### Os 4 Estados Obrigatórios de Toda Tela/Widget
Nenhuma tela pode exibir tela branca ou spinner genérico solto:
1. **Loading:** Skeleton com a exata geometria dos cards/linhas da tabela.
2. **Empty:** Mensagem objetiva explicando por que não há dados (ex: filtros restritivos ou CATMAT sem homologações) + botão "Limpar filtros" ou exemplo clicável real.
3. **Error:** Alerta inline discreto com mensagem da API + botão "Tentar novamente" (`refetch()`).
4. **Data:** Renderização limpa com `tabular-nums`, tooltips didáticos e timestamps/latência visíveis.

---

## 7. Checklist de QA Visual da Fábrica (Antes de `In Review`)

Antes de abrir/aprovar qualquer PR de frontend (`SPE-37` a `SPE-44`), valide:
- [ ] Todos os valores financeiros, percentuais, CNPJs e scores usam `JetBrains Mono` + `tabular-nums`?
- [ ] A paleta respeita estritamente os tokens de `DESIGN.md` (sem cores arbitrárias ou gradientes decorativos)?
- [ ] Todos os 4 estados (Loading Skeleton, Empty, Error, Data) estão implementados?
- [ ] O build gera Static Export (`web/out`) sem erros de TypeScript, ESLint ou hidratação?
- [ ] A página funciona em `1440px` (desktop), `1280px` (laptop) e `390px` (mobile sem overflow horizontal quebrado)?

---

## 8. Anti-Slop Guardrails & Linguagem Bento (Precision Terminal)

Para manter o visual com cara de produto real (Linear / Ramp / Vercel Bento Dark) — visualmente rico, escaneável e **nunca** com cara de "AI slop" — todo agente e desenvolvedor deve seguir:

1. **Bento Grid Assimétrico (`grid-cols-12`):** combine módulos de proporções complementares (`col-span-4`, `col-span-5`, `col-span-7`, `col-span-8`) com **micro-visualizações** (barras de distribuição, sparklines, medidores de score `0–100`) para reduzir blocos de texto puro.
2. **Ícones Lucide com Propósito (`lucide-react`, `strokeWidth={1.5}`):** use ícones em KPIs, títulos de seção, badges de risco, ações e navegação. Em KPIs/cards, use containers discretos (`h-7 w-7 rounded-md border border-border-default bg-canvas/80`) — **NUNCA** bolinhas neon ou gradientes chamativos.
3. **NEVER use gradientes decorativos ou arco-íris:** a interface permanece **85–90% monocromática** (`#09090B` / `#111113` / `#27272A`); cor só entra em dados semânticos (Emerald/Sky/Amber/Rose).
4. **NEVER aninhe cards pesados nem use `shadow-lg`/`rounded-2xl`:** separação limpa por bordas hairline `1px` (`#27272A`) e `rounded-md` (`6px`).
5. **NEVER escreva parágrafos promocionais ou emojis:** substitua frases longas por labels curtos + ícone + dado numérico (`tabular-nums`). Explicações didáticas ficam sob demanda em `<DomainTooltip />`.
6. **NEVER alinhe números à esquerda** em tabelas ou use fonte proporcional para moeda/CNPJ/percentuais.
7. **NEVER coloque mais de 1 botão primário** por viewport/drawer. Ações secundárias devem ser `outline` ou `ghost`.
