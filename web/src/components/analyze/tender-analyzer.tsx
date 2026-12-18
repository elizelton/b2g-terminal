"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ArrowLeft, ArrowRight } from "lucide-react";
import {
  buildInitialSimulation,
  computeSimulationTotals,
  loadSimulation,
  saveSimulation,
  type ItemSimRow,
} from "@/components/analyze/simulation-store";
import { StepDecision } from "@/components/analyze/step-decision";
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
  type DecisionStatus,
  type EditalAuditResult,
} from "@/lib/api";
import { formatBRL } from "@/lib/format";

function normalizeStep(raw: string | null): AnalyzeStepKey {
  const value = (raw || "").trim().toLowerCase();
  if (value === "simulate") return "simulate";
  if (value === "decision") return "decision";
  return "review";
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

  // Estado da etapa 04 (Decisão)
  const [statusDraft, setStatusDraft] = useState<DecisionStatus>("watching");
  const [targetBidText, setTargetBidText] = useState<string>("");
  const [targetBidDirty, setTargetBidDirty] = useState(false);
  const [notesDraft, setNotesDraft] = useState<string>("");
  const [savedNotice, setSavedNotice] = useState<string>("");
  const [decisionErrorNotice, setDecisionErrorNotice] = useState<string>("");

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
    setTargetBidDirty(false);
    setSavedNotice("");
    setDecisionErrorNotice("");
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

  // Inicializa / hidrata simulação de preços a partir do sessionStorage ou do dossiê
  useEffect(() => {
    const dossier = dossierQuery.data;
    if (!tenderId || !dossier) return;

    const stored = loadSimulation(tenderId);
    const shouldRebuildForExtractedItems =
      stored !== null &&
      dossier.items.length > 1 &&
      stored.length === 1 &&
      stored[0]?.numero_item === 1;

    if (stored && !shouldRebuildForExtractedItems) {
      setSimRows(stored);
      return;
    }

    const initial = buildInitialSimulation(dossier);
    setSimRows(initial);
    saveSimulation(tenderId, initial);
  }, [tenderId, dossierQuery.data]);

  const simTotals = useMemo(() => computeSimulationTotals(simRows), [simRows]);

  // Sincroniza rascunho da decisão existente ou valor simulado
  useEffect(() => {
    if (existingDecision) {
      setStatusDraft(existingDecision.status);
      setNotesDraft(existingDecision.notes ?? "");
      if (!targetBidDirty) {
        if (existingDecision.target_bid_value > 0) {
          setTargetBidText(existingDecision.target_bid_value.toFixed(2));
        } else if (simTotals.totalBid > 0) {
          setTargetBidText(simTotals.totalBid.toFixed(2));
        } else {
          setTargetBidText("");
        }
      }
    } else {
      setStatusDraft("watching");
      setNotesDraft("");
      if (!targetBidDirty) {
        setTargetBidText(
          simTotals.totalBid > 0 ? simTotals.totalBid.toFixed(2) : "",
        );
      }
    }
  }, [existingDecision, tenderId, simTotals.totalBid, targetBidDirty]);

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
        saveSimulation(tenderId, next);
        return next;
      });
    },
    [tenderId],
  );

  const goToStep = useCallback(
    (nextStep: AnalyzeStepKey) => {
      if (!tenderId) return;
      if (
        nextStep === "decision" &&
        activeStep === "simulate" &&
        simTotals.totalBid > 0 &&
        !targetBidDirty
      ) {
        setTargetBidText(simTotals.totalBid.toFixed(2));
      }
      setSavedNotice("");
      setDecisionErrorNotice("");
      router.push(
        `/analyze/?id=${encodeURIComponent(tenderId)}&step=${nextStep}`,
      );
    },
    [tenderId, activeStep, simTotals.totalBid, targetBidDirty, router],
  );

  const saveDecisionMutation = useMutation({
    mutationFn: () => {
      const tenantId = user?.tenant_id ?? "";
      const normalized = targetBidText.trim().includes(",")
        ? targetBidText.trim().replace(/\./g, "").replace(",", ".")
        : targetBidText.trim();
      const bidValue = Number(normalized) || 0;
      return b2gApi.putDecision(tenantId, {
        numero_controle_pncp: tenderId,
        status: statusDraft,
        target_bid_value: bidValue,
        notes: notesDraft.trim(),
      });
    },
    onSuccess: (saved) => {
      setStatusDraft(saved.status);
      setDecisionErrorNotice("");
      setSavedNotice("Decisão registrada na esteira da equipe.");
      if (user?.tenant_id) {
        void queryClient.invalidateQueries({
          queryKey: ["tenant-decisions", user.tenant_id],
        });
      }
    },
    onError: (err) => {
      setSavedNotice("");
      setDecisionErrorNotice(
        err instanceof Error && err.message
          ? err.message
          : "Não foi possível salvar a decisão.",
      );
    },
  });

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
        totalEstimated={simTotals.totalEstimated}
        totalCost={simTotals.totalCost}
        totalBid={simTotals.totalBid}
        marginPct={simTotals.marginPct}
        canEdit={canEdit}
        statusDraft={statusDraft}
        targetBidText={targetBidText}
        notesDraft={notesDraft}
        savedNotice={savedNotice}
        errorNotice={decisionErrorNotice}
        isSaving={saveDecisionMutation.isPending}
        onChangeStatus={setStatusDraft}
        onChangeTargetBid={(next) => {
          setTargetBidDirty(true);
          setTargetBidText(next);
        }}
        onChangeNotes={setNotesDraft}
        onSave={() => saveDecisionMutation.mutate()}
        onGoStep={goToStep}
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
