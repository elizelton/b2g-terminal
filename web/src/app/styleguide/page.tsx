"use client";

import { useState } from "react";
import Link from "next/link";
import {
  AlertTriangle,
  ArrowUpRight,
  Copy,
  Info,
  RefreshCw,
  Search,
  SlidersHorizontal,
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
    orgao: "Prefeitura Municipal de Ponta Grossa",
    municipio: "Ponta Grossa · PR",
    ibge: "4119905",
    cnpj: "76175884000187",
    objeto: "Aquisição parcelada de medicamentos da farmácia básica (CATMAT 267203) para UPA Santa Paula",
    modalidade: "Pregão Eletrônico",
    valor: 2480500.0,
    score: 86.4,
    faixa: "A",
    data: "2026-12-14",
  },
  {
    id: "77001311000108-1-000089/2026",
    orgao: "Prefeitura Municipal de Castro",
    municipio: "Castro · PR",
    ibge: "4104907",
    cnpj: "77001311000108",
    objeto: "Registro de preços para insumos hospitalares estéreis e materiais de curativo",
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
    objeto: "Contratação de equipamentos de diagnóstico laboratorial com manutenção preventiva",
    modalidade: "Concorrência",
    valor: 1340000.0,
    score: 58.0,
    faixa: "C",
    ceisOrfao: true,
    data: "2026-12-10",
  },
  {
    id: "76970383000192-1-000018/2026",
    orgao: "Consórcio Intermunicipal de Saúde",
    municipio: "Telêmaco Borba · PR",
    ibge: "4127106",
    cnpj: "76970383000192",
    objeto: "Fornecimento contínuo de dietas enterais e suplementos nutricionais",
    modalidade: "Dispensa",
    valor: 312900.0,
    score: 39.2,
    faixa: "D",
    data: "2026-12-09",
  },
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
          <Link href="/" className="font-semibold tracking-[-0.01em] text-text-primary">
            B2G Terminal
          </Link>
          <span className="text-text-muted">/</span>
          <span className="text-text-secondary">Precision Terminal · Styleguide</span>
        </div>
        <div className="flex items-center gap-3">
          <span className="font-mono-num text-[11px] text-text-muted">
            Inter + JetBrains Mono · Lucide 1.5px
          </span>
          <Badge variant="positive">DESIGN.md v1</Badge>
        </div>
      </header>

      <main className="mx-auto flex max-w-[1440px] flex-col gap-6 p-5">
        {/* Heading */}
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div>
            <h1 className="text-xl font-semibold tracking-[-0.02em] text-text-primary">
              Calibração Visual · Precision Terminal
            </h1>
            <p className="mt-1 text-[13px] text-text-secondary">
              Validação de contraste, densidade de tabela, números tabulares e semântica de risco antes de escalar para M6–M8.
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Button variant="ghost" size="sm">
              <SlidersHorizontal size={14} strokeWidth={1.5} />
              Filtros
            </Button>
            <Button variant="outline" size="sm">
              <RefreshCw size={14} strokeWidth={1.5} />
              Atualizar
            </Button>
            <Button variant="primary" size="sm">
              Ação Primária Única
            </Button>
          </div>
        </div>

        {/* 1. KPI Strip (Anti-Slop #2: sem icones em bolinhas) */}
        <section className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <KPICard
            label="Volume Estimado (30d)"
            value={formatCompactBRL(192_640_000)}
            title={formatBRL(192_640_000)}
            meta="Campos Gerais · 3 municípios"
          />
          <KPICard
            label="Editais Mapeados"
            value="178"
            meta="131 Ponta Grossa · 42 Castro · 5 Carambeí"
          />
          <KPICard
            label="Desconto Médio Homologado"
            value={formatPercent(-18.4, true)}
            tone="positive"
            meta="66 resultados homologados"
          />
          <KPICard
            label="Contratos Órfãos CEIS"
            value="3"
            tone="critical"
            meta="Incumbente sancionado · alta oportunidade"
          />
        </section>

        {/* 2. Semantic Palette & Tokens */}
        <section className="grid grid-cols-1 gap-3 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <CardTitle>Semântica de Negócio (Uso Estrito)</CardTitle>
              <span className="font-mono-num text-[11px] text-text-muted">4 cores + neutros</span>
            </CardHeader>
            <CardContent className="flex flex-wrap items-center gap-2">
              <Badge variant="positive">SCORE A · 86,4</Badge>
              <Badge variant="action">SCORE B · 74,1</Badge>
              <Badge variant="warning">SCORE C · PRÉ-EDITAL 60d</Badge>
              <Badge variant="critical">CEIS · ÓRFÃO ATIVO</Badge>
              <Badge variant="neutral">PREGÃO ELETRÔNICO</Badge>
              <Badge variant="neutral">query_ms: 4.2ms</Badge>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Superfícies & Controles</CardTitle>
              <Tooltip>
                <TooltipTrigger asChild>
                  <button
                    type="button"
                    className="inline-flex items-center gap-1 text-[12px] text-text-secondary hover:text-text-primary cursor-pointer"
                  >
                    <Info size={14} strokeWidth={1.5} />
                    <span>O que é Score Fiscal?</span>
                  </button>
                </TooltipTrigger>
                <TooltipContent>
                  Nota 0–100 baseada em SICONFI/CAPAG que estima o risco de atraso de pagamento do órgão público.
                </TooltipContent>
              </Tooltip>
            </CardHeader>
            <CardContent className="flex flex-wrap items-center gap-2">
              <div className="relative flex-1 min-w-[220px]">
                <Search
                  size={14}
                  strokeWidth={1.5}
                  className="pointer-events-none absolute left-2.5 top-2 text-text-muted"
                />
                <Input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Filtrar amostra por órgão, município ou objeto..."
                  className="pl-8"
                />
              </div>
              <Button variant="action" size="md">
                Simular Lance
              </Button>
              <Button variant="critical" size="md">
                Bloquear Risco
              </Button>
            </CardContent>
          </Card>
        </section>

        {/* 3. High-Density Table + Master-Detail Drawer */}
        <Card>
          <CardHeader className="border-b border-border-default pb-3">
            <div className="flex items-center gap-2">
              <CardTitle>Tabela de Alta Densidade · Master-Detail</CardTitle>
              <span className="font-mono-num text-[11px] text-text-muted">
                Clique em qualquer linha para abrir o Drawer
              </span>
            </div>
            <span className="font-mono-num text-[11px] text-text-secondary">
              {filtered.length} itens
            </span>
          </CardHeader>
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>Órgão / Município</TableHead>
                <TableHead>Objeto da Contratação</TableHead>
                <TableHead>Modalidade</TableHead>
                <TableHead align="right">Valor Estimado</TableHead>
                <TableHead align="right">Liquidez</TableHead>
                <TableHead align="right">Publicação</TableHead>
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
                    <div className="font-medium text-text-primary">{row.orgao}</div>
                    <div className="font-mono-num text-[11px] text-text-muted">
                      {row.municipio} · IBGE {row.ibge}
                    </div>
                  </TableCell>
                  <TableCell className="max-w-[420px]">
                    <div className="truncate text-text-primary">{row.objeto}</div>
                    {row.ceisOrfao ? (
                      <div className="mt-0.5">
                        <Badge variant="critical">ÓRFÃO CEIS</Badge>
                      </div>
                    ) : null}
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
                    {formatDateBR(row.data)}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Card>

        {/* 4. Mandatory States: Loading, Empty, Error */}
        <section className="grid grid-cols-1 gap-3 lg:grid-cols-3">
          <Card>
            <CardHeader>
              <CardTitle>Estado: Loading (Skeleton)</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-2">
              <Skeleton className="h-4 w-2/3" />
              <Skeleton className="h-7 w-1/2" />
              <Skeleton className="h-3 w-full" />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Estado: Empty</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col items-start gap-2.5">
              <p className="text-[13px] text-text-secondary">
                Nenhum edital encontrado para os filtros aplicados nos últimos 30 dias.
              </p>
              <Button variant="outline" size="sm" onClick={() => setQuery("")}>
                Limpar filtros
              </Button>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Estado: Error</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col items-start gap-2.5">
              <div className="flex items-center gap-1.5 text-[13px] text-critical">
                <AlertTriangle size={14} strokeWidth={1.5} />
                <span>Falha ao consultar /api/v1/region/tenders (503)</span>
              </div>
              <Button variant="outline" size="sm">
                <RefreshCw size={13} strokeWidth={1.5} />
                Tentar novamente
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
                    Liquidez {selected.faixa} · {selected.score.toFixed(1)}
                  </Badge>
                  <Badge variant="neutral">{selected.modalidade}</Badge>
                </div>
                <SheetTitle className="mt-1">{selected.orgao}</SheetTitle>
                <SheetDescription className="font-mono-num">
                  CNPJ {formatCNPJ(selected.cnpj)} · IBGE {selected.ibge}
                </SheetDescription>
              </SheetHeader>

              <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-5">
                <div>
                  <span className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-muted">
                    Objeto Completo
                  </span>
                  <p className="mt-1.5 text-[13px] leading-relaxed text-text-primary">
                    {selected.objeto}
                  </p>
                </div>

                <Separator />

                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <span className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-muted">
                      Valor Estimado
                    </span>
                    <div className="mt-1 font-mono-num text-lg font-semibold text-text-primary">
                      {formatBRL(selected.valor)}
                    </div>
                  </div>
                  <div>
                    <span className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-muted">
                      Controle PNCP
                    </span>
                    <div className="mt-1 flex items-center gap-1.5 font-mono-num text-[12px] text-text-secondary">
                      <span className="truncate">{selected.id}</span>
                      <Copy size={13} strokeWidth={1.5} className="shrink-0 text-text-muted" />
                    </div>
                  </div>
                </div>

                <Separator />

                <div className="flex items-center gap-2">
                  <Button variant="primary" size="md" className="flex-1">
                    Inspecionar Score Fiscal
                    <ArrowUpRight size={14} strokeWidth={1.5} />
                  </Button>
                  <Button variant="outline" size="md">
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
