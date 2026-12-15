"use client";

import { useState } from "react";
import Link from "next/link";
import {
  Activity,
  AlertTriangle,
  ArrowUpRight,
  Building2,
  CheckCircle2,
  Clock,
  Command as CommandIcon,
  Copy,
  FileText,
  Gauge,
  Info,
  Landmark,
  MapPin,
  Radar,
  RefreshCw,
  Scale,
  Search,
  ShieldAlert,
  SlidersHorizontal,
  TrendingDown,
} from "lucide-react";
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
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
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
    data: "2026-12-14",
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
    data: "2026-12-12",
  },
  {
    id: "01613765000160-1-000031/2026",
    orgao: "Município de Carambeí",
    municipio: "Carambeí · PR",
    ibge: "4104659",
    cnpj: "01613765000160",
    objeto: "Equipamentos de diagnóstico laboratorial com manutenção",
    modalidade: "Concorrência",
    valor: 1340000.0,
    score: 58.0,
    faixa: "C",
    ceisOrfao: true,
    data: "2026-12-10",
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
    data: "2026-12-09",
  },
];

const REGIONAL_BARS = [
  { city: "Ponta Grossa", tenders: 131, volume: 148_200_000, pct: 77, score: "A" as const },
  { city: "Castro", tenders: 42, volume: 36_100_000, pct: 19, score: "B" as const },
  { city: "Carambeí", tenders: 5, volume: 8_340_000, pct: 4, score: "C" as const },
];

const FISCAL_DIST = [
  { grade: "A", label: "Alta Liquidez", pct: 46, color: "bg-positive" },
  { grade: "B", label: "Saudável", pct: 31, color: "bg-action" },
  { grade: "C", label: "Atenção", pct: 16, color: "bg-warning" },
  { grade: "D", label: "Risco Atraso", pct: 7, color: "bg-critical" },
];

function scoreVariant(faixa: SampleTender["faixa"]) {
  if (faixa === "A") return "positive" as const;
  if (faixa === "B") return "action" as const;
  if (faixa === "C") return "warning" as const;
  return "critical" as const;
}

export default function StyleguidePage() {
  const [selected, setSelected] = useState<SampleTender | null>(null);
  const [query, setQuery] = useState("");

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
          <span className="text-text-secondary">Styleguide · Bento Precision</span>
        </div>
        <div className="flex items-center gap-2.5">
          <div className="hidden sm:flex items-center gap-1.5 rounded-md border border-border-default bg-canvas px-2 py-1 font-mono-num text-[11px] text-text-muted">
            <CommandIcon size={12} strokeWidth={1.5} />
            <span>K</span>
          </div>
          <Badge variant="positive">
            <Activity size={11} strokeWidth={1.75} />
            API 4.2ms
          </Badge>
        </div>
      </header>

      <main className="mx-auto flex max-w-[1440px] flex-col gap-4 p-5">
        {/* Header enxuto */}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
              <MapPin size={16} strokeWidth={1.5} className="text-action" />
            </span>
            <div>
              <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
                Campos Gerais · PR
              </h1>
              <span className="font-mono-num text-[11px] text-text-muted">
                JANELA 30D · PNCP + SICONFI + CEIS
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
              Simular Lance
            </Button>
          </div>
        </div>

        {/* BENTO GRID PRINCIPAL (12 colunas assimétricas) */}
        <section className="grid grid-cols-1 gap-3 lg:grid-cols-12">
          {/* Coluna Esquerda (7 cols): 4 KPIs em 2x2 com ícones + sparklines */}
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:col-span-7">
            <KPICard
              label="Volume Estimado"
              value={formatCompactBRL(192_640_000)}
              title={formatBRL(192_640_000)}
              meta="+14,2% vs mês ant."
              icon={Landmark}
              tone="action"
              sparkline={[110, 128, 122, 145, 160, 174, 192]}
            />
            <KPICard
              label="Editais Ativos"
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
              label="Órfãos CEIS"
              value="3"
              meta="Incumbente impedido"
              icon={ShieldAlert}
              tone="critical"
              sparkline={[1, 1, 2, 2, 2, 3, 3]}
            />
          </div>

          {/* Coluna Direita (5 cols): 2 Bento Widgets Visuais empilhados */}
          <div className="flex flex-col gap-3 lg:col-span-5">
            {/* Bento Widget 1: Volume por Município (Barras visuais) */}
            <Card className="flex-1">
              <CardHeader className="pb-2">
                <div className="flex items-center gap-2">
                  <Building2 size={14} strokeWidth={1.5} className="text-text-secondary" />
                  <CardTitle>Concentração Regional</CardTitle>
                </div>
                <span className="font-mono-num text-[11px] text-text-muted">TOP 3 IBGE</span>
              </CardHeader>
              <CardContent className="flex flex-col gap-2.5">
                {REGIONAL_BARS.map((b) => (
                  <div key={b.city} className="flex flex-col gap-1">
                    <div className="flex items-center justify-between text-[12px]">
                      <div className="flex items-center gap-1.5">
                        <span className="font-medium text-text-primary">{b.city}</span>
                        <Badge variant={scoreVariant(b.score)}>{b.score}</Badge>
                      </div>
                      <div className="flex items-center gap-2 font-mono-num">
                        <span className="text-text-muted">{b.tenders} ed.</span>
                        <span className="text-text-primary">{formatCompactBRL(b.volume)}</span>
                      </div>
                    </div>
                    <div className="h-1.5 w-full overflow-hidden rounded-full bg-subtle">
                      <div
                        className="h-full rounded-full bg-action"
                        style={{ width: `${b.pct}%` }}
                      />
                    </div>
                  </div>
                ))}
              </CardContent>
            </Card>

            {/* Bento Widget 2: Distribuição de Liquidez Fiscal (Stacked Bar) */}
            <Card>
              <CardHeader className="pb-2">
                <div className="flex items-center gap-2">
                  <Gauge size={14} strokeWidth={1.5} className="text-positive" />
                  <CardTitle>Liquidez Fiscal dos Órgãos</CardTitle>
                </div>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <button
                      type="button"
                      className="inline-flex items-center gap-1 text-[11px] text-text-muted hover:text-text-primary cursor-pointer"
                    >
                      <Info size={13} strokeWidth={1.5} />
                      <span>CAPAG</span>
                    </button>
                  </TooltipTrigger>
                  <TooltipContent>
                    Score 0–100 (SICONFI/CAPAG): mede a saúde de caixa e risco de atraso do município pagador.
                  </TooltipContent>
                </Tooltip>
              </CardHeader>
              <CardContent className="flex flex-col gap-2.5">
                <div className="flex h-2 w-full overflow-hidden rounded-full bg-subtle">
                  {FISCAL_DIST.map((d) => (
                    <div
                      key={d.grade}
                      className={d.color}
                      style={{ width: `${d.pct}%` }}
                      title={`${d.grade} (${d.label}): ${d.pct}%`}
                    />
                  ))}
                </div>
                <div className="grid grid-cols-4 gap-1.5">
                  {FISCAL_DIST.map((d) => (
                    <div key={d.grade} className="flex items-center gap-1.5 font-mono-num text-[11px]">
                      <span className={`h-2 w-2 rounded-sm ${d.color}`} />
                      <span className="text-text-secondary">{d.grade}</span>
                      <span className="text-text-primary">{d.pct}%</span>
                    </div>
                  ))}
                </div>
              </CardContent>
            </Card>
          </div>
        </section>

        {/* BENTO TABELA MASTER-DETAIL */}
        <Card>
          <CardHeader className="flex-wrap border-b border-border-default pb-3">
            <div className="flex items-center gap-2">
              <FileText size={15} strokeWidth={1.5} className="text-text-secondary" />
              <CardTitle>Editais Recentes · Clique para Inspecionar</CardTitle>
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
                <TableHead>Órgão / IBGE</TableHead>
                <TableHead>Objeto</TableHead>
                <TableHead>Modalidade</TableHead>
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
                  <TableCell className="max-w-[380px]">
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
                  <TableCell>
                    <Badge variant="neutral">{row.modalidade}</Badge>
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

        {/* BENTO ESTADOS OBRIGATÓRIOS (compactos com ícones) */}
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

      {/* Master-Detail Drawer */}
      <Sheet open={selected !== null} onOpenChange={(open) => !open && setSelected(null)}>
        <SheetContent>
          {selected ? (
            <>
              <SheetHeader>
                <div className="flex items-center gap-2">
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
                <div className="rounded-md border border-border-default bg-surface p-3.5">
                  <div className="flex items-center justify-between text-[11px] font-medium uppercase tracking-[0.05em] text-text-muted">
                    <span>Medidor de Liquidez Fiscal</span>
                    <span className="font-mono-num text-text-primary">{selected.score.toFixed(1)}/100</span>
                  </div>
                  <div className="mt-2 h-2 w-full overflow-hidden rounded-full bg-subtle">
                    <div
                      className={
                        selected.faixa === "A"
                          ? "h-full rounded-full bg-positive"
                          : selected.faixa === "B"
                            ? "h-full rounded-full bg-action"
                            : selected.faixa === "C"
                              ? "h-full rounded-full bg-warning"
                              : "h-full rounded-full bg-critical"
                      }
                      style={{ width: `${selected.score}%` }}
                    />
                  </div>
                </div>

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
                    Raio-X Fiscal
                    <ArrowUpRight size={14} strokeWidth={1.5} />
                  </Button>
                  <Button variant="outline" size="md">
                    <Scale size={14} strokeWidth={1.5} />
                    CATMAT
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
