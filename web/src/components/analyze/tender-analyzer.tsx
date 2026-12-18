"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ArrowLeft, ArrowRight } from "lucide-react";
import { RaioxView } from "@/components/analyze/raiox-view";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Skeleton } from "@/components/ui/skeleton";
import {
  b2gApi,
  type DecisionChecklistItem,
  type DecisionSimulationPayload,
  type DecisionStatus,
  type EditalAuditResult,
  type ListDecisionsResponse,
  type TenderDecisionRecord,
} from "@/lib/api";
import { formatBRL } from "@/lib/format";

function upsertDecisionInCache(
  prev: ListDecisionsResponse | undefined,
  saved: TenderDecisionRecord,
): ListDecisionsResponse | undefined {
  if (!prev) return prev;
  const exists = prev.decisions.some(
    (d) => d.numero_controle_pncp === saved.numero_controle_pncp,
  );
  const decisions = exists
    ? prev.decisions.map((d) =>
        d.numero_controle_pncp === saved.numero_controle_pncp ? saved : d,
      )
    : [saved, ...prev.decisions];
  return {
    ...prev,
    count: decisions.length,
    decisions,
  };
}

export function TenderAnalyzer() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const { user, hasRole } = useAuth();
  const { workspace } = useWorkspace();
  const canEdit = hasRole("analyst", "admin");

  const tenderId = (searchParams.get("id") || "").trim();

  const [manualAuditLoading, setManualAuditLoading] = useState(false);
  const [manualAuditError, setManualAuditError] = useState<string | null>(null);
  const [saveFeedback, setSaveFeedback] = useState<{
    type: "ok" | "err";
    text: string;
  } | null>(null);
  const auditSeqRef = useRef(0);
  const itemsPopulatedRef = useRef<string>("");

  const dossierQuery = useQuery({
    queryKey: ["tender-dossier", tenderId],
    queryFn: () => b2gApi.tenderDossier(tenderId),
    enabled: Boolean(tenderId),
    retry: false,
  });

  const auditQuery = useQuery({
    queryKey: ["tender-audit", tenderId],
    queryFn: () => b2gApi.tenderAudit(tenderId, false),
    enabled: Boolean(tenderId),
    staleTime: 5 * 60_000,
    retry: false,
  });

  const fallbackListQuery = useQuery({
    queryKey: ["analyze-picker", workspace.uf, workspace.ibge_codes.join(",")],
    queryFn: () =>
      b2gApi.regionTenders({
        uf: workspace.uf,
        ibges: workspace.ibge_codes,
        limit: 12,
      }),
    enabled: !tenderId,
  });

  const decisionsQuery = useQuery({
    queryKey: ["tenant-decisions", user?.tenant_id ?? ""],
    queryFn: () => b2gApi.listDecisions(user!.tenant_id),
    enabled: Boolean(user?.tenant_id),
  });

  const existingDecision = useMemo(
    () =>
      (decisionsQuery.data?.decisions ?? []).find(
        (d) => d.numero_controle_pncp === tenderId,
      ),
    [decisionsQuery.data, tenderId],
  );

  useEffect(() => {
    auditSeqRef.current += 1;
    itemsPopulatedRef.current = "";
    setManualAuditLoading(false);
    setManualAuditError(null);
    setSaveFeedback(null);
  }, [tenderId]);

  useEffect(() => {
    const audit = auditQuery.data;
    const dossier = dossierQuery.data;
    if (
      tenderId &&
      audit?.items_populated &&
      audit.items_populated > 0 &&
      dossier &&
      dossier.items.length === 0 &&
      itemsPopulatedRef.current !== tenderId
    ) {
      itemsPopulatedRef.current = tenderId;
      void queryClient.invalidateQueries({
        queryKey: ["tender-dossier", tenderId],
      });
    }
  }, [tenderId, auditQuery.data, dossierQuery.data, queryClient]);

  const handleRunAudit = useCallback(
    async (refresh: boolean) => {
      if (!tenderId) return;
      const seq = ++auditSeqRef.current;
      setManualAuditLoading(true);
      setManualAuditError(null);

      try {
        const res: EditalAuditResult = await b2gApi.tenderAudit(
          tenderId,
          refresh,
        );
        if (seq !== auditSeqRef.current) return;
        queryClient.setQueryData(["tender-audit", tenderId], res);
        await queryClient.invalidateQueries({
          queryKey: ["tender-dossier", tenderId],
        });
      } catch (err) {
        if (seq !== auditSeqRef.current) return;
        setManualAuditError(
          err instanceof Error && err.message
            ? err.message
            : "Não foi possível ler o documento do edital no PNCP.",
        );
      } finally {
        if (seq === auditSeqRef.current) {
          setManualAuditLoading(false);
        }
      }
    },
    [tenderId, queryClient],
  );

  const saveDecisionMutation = useMutation({
    mutationFn: (payload: {
      status: DecisionStatus;
      targetBidValue: number;
      simulation: DecisionSimulationPayload;
      checklist: DecisionChecklistItem[];
    }) => {
      const tenantId = user?.tenant_id ?? "";
      return b2gApi.putDecision(tenantId, {
        numero_controle_pncp: tenderId,
        status: payload.status,
        target_bid_value: payload.targetBidValue,
        notes: existingDecision?.notes ?? "",
        simulation: payload.simulation,
        checklist: payload.checklist,
      });
    },
    onSuccess: (saved) => {
      if (user?.tenant_id) {
        const key = ["tenant-decisions", user.tenant_id];
        queryClient.setQueryData<ListDecisionsResponse>(key, (prev) =>
          upsertDecisionInCache(prev, saved),
        );
        void queryClient.invalidateQueries({ queryKey: key });
      }
      const itemCount =
        saved.simulation?.selected_item_numbers?.length ??
        saved.simulation?.items?.length ??
        0;
      setSaveFeedback({
        type: "ok",
        text:
          saved.status === "discarded"
            ? "Edital marcado como descartado."
            : `Salvo no seu Funil (${itemCount} ${itemCount === 1 ? "item" : "itens"}).`,
      });
    },
    onError: (err) => {
      setSaveFeedback({
        type: "err",
        text:
          err instanceof Error && err.message
            ? err.message
            : "Não foi possível salvar no Funil.",
      });
    },
  });

  // Se aberto sem ?id=, exibe seletor editorial de oportunidades
  if (!tenderId) {
    const candidates = fallbackListQuery.data?.tenders ?? [];
    return (
      <div className="space-y-6 pb-12">
        <header className="flex flex-wrap items-end justify-between gap-4 border-b border-[#CECECE] pb-5">
          <div className="space-y-1.5">
            <div className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6]">
              RAIO-X POR ITEM · {workspace.uf}
            </div>
            <h1 className="text-[32px] font-bold leading-tight tracking-tight text-[#0B0C0C] md:text-[40px]">
              Escolha uma oportunidade para abrir
            </h1>
            <p className="text-[15px] text-[#484949]">
              Selecione uma compra pública abaixo para escolher itens, simular margem e salvar no funil.
            </p>
          </div>
          <Link
            href="/"
            className="inline-flex items-center gap-1.5 border border-[#0B0C0C] bg-white px-4 py-2 text-[13px] font-semibold text-[#0B0C0C] hover:bg-[#F3F3F3]"
          >
            <ArrowLeft size={14} strokeWidth={1.75} />
            <span>Voltar às oportunidades</span>
          </Link>
        </header>

        <section className="border border-[#CECECE] bg-white">
          <div className="border-b border-[#CECECE] bg-[#F3F3F3] px-4 py-3 text-[12px] font-semibold uppercase tracking-wider text-[#505A5F]">
            Principais oportunidades em {workspace.region_name}
          </div>

          {fallbackListQuery.isLoading ? (
            <div className="space-y-3 p-4">
              {Array.from({ length: 5 }).map((_, i) => (
                <Skeleton key={i} className="h-12 w-full" />
              ))}
            </div>
          ) : candidates.length === 0 ? (
            <div className="p-6 text-[14px] text-[#484949]">
              Nenhuma oportunidade encontrada para esta região. Volte para Oportunidades para ajustar os filtros.
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-left">
                <thead>
                  <tr className="border-b border-[#CECECE] bg-[#F3F3F3]">
                    <th className="px-4 py-3 text-[11px] font-semibold uppercase tracking-wider text-[#505A5F]">
                      Órgão / Município
                    </th>
                    <th className="px-4 py-3 text-[11px] font-semibold uppercase tracking-wider text-[#505A5F]">
                      Objeto
                    </th>
                    <th className="px-4 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F]">
                      Valor estimado
                    </th>
                    <th className="px-4 py-3 text-right text-[11px] font-semibold uppercase tracking-wider text-[#505A5F]">
                      Ação
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#CECECE]">
                  {candidates.map((row) => (
                    <tr
                      key={row.numero_controle_pncp}
                      onClick={() =>
                        router.push(
                          `/analyze/?id=${encodeURIComponent(row.numero_controle_pncp)}`,
                        )
                      }
                      className="cursor-pointer bg-white transition-colors hover:bg-[#F4F8FB]"
                    >
                      <td className="px-4 py-3.5 align-top">
                        <div className="text-[13px] font-semibold text-[#0B0C0C]">
                          {row.orgao_razao_social}
                        </div>
                        <div className="mt-0.5 text-[12px] text-[#484949]">
                          {row.municipio_nome || row.uf} · {row.uf}
                        </div>
                      </td>
                      <td className="max-w-[440px] px-4 py-3.5 align-top">
                        <div className="line-clamp-2 text-[13px] text-[#0B0C0C]">
                          {row.objeto_compra}
                        </div>
                      </td>
                      <td className="px-4 py-3.5 text-right align-top font-mono-num text-[13px] font-semibold text-[#0B0C0C] whitespace-nowrap">
                        {formatBRL(row.valor_total_estimado)}
                      </td>
                      <td className="px-4 py-3.5 text-right align-top whitespace-nowrap">
                        <span className="inline-flex items-center gap-1 text-[13px] font-semibold text-[#1A65A6]">
                          <span>Ver itens</span>
                          <ArrowRight size={13} strokeWidth={1.75} />
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </div>
    );
  }

  if (dossierQuery.isLoading) {
    return (
      <div className="space-y-6 pb-24">
        <div className="space-y-3 border-b border-[#CECECE] pb-5">
          <Skeleton className="h-4 w-72" />
          <Skeleton className="h-10 w-3/4" />
          <Skeleton className="h-5 w-full max-w-2xl" />
          <div className="flex gap-2">
            <Skeleton className="h-7 w-40" />
            <Skeleton className="h-7 w-32" />
            <Skeleton className="h-7 w-36" />
            <Skeleton className="h-7 w-44" />
          </div>
        </div>
        <div className="grid grid-cols-1 gap-8 lg:grid-cols-12">
          <div className="space-y-4 lg:col-span-8">
            <Skeleton className="h-40 w-full" />
            <Skeleton className="h-40 w-full" />
            <Skeleton className="h-64 w-full" />
          </div>
          <div className="space-y-4 lg:col-span-4">
            <Skeleton className="h-60 w-full" />
            <Skeleton className="h-48 w-full" />
          </div>
        </div>
      </div>
    );
  }

  if (dossierQuery.isError || !dossierQuery.data) {
    return (
      <section className="border border-[#CECECE] bg-white p-6">
        <div className="flex items-center gap-2 text-[14px] font-semibold text-[#9E1C28]">
          <AlertTriangle size={16} strokeWidth={1.75} />
          <span>
            Não foi possível carregar o Raio-X deste edital ({tenderId}).
          </span>
        </div>
        <p className="mt-2 text-[13px] text-[#484949]">
          Verifique o identificador do edital ou retorne às oportunidades.
        </p>
        <Link
          href="/"
          className="mt-4 inline-flex items-center gap-1.5 border border-[#0B0C0C] bg-white px-4 py-2 text-[13px] font-semibold text-[#0B0C0C] hover:bg-[#F3F3F3]"
        >
          <ArrowLeft size={14} strokeWidth={1.75} />
          <span>Voltar às oportunidades</span>
        </Link>
      </section>
    );
  }

  const dossier = dossierQuery.data;
  const audit = auditQuery.data ?? null;
  const auditLoading = manualAuditLoading || auditQuery.isFetching;
  const auditError =
    manualAuditError ??
    (auditQuery.isError
      ? auditQuery.error instanceof Error
        ? auditQuery.error.message
        : "Falha ao ler o documento do edital."
      : null);

  return (
    <RaioxView
      dossier={dossier}
      audit={audit}
      auditLoading={auditLoading}
      auditError={auditError}
      existingDecision={existingDecision}
      workspaceTaxRatePct={workspace.tax_rate_pct ?? 6}
      canEdit={canEdit}
      isSavingDecision={saveDecisionMutation.isPending}
      saveFeedback={saveFeedback}
      onRunAudit={(refresh) => {
        void handleRunAudit(refresh);
      }}
      onSaveDecision={(payload) => {
        setSaveFeedback(null);
        saveDecisionMutation.mutate(payload);
      }}
    />
  );
}
