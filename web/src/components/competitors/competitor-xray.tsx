"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  ArrowLeft,
  ArrowRight,
  Award,
  Building2,
  CheckCircle2,
  Landmark,
  MapPin,
  RefreshCw,
  Search,
  ShieldAlert,
  Trophy,
  Users,
} from "lucide-react";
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
  formatCNPJ,
  formatCompactBRL,
  formatDateBR,
  formatInteger,
  normalizeCNPJ,
} from "@/lib/format";

const SAMPLE_CNPJS = [
  { cnpj: "33444555000103", label: "Saúde Sul (Exemplo CEIS)" },
  { cnpj: "11222333000181", label: "Farma Paulista (Regular)" },
];

function applyCNPJMask(raw: string): string {
  const d = normalizeCNPJ(raw);
  if (d.length <= 2) return d;
  if (d.length <= 5) return `${d.slice(0, 2)}.${d.slice(2)}`;
  if (d.length <= 8) return `${d.slice(0, 2)}.${d.slice(2, 5)}.${d.slice(5)}`;
  if (d.length <= 12) return `${d.slice(0, 2)}.${d.slice(2, 5)}.${d.slice(5, 8)}/${d.slice(8)}`;
  return `${d.slice(0, 2)}.${d.slice(2, 5)}.${d.slice(5, 8)}/${d.slice(8, 12)}-${d.slice(12)}`;
}

export function CompetitorXRay() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { workspace } = useWorkspace();
  const urlCNPJ = normalizeCNPJ(searchParams.get("cnpj") || "");
  const [inputCNPJ, setInputCNPJ] = useState(urlCNPJ ? applyCNPJMask(urlCNPJ) : "");

  useEffect(() => {
    setInputCNPJ(urlCNPJ ? applyCNPJMask(urlCNPJ) : "");
  }, [urlCNPJ]);

  const navigateCNPJ = useCallback(
    (cnpjDigits: string) => {
      const clean = normalizeCNPJ(cnpjDigits);
      if (!clean) {
        router.replace("/competitors/", { scroll: false });
        return;
      }
      if (clean.length !== 14) return;
      router.replace(`/competitors/?cnpj=${clean}`, { scroll: false });
    },
    [router],
  );

  const rankingsQuery = useQuery({
    queryKey: [
      "regional-rankings-competitors",
      workspace.uf,
      workspace.ibge_codes.join(","),
    ],
    queryFn: () =>
      b2gApi.regionalRankings({
        uf: workspace.uf,
        ibges: workspace.ibge_codes,
        limit: 15,
      }),
  });

  const rankedCompetitors = rankingsQuery.data?.top_competitors ?? [];

  const compQuery = useQuery({
    queryKey: ["competitor", urlCNPJ],
    queryFn: () => b2gApi.competitor(urlCNPJ),
    enabled: urlCNPJ.length === 14,
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    navigateCNPJ(inputCNPJ);
  };

  const data = compQuery.data;
  const perfil = data?.perfil_receita_ceis;
  const hist = data?.historico_pncp;

  return (
    <div className="flex flex-col gap-4">
      {/* Header + Busca CNPJ */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
            <Users size={16} strokeWidth={1.5} className="text-action" />
          </span>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
                Raio-X de Concorrentes · CNPJ & CEIS
              </h1>
              <DomainTooltip term="CEIS" />
            </div>
            <span className="font-mono-num text-[11px] text-text-muted">
              HISTÓRICO PNCP (CLICKHOUSE) + CADASTRO RECEITA & SANÇÕES CEIS (POSTGRES)
            </span>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="flex flex-wrap items-center gap-2">
          <div className="relative w-56">
            <Search
              size={14}
              strokeWidth={1.5}
              className="pointer-events-none absolute left-2.5 top-2 text-text-muted"
            />
            <Input
              value={inputCNPJ}
              onChange={(e) => setInputCNPJ(applyCNPJMask(e.target.value))}
              placeholder="00.000.000/0000-00"
              className="pl-8 font-mono-num"
            />
          </div>
          <Button
            type="submit"
            variant="primary"
            size="md"
            disabled={normalizeCNPJ(inputCNPJ).length !== 14}
          >
            Consultar CNPJ
          </Button>
          {data ? (
            <Badge variant="positive">
              <Activity size={11} strokeWidth={1.75} />
              {data.query_ms.toFixed(1)}ms
            </Badge>
          ) : null}
        </form>
      </div>

      {/* Atalhos rápidos / Voltar ao Ranking */}
      <div className="flex flex-wrap items-center gap-1.5 text-[12px]">
        {urlCNPJ.length === 14 ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => navigateCNPJ("")}
            className="h-6 px-2 text-[11px]"
          >
            <ArrowLeft size={12} strokeWidth={1.5} />
            Ranking de {workspace.region_name}
          </Button>
        ) : null}
        <span className="text-text-muted">
          {rankedCompetitors.length > 0 ? "Líderes da região:" : "Exemplos:"}
        </span>
        {(rankedCompetitors.length > 0
          ? rankedCompetitors.slice(0, 3).map((c) => ({
              cnpj: c.cnpj_vencedor,
              label: (c.razao_social || "Fornecedor").slice(0, 28),
            }))
          : SAMPLE_CNPJS
        ).map((ex) => (
          <button
            key={ex.cnpj}
            type="button"
            onClick={() => navigateCNPJ(ex.cnpj)}
            className={`h-6 rounded border px-2 font-mono-num text-[11px] transition-colors cursor-pointer ${
              urlCNPJ === ex.cnpj
                ? "border-action/50 bg-action/12 text-action"
                : "border-border-default bg-surface text-text-secondary hover:text-text-primary"
            }`}
          >
            {formatCNPJ(ex.cnpj)} · {ex.label}
          </button>
        ))}
      </div>

      {/* Estados: Descoberta Guiada (Ranking Real) ou Raio-X do CNPJ */}
      {urlCNPJ.length !== 14 ? (
        <Card>
          <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2 border-b border-border-default pb-3">
            <CardTitle className="flex items-center gap-2 text-[14px]">
              <Trophy size={15} strokeWidth={1.5} className="text-action" />
              Maiores Vencedores Homologados em {workspace.region_name}
            </CardTitle>
            {rankingsQuery.data ? (
              <Badge variant="neutral">
                {rankedCompetitors.length} empresas · {rankingsQuery.data.query_ms.toFixed(1)}ms
              </Badge>
            ) : null}
          </CardHeader>
          {rankingsQuery.isLoading ? (
            <CardContent className="flex flex-col gap-2 pt-4">
              {Array.from({ length: 6 }).map((_, i) => (
                <Skeleton key={i} className="h-10 w-full" />
              ))}
            </CardContent>
          ) : rankedCompetitors.length === 0 ? (
            <CardContent className="flex flex-col items-start gap-2.5 py-10">
              <span className="text-[13px] font-medium text-text-primary">
                Nenhum vencedor homologado listado ainda para {workspace.region_name}.
              </span>
              <p className="text-[12px] text-text-secondary">
                Informe um CNPJ de 14 dígitos acima para consultar diretamente Receita Federal, CEIS/CNEP e histórico PNCP.
              </p>
            </CardContent>
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-12">#</TableHead>
                    <TableHead>Fornecedor / CNPJ</TableHead>
                    <TableHead>Porte</TableHead>
                    <TableHead className="text-right">Itens Ganhos</TableHead>
                    <TableHead className="text-right">UFs</TableHead>
                    <TableHead className="text-right">Volume Homologado</TableHead>
                    <TableHead className="text-right">Ação</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rankedCompetitors.map((comp, idx) => (
                    <TableRow
                      key={comp.cnpj_vencedor}
                      onClick={() => navigateCNPJ(comp.cnpj_vencedor)}
                      className="cursor-pointer hover:bg-elevated/60"
                    >
                      <TableCell className="font-mono-num text-text-muted">
                        #{idx + 1}
                      </TableCell>
                      <TableCell className="max-w-[360px]">
                        <div className="truncate font-medium text-text-primary">
                          {comp.razao_social || "Fornecedor PNCP"}
                        </div>
                        <div className="font-mono-num text-[11px] text-text-muted">
                          {formatCNPJ(comp.cnpj_vencedor)}
                        </div>
                      </TableCell>
                      <TableCell>
                        <Badge variant={comp.is_me_epp ? "action" : "neutral"}>
                          {comp.is_me_epp ? "ME / EPP" : "Demais"}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-right font-mono-num text-text-secondary">
                        {formatInteger(Number(comp.itens_ganhos))}
                      </TableCell>
                      <TableCell className="text-right font-mono-num text-text-secondary">
                        {formatInteger(Number(comp.ufs_atuacao))}
                      </TableCell>
                      <TableCell className="text-right font-mono-num font-medium text-positive">
                        {formatCompactBRL(comp.valor_total)}
                      </TableCell>
                      <TableCell className="text-right">
                        <span className="inline-flex items-center gap-1 text-[11px] font-medium text-action">
                          Raio-X <ArrowRight size={12} strokeWidth={1.5} />
                        </span>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </Card>
      ) : compQuery.isLoading ? (
        <div className="flex flex-col gap-3">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <Skeleton key={i} className="h-24 w-full" />
            ))}
          </div>
          <Skeleton className="h-56 w-full" />
        </div>
      ) : compQuery.isError ? (
        <Card>
          <CardContent className="flex flex-col items-start gap-3 py-8">
            <div className="flex items-center gap-2 text-[13px] text-critical">
              <AlertTriangle size={15} strokeWidth={1.5} />
              <span>
                Falha ao consultar CNPJ {formatCNPJ(urlCNPJ)}:{" "}
                {compQuery.error instanceof Error ? compQuery.error.message : "erro"}
              </span>
            </div>
            <Button variant="outline" size="sm" onClick={() => void compQuery.refetch()}>
              <RefreshCw size={13} strokeWidth={1.5} />
              Tentar novamente
            </Button>
          </CardContent>
        </Card>
      ) : data && perfil && hist ? (
        <>
          {/* Banner Crítico CEIS/CNEP */}
          {perfil.tem_sancao ? (
            <div className="flex flex-col gap-2 rounded-md border border-critical/40 bg-critical/10 p-4">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 text-critical">
                  <ShieldAlert size={16} strokeWidth={1.75} />
                  <span className="text-sm font-semibold">
                    ALERTA CRÍTICO CEIS / CNEP — FORNECEDOR SANCIONADO
                  </span>
                </div>
                <Badge variant="critical">
                  {perfil.sancoes_ceis.length} sanção(ões) ativa(s)
                </Badge>
              </div>
              <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
                {perfil.sancoes_ceis.map((s, idx) => (
                  <div
                    key={idx}
                    className="rounded border border-critical/30 bg-canvas/80 p-2.5 text-[12px]"
                  >
                    <div className="font-medium text-text-primary">{s.tipo_sancao}</div>
                    <div className="mt-0.5 text-text-secondary">{s.orgao_sancionador}</div>
                    <div className="mt-1 font-mono-num text-[11px] text-text-muted">
                      Início: {formatDateBR(s.data_inicio)}
                      {s.data_fim ? ` · Fim: ${formatDateBR(s.data_fim)}` : " · Vigente"}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          ) : (
            <div className="flex items-center justify-between rounded-md border border-positive/30 bg-positive/8 px-4 py-2.5 text-[12px]">
              <span className="inline-flex items-center gap-2 text-positive font-medium">
                <CheckCircle2 size={14} strokeWidth={1.75} />
                Nenhuma sanção CEIS/CNEP registrada para {formatCNPJ(data.cnpj)}
              </span>
              <Badge variant="positive">REGULARIDADE CEIS OK</Badge>
            </div>
          )}

          {/* 4 KPIs PNCP */}
          <section className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <KPICard
              label="Volume Total Homologado"
              value={formatCompactBRL(hist.valor_total)}
              title={formatBRL(hist.valor_total)}
              meta="Histórico PNCP"
              icon={Landmark}
              tone="action"
            />
            <KPICard
              label="Itens Ganhos"
              value={formatInteger(Number(hist.itens_ganhos ?? 0))}
              meta="Lotes homologados"
              icon={Award}
              tone="positive"
            />
            <KPICard
              label="UFs de Atuação"
              value={formatInteger(Number(hist.ufs_atuacao ?? 0))}
              meta="Presença geográfica"
              icon={MapPin}
              tone="neutral"
            />
            <KPICard
              label="Porte / Benefício LC 123"
              value={perfil.cadastro?.porte || (hist.is_me_epp ? "ME/EPP" : "Demais")}
              meta={hist.is_me_epp ? "Possui preferência ME/EPP" : "Sem preferência ME/EPP"}
              icon={Building2}
              tone="warning"
            />
          </section>

          {/* Perfil Receita Federal */}
          <Card>
            <CardHeader className="border-b border-border-default pb-3">
              <div className="flex items-center gap-2">
                <Building2 size={15} strokeWidth={1.5} className="text-text-secondary" />
                <CardTitle>
                  {perfil.cadastro?.razao_social ||
                    hist.razao_social ||
                    "Fornecedor sem cadastro Receita carregado"}
                </CardTitle>
              </div>
              <Badge variant={perfil.found ? "positive" : "neutral"}>
                {perfil.found
                  ? perfil.cadastro?.situacao_cadastral || "ATIVA"
                  : "Somente PNCP"}
              </Badge>
            </CardHeader>
            <CardContent className="grid grid-cols-2 gap-4 pt-4 sm:grid-cols-4">
              <div>
                <span className="text-[11px] uppercase tracking-[0.05em] text-text-muted">
                  CNPJ
                </span>
                <div className="mt-1 font-mono-num text-[13px] text-text-primary">
                  {formatCNPJ(data.cnpj)}
                </div>
              </div>
              <div>
                <span className="text-[11px] uppercase tracking-[0.05em] text-text-muted">
                  Capital Social
                </span>
                <div className="mt-1 font-mono-num text-[13px] text-text-primary">
                  {perfil.cadastro ? formatBRL(perfil.cadastro.capital_social) : "—"}
                </div>
              </div>
              <div>
                <span className="text-[11px] uppercase tracking-[0.05em] text-text-muted">
                  CNAE Principal
                </span>
                <div className="mt-1 font-mono-num text-[13px] text-text-primary">
                  {perfil.cadastro?.cnae_principal || "—"}
                </div>
              </div>
              <div>
                <span className="text-[11px] uppercase tracking-[0.05em] text-text-muted">
                  Sede (UF / IBGE)
                </span>
                <div className="mt-1 font-mono-num text-[13px] text-text-primary">
                  {perfil.cadastro
                    ? `${perfil.cadastro.uf || "—"} · ${perfil.cadastro.codigo_ibge || "—"}`
                    : "—"}
                </div>
              </div>
            </CardContent>
          </Card>
        </>
      ) : null}
    </div>
  );
}
