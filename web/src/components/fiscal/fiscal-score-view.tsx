"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  Building2,
  Gauge,
  MapPin,
  RefreshCw,
  Search,
} from "lucide-react";
import { BenchmarkMatrix } from "@/components/analytics/benchmark-matrix";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { DomainTooltip } from "@/components/ui/domain-tooltip";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { b2gApi } from "@/lib/api";
import { formatInteger, formatPercent } from "@/lib/format";

const CAMPOS_GERAIS_IBGE = [
  { ibge: "4119905", name: "Ponta Grossa" },
  { ibge: "4104907", name: "Castro" },
  { ibge: "4104659", name: "Carambeí" },
  { ibge: "4127106", name: "Telêmaco Borba" },
  { ibge: "4117701", name: "Palmeira" },
  { ibge: "4112009", name: "Jaguariaíva" },
];

function riskBadge(faixa?: string) {
  const f = (faixa ?? "").toUpperCase();
  if (f.startsWith("A") || f === "BAIXO") return "positive" as const;
  if (f.startsWith("B") || f === "MODERADO") return "action" as const;
  if (f.startsWith("C") || f === "ATENCAO") return "warning" as const;
  return "critical" as const;
}

function barColor(score: number) {
  if (score >= 75) return "bg-positive";
  if (score >= 55) return "bg-action";
  if (score >= 40) return "bg-warning";
  return "bg-critical";
}

export function FiscalScoreView() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const urlIBGE = (searchParams.get("ibge") || "4119905").replace(/\D/g, "").slice(0, 7);
  const [inputIBGE, setInputIBGE] = useState(urlIBGE);

  useEffect(() => {
    setInputIBGE(urlIBGE);
  }, [urlIBGE]);

  const navigateIBGE = useCallback(
    (code: string) => {
      const clean = code.replace(/\D/g, "").slice(0, 7);
      if (clean.length !== 7) return;
      router.replace(`/fiscal/?ibge=${clean}`, { scroll: false });
    },
    [router],
  );

  const fiscalQuery = useQuery({
    queryKey: ["organ-fiscal", urlIBGE],
    queryFn: () => b2gApi.organFiscal(urlIBGE),
    enabled: urlIBGE.length === 7,
    retry: false,
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    navigateIBGE(inputIBGE);
  };

  const score = fiscalQuery.data?.score;

  return (
    <div className="flex flex-col gap-4">
      {/* Header + Busca IBGE */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
            <Building2 size={16} strokeWidth={1.5} className="text-positive" />
          </span>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
                Score de Liquidez Fiscal & Benchmarking
              </h1>
              <DomainTooltip term="LIQUIDEZ_FISCAL" />
            </div>
            <span className="font-mono-num text-[11px] text-text-muted">
              SICONFI + CAPAG + IBGE · RISCO DE ATRASO DO PAGADOR PÚBLICO
            </span>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="flex flex-wrap items-center gap-2">
          <div className="relative w-44">
            <Search
              size={14}
              strokeWidth={1.5}
              className="pointer-events-none absolute left-2.5 top-2 text-text-muted"
            />
            <Input
              value={inputIBGE}
              onChange={(e) => setInputIBGE(e.target.value.replace(/\D/g, "").slice(0, 7))}
              placeholder="IBGE 7 dígitos"
              className="pl-8 font-mono-num"
            />
          </div>
          <Button type="submit" variant="primary" size="md" disabled={inputIBGE.length !== 7}>
            Consultar IBGE
          </Button>
          {fiscalQuery.data ? (
            <Badge variant="positive">
              <Activity size={11} strokeWidth={1.75} />
              {fiscalQuery.data.query_ms.toFixed(1)}ms
            </Badge>
          ) : null}
        </form>
      </div>

      {/* Atalhos Campos Gerais */}
      <div className="flex flex-wrap items-center gap-1.5">
        <MapPin size={13} strokeWidth={1.5} className="text-text-muted" />
        {CAMPOS_GERAIS_IBGE.map((city) => (
          <button
            key={city.ibge}
            type="button"
            onClick={() => navigateIBGE(city.ibge)}
            className={`h-7 rounded-md border px-2.5 text-[12px] transition-colors cursor-pointer ${
              urlIBGE === city.ibge
                ? "border-action/50 bg-action/12 font-medium text-action"
                : "border-border-default bg-surface text-text-secondary hover:text-text-primary"
            }`}
          >
            {city.name}
          </button>
        ))}
      </div>

      {/* Bento 12 Colunas: Score Detalhado (7) + Benchmarking Regional (5) */}
      <section className="grid grid-cols-1 gap-3 lg:grid-cols-12">
        <div className="lg:col-span-7">
          {fiscalQuery.isLoading ? (
            <Skeleton className="h-72 w-full" />
          ) : fiscalQuery.isError ? (
            <Card>
              <CardContent className="flex flex-col items-start gap-3 py-8">
                <div className="flex items-center gap-2 text-[13px] text-critical">
                  <AlertTriangle size={15} strokeWidth={1.5} />
                  <span>
                    Score fiscal indisponível para IBGE {urlIBGE}.
                  </span>
                </div>
                <Button variant="outline" size="sm" onClick={() => void fiscalQuery.refetch()}>
                  <RefreshCw size={13} strokeWidth={1.5} />
                  Tentar novamente
                </Button>
              </CardContent>
            </Card>
          ) : score ? (
            <Card>
              <CardHeader className="border-b border-border-default pb-3">
                <div className="flex items-center gap-2">
                  <Gauge size={16} strokeWidth={1.5} className="text-positive" />
                  <CardTitle>
                    {score.municipio_nome} ({score.uf})
                  </CardTitle>
                  <span className="font-mono-num text-[11px] text-text-muted">
                    IBGE {score.codigo_ibge}
                  </span>
                </div>
                <Badge variant={riskBadge(score.faixa_risco)}>
                  Faixa {score.faixa_risco} · CAPAG {score.capag_nota || "—"}
                </Badge>
              </CardHeader>

              <CardContent className="flex flex-col gap-5 pt-4">
                {/* Score Principal 0-100 */}
                <div>
                  <div className="flex items-baseline justify-between">
                    <span className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-secondary">
                      Índice Determinístico de Liquidez ({score.formula_version || "v1.0"})
                    </span>
                    <span className="font-mono-num text-3xl font-semibold text-text-primary">
                      {score.score.toFixed(1)}
                      <span className="text-sm font-normal text-text-muted"> / 100</span>
                    </span>
                  </div>
                  <div className="mt-2.5 h-2.5 w-full overflow-hidden rounded-full bg-subtle">
                    <div
                      className={`h-full rounded-full ${barColor(score.score)}`}
                      style={{ width: `${Math.max(4, Math.min(100, score.score))}%` }}
                    />
                  </div>
                </div>

                {/* Pilares Fiscais */}
                <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                  <div className="rounded-md border border-border-default bg-canvas/70 p-3">
                    <div className="flex items-center justify-between text-[10px] uppercase tracking-[0.04em] text-text-muted">
                      <span>CAPAG</span>
                      <DomainTooltip term="CAPAG" />
                    </div>
                    <div className="mt-1 font-mono-num text-lg font-semibold text-text-primary">
                      {score.capag_nota || "—"}
                    </div>
                  </div>
                  <div className="rounded-md border border-border-default bg-canvas/70 p-3">
                    <div className="flex items-center justify-between text-[10px] uppercase tracking-[0.04em] text-text-muted">
                      <span>RAP / RCL</span>
                      <DomainTooltip term="RAP_RCL" />
                    </div>
                    <div className="mt-1 font-mono-num text-lg font-semibold text-text-primary">
                      {score.rap_sobre_rcl_pct !== undefined
                        ? formatPercent(score.rap_sobre_rcl_pct)
                        : "—"}
                    </div>
                  </div>
                  <div className="rounded-md border border-border-default bg-canvas/70 p-3">
                    <span className="text-[10px] uppercase tracking-[0.04em] text-text-muted">
                      Cobertura Caixa
                    </span>
                    <div className="mt-1 font-mono-num text-lg font-semibold text-text-primary">
                      {score.cobertura_caixa !== undefined
                        ? `${score.cobertura_caixa.toFixed(2)}x`
                        : "—"}
                    </div>
                  </div>
                  <div className="rounded-md border border-border-default bg-canvas/70 p-3">
                    <span className="text-[10px] uppercase tracking-[0.04em] text-text-muted">
                      Desp. Pessoal
                    </span>
                    <div className="mt-1 font-mono-num text-lg font-semibold text-text-primary">
                      {score.despesa_pessoal_pct !== undefined
                        ? formatPercent(score.despesa_pessoal_pct)
                        : "—"}
                    </div>
                  </div>
                </div>

                <div className="flex items-center justify-between border-t border-border-default pt-3 font-mono-num text-[11px] text-text-muted">
                  <span>
                    Exercício: {score.exercicio || "—"} · Período: {score.periodo || "—"}
                  </span>
                  <span>
                    População IBGE: {formatInteger(Number(score.populacao ?? 0))} hab.
                  </span>
                </div>
              </CardContent>
            </Card>
          ) : null}
        </div>

        <div className="lg:col-span-5">
          <BenchmarkMatrix />
        </div>
      </section>
    </div>
  );
}
