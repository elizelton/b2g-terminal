"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ArrowLeft, ArrowRight } from "lucide-react";
import {
  buildDefaultChecklist,
  buildInitialSimulation,
  clearUserEditedSimulation,
  computeSimulationTotals,
  fromSimulationPayload,
  hasUserEditedSimulation,
  loadSimulation,
  saveSimulation,
  toSimulationPayload,
  type ItemSimRow,
} from "@/components/analyze/simulation-store";
import { StepConfirmed } from "@/components/analyze/step-confirmed";
import { StepDecision } from "@/components/analyze/step-decision";
import { StepPrepare } from "@/components/analyze/step-prepare";
import {
  StepReview,
  type AnalyzeStepKey,
} from "@/components/analyze/step-review";
import { StepSimulate } from "@/components/analyze/step-simulate";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { Skeleton } from "@/components/ui/skeleton";
import {
  b2gApi,
  type DecisionChecklistItem,
  type DecisionStatus,
  type EditalAuditResult,
  type ListDecisionsResponse,
  type TenderDecisionRecord,
} from "@/lib/api";
import { formatBRL } from "@/lib/format";

function normalizeStep(raw: string | null): AnalyzeStepKey {
  const value = (raw || "").trim().toLowerCase();
  if (value === "simulate") return "simulate";
  if (value === "decision") return "decision";
  if (value === "confirmed") return "confirmed";
  if (value === "prepare") return "prepare";
  return "review";
}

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
  const activeStep = normalizeStep(searchParams.get("step"));

  const [simRows, setSimRows] = useState<ItemSimRow[]>([]);
  const [manualAuditLoading, setManualAuditLoading] = useState(false);
  const [manualAuditError, setManualAuditError] = useState<string | null>(null);
  const auditSeqRef = useRef(0);
  const itemsPopulatedRef = useRef<string>("");

  // Estado da etapa 04 (Decisão) e etapa 06 (Checklist)
  const [statusDraft, setStatusDraft] = useState<DecisionStatus>("bidding");
  const [notesDraft, setNotesDraft] = useState<string>("");
  const [decisionDraftDirty, setDecisionDraftDirty] = useState(false);
  const [decisionErrorNotice, setDecisionErrorNotice] = useState<string>("");
  const [checklistErrorNotice, setChecklistErrorNotice] = useState<string>("");
  const [optimisticChecklist, setOptimisticChecklist] = useState<
    DecisionChecklistItem[] | null
  >(null);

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

  // Reset estado local ao trocar de edital
  useEffect(() => {
    auditSeqRef.current += 1;
    itemsPopulatedRef.current = "";
    setManualAuditLoading(false);
    setManualAuditError(null);
    setSimRows([]);
    setStatusDraft("bidding");
    setNotesDraft("");
    setDecisionDraftDirty(false);
    setDecisionErrorNotice("");
    setChecklistErrorNotice("");
    setOptimisticChecklist(null);
  }, [tenderId]);

  // Se a auditoria extraiu itens do PDF e o dossiê ainda tinha 0 itens, atualiza o dossiê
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

  // Inicializa / hidrata simulação: edições recentes > Postgres > sessionStorage > default
  useEffect(() => {
    const dossier = dossierQuery.data;
    if (!tenderId || !dossier) return;

    const stored = loadSimulation(tenderId);
    const userEdited = hasUserEditedSimulation(tenderId);
    const shouldRebuildForExtractedItems =
      stored !== null &&
      dossier.items.length > 1 &&
      stored.length === 1 &&
      stored[0]?.numero_item === 1;

    if (userEdited && stored && !shouldRebuildForExtractedItems) {
      setSimRows(stored);
      return;
    }

    if (existingDecision?.simulation?.items?.length) {
      const hydrated = fromSimulationPayload(
        existingDecision.simulation,
        dossier,
      );
      setSimRows(hydrated);
      saveSimulation(tenderId, hydrated, false);
      return;
    }

    if (stored && !shouldRebuildForExtractedItems) {
      setSimRows(stored);
      return;
    }

    const initial = buildInitialSimulation(dossier);
    setSimRows(initial);
    saveSimulation(tenderId, initial, false);
  }, [tenderId, dossierQuery.data, existingDecision]);

  const simTotals = useMemo(() => computeSimulationTotals(simRows), [simRows]);

  const defaultChecklist = useMemo(() => {
    if (!dossierQuery.data) return [];
    return buildDefaultChecklist(dossierQuery.data, auditQuery.data ?? null);
  }, [dossierQuery.data, auditQuery.data]);

  const effectiveChecklist = useMemo(() => {
    if (optimisticChecklist) return optimisticChecklist;
    if (existingDecision?.checklist && existingDecision.checklist.length > 0) {
      return existingDecision.checklist;
    }
    return defaultChecklist;
  }, [optimisticChecklist, existingDecision, defaultChecklist]);

  // Sincroniza rascunho da decisão existente quando não houver edição local pendente
  useEffect(() => {
    if (decisionDraftDirty) return;
    if (existingDecision) {
      setStatusDraft(
        existingDecision.status === "discarded" ? "discarded" : "bidding",
      );
      setNotesDraft(existingDecision.notes ?? "");
    } else {
      setStatusDraft("bidding");
      setNotesDraft("");
    }
  }, [existingDecision, tenderId, decisionDraftDirty]);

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
        if (res.items_populated && res.items_populated > 0) {
          await queryClient.invalidateQueries({
            queryKey: ["tender-dossier", tenderId],
          });
        }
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

  const handleChangeSimRow = useCallback(
    (numeroItem: number, field: "costTotal" | "bidTotal", value: number) => {
      setSimRows((prev) => {
        const next = prev.map((row) =>
          row.numero_item === numeroItem ? { ...row, [field]: value } : row,
        );
        saveSimulation(tenderId, next, true);
        return next;
      });
    },
    [tenderId],
  );

  const goToStep = useCallback(
    (nextStep: AnalyzeStepKey) => {
      if (!tenderId) return;
      setDecisionErrorNotice("");
      setChecklistErrorNotice("");
      router.push(
        `/analyze/?id=${encodeURIComponent(tenderId)}&step=${nextStep}`,
      );
    },
    [tenderId, router],
  );

  const saveDecisionMutation = useMutation({
    mutationFn: () => {
      const tenantId = user?.tenant_id ?? "";
      const simulation = toSimulationPayload(simRows);
      const checklist =
        existingDecision?.checklist && existingDecision.checklist.length > 0
          ? existingDecision.checklist
          : defaultChecklist;

      return b2gApi.putDecision(tenantId, {
        numero_controle_pncp: tenderId,
        status: statusDraft,
        target_bid_value: simulation.bid_total,
        notes: notesDraft.trim(),
        simulation,
        checklist,
      });
    },
    onSuccess: (saved) => {
      clearUserEditedSimulation(tenderId);
      setStatusDraft(saved.status === "discarded" ? "discarded" : "bidding");
      setNotesDraft(saved.notes ?? "");
      setDecisionDraftDirty(false);
      setDecisionErrorNotice("");
      setOptimisticChecklist(null);

      if (user?.tenant_id) {
        const key = ["tenant-decisions", user.tenant_id];
        queryClient.setQueryData<ListDecisionsResponse>(key, (prev) =>
          upsertDecisionInCache(prev, saved),
        );
        void queryClient.invalidateQueries({ queryKey: key });
      }

      router.push(
        `/analyze/?id=${encodeURIComponent(tenderId)}&step=confirmed`,
      );
    },
    onError: (err) => {
      setDecisionErrorNotice(
        err instanceof Error && err.message
          ? err.message
          : "Não foi possível registrar a decisão.",
      );
    },
  });

  const toggleChecklistMutation = useMutation({
    mutationFn: (nextChecklist: DecisionChecklistItem[]) => {
      const tenantId = user?.tenant_id ?? "";
      const simulation =
        existingDecision?.simulation ?? toSimulationPayload(simRows);
      const bidValue =
        existingDecision?.target_bid_value &&
        existingDecision.target_bid_value > 0
          ? existingDecision.target_bid_value
          : simulation.bid_total;

      return b2gApi.putDecision(tenantId, {
        numero_controle_pncp: tenderId,
        status: existingDecision?.status ?? "bidding",
        target_bid_value: bidValue,
        notes: existingDecision?.notes ?? notesDraft.trim(),
        simulation,
        checklist: nextChecklist,
      });
    },
    onMutate: async (nextChecklist) => {
      setChecklistErrorNotice("");
      const previousOptimistic = optimisticChecklist;
      setOptimisticChecklist(nextChecklist);

      const tenantId = user?.tenant_id ?? "";
      const key = ["tenant-decisions", tenantId];
      await queryClient.cancelQueries({ queryKey: key });
      const previousCache = queryClient.getQueryData<ListDecisionsResponse>(key);

      if (previousCache && existingDecision) {
        queryClient.setQueryData<ListDecisionsResponse>(
          key,
          upsertDecisionInCache(previousCache, {
            ...existingDecision,
            checklist: nextChecklist,
          }),
        );
      }

      return { previousCache, previousOptimistic, key };
    },
    onSuccess: (saved) => {
      setOptimisticChecklist(null);
      if (user?.tenant_id) {
        const key = ["tenant-decisions", user.tenant_id];
        queryClient.setQueryData<ListDecisionsResponse>(key, (prev) =>
          upsertDecisionInCache(prev, saved),
        );
        void queryClient.invalidateQueries({ queryKey: key });
      }
    },
    onError: (err, _vars, context) => {
      setOptimisticChecklist(context?.previousOptimistic ?? null);
      if (context?.previousCache) {
        queryClient.setQueryData(context.key, context.previousCache);
      }
      setChecklistErrorNotice(
        err instanceof Error && err.message
          ? err.message
          : "Não foi possível atualizar a verificação.",
      );
    },
  });

  const handleToggleChecklistItem = useCallback(
    (itemId: string) => {
      if (!canEdit || !tenderId) return;
      const nextChecklist: DecisionChecklistItem[] = effectiveChecklist.map(
        (item) =>
          item.id === itemId
            ? {
                ...item,
                status: item.status === "validated" ? "pending" : "validated",
              }
            : item,
      );
      toggleChecklistMutation.mutate(nextChecklist);
    },
    [canEdit, tenderId, effectiveChecklist, toggleChecklistMutation],
  );

  // Se aberto sem ?id=, exibe seletor editorial de editais da região
  if (!tenderId) {
    const candidates = fallbackListQuery.data?.tenders ?? [];
    return (
      <div className="space-y-6 pb-12">
        <header className="flex flex-wrap items-end justify-between gap-4 border-b border-[#CECECE] pb-5">
          <div className="space-y-1.5">
            <div className="text-[12px] font-semibold uppercase tracking-wide text-[#1A65A6]">
              MESA DE DECISÃO · {workspace.region_name}
            </div>
            <h1 className="text-[32px] font-bold leading-tight tracking-tight text-[#0B0C0C] md:text-[40px]">
              Escolha um edital para revisar
            </h1>
            <p className="text-[15px] text-[#484949]">
              Selecione uma oportunidade aberta para revisar o edital, simular o preço e registrar a decisão.
            </p>
          </div>
          <Link
            href="/"
            className="inline-flex items-center gap-1.5 border border-[#0B0C0C] bg-white px-4 py-2 text-[13px] font-semibold text-[#0B0C0C] hover:bg-[#F3F3F3]"
          >
            <ArrowLeft size={14} strokeWidth={1.75} />
            <span>Voltar à triagem</span>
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
              Nenhuma oportunidade encontrada para esta região. Volte para a triagem para ajustar os filtros.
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
                          `/analyze/?id=${encodeURIComponent(row.numero_controle_pncp)}&step=review`,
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
                        {row.nicho_label ? (
                          <span className="mt-1 inline-block bg-[#F4F8FB] px-2 py-0.5 text-[11px] font-semibold text-[#1A65A6]">
                            {row.nicho_label.split(",")[0]}
                          </span>
                        ) : null}
                      </td>
                      <td className="px-4 py-3.5 text-right align-top font-mono-num text-[13px] font-semibold text-[#0B0C0C] whitespace-nowrap">
                        {formatBRL(row.valor_total_estimado)}
                      </td>
                      <td className="px-4 py-3.5 text-right align-top whitespace-nowrap">
                        <span className="inline-flex items-center gap-1 text-[13px] font-semibold text-[#1A65A6]">
                          <span>Revisar</span>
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
          <Skeleton className="h-10 w-80" />
          <Skeleton className="h-5 w-full max-w-2xl" />
        </div>
        <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
          <div className="space-y-4 lg:col-span-8">
            <Skeleton className="h-48 w-full" />
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              {Array.from({ length: 6 }).map((_, i) => (
                <Skeleton key={i} className="h-32 w-full" />
              ))}
            </div>
          </div>
          <div className="space-y-4 lg:col-span-4">
            <Skeleton className="h-44 w-full" />
            <Skeleton className="h-56 w-full" />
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
          <span>Não foi possível carregar o dossiê deste edital ({tenderId}).</span>
        </div>
        <p className="mt-2 text-[13px] text-[#484949]">
          Verifique o identificador do edital ou retorne à tela de triagem.
        </p>
        <Link
          href="/"
          className="mt-4 inline-flex items-center gap-1.5 border border-[#0B0C0C] bg-white px-4 py-2 text-[13px] font-semibold text-[#0B0C0C] hover:bg-[#F3F3F3]"
        >
          <ArrowLeft size={14} strokeWidth={1.75} />
          <span>Voltar à triagem</span>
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

  if (activeStep === "simulate") {
    return (
      <StepSimulate
        dossier={dossier}
        audit={audit}
        rows={simRows}
        onChangeRow={handleChangeSimRow}
        onGoStep={goToStep}
      />
    );
  }

  if (activeStep === "decision") {
    return (
      <StepDecision
        dossier={dossier}
        audit={audit}
        checklistPreview={effectiveChecklist}
        totalEstimated={simTotals.totalEstimated}
        totalBid={simTotals.totalBid}
        marginPct={simTotals.marginPct}
        canEdit={canEdit}
        statusDraft={statusDraft}
        notesDraft={notesDraft}
        errorNotice={decisionErrorNotice}
        isSaving={saveDecisionMutation.isPending}
        onChangeStatus={(next) => {
          setDecisionDraftDirty(true);
          setStatusDraft(next);
        }}
        onChangeNotes={(next) => {
          setDecisionDraftDirty(true);
          setNotesDraft(next);
        }}
        onSave={() => saveDecisionMutation.mutate()}
        onGoStep={goToStep}
      />
    );
  }

  if (activeStep === "confirmed") {
    return (
      <StepConfirmed
        dossier={dossier}
        audit={audit}
        decisionRecord={existingDecision}
        checklist={effectiveChecklist}
        totalEstimated={simTotals.totalEstimated}
        totalBid={simTotals.totalBid}
        marginPct={simTotals.marginPct}
        onGoStep={goToStep}
      />
    );
  }

  if (activeStep === "prepare") {
    return (
      <StepPrepare
        dossier={dossier}
        audit={audit}
        decisionRecord={existingDecision}
        checklist={effectiveChecklist}
        totalEstimated={simTotals.totalEstimated}
        totalCost={simTotals.totalCost}
        totalBid={simTotals.totalBid}
        marginPct={simTotals.marginPct}
        canEdit={canEdit}
        isUpdatingChecklist={toggleChecklistMutation.isPending}
        checklistError={checklistErrorNotice}
        onToggleChecklistItem={handleToggleChecklistItem}
      />
    );
  }

  return (
    <StepReview
      dossier={dossier}
      audit={audit}
      auditLoading={auditLoading}
      auditError={auditError}
      onRunAudit={(refresh) => {
        void handleRunAudit(refresh);
      }}
      onGoStep={goToStep}
    />
  );
}
