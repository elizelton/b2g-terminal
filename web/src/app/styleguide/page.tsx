"use client";

import { useState } from "react";
import Link from "next/link";
import {
  Activity,
  AlertTriangle,
  ArrowUpRight,
  Building2,
  CalendarClock,
  CheckCircle2,
  Clock,
  Command as CommandIcon,
  Copy,
  FileText,
  Gauge,
  Landmark,
  MapPin,
  Radar,
  RefreshCw,
  Scale,
  Search,
  ShieldAlert,
  SlidersHorizontal,
  Swords,
  TrendingDown,
} from "lucide-react";
import { BenchmarkMatrix } from "@/components/analytics/benchmark-matrix";
import { DecisionScorecard } from "@/components/analytics/decision-scorecard";
import { PriceBulletChart } from "@/components/analytics/price-bullet-chart";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { KPICard } from "@/components/ui/kpi-card";
import { Separator } from "@/components/ui/separator";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  formatBRL,
  formatCNPJ,
  formatCompactBRL,
  formatDateBR,
  formatPercent,
} from "@/lib/format";

interface SampleTender {
  id: string;
  orgao: string;
  municipio: string;
  ibge: string;
  cnpj: string;
  objeto: string;
  modalidade: string;
  valor: number;
  score: number;
  faixa: "A" | "B" | "C" | "D";
  verdict: "GO" | "AVALIAR" | "NO-GO";
  marginScore: number;
  competitionScore: number;
  ceisOrfao?: boolean;
  data: string;
}

const SAMPLE_ROWS: SampleTender[] = [
  {
    id: "76175884000187-1-000142/2026",
    orgao: "Prefeitura de Ponta Grossa",
    municipio: "Ponta Grossa · PR",
    ibge: "4119905",
    cnpj: "76175884000187",
    objeto: "Medicamentos farmácia básica (CATMAT 267203) · UPA Santa Paula",
    modalidade: "Pregão Eletrônico",
    valor: 2480500.0,
    score: 86.4,
    faixa: "A",
    verdict: "GO",
    marginScore: 82,
    competitionScore: 76,
    data: "2026-12-14",
  },
  {
    id: "01613765000160-1-000031/2026",
    orgao: "Município de Carambeí",
    municipio: "Carambeí · PR",
    ibge: "4104659",
    cnpj: "01613765000160",
    objeto: "Equipamentos diagnóstico laboratorial · Renovação contrato órfão",
    modalidade: "Concorrência",
    valor: 1340000.0,
    score: 68.0,
    faixa: "B",
    verdict: "GO",
    marginScore: 78,
    competitionScore: 94,
    ceisOrfao: true,
    data: "2026-12-10",
  },
  {
    id: "77001311000108-1-000089/2026",
    orgao: "Prefeitura de Castro",
    municipio: "Castro · PR",
    ibge: "4104907",
    cnpj: "77001311000108",
    objeto: "Insumos hospitalares estéreis e materiais de curativo",
    modalidade: "Pregão Eletrônico",
    valor: 894200.5,
    score: 74.1,
    faixa: "B",
    verdict: "AVALIAR",
    marginScore: 54,
    competitionScore: 48,
    data: "2026-12-12",
  },
  {
    id: "76970383000192-1-000018/2026",
    orgao: "Consórcio Intermunicipal Saúde",
    municipio: "Telêmaco Borba · PR",
    ibge: "4127106",
    cnpj: "76970383000192",
    objeto: "Dietas enterais e suplementos nutricionais contínuos",
    modalidade: "Dispensa",
    valor: 312900.0,
    score: 39.2,
    faixa: "D",
    verdict: "NO-GO",
    marginScore: 61,
    competitionScore: 52,
    data: "2026-12-09",
  },
];

function scoreVariant(faixa: SampleTender["faixa"]) {
  if (faixa === "A") return "positive" as const;
  if (faixa === "B") return "action" as const;
  if (faixa === "C") return "warning" as const;
  return "critical" as const;
}

function verdictVariant(v: SampleTender["verdict"]) {
  if (v === "GO") return "positive" as const;
  if (v === "AVALIAR") return "warning" as const;
  return "critical" as const;
}

export default function StyleguidePage() {
  const [selected, setSelected] = useState<SampleTender | null>(null);
  const [query, setQuery] = useState("");
  const [simBid, setSimBid] = useState(0.19);

  const filtered = SAMPLE_ROWS.filter(
    (r) =>
      r.orgao.toLowerCase().includes(query.toLowerCase()) ||
      r.objeto.toLowerCase().includes(query.toLowerCase()) ||
      r.municipio.toLowerCase().includes(query.toLowerCase()),
  );

  return (
    <div className="min-h-screen bg-canvas">
      {/* Topbar */}
      <header className="sticky top-0 z-20 flex h-12 items-center justify-between border-b border-border-default bg-surface px-5">
        <div className="flex items-center gap-2 text-[13px]">
          <Radar size={15} strokeWidth={1.5} className="text-action" />
          <Link href="/" className="font-semibold tracking-[-0.01em] text-text-primary">
            B2G Terminal
          </Link>
          <span className="text-text-muted">/</span>
          <span className="text-text-secondary">Decision Cockpit · Styleguide</span>
        </div>
        <div className="flex items-center gap-2.5">
          <div className="hidden sm:flex items-center gap-1.5 rounded-md border border-border-default bg-canvas px-2 py-1 font-mono-num text-[11px] text-text-muted">
            <CommandIcon size={12} strokeWidth={1.5} />
            <span>K</span>
          </div>
          <Badge variant="positive">
            <Activity size={11} strokeWidth={1.75} />
            ClickHouse 4.2ms
          </Badge>
        </div>
      </header>

      <main className="mx-auto flex max-w-[1440px] flex-col gap-4 p-5">
        {/* Header de Contexto */}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
              <MapPin size={16} strokeWidth={1.5} className="text-action" />
            </span>
            <div>
              <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
                Decision Cockpit · Campos Gerais (PR)
              </h1>
              <span className="font-mono-num text-[11px] text-text-muted">
                JANELA 30D · PNCP + SICONFI + RECEITA + CEIS + CMED
              </span>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <Button variant="ghost" size="sm">
              <SlidersHorizontal size={14} strokeWidth={1.5} />
              Filtros
            </Button>
            <Button variant="outline" size="sm">
              <RefreshCw size={14} strokeWidth={1.5} />
              Sincronizar
            </Button>
            <Button variant="primary" size="sm">
              <Scale size={14} strokeWidth={1.5} />
              Nova Simulação
            </Button>
          </div>
        </div>

        {/* ROW 1: 4 KPIs Executivos com Ícones + Sparklines */}
        <section className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <KPICard
            label="Volume Estimado (30d)"
            value={formatCompactBRL(192_640_000)}
            title={formatBRL(192_640_000)}
            meta="+14,2% vs mês ant."
            icon={Landmark}
            tone="action"
            sparkline={[110, 128, 122, 145, 160, 174, 192]}
          />
          <KPICard
            label="Editais Mapeados"
            value="178"
            meta="3 municípios · 12 órgãos"
            icon={FileText}
            tone="neutral"
            sparkline={[18, 24, 31, 22, 29, 34, 20]}
          />
          <KPICard
            label="Desconto Homologado"
            value={formatPercent(-18.4, true)}
            meta="Mediana p50 · 66 lotes"
            icon={TrendingDown}
            tone="positive"
            sparkline={[12, 14, 15, 16, 17.5, 18.1, 18.4]}
          />
          <KPICard
            label="Órfãos CEIS (Pré-Edital)"
            value="3"
            meta="R$ 4,8M sem incumbente"
            icon={ShieldAlert}
            tone="critical"
            sparkline={[1, 1, 2, 2, 2, 3, 3]}
          />
        </section>

        {/* ROW 2: BENTO ANALÍTICO DE DECISÃO (7 cols Preço + 5 cols Scorecard Go/No-Go) */}
        <section className="grid grid-cols-1 gap-3 lg:grid-cols-12">
          <div className="lg:col-span-7">
            <PriceBulletChart
              title="Curva de Preço · Dipirona 500mg"
              code="CATMAT 267203"
              min={0.14}
              p25={0.17}
              p50={0.20}
              p75={0.24}
              max={0.30}
              ceiling={0.27}
              ceilingLabel="Teto CMED"
              userBid={simBid}
              onUserBidChange={setSimBid}
              benchmarkDeltaPct={-6.4}
              benchmarkLabel="PR vs Brasil"
            />
          </div>
          <div className="lg:col-span-5">
            <DecisionScorecard
              verdict="GO"
              liquidityScore={86}
              marginScore={82}
              competitionScore={78}
              liquidityNote="Ponta Grossa · CAPAG A"
              marginNote="+11,2% sobre p50"
              competitionNote="3 licitantes · 0 bloqueios"
            />
          </div>
        </section>

        {/* ROW 3: BENTO COMPARATIVOS (7 cols Benchmarking Regional + 5 cols Aberto vs Pré-Edital) */}
        <section className="grid grid-cols-1 gap-3 lg:grid-cols-12">
          <div className="lg:col-span-7">
            <BenchmarkMatrix />
          </div>

          <Card className="lg:col-span-5">
            <CardHeader className="pb-2">
              <div className="flex items-center gap-2">
                <CalendarClock size={14} strokeWidth={1.5} className="text-warning" />
                <CardTitle>Janela Estratégica · Onde Atuar</CardTitle>
              </div>
              <Badge variant="warning">ROI COMPARATIVO</Badge>
            </CardHeader>
            <CardContent className="grid grid-cols-2 gap-2.5 pt-1">
              {/* Lado A: Editais Abertos */}
              <div className="flex flex-col gap-2 rounded-md border border-border-default bg-canvas/70 p-3">
                <div className="flex items-center justify-between">
                  <span className="inline-flex items-center gap-1 text-[11px] font-medium uppercase tracking-[0.04em] text-text-secondary">
                    <Swords size={12} strokeWidth={1.5} />
                    Abertos (30d)
                  </span>
                  <Badge variant="neutral">Alta disp.</Badge>
                </div>
                <div className="font-mono-num text-xl font-semibold text-text-primary">
                  R$ 192,6M
                </div>
                <div className="flex flex-col gap-1 font-mono-num text-[11px] text-text-muted">
                  <span>178 editais ativos</span>
                  <span className="text-warning">Desconto méd. -18,4%</span>
                </div>
              </div>

              {/* Lado B: Pré-Edital + Órfãos CEIS */}
              <div className="flex flex-col gap-2 rounded-md border border-positive/30 bg-positive/5 p-3">
                <div className="flex items-center justify-between">
                  <span className="inline-flex items-center gap-1 text-[11px] font-medium uppercase tracking-[0.04em] text-positive">
                    <Building2 size={12} strokeWidth={1.5} />
                    Pré-Edital
                  </span>
                  <Badge variant="critical">3 CEIS</Badge>
                </div>
                <div className="font-mono-num text-xl font-semibold text-text-primary">
                  R$ 28,4M
                </div>
                <div className="flex flex-col gap-1 font-mono-num text-[11px] text-text-secondary">
                  <span>14 contratos 60–120d</span>
                  <span className="text-positive">Margem +6,8pp maior</span>
                </div>
              </div>
            </CardContent>
          </Card>
        </section>

        {/* ROW 4: TABELA DE TRIAGEM COM VEREDITO GO / NO-GO */}
        <Card>
          <CardHeader className="flex-wrap border-b border-border-default pb-3">
            <div className="flex items-center gap-2">
              <FileText size={15} strokeWidth={1.5} className="text-text-secondary" />
              <CardTitle>Triagem de Oportunidades · Clique para Abrir Scorecard</CardTitle>
              <Badge variant="neutral">{filtered.length}</Badge>
            </div>
            <div className="relative w-full sm:w-72">
              <Search
                size={14}
                strokeWidth={1.5}
                className="pointer-events-none absolute left-2.5 top-2 text-text-muted"
              />
              <Input
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="Filtrar órgão, cidade ou objeto..."
                className="pl-8"
              />
            </div>
          </CardHeader>
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>Veredito</TableHead>
                <TableHead>Órgão / IBGE</TableHead>
                <TableHead>Objeto</TableHead>
                <TableHead align="right">Estimado</TableHead>
                <TableHead align="right">Liquidez</TableHead>
                <TableHead align="right">Data</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((row) => (
                <TableRow
                  key={row.id}
                  selected={selected?.id === row.id}
                  onClick={() => setSelected(row)}
                  className="cursor-pointer"
                >
                  <TableCell>
                    <Badge variant={verdictVariant(row.verdict)}>{row.verdict}</Badge>
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center gap-2">
                      <Landmark size={14} strokeWidth={1.5} className="shrink-0 text-text-muted" />
                      <div>
                        <div className="font-medium text-text-primary">{row.orgao}</div>
                        <div className="font-mono-num text-[11px] text-text-muted">
                          {row.municipio} · {row.ibge}
                        </div>
                      </div>
                    </div>
                  </TableCell>
                  <TableCell className="max-w-[360px]">
                    <div className="flex items-center gap-2">
                      <span className="truncate text-text-primary">{row.objeto}</span>
                      {row.ceisOrfao ? (
                        <Badge variant="critical">
                          <ShieldAlert size={11} strokeWidth={1.75} />
                          CEIS
                        </Badge>
                      ) : null}
                    </div>
                  </TableCell>
                  <TableCell numeric>{formatBRL(row.valor)}</TableCell>
                  <TableCell numeric>
                    <Badge variant={scoreVariant(row.faixa)}>
                      {row.faixa} · {row.score.toFixed(1)}
                    </Badge>
                  </TableCell>
                  <TableCell numeric className="text-text-secondary">
                    <span className="inline-flex items-center gap-1">
                      <Clock size={12} strokeWidth={1.5} className="text-text-muted" />
                      {formatDateBR(row.data)}
                    </span>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Card>

        {/* ROW 5: ESTADOS COMPACTOS */}
        <section className="grid grid-cols-1 gap-3 lg:grid-cols-12">
          <Card className="lg:col-span-4">
            <CardHeader>
              <div className="flex items-center gap-1.5">
                <Activity size={14} strokeWidth={1.5} className="text-text-muted" />
                <CardTitle>Loading</CardTitle>
              </div>
            </CardHeader>
            <CardContent className="flex flex-col gap-2">
              <Skeleton className="h-3.5 w-1/2" />
              <Skeleton className="h-6 w-2/3" />
              <Skeleton className="h-2 w-full" />
            </CardContent>
          </Card>

          <Card className="lg:col-span-4">
            <CardHeader>
              <div className="flex items-center gap-1.5">
                <CheckCircle2 size={14} strokeWidth={1.5} className="text-text-muted" />
                <CardTitle>Empty</CardTitle>
              </div>
            </CardHeader>
            <CardContent className="flex items-center justify-between gap-2">
              <span className="text-[12px] text-text-secondary">0 editais no filtro atual.</span>
              <Button variant="outline" size="sm" onClick={() => setQuery("")}>
                Limpar
              </Button>
            </CardContent>
          </Card>

          <Card className="lg:col-span-4">
            <CardHeader>
              <div className="flex items-center gap-1.5">
                <AlertTriangle size={14} strokeWidth={1.5} className="text-critical" />
                <CardTitle>Error</CardTitle>
              </div>
            </CardHeader>
            <CardContent className="flex items-center justify-between gap-2">
              <span className="font-mono-num text-[12px] text-critical">HTTP 503 · timeout</span>
              <Button variant="outline" size="sm">
                <RefreshCw size={12} strokeWidth={1.5} />
                Retry
              </Button>
            </CardContent>
          </Card>
        </section>
      </main>

      {/* Master-Detail Drawer com Scorecard de Decisão */}
      <Sheet open={selected !== null} onOpenChange={(open) => !open && setSelected(null)}>
        <SheetContent>
          {selected ? (
            <>
              <SheetHeader>
                <div className="flex items-center gap-2">
                  <Badge variant={verdictVariant(selected.verdict)}>
                    {selected.verdict}
                  </Badge>
                  <Badge variant={scoreVariant(selected.faixa)}>
                    <Gauge size={11} strokeWidth={1.75} />
                    Score {selected.faixa} · {selected.score.toFixed(1)}
                  </Badge>
                  <Badge variant="neutral">{selected.modalidade}</Badge>
                </div>
                <SheetTitle className="mt-1">{selected.orgao}</SheetTitle>
                <SheetDescription className="font-mono-num">
                  CNPJ {formatCNPJ(selected.cnpj)} · IBGE {selected.ibge}
                </SheetDescription>
              </SheetHeader>

              <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-5">
                <DecisionScorecard
                  verdict={selected.verdict}
                  liquidityScore={Math.round(selected.score)}
                  marginScore={selected.marginScore}
                  competitionScore={selected.competitionScore}
                  liquidityNote={`Faixa ${selected.faixa}`}
                  marginNote="vs curva CATMAT"
                  competitionNote={selected.ceisOrfao ? "Incumbente CEIS" : "Mercado aberto"}
                />

                <div>
                  <span className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-muted">
                    Objeto
                  </span>
                  <p className="mt-1 text-[13px] leading-relaxed text-text-primary">
                    {selected.objeto}
                  </p>
                </div>

                <Separator />

                <div className="grid grid-cols-2 gap-3">
                  <div className="rounded-md border border-border-default bg-surface p-3">
                    <span className="text-[11px] uppercase tracking-[0.05em] text-text-muted">
                      Valor Estimado
                    </span>
                    <div className="mt-1 font-mono-num text-base font-semibold text-text-primary">
                      {formatBRL(selected.valor)}
                    </div>
                  </div>
                  <div className="rounded-md border border-border-default bg-surface p-3">
                    <span className="text-[11px] uppercase tracking-[0.05em] text-text-muted">
                      Controle PNCP
                    </span>
                    <div className="mt-1 flex items-center gap-1.5 font-mono-num text-[11px] text-text-secondary">
                      <span className="truncate">{selected.id}</span>
                      <Copy size={12} strokeWidth={1.5} className="shrink-0 text-text-muted" />
                    </div>
                  </div>
                </div>

                <div className="mt-auto flex items-center gap-2 pt-2">
                  <Button variant="primary" size="md" className="flex-1">
                    <Gauge size={14} strokeWidth={1.5} />
                    Abrir Raio-X Fiscal
                    <ArrowUpRight size={14} strokeWidth={1.5} />
                  </Button>
                  <Button variant="outline" size="md">
                    <Scale size={14} strokeWidth={1.5} />
                    Curva CATMAT
                  </Button>
                </div>
              </div>
            </>
          ) : null}
        </SheetContent>
      </Sheet>
    </div>
  );
}
