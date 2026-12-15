"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  ArrowUpRight,
  CalendarClock,
  Landmark,
  RefreshCw,
  ShieldAlert,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { DomainTooltip } from "@/components/ui/domain-tooltip";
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
import { b2gApi, type ExpiringContractRow } from "@/lib/api";
import {
  formatBRL,
  formatCNPJ,
  formatCompactBRL,
  formatDateBR,
  formatInteger,
} from "@/lib/format";
import { cn } from "@/lib/utils";

const WINDOWS = [60, 90, 120] as const;
const UFS = ["", "PR", "SP", "SC", "RS", "MG"];

function daysRemaining(row: ExpiringContractRow): number {
  if (typeof row.dias_para_vencer === "number" && !Number.isNaN(row.dias_para_vencer)) {
    return row.dias_para_vencer;
  }
  const end = new Date(row.data_vigencia_fim.replace(" ", "T"));
  if (Number.isNaN(end.getTime())) return 0;
  return Math.max(0, Math.ceil((end.getTime() - Date.now()) / (1000 * 60 * 60 * 24)));
}

export function PreEditalRadar() {
  const [days, setDays] = useState<number>(120);
  const [uf, setUF] = useState<string>("");
  const [onlyCEIS, setOnlyCEIS] = useState<boolean>(false);

  const query = useQuery({
    queryKey: ["pre-edital", uf, days],
    queryFn: () => b2gApi.expiringContracts({ uf: uf || undefined, days }),
  });

  const allContracts = useMemo(() => query.data?.contracts ?? [], [query.data]);
  const ceisCount = useMemo(
    () => allContracts.filter((c) => c.contrato_orfao_ceis).length,
    [allContracts],
  );
  const filtered = useMemo(
    () => (onlyCEIS ? allContracts.filter((c) => c.contrato_orfao_ceis) : allContracts),
    [allContracts, onlyCEIS],
  );
  const totalVolume = useMemo(
    () => filtered.reduce((acc, c) => acc + (c.valor_global || 0), 0),
    [filtered],
  );

  return (
    <div className="flex flex-col gap-4">
      {/* Header + Controles */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
            <CalendarClock size={16} strokeWidth={1.5} className="text-warning" />
          </span>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
                Radar Pré-Edital & Contratos Órfãos CEIS
              </h1>
              <DomainTooltip term="PRE_EDITAL" />
              <DomainTooltip term="CEIS" />
            </div>
            <span className="font-mono-num text-[11px] text-text-muted">
              CONTRATOS VENCENDO ANTES DA PUBLICAÇÃO DO NOVO EDITAL
            </span>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {/* Janela 60 / 90 / 120d */}
          <div className="inline-flex rounded-md border border-border-default bg-surface p-0.5">
            {WINDOWS.map((w) => (
              <button
                key={w}
                type="button"
                onClick={() => setDays(w)}
                className={cn(
                  "h-7 rounded px-2.5 font-mono-num text-[12px] transition-colors cursor-pointer",
                  days === w
                    ? "bg-elevated font-medium text-text-primary"
                    : "text-text-secondary hover:text-text-primary",
                )}
              >
                {w}d
              </button>
            ))}
          </div>

          <select
            aria-label="Filtrar UF"
            value={uf}
            onChange={(e) => setUF(e.target.value)}
            className="h-8 rounded-md border border-border-default bg-canvas px-2.5 text-[12px] text-text-primary focus:border-action focus:outline-none"
          >
            {UFS.map((u) => (
              <option key={u || "ALL"} value={u}>
                {u ? `UF: ${u}` : "Brasil (Todas UFs)"}
              </option>
            ))}
          </select>

          <Button
            variant={onlyCEIS ? "critical" : "outline"}
            size="sm"
            onClick={() => setOnlyCEIS((v) => !v)}
          >
            <ShieldAlert size={13} strokeWidth={1.75} />
            Apenas Órfãos CEIS ({ceisCount})
          </Button>

          {query.data ? (
            <Badge variant="positive">
              <Activity size={11} strokeWidth={1.75} />
              {query.data.query_ms.toFixed(1)}ms
            </Badge>
          ) : null}
        </div>
      </div>

      {/* 3 KPIs Clicáveis */}
      <section className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <KPICard
          label={`Contratos Vencendo (${days}d)`}
          value={formatInteger(allContracts.length)}
          meta="Clique para ver todos"
          icon={CalendarClock}
          tone="warning"
          active={!onlyCEIS}
          onClick={() => setOnlyCEIS(false)}
        />
        <KPICard
          label="Volume Global em Renovação"
          value={formatCompactBRL(totalVolume)}
          title={formatBRL(totalVolume)}
          meta={`${filtered.length} contratos no recorte`}
          icon={Landmark}
          tone="action"
        />
        <KPICard
          label="Contratos Órfãos CEIS"
          value={formatInteger(ceisCount)}
          meta="Fornecedor atual impedido · clique p/ filtrar"
          icon={ShieldAlert}
          tone="critical"
          active={onlyCEIS}
          onClick={() => setOnlyCEIS((v) => !v)}
        />
      </section>

      {/* Tabela */}
      <Card>
        <CardHeader className="border-b border-border-default pb-3">
          <CardTitle>Carteira de Contratos na Janela de {days} dias</CardTitle>
          <Badge variant="neutral">{filtered.length} registros</Badge>
        </CardHeader>

        {query.isLoading ? (
          <CardContent className="flex flex-col gap-2.5 pt-4">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-9 w-full" />
            ))}
          </CardContent>
        ) : query.isError ? (
          <CardContent className="flex flex-col items-start gap-3 py-8">
            <div className="flex items-center gap-2 text-[13px] text-critical">
              <AlertTriangle size={15} strokeWidth={1.5} />
              <span>Falha ao consultar GET /api/v1/pre-edital/expiring.</span>
            </div>
            <Button variant="outline" size="sm" onClick={() => void query.refetch()}>
              <RefreshCw size={13} strokeWidth={1.5} />
              Tentar novamente
            </Button>
          </CardContent>
        ) : filtered.length === 0 ? (
          <CardContent className="flex flex-col items-start gap-3 py-8">
            <p className="text-[13px] text-text-secondary">
              Nenhum contrato encontrado para a janela de {days} dias
              {onlyCEIS ? " com filtro Órfão CEIS ativo" : ""}.
            </p>
            {onlyCEIS ? (
              <Button variant="outline" size="sm" onClick={() => setOnlyCEIS(false)}>
                Mostrar todos os contratos
              </Button>
            ) : null}
          </CardContent>
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead>Órgão Contratante</TableHead>
                <TableHead>Objeto & Incumbente</TableHead>
                <TableHead align="right">Valor Global</TableHead>
                <TableHead align="right">Liquidez</TableHead>
                <TableHead align="right">Vencimento</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((c) => {
                const rem = daysRemaining(c);
                return (
                  <TableRow key={c.numero_controle_contrato}>
                    <TableCell>
                      <div className="font-medium text-text-primary">
                        {c.orgao_razao_social}
                      </div>
                      <Link
                        href={`/fiscal/?ibge=${c.codigo_ibge}`}
                        className="inline-flex items-center gap-1 font-mono-num text-[11px] text-text-muted hover:text-action"
                      >
                        IBGE {c.codigo_ibge} · {c.uf}
                        <ArrowUpRight size={10} strokeWidth={1.5} />
                      </Link>
                    </TableCell>
                    <TableCell className="max-w-[400px]">
                      <div className="flex items-center gap-2">
                        <span className="truncate text-text-primary">{c.objeto}</span>
                        {c.contrato_orfao_ceis ? (
                          <Badge variant="critical">
                            <ShieldAlert size={11} strokeWidth={1.75} />
                            ÓRFÃO CEIS
                          </Badge>
                        ) : null}
                      </div>
                      <Link
                        href={`/competitors/?cnpj=${c.cnpj_fornecedor}`}
                        className="mt-0.5 inline-flex items-center gap-1 font-mono-num text-[11px] text-text-muted hover:text-action"
                      >
                        {c.razao_social_fornecedor} ({formatCNPJ(c.cnpj_fornecedor)})
                        <ArrowUpRight size={10} strokeWidth={1.5} />
                      </Link>
                    </TableCell>
                    <TableCell numeric>{formatBRL(c.valor_global)}</TableCell>
                    <TableCell numeric>
                      {c.score_fiscal > 0 ? (
                        <Badge
                          variant={
                            c.score_fiscal >= 75
                              ? "positive"
                              : c.score_fiscal >= 55
                                ? "action"
                                : "warning"
                          }
                        >
                          {c.score_fiscal.toFixed(1)} · {c.faixa_risco || "—"}
                        </Badge>
                      ) : (
                        <span className="text-text-muted">—</span>
                      )}
                    </TableCell>
                    <TableCell numeric>
                      <Badge variant={rem <= 60 ? "critical" : "warning"}>
                        {rem}d · {formatDateBR(c.data_vigencia_fim)}
                      </Badge>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}
      </Card>
    </div>
  );
}
