"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowRight, Lock, RefreshCw } from "lucide-react";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Skeleton } from "@/components/ui/skeleton";
import {
  b2gApi,
  type DecisionStatus,
  type RegionalTenderRow,
  type TenderDecisionRecord,
} from "@/lib/api";
import { formatBRL, formatDateBR, formatInteger, formatPercent } from "@/lib/format";
import { cn } from "@/lib/utils";

type StatusFilter = "all" | DecisionStatus;

const STATUS_META: Record<
  DecisionStatus,
  {
    label: string;
    bg: string;
    text: string;
    nextStatus?: DecisionStatus;
    nextLabel?: string;
  }
> = {
  bidding: {
    label: "Em disputa",
    bg: "bg-[#BBD4EA]",
    text: "text-[#0B0C0C]",
    nextStatus: "won",
    nextLabel: "Marcar ganho",
  },
  watching: {
    label: "Acompanhando",
    bg: "bg-[#FFF7BF]",
    text: "text-[#625100]",
    nextStatus: "bidding",
    nextLabel: "Mover p/ Em disputa",
  },
  won: {
    label: "Ganho",
    bg: "bg-[#CCE2D8]",
    text: "text-[#005A30]",
  },
  discarded: {
    label: "Descartado",
    bg: "bg-[#FADBD8]",
    text: "text-[#9E1C28]",
    nextStatus: "watching",
    nextLabel: "Reabrir",
  },
};

export function DecisionPipeline() {
  const { user, hasRole } = useAuth();
  const { workspace } = useWorkspace();
  const queryClient = useQueryClient();
  const canEdit = hasRole("analyst", "admin");
  const tenantId = user?.tenant_id ?? "";
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all");

  const decisionsQuery = useQuery({
    queryKey: ["tenant-decisions", tenantId],
    queryFn: () => b2gApi.listDecisions(tenantId),
    enabled: Boolean(tenantId),
  });

  const tendersQuery = useQuery({
    queryKey: ["pipeline-tenders", workspace.uf, workspace.ibge_codes.join(",")],
    queryFn: () =>
      b2gApi.regionTenders({
        uf: workspace.uf,
        ibges: workspace.ibge_codes,
        limit: 100,
      }),
  });

  const tenderMap = useMemo(() => {
    const m = new Map<string, RegionalTenderRow>();
    for (const t of tendersQuery.data?.tenders ?? []) {
      m.set(t.numero_controle_pncp, t);
    }
    return m;
  }, [tendersQuery.data]);

  const moveMutation = useMutation({
    mutationFn: ({
      rec,
      newStatus,
    }: {
      rec: TenderDecisionRecord;
      newStatus: DecisionStatus;
    }) =>
      b2gApi.putDecision(tenantId, {
        numero_controle_pncp: rec.numero_controle_pncp,
        status: newStatus,
        target_bid_value: rec.target_bid_value,
        notes: rec.notes,
        simulation: rec.simulation,
        checklist: rec.checklist,
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: ["tenant-decisions", tenantId],
      });
    },
  });

  const decisions = useMemo(
    () => decisionsQuery.data?.decisions ?? [],
    [decisionsQuery.data],
  );

  const counts = useMemo(() => {
    const c = { all: decisions.length, bidding: 0, watching: 0, won: 0, discarded: 0 };
    for (const d of decisions) {
      if (d.status in c) {
        c[d.status] += 1;
      }
    }
    return c;
  }, [decisions]);

  const activeVolume = useMemo(() => {
    let sum = 0;
    for (const d of decisions) {
      if (d.status === "discarded") continue;
      const t = tenderMap.get(d.numero_controle_pncp);
      const val =
        d.simulation?.bid_total && d.simulation.bid_total > 0
          ? d.simulation.bid_total
          : d.target_bid_value > 0
            ? d.target_bid_value
            : (t?.valor_total_estimado ?? 0);
      sum += val;
    }
    return sum;
  }, [decisions, tenderMap]);

  const filteredDecisions = useMemo(() => {
    if (statusFilter === "all") return decisions;
    return decisions.filter((d) => d.status === statusFilter);
  }, [decisions, statusFilter]);

  return (
    <div className="space-y-6">
      {/* Cabeçalho Light Editorial */}
      <header className="flex flex-wrap items-end justify-between gap-4 border-b border-[#CECECE] pb-5">
        <div className="space-y-1.5">
          <h1 className="text-[34px] font-bold leading-tight tracking-tight text-[#0B0C0C] md:text-[42px]">
            Meu Funil
          </h1>
          <p className="text-[15px] text-[#484949]">
            Oportunidades salvas com itens selecionados, lance simulado e margem estimada em {workspace.uf}.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          {!canEdit ? (
            <span className="inline-flex items-center gap-1.5 border border-[#CECECE] bg-[#F3F3F3] px-3 py-2 text-[12px] font-semibold text-[#505A5F]">
              <Lock size={12} strokeWidth={1.75} />
              Somente leitura
            </span>
          ) : null}

          <button
            type="button"
            onClick={() => void decisionsQuery.refetch()}
            className="inline-flex items-center gap-1.5 border border-[#CECECE] bg-white px-3.5 py-2 text-[13px] font-semibold text-[#0B0C0C] hover:border-[#0B0C0C] hover:bg-[#F3F3F3] cursor-pointer"
          >
            <RefreshCw
              size={13}
              strokeWidth={1.75}
              className={decisionsQuery.isFetching ? "animate-spin" : undefined}
            />
            <span>Atualizar</span>
          </button>

          <Link
            href="/"
            className="inline-flex items-center gap-1.5 bg-[#00703C] px-4 py-2 text-[13px] font-semibold text-white transition-colors hover:bg-[#005A30]"
          >
            <span>Explorar oportunidades</span>
            <ArrowRight size={14} strokeWidth={2} />
          </Link>
        </div>
      </header>

      {/* Resumo 4 blocos */}
      <section className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <div className="border border-[#8EB8DC] bg-[#F4F8FB] p-4">
          <div className="text-[11px] font-semibold uppercase tracking-wide text-[#1A65A6]">
            VOLUME ATIVO SIMULADO
          </div>
          <div className="mt-1.5 font-mono-num text-[22px] font-bold text-[#0B0C0C]">
            {formatBRL(activeVolume)}
          </div>
          <div className="mt-1 text-[12px] text-[#484949]">
            {counts.all - counts.discarded} editais ativos
          </div>
        </div>

        <div className="border border-[#CECECE] bg-white p-4">
          <div className="text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
            EM DISPUTA
          </div>
          <div className="mt-1.5 font-mono-num text-[22px] font-bold text-[#0B0C0C]">
            {formatInteger(counts.bidding)}
          </div>
          <div className="mt-1 text-[12px] text-[#484949]">
            Com lance e itens definidos
          </div>
        </div>

        <div className="border border-[#CECECE] bg-white p-4">
          <div className="text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
            ACOMPANHANDO
          </div>
          <div className="mt-1.5 font-mono-num text-[22px] font-bold text-[#0B0C0C]">
            {formatInteger(counts.watching)}
          </div>
          <div className="mt-1 text-[12px] text-[#484949]">
            Em validação operacional
          </div>
        </div>

        <div className="border border-[#CECECE] bg-white p-4">
          <div className="text-[11px] font-semibold uppercase tracking-wide text-[#505A5F]">
            GANHOS / DESCARTADOS
          </div>
          <div className="mt-1.5 font-mono-num text-[22px] font-bold text-[#005A30]">
            {formatInteger(counts.won)}{" "}
            <span className="text-[15px] font-normal text-[#505A5F]">
              / {formatInteger(counts.discarded)}
            </span>
          </div>
          <div className="mt-1 text-[12px] text-[#484949]">
            Homologados vs. arquivados
          </div>
        </div>
      </section>

      {/* Chips de filtro de status */}
      <div className="flex flex-wrap items-center gap-2">
        {(
          [
            { id: "all" as const, label: `Todos (${counts.all})` },
            { id: "bidding" as const, label: `Em disputa (${counts.bidding})` },
            { id: "watching" as const, label: `Acompanhando (${counts.watching})` },
            { id: "won" as const, label: `Ganho (${counts.won})` },
            { id: "discarded" as const, label: `Descartado (${counts.discarded})` },
          ] as const
        ).map((tab) => {
          const active = statusFilter === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              onClick={() => setStatusFilter(tab.id)}
              className={cn(
                "inline-flex items-center border px-3.5 py-1.5 text-[13px] transition-colors cursor-pointer",
                active
                  ? "border-[#1D70B8] bg-[#1D70B8] font-semibold text-white"
                  : "border-[#CECECE] bg-[#F3F3F3] font-medium text-[#0B0C0C] hover:border-[#0B0C0C]",
              )}
            >
              {tab.label}
            </button>
          );
        })}
      </div>

      {/* Lista / Tabela Light Editorial */}
      <section className="border-t border-b border-[#CECECE] bg-white">
        {decisionsQuery.isLoading ? (
          <div className="divide-y divide-[#CECECE]">
            {Array.from({ length: 5 }).map((_, i) => (
              <div key={i} className="flex items-center justify-between gap-4 px-4 py-4">
                <div className="flex-1 space-y-2">
                  <Skeleton className="h-4 w-3/4" />
                  <Skeleton className="h-3 w-1/2" />
                </div>
                <Skeleton className="h-6 w-24" />
                <Skeleton className="h-5 w-28" />
                <Skeleton className="h-5 w-24" />
              </div>
            ))}
          </div>
        ) : filteredDecisions.length === 0 ? (
          <div className="flex flex-col items-start gap-3 p-6">
            <p className="text-[14px] font-medium text-[#0B0C0C]">
              Nenhum edital salvo nesta etapa do funil.
            </p>
            <p className="text-[13px] text-[#484949]">
              Abra uma oportunidade no Raio-X por Item, selecione os itens que consegue fornecer e salve no seu Funil.
            </p>
            <Link
              href="/"
              className="inline-flex items-center border border-[#0B0C0C] bg-white px-4 py-2 text-[13px] font-semibold text-[#0B0C0C] hover:bg-[#F3F3F3]"
            >
              Ver oportunidades abertas
            </Link>
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-left">
              <thead>
                <tr className="border-b border-[#CECECE] bg-[#F3F3F3]">
                  <th className="px-4 py-3 text-[12px] font-semibold uppercase tracking-wider text-[#505A5F]">
                    EDITAL / ÓRGÃO
                  </th>
                  <th className="px-4 py-3 text-[12px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                    STATUS
                  </th>
                  <th className="px-4 py-3 text-right text-[12px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                    ITENS
                  </th>
                  <th className="px-4 py-3 text-right text-[12px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                    LANCE TOTAL
                  </th>
                  <th className="px-4 py-3 text-right text-[12px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                    MARGEM EST.
                  </th>
                  <th className="px-4 py-3 text-right text-[12px] font-semibold uppercase tracking-wider text-[#505A5F] whitespace-nowrap">
                    AÇÃO
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#CECECE]">
                {filteredDecisions.map((rec) => {
                  const tender = tenderMap.get(rec.numero_controle_pncp);
                  const meta = STATUS_META[rec.status] ?? STATUS_META.watching;
                  const selectedCount =
                    rec.simulation?.selected_item_numbers?.length ??
                    rec.simulation?.items?.length ??
                    0;
                  const bidTotal =
                    rec.simulation?.bid_total && rec.simulation.bid_total > 0
                      ? rec.simulation.bid_total
                      : rec.target_bid_value;
                  const marginPct = rec.simulation?.margin_pct;
                  const raioxHref = `/analyze/?id=${encodeURIComponent(rec.numero_controle_pncp)}`;

                  return (
                    <tr
                      key={rec.numero_controle_pncp}
                      className="bg-white transition-colors hover:bg-[#F4F8FB]"
                    >
                      <td className="px-4 py-4 align-top">
                        <Link
                          href={raioxHref}
                          className="line-clamp-2 text-[14px] font-bold leading-snug text-[#0B0C0C] hover:text-[#1A65A6]"
                        >
                          {tender?.objeto_compra || rec.numero_controle_pncp}
                        </Link>
                        <div className="mt-1 text-[13px] text-[#484949]">
                          {tender
                            ? `${tender.orgao_razao_social} · ${tender.uf}`
                            : `PNCP ${rec.numero_controle_pncp}`}{" "}
                          · Atualizado em {formatDateBR(rec.updated_at)}
                        </div>
                        {rec.notes ? (
                          <p className="mt-1.5 border-l-2 border-[#CECECE] pl-2.5 text-[12px] text-[#505A5F]">
                            {rec.notes}
                          </p>
                        ) : null}
                      </td>

                      <td className="px-4 py-4 align-top whitespace-nowrap">
                        <span
                          className={cn(
                            "inline-flex items-center px-2.5 py-1 text-[12px] font-semibold",
                            meta.bg,
                            meta.text,
                          )}
                        >
                          {meta.label}
                        </span>
                      </td>

                      <td className="px-4 py-4 text-right align-top font-mono-num text-[13px] font-semibold text-[#0B0C0C] whitespace-nowrap">
                        {selectedCount > 0
                          ? `${selectedCount} ${selectedCount === 1 ? "item" : "itens"}`
                          : "—"}
                      </td>

                      <td className="px-4 py-4 text-right align-top font-mono-num text-[14px] font-bold text-[#0B0C0C] whitespace-nowrap">
                        {bidTotal > 0 ? formatBRL(bidTotal) : "—"}
                      </td>

                      <td className="px-4 py-4 text-right align-top font-mono-num text-[13px] font-bold whitespace-nowrap">
                        {marginPct !== undefined && marginPct !== null ? (
                          <span
                            className={
                              marginPct >= 0
                                ? "text-[#005A30]"
                                : "text-[#9E1C28]"
                            }
                          >
                            {formatPercent(marginPct)}
                          </span>
                        ) : (
                          <span className="font-normal text-[#505A5F]">—</span>
                        )}
                      </td>

                      <td className="px-4 py-4 text-right align-top whitespace-nowrap">
                        <div className="flex flex-col items-end gap-2">
                          <Link
                            href={raioxHref}
                            className="text-[13px] font-semibold text-[#1A65A6] underline underline-offset-4 hover:text-[#0B0C0C]"
                          >
                            Abrir Raio-X →
                          </Link>

                          {canEdit && meta.nextStatus ? (
                            <button
                              type="button"
                              disabled={moveMutation.isPending}
                              onClick={() =>
                                moveMutation.mutate({
                                  rec,
                                  newStatus: meta.nextStatus!,
                                })
                              }
                              className="border border-[#CECECE] bg-white px-2.5 py-1 text-[11px] font-semibold text-[#484949] hover:border-[#0B0C0C] hover:text-[#0B0C0C] disabled:opacity-50 cursor-pointer"
                            >
                              {meta.nextLabel}
                            </button>
                          ) : null}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
