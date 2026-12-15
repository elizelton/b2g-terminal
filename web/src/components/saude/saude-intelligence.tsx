"use client";

import { useState, type FormEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  BedDouble,
  Building2,
  CheckCircle2,
  HeartPulse,
  RefreshCw,
  Search,
  Stethoscope,
} from "lucide-react";
import { PriceBulletChart } from "@/components/analytics/price-bullet-chart";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { DomainTooltip } from "@/components/ui/domain-tooltip";
import { Input } from "@/components/ui/input";
import { KPICard } from "@/components/ui/kpi-card";
import { Skeleton } from "@/components/ui/skeleton";
import { b2gApi } from "@/lib/api";
import { formatBRL, formatInteger, formatPercent } from "@/lib/format";

export function SaudeIntelligence() {
  const [catmat, setCatmat] = useState("267203");
  const [ibge, setIBGE] = useState("4119905");
  const [submitted, setSubmitted] = useState({ catmat: "267203", ibge: "4119905" });

  const query = useQuery({
    queryKey: ["saude-intelligence", submitted.catmat, submitted.ibge],
    queryFn: () => b2gApi.saudeIntelligence(submitted.catmat, submitted.ibge),
    enabled: Boolean(submitted.catmat) && submitted.ibge.length === 7,
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    if (!catmat.trim() || ibge.length !== 7) return;
    setSubmitted({ catmat: catmat.trim(), ibge });
  };

  const data = query.data;
  const cmed = data?.cmed_teto_anvisa;
  const cnes = data?.cnes_infraestrutura;
  const curve = data?.price_curve;

  return (
    <div className="flex flex-col gap-4">
      {/* Header + Busca */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
            <HeartPulse size={16} strokeWidth={1.5} className="text-positive" />
          </span>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
                Vertical Saúde · CMED PMVG & CNES
              </h1>
              <DomainTooltip term="PMVG" />
            </div>
            <span className="font-mono-num text-[11px] text-text-muted">
              TETO REGULATÓRIO ANVISA + INFRAESTRUTURA HOSPITALAR DO MUNICÍPIO
            </span>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="flex flex-wrap items-center gap-2">
          <div className="relative w-36">
            <Search
              size={14}
              strokeWidth={1.5}
              className="pointer-events-none absolute left-2.5 top-2 text-text-muted"
            />
            <Input
              value={catmat}
              onChange={(e) => setCatmat(e.target.value)}
              placeholder="CATMAT"
              className="pl-8 font-mono-num"
            />
          </div>
          <Input
            value={ibge}
            onChange={(e) => setIBGE(e.target.value.replace(/\D/g, "").slice(0, 7))}
            placeholder="IBGE 7d"
            className="w-32 font-mono-num"
          />
          <Button type="submit" variant="primary" size="md">
            Analisar Saúde
          </Button>
          {data ? (
            <Badge variant="positive">
              <Activity size={11} strokeWidth={1.75} />
              {data.query_ms.toFixed(1)}ms
            </Badge>
          ) : null}
        </form>
      </div>

      {/* Estados */}
      {query.isLoading ? (
        <div className="grid grid-cols-1 gap-3 lg:grid-cols-12">
          <Skeleton className="h-64 w-full lg:col-span-7" />
          <Skeleton className="h-64 w-full lg:col-span-5" />
        </div>
      ) : query.isError ? (
        <Card>
          <CardContent className="flex flex-col items-start gap-3 py-8">
            <div className="flex items-center gap-2 text-[13px] text-critical">
              <AlertTriangle size={15} strokeWidth={1.5} />
              <span>Falha ao consultar GET /api/v1/saude/intelligence.</span>
            </div>
            <Button variant="outline" size="sm" onClick={() => void query.refetch()}>
              <RefreshCw size={13} strokeWidth={1.5} />
              Tentar novamente
            </Button>
          </CardContent>
        </Card>
      ) : data ? (
        <>
          {/* KPIs Saúde */}
          <section className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <KPICard
              label="Teto ANVISA (PMVG)"
              value={cmed ? formatBRL(cmed.pmvg_teto) : "—"}
              meta={cmed ? `ICMS ${cmed.icms_aliquota}% · ${cmed.vigencia_mes}` : "Sem CMED"}
              icon={HeartPulse}
              tone="action"
            />
            <KPICard
              label="Folga até o Teto PMVG"
              value={
                data.folga_pmvg_pct !== undefined
                  ? formatPercent(data.folga_pmvg_pct, true)
                  : "—"
              }
              meta={
                data.dentro_do_teto === undefined
                  ? "Sem amostras PNCP"
                  : data.dentro_do_teto
                    ? "Dentro do teto legal"
                    : "ACIMA DO TETO ANVISA"
              }
              icon={CheckCircle2}
              tone={
                data.dentro_do_teto === undefined
                  ? "neutral"
                  : data.dentro_do_teto
                    ? "positive"
                    : "critical"
              }
            />
            <KPICard
              label="Leitos SUS (CNES)"
              value={cnes ? formatInteger(cnes.total_leitos_sus) : "—"}
              meta={cnes ? `${cnes.municipio_nome} (${cnes.uf})` : `IBGE ${data.codigo_ibge}`}
              icon={BedDouble}
              tone="neutral"
            />
            <KPICard
              label="Estabelecimentos / UBS"
              value={
                cnes
                  ? `${formatInteger(cnes.total_estabelecimentos)} / ${formatInteger(cnes.total_ubs)}`
                  : "—"
              }
              meta={
                cnes
                  ? `${formatInteger(cnes.equipamentos_diagnostico)} equip. diagnóstico`
                  : "Sem CNES"
              }
              icon={Stethoscope}
              tone="neutral"
            />
          </section>

          {/* Bento 12 Colunas: Comparativo PMVG vs PNCP (7) + Contexto CMED/CNES (5) */}
          <section className="grid grid-cols-1 gap-3 lg:grid-cols-12">
            <div className="lg:col-span-7">
              {curve && Number(curve.amostras) > 0 && cmed ? (
                <PriceBulletChart
                  title={cmed.principio_ativo || `CATMAT ${data.codigo_catmat}`}
                  code={`CATMAT ${data.codigo_catmat}`}
                  min={curve.min_price}
                  p25={curve.p25}
                  p50={curve.median}
                  p75={curve.p75}
                  max={Math.max(curve.max_price, cmed.pmvg_teto)}
                  ceiling={cmed.pmvg_teto}
                  ceilingLabel="Teto PMVG"
                  userBid={curve.median}
                  benchmarkDeltaPct={data.folga_pmvg_pct ?? 0}
                  benchmarkLabel="folga PMVG"
                />
              ) : (
                <Card>
                  <CardContent className="py-8 text-[13px] text-text-secondary">
                    Sem curva PNCP + tabela CMED simultâneas para CATMAT{" "}
                    <span className="font-mono-num text-text-primary">{data.codigo_catmat}</span>.
                  </CardContent>
                </Card>
              )}
            </div>

            <Card className="lg:col-span-5">
              <CardHeader className="border-b border-border-default pb-3">
                <div className="flex items-center gap-2">
                  <Building2 size={15} strokeWidth={1.5} className="text-text-secondary" />
                  <CardTitle>Enquadramento Regulatório CMED</CardTitle>
                </div>
                {data.dentro_do_teto !== undefined ? (
                  <Badge variant={data.dentro_do_teto ? "positive" : "critical"}>
                    {data.dentro_do_teto ? "CONFORME PMVG" : "ACIMA DO TETO"}
                  </Badge>
                ) : null}
              </CardHeader>
              <CardContent className="flex flex-col gap-3 pt-4 text-[12px]">
                <div>
                  <span className="text-[11px] uppercase tracking-[0.05em] text-text-muted">
                    Princípio Ativo & Apresentação
                  </span>
                  <div className="mt-1 font-medium text-text-primary">
                    {cmed ? `${cmed.principio_ativo} — ${cmed.apresentacao}` : "Não localizado na CMED"}
                  </div>
                </div>
                <div className="rounded-md border border-border-default bg-canvas/70 p-3 text-text-secondary leading-relaxed">
                  Compras públicas de medicamentos aplicam obrigatoriamente o{" "}
                  <span className="text-text-primary font-medium">CAP (Coeficiente de Adequação de Preços)</span>{" "}
                  sobre o Preço Fábrica, definindo o teto <span className="font-mono-num text-text-primary">PMVG</span>.
                  Propostas acima desse teto são desclassificadas por lei.
                </div>
              </CardContent>
            </Card>
          </section>
        </>
      ) : null}
    </div>
  );
}
