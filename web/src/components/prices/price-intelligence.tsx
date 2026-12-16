"use client";

import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  Calculator,
  CheckCircle2,
  RefreshCw,
  Scale,
  Search,
  Sparkles,
  TrendingDown,
} from "lucide-react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip as RechartsTooltip,
  XAxis,
  YAxis,
} from "recharts";
import { PriceBulletChart } from "@/components/analytics/price-bullet-chart";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { DomainTooltip } from "@/components/ui/domain-tooltip";
import { Input } from "@/components/ui/input";
import { KPICard } from "@/components/ui/kpi-card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { b2gApi } from "@/lib/api";
import {
  formatBRL,
  formatCompactBRL,
  formatInteger,
  formatPercent,
} from "@/lib/format";

const UF_OPTIONS = ["", "PR", "SP", "SC", "RS", "MG", "RJ"];
const SAMPLE_CATMATS = [
  { code: "267203", label: "Dipirona 500mg" },
  { code: "448715", label: "Insumo Hospitalar" },
  { code: "150512", label: "Equip. Informática" },
];

export function PriceIntelligence() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { workspace } = useWorkspace();

  const urlCatmat = (searchParams.get("catmat") || "").trim();
  const urlUF = (searchParams.get("uf") || "").toUpperCase();
  const activeNiches = useMemo(
    () =>
      workspace.enabled_niches.length > 0 && workspace.enabled_niches.length < 8
        ? workspace.enabled_niches
        : undefined,
    [workspace.enabled_niches],
  );

  const [catmatInput, setCatmatInput] = useState(urlCatmat);
  const [unitCost, setUnitCost] = useState<string>("");
  const [targetMargin, setTargetMargin] = useState<string>("22");
  const [manualBid, setManualBid] = useState<number | null>(null);

  useEffect(() => {
    setCatmatInput(urlCatmat);
  }, [urlCatmat]);

  const rankingsQuery = useQuery({
    queryKey: [
      "regional-rankings-prices",
      workspace.uf,
      workspace.ibge_codes.join(","),
      (activeNiches ?? []).join(","),
    ],
    queryFn: () =>
      b2gApi.regionalRankings({
        uf: workspace.uf,
        ibges: workspace.ibge_codes,
        niches: activeNiches,
        limit: 15,
      }),
  });

  const rankedItems = useMemo(
    () => rankingsQuery.data?.top_items ?? [],
    [rankingsQuery.data],
  );

  const updateParams = useCallback(
    (catmat: string, uf: string) => {
      const next = new URLSearchParams();
      if (catmat.trim()) next.set("catmat", catmat.trim());
      if (uf.trim()) next.set("uf", uf.trim().toUpperCase());
      const qs = next.toString();
      router.replace(qs ? `/prices/?${qs}` : "/prices/", { scroll: false });
    },
    [router],
  );

  const curveQuery = useQuery({
    queryKey: ["price-curve", urlCatmat, urlUF],
    queryFn: () => b2gApi.priceCurve(urlCatmat, urlUF || undefined),
    enabled: Boolean(urlCatmat),
  });

  // Consulta paralela nacional para comparativo UF vs Brasil quando UF está ativa
  const brQuery = useQuery({
    queryKey: ["price-curve", urlCatmat, ""],
    queryFn: () => b2gApi.priceCurve(urlCatmat),
    enabled: Boolean(urlCatmat) && Boolean(urlUF),
  });

  const curve = curveQuery.data?.curve;
  const amostras = Number(curve?.amostras ?? 0);

  // Inicializa custo sugerido baseado no p25 quando carrega uma nova curva
  useEffect(() => {
    if (curve && Number(curve.amostras) > 0) {
      const suggestedCost = Math.max(curve.p25 * 0.78, 0.01);
      setUnitCost(suggestedCost.toFixed(2));
      setManualBid(null);
    }
  }, [curve]);

  const parsedCost = Number(unitCost.replace(",", ".")) || 0;
  const parsedMargin = Number(targetMargin.replace(",", ".")) || 0;
  const computedBid =
    parsedCost > 0
      ? parsedCost * (1 + parsedMargin / 100)
      : (curve?.median ?? 0);
  const activeBid = manualBid ?? computedBid;

  const benchmarkDeltaPct = useMemo(() => {
    if (!urlUF || !curve || !brQuery.data?.curve) return 0;
    const brMed = brQuery.data.curve.median;
    if (!brMed || brMed <= 0) return 0;
    return ((curve.median - brMed) / brMed) * 100;
  }, [urlUF, curve, brQuery.data]);

  const chartData = useMemo(() => {
    if (!curve || amostras === 0) return [];
    return [
      { name: "Mínimo", value: curve.min_price, color: "#34D399" },
      { name: "p25", value: curve.p25, color: "#34D399" },
      { name: "Mediana p50", value: curve.median, color: "#38BDF8" },
      { name: "p75", value: curve.p75, color: "#FBBF24" },
      { name: "Máximo", value: curve.max_price, color: "#FB7185" },
    ];
  }, [curve, amostras]);

  const handleSearch = (e: FormEvent) => {
    e.preventDefault();
    if (!catmatInput.trim()) return;
    updateParams(catmatInput, urlUF);
  };

  const bidDeltaVsP50 =
    curve && curve.median > 0
      ? ((activeBid - curve.median) / curve.median) * 100
      : 0;
  const unitProfit = activeBid - parsedCost;

  const bidStatus = !curve || amostras === 0
    ? null
    : activeBid <= curve.median
      ? { label: "ZONA VENCEDORA (≤ p50)", variant: "positive" as const }
      : activeBid <= curve.p75
        ? { label: "COMPETITIVO (p50–p75)", variant: "action" as const }
        : activeBid <= curve.max_price
          ? { label: "RISCO DE PERDA (> p75)", variant: "warning" as const }
          : { label: "ACIMA DO HISTÓRICO", variant: "critical" as const };

  return (
    <div className="flex flex-col gap-4">
      {/* Header + Barra de Busca CATMAT */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
            <Scale size={16} strokeWidth={1.5} className="text-action" />
          </span>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
                Inteligência de Precificação · CATMAT
              </h1>
              <DomainTooltip term="CATMAT" />
            </div>
            <span className="font-mono-num text-[11px] text-text-muted">
              CURVA DE PERCENTIS CLICKHOUSE + SIMULADOR DE LANCE EM TEMPO REAL
            </span>
          </div>
        </div>

        <form onSubmit={handleSearch} className="flex flex-wrap items-center gap-2">
          <div className="relative w-44">
            <Search
              size={14}
              strokeWidth={1.5}
              className="pointer-events-none absolute left-2.5 top-2 text-text-muted"
            />
            <Input
              value={catmatInput}
              onChange={(e) => setCatmatInput(e.target.value)}
              placeholder="Código CATMAT..."
              className="pl-8 font-mono-num"
            />
          </div>

          <select
            aria-label="Filtrar por UF"
            value={urlUF}
            onChange={(e) => updateParams(urlCatmat, e.target.value)}
            className="h-8 rounded-md border border-border-default bg-canvas px-2.5 text-[12px] text-text-primary focus:border-action focus:outline-none"
          >
            {UF_OPTIONS.map((u) => (
              <option key={u || "BR"} value={u}>
                {u ? `UF: ${u}` : "Brasil (Todas UFs)"}
              </option>
            ))}
          </select>

          <Button type="submit" variant="primary" size="md">
            Consultar
          </Button>

          {curveQuery.data ? (
            <Badge variant="positive">
              <Activity size={11} strokeWidth={1.75} />
              {curveQuery.data.query_ms.toFixed(1)}ms
            </Badge>
          ) : null}
        </form>
      </div>

      {/* Atalhos rápidos da região + voltar ao ranking */}
      <div className="flex flex-wrap items-center gap-1.5 text-[12px]">
        {urlCatmat ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => updateParams("", urlUF)}
            className="h-6 px-2 text-[11px]"
          >
            <ArrowLeft size={12} strokeWidth={1.5} />
            Ranking de {workspace.region_name}
          </Button>
        ) : null}
        <span className="text-text-muted">
          {rankedItems.length > 0 ? "Top da região:" : "Exemplos:"}
        </span>
        {(rankedItems.length > 0
          ? rankedItems.slice(0, 4).map((it) => ({
              code: it.codigo_catmat,
              label: it.descricao.slice(0, 32),
            }))
          : SAMPLE_CATMATS
        ).map((ex) => (
          <button
            key={ex.code}
            type="button"
            onClick={() => updateParams(ex.code, urlUF)}
            className={`h-6 rounded border px-2 font-mono-num text-[11px] transition-colors cursor-pointer ${
              urlCatmat === ex.code
                ? "border-action/50 bg-action/12 text-action"
                : "border-border-default bg-surface text-text-secondary hover:text-text-primary"
            }`}
          >
            {ex.code} · {ex.label}
          </button>
        ))}
      </div>

      {/* Estados: Descoberta Guiada (sem CATMAT) / Loading / Error / Empty / Data */}
      {!urlCatmat ? (
        <Card>
          <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 border-b border-border-default pb-3">
            <CardTitle className="flex items-center gap-2 text-[14px]">
              <Sparkles size={15} strokeWidth={1.5} className="text-action" />
              Top Itens / CATMATs Homologados em {workspace.region_name}
            </CardTitle>
            {rankingsQuery.data ? (
              <Badge variant="neutral">
                {rankedItems.length} itens · {rankingsQuery.data.query_ms.toFixed(1)}ms
              </Badge>
            ) : null}
          </CardHeader>
          {rankingsQuery.isLoading ? (
            <CardContent className="flex flex-col gap-2 pt-4">
              {Array.from({ length: 6 }).map((_, i) => (
                <Skeleton key={i} className="h-10 w-full" />
              ))}
            </CardContent>
          ) : rankedItems.length === 0 ? (
            <CardContent className="flex flex-col items-start gap-2.5 py-10">
              <span className="text-[13px] font-medium text-text-primary">
                Nenhum item CATMAT homologado encontrado ainda para {workspace.region_name}.
              </span>
              <p className="text-[12px] text-text-secondary">
                Digite um código CATMAT acima ou clique em um dos exemplos para consultar a curva histórica nacional.
              </p>
            </CardContent>
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>CATMAT</TableHead>
                    <TableHead>Descrição &amp; Nicho</TableHead>
                    <TableHead className="text-right">Amostras</TableHead>
                    <TableHead className="text-right">Mediana p50</TableHead>
                    <TableHead className="text-right">Faixa p25–p75</TableHead>
                    <TableHead className="text-right">Volume Total</TableHead>
                    <TableHead className="text-right">Ação</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rankedItems.map((it) => (
                    <TableRow
                      key={it.codigo_catmat}
                      onClick={() => updateParams(it.codigo_catmat, urlUF || workspace.uf)}
                      className="cursor-pointer hover:bg-elevated/60"
                    >
                      <TableCell className="font-mono-num font-medium text-action">
                        {it.codigo_catmat}
                      </TableCell>
                      <TableCell className="max-w-[420px]">
                        <div className="truncate text-text-primary" title={it.descricao}>
                          {it.descricao}
                        </div>
                        {it.nicho_label ? (
                          <Badge variant="neutral" className="mt-1 px-1.5 py-0 text-[10px]">
                            {it.nicho_label}
                          </Badge>
                        ) : null}
                      </TableCell>
                      <TableCell className="text-right font-mono-num text-text-secondary">
                        {formatInteger(Number(it.amostras))}
                      </TableCell>
                      <TableCell className="text-right font-mono-num font-medium text-text-primary">
                        {formatBRL(it.mediana)}
                      </TableCell>
                      <TableCell className="text-right font-mono-num text-[11px] text-text-muted">
                        {formatBRL(it.p25)} – {formatBRL(it.p75)}
                      </TableCell>
                      <TableCell className="text-right font-mono-num font-medium text-positive">
                        {formatCompactBRL(it.volume_total)}
                      </TableCell>
                      <TableCell className="text-right">
                        <span className="inline-flex items-center gap-1 text-[11px] font-medium text-action">
                          Analisar <ArrowRight size={12} strokeWidth={1.5} />
                        </span>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </Card>
      ) : curveQuery.isLoading ? (
        <div className="grid grid-cols-1 gap-3 lg:grid-cols-12">
          <Skeleton className="h-80 w-full lg:col-span-7" />
          <Skeleton className="h-80 w-full lg:col-span-5" />
        </div>
      ) : curveQuery.isError ? (
        <Card>
          <CardContent className="flex flex-col items-start gap-3 py-8">
            <div className="flex items-center gap-2 text-[13px] text-critical">
              <AlertTriangle size={15} strokeWidth={1.5} />
              <span>
                Erro ao consultar curva CATMAT:{" "}
                {curveQuery.error instanceof Error
                  ? curveQuery.error.message
                  : "erro desconhecido"}
              </span>
            </div>
            <Button variant="outline" size="sm" onClick={() => void curveQuery.refetch()}>
              <RefreshCw size={13} strokeWidth={1.5} />
              Tentar novamente
            </Button>
          </CardContent>
        </Card>
      ) : !curve || amostras === 0 ? (
        <Card>
          <CardContent className="flex flex-col items-start gap-3 py-8">
            <div className="flex items-center gap-2 text-[13px] text-text-primary">
              <TrendingDown size={15} strokeWidth={1.5} className="text-text-muted" />
              <span>
                Nenhuma homologação encontrada para CATMAT{" "}
                <span className="font-mono-num font-semibold">{urlCatmat}</span>
                {urlUF ? ` em ${urlUF}` : " no Brasil"}.
              </span>
            </div>
            <p className="text-[12px] text-text-secondary">
              Tente remover o filtro de UF para consultar a base nacional ou teste o código de exemplo{" "}
              <span className="font-mono-num text-text-primary">267203</span>.
            </p>
            <div className="flex items-center gap-2">
              {urlUF ? (
                <Button variant="outline" size="sm" onClick={() => updateParams(urlCatmat, "")}>
                  Consultar Brasil (Todas UFs)
                </Button>
              ) : null}
              <Button variant="primary" size="sm" onClick={() => updateParams("267203", "")}>
                Abrir Exemplo 267203
              </Button>
            </div>
          </CardContent>
        </Card>
      ) : (
        <>
          {/* KPIs da Curva */}
          <section className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <KPICard
              label="Mediana Vencedora (p50)"
              value={formatBRL(curve.median)}
              meta={`Zona p25–p75: ${formatBRL(curve.p25)} a ${formatBRL(curve.p75)}`}
              icon={Scale}
              tone="action"
            />
            <KPICard
              label="Piso Competitivo (p25)"
              value={formatBRL(curve.p25)}
              meta={`Mínimo histórico: ${formatBRL(curve.min_price)}`}
              icon={CheckCircle2}
              tone="positive"
            />
            <KPICard
              label="Amostras Homologadas"
              value={formatInteger(amostras)}
              meta={urlUF ? `Escopo: ${urlUF}` : "Escopo: Brasil"}
              icon={Activity}
              tone="neutral"
            />
            <KPICard
              label="Volume Homologado"
              value={formatCompactBRL(curve.total_volume)}
              title={formatBRL(curve.total_volume)}
              meta={`Teto histórico: ${formatBRL(curve.max_price)}`}
              icon={TrendingDown}
              tone="warning"
            />
          </section>

          {/* Bento 12 Colunas: Bullet + Recharts (7) | Simulador de Lance (5) */}
          <section className="grid grid-cols-1 gap-3 lg:grid-cols-12">
            <div className="flex flex-col gap-3 lg:col-span-7">
              <PriceBulletChart
                title={`Faixa de Preços · ${urlUF || "Brasil"}`}
                code={`CATMAT ${curve.codigo_catmat}`}
                min={curve.min_price}
                p25={curve.p25}
                p50={curve.median}
                p75={curve.p75}
                max={curve.max_price}
                ceiling={curve.max_price}
                ceilingLabel="Máximo"
                userBid={activeBid}
                onUserBidChange={(v) => setManualBid(v)}
                benchmarkDeltaPct={benchmarkDeltaPct}
                benchmarkLabel={urlUF ? `${urlUF} vs Brasil` : "Base Nacional"}
              />

              <Card>
                <CardHeader className="pb-2">
                  <CardTitle>Distribuição de Percentis (Recharts)</CardTitle>
                  <span className="font-mono-num text-[11px] text-text-muted">
                    Linha branca = Seu Lance ({formatBRL(activeBid)})
                  </span>
                </CardHeader>
                <CardContent className="h-64 pt-2">
                  <ResponsiveContainer width="100%" height="100%">
                    <BarChart
                      data={chartData}
                      margin={{ top: 12, right: 16, left: 4, bottom: 4 }}
                    >
                      <CartesianGrid stroke="#27272A" strokeDasharray="3 3" vertical={false} />
                      <XAxis
                        dataKey="name"
                        stroke="#71717A"
                        fontSize={11}
                        tickLine={false}
                        axisLine={false}
                      />
                      <YAxis
                        stroke="#71717A"
                        fontSize={11}
                        tickLine={false}
                        axisLine={false}
                        tickFormatter={(v: number) => `R$${v.toFixed(2)}`}
                      />
                      <RechartsTooltip
                        cursor={{ fill: "rgba(255,255,255,0.04)" }}
                        contentStyle={{
                          backgroundColor: "#18181B",
                          border: "1px solid #3F3F46",
                          borderRadius: "6px",
                          fontSize: "12px",
                          color: "#FAFAFA",
                        }}
                        formatter={(value) => [
                          formatBRL(Number(Array.isArray(value) ? value[0] : (value ?? 0))),
                          "Preço Unitário",
                        ]}
                      />
                      <ReferenceLine
                        y={activeBid}
                        stroke="#FAFAFA"
                        strokeDasharray="4 4"
                        strokeWidth={1.5}
                      />
                      <Bar dataKey="value" radius={[4, 4, 0, 0]} maxBarSize={48}>
                        {chartData.map((entry) => (
                          <Cell key={entry.name} fill={entry.color} />
                        ))}
                      </Bar>
                    </BarChart>
                  </ResponsiveContainer>
                </CardContent>
              </Card>
            </div>

            {/* Simulador Interativo de Lance */}
            <Card className="lg:col-span-5">
              <CardHeader className="border-b border-border-default pb-3">
                <div className="flex items-center gap-2">
                  <Calculator size={15} strokeWidth={1.5} className="text-action" />
                  <CardTitle>Simulador de Lance</CardTitle>
                </div>
                {bidStatus ? (
                  <Badge variant={bidStatus.variant}>{bidStatus.label}</Badge>
                ) : null}
              </CardHeader>
              <CardContent className="flex flex-col gap-4 pt-4">
                <div className="grid grid-cols-2 gap-3">
                  <div className="flex flex-col gap-1.5">
                    <label
                      htmlFor="unit-cost"
                      className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-secondary"
                    >
                      Custo Unitário (R$)
                    </label>
                    <Input
                      id="unit-cost"
                      type="number"
                      step="0.01"
                      min="0"
                      value={unitCost}
                      onChange={(e) => {
                        setUnitCost(e.target.value);
                        setManualBid(null);
                      }}
                      className="font-mono-num"
                    />
                  </div>
                  <div className="flex flex-col gap-1.5">
                    <label
                      htmlFor="target-margin"
                      className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-secondary"
                    >
                      Margem Alvo (%)
                    </label>
                    <Input
                      id="target-margin"
                      type="number"
                      step="1"
                      min="0"
                      max="300"
                      value={targetMargin}
                      onChange={(e) => {
                        setTargetMargin(e.target.value);
                        setManualBid(null);
                      }}
                      className="font-mono-num"
                    />
                  </div>
                </div>

                {/* Resultado do Simulador */}
                <div className="rounded-md border border-border-default bg-canvas/80 p-4">
                  <span className="text-[11px] uppercase tracking-[0.05em] text-text-muted">
                    Preço de Lance Simulado
                  </span>
                  <div className="mt-1 flex items-baseline justify-between gap-2">
                    <span className="font-mono-num text-2xl font-semibold text-text-primary">
                      {formatBRL(activeBid)}
                    </span>
                    <span
                      className={`font-mono-num text-[12px] ${
                        bidDeltaVsP50 <= 0 ? "text-positive" : "text-warning"
                      }`}
                    >
                      {formatPercent(bidDeltaVsP50, true)} vs p50
                    </span>
                  </div>
                  <div className="mt-3 grid grid-cols-2 gap-2 border-t border-border-default pt-3 font-mono-num text-[11px]">
                    <div>
                      <div className="text-text-muted">LUCRO UNITÁRIO</div>
                      <div className={unitProfit >= 0 ? "text-positive" : "text-critical"}>
                        {formatBRL(unitProfit)}
                      </div>
                    </div>
                    <div className="text-right">
                      <div className="text-text-muted">MARGEM REAL</div>
                      <div className="text-text-primary">
                        {parsedCost > 0
                          ? formatPercent(((activeBid - parsedCost) / parsedCost) * 100)
                          : "—"}
                      </div>
                    </div>
                  </div>
                </div>

                {/* Atalhos de estratégia */}
                <div className="flex flex-col gap-1.5">
                  <span className="text-[11px] uppercase tracking-[0.05em] text-text-muted">
                    Atalhos de Posicionamento
                  </span>
                  <div className="grid grid-cols-3 gap-2">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => setManualBid(curve.p25)}
                    >
                      Agressivo (p25)
                    </Button>
                    <Button
                      variant="action"
                      size="sm"
                      onClick={() => setManualBid(curve.median)}
                    >
                      Mediana (p50)
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => setManualBid(curve.p75)}
                    >
                      Conserv. (p75)
                    </Button>
                  </div>
                </div>
              </CardContent>
            </Card>
          </section>
        </>
      )}
    </div>
  );
}
