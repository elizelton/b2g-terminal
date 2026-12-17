"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import {
  flexRender,
  getCoreRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
  type SortingState,
} from "@tanstack/react-table";
import {
  AlertTriangle,
  ArrowRight,
  ArrowUpDown,
  Bookmark,
  CalendarClock,
  Check,
  CheckCircle2,
  Circle,
  Clock,
  FileText,
  GitCompareArrows,
  Landmark,
  Lock,
  MapPin,
  Radar,
  RefreshCw,
  Search,
  ShieldAlert,
  ShieldCheck,
  SlidersHorizontal,
  Tag,
  TrendingUp,
  X,
} from "lucide-react";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { TenderDrawer } from "@/components/radar/tender-drawer";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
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
import { b2gApi, type DecisionStatus, type RegionalTenderRow, type TenderDecisionRecord } from "@/lib/api";
import {
  formatBRL,
  formatCompactBRL,
  formatDateBR,
  formatInteger,
} from "@/lib/format";
import { cn } from "@/lib/utils";

const CAMPOS_GERAIS_CITIES = [
  { ibge: "", label: "Todos · PR" },
  { ibge: "4119905", label: "Ponta Grossa" },
  { ibge: "4104907", label: "Castro" },
  { ibge: "4104659", label: "Carambeí" },
];

type TabMode = "open" | "pipeline" | "pre-edital";
type QuickChip = "all" | "high_value" | "homologated" | "me_epp";

function decisionBadgeMeta(status: DecisionStatus) {
  switch (status) {
    case "watching":
      return { label: "Acompanhando", variant: "positive" as const };
    case "bidding":
      return { label: "Em Proposta", variant: "action" as const };
    case "won":
      return { label: "Ganho", variant: "positive" as const };
    case "discarded":
      return { label: "Descartado", variant: "critical" as const };
  }
}

export function RegionalRadar() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const searchInputRef = useRef<HTMLInputElement>(null);
  const { user } = useAuth();
  const { workspace } = useWorkspace();

  const rawTab = searchParams.get("tab");
  const tab: TabMode =
    rawTab === "pre-edital" ? "pre-edital" : rawTab === "pipeline" ? "pipeline" : "open";
  const uf = (searchParams.get("uf") || workspace.uf || "PR").toUpperCase();
  const ibge = searchParams.get("ibge") || "";
  const activeNiche = searchParams.get("niche") || "";
  const urlQuery = searchParams.get("q") || "";
  const modalidade = searchParams.get("mod") || "";
  const includeInex = searchParams.get("inex") === "1";
  const chip = (searchParams.get("chip") as QuickChip) || "all";

  const effectiveIBGEs = useMemo(() => {
    if (ibge) return [ibge];
    return workspace.ibge_codes;
  }, [ibge, workspace.ibge_codes]);

  const effectiveNiches = useMemo(() => {
    if (activeNiche) return [activeNiche];
    if (workspace.enabled_niches.length > 0 && workspace.enabled_niches.length < 8) {
      return workspace.enabled_niches;
    }
    return [];
  }, [activeNiche, workspace.enabled_niches]);

  const [searchDraft, setSearchDraft] = useState(urlQuery);
  const [sorting, setSorting] = useState<SortingState>([
    { id: "valor_total_estimado", desc: true },
  ]);
  const [selectedIndex, setSelectedIndex] = useState(0);
  const [inspectedTender, setInspectedTender] = useState<RegionalTenderRow | null>(null);
  const [hideChecklist, setHideChecklist] = useState(false);
  const [compareIds, setCompareIds] = useState<string[]>([]);

  const toggleCompare = useCallback((nc: string) => {
    setCompareIds((prev) => {
      if (prev.includes(nc)) return prev.filter((id) => id !== nc);
      if (prev.length >= 4) return prev;
      return [...prev, nc];
    });
  }, []);

  const updateParams = useCallback(
    (patch: Record<string, string>) => {
      const next = new URLSearchParams(searchParams.toString());
      for (const [k, v] of Object.entries(patch)) {
        if (!v || v === "all") {
          next.delete(k);
        } else {
          next.set(k, v);
        }
      }
      const qs = next.toString();
      router.replace(qs ? `/?${qs}` : "/", { scroll: false });
    },
    [router, searchParams],
  );

  // Sync draft when URL changes externally
  useEffect(() => {
    setSearchDraft(urlQuery);
  }, [urlQuery]);

  // Debounce search -> URL (250ms)
  useEffect(() => {
    if (searchDraft === urlQuery) return;
    const t = setTimeout(() => {
      updateParams({ q: searchDraft.trim() });
    }, 250);
    return () => clearTimeout(t);
  }, [searchDraft, urlQuery, updateParams]);

  const tendersQuery = useQuery({
    queryKey: [
      "region-tenders",
      uf,
      effectiveIBGEs.join(","),
      effectiveNiches.join(","),
      urlQuery,
      chip === "me_epp",
      includeInex,
    ],
    queryFn: () =>
      b2gApi.regionTenders({
        uf,
        ibges: effectiveIBGEs,
        niches: effectiveNiches,
        q: urlQuery,
        me_epp_only: chip === "me_epp" ? true : undefined,
        include_inexigibilidade: includeInex || undefined,
        limit: 100,
      }),
  });

  const preEditalQuery = useQuery({
    queryKey: ["pre-edital-expiring", uf],
    queryFn: () => b2gApi.expiringContracts({ uf, days: 120 }),
  });

  const decisionsQuery = useQuery({
    queryKey: ["tenant-decisions", user?.tenant_id ?? ""],
    queryFn: () => b2gApi.listDecisions(user!.tenant_id),
    enabled: Boolean(user?.tenant_id),
  });

  const decisionsMap = useMemo(() => {
    const map = new Map<string, TenderDecisionRecord>();
    for (const d of decisionsQuery.data?.decisions ?? []) {
      map.set(d.numero_controle_pncp, d);
    }
    return map;
  }, [decisionsQuery.data]);

  const activePipelineCount = useMemo(() => {
    let n = 0;
    for (const d of decisionsQuery.data?.decisions ?? []) {
      if (d.status === "watching" || d.status === "bidding" || d.status === "won") {
        n++;
      }
    }
    return n;
  }, [decisionsQuery.data]);

  const rawTenders = useMemo(
    () => tendersQuery.data?.tenders ?? [],
    [tendersQuery.data],
  );

  const modalidades = useMemo(() => {
    const set = new Set<string>();
    for (const row of rawTenders) {
      if (row.modalidade_nome) set.add(row.modalidade_nome);
    }
    return Array.from(set).sort();
  }, [rawTenders]);

  const filteredTenders = useMemo(() => {
    return rawTenders.filter((row) => {
      if (tab === "pipeline") {
        const d = decisionsMap.get(row.numero_controle_pncp);
        if (!d || d.status === "discarded") return false;
      }
      if (modalidade && row.modalidade_nome !== modalidade) return false;
      if (chip === "high_value" && row.valor_total_estimado < 500_000) return false;
      if (chip === "homologated" && row.valor_total_homologado <= 0) return false;
      if (chip === "me_epp" && !row.has_me_epp_benefit) return false;
      return true;
    });
  }, [rawTenders, tab, decisionsMap, modalidade, chip]);

  // Keyboard navigation j / k / Enter / "/"
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const inInput =
        target?.tagName === "INPUT" ||
        target?.tagName === "TEXTAREA" ||
        target?.tagName === "SELECT";
      if (inInput) return;

      if (e.key === "/") {
        e.preventDefault();
        searchInputRef.current?.focus();
      } else if (e.key === "j") {
        e.preventDefault();
        setSelectedIndex((i) => Math.min(i + 1, Math.max(filteredTenders.length - 1, 0)));
      } else if (e.key === "k") {
        e.preventDefault();
        setSelectedIndex((i) => Math.max(i - 1, 0));
      } else if (e.key === "Enter" && (tab === "open" || tab === "pipeline") && inspectedTender === null) {
        const current = filteredTenders[selectedIndex];
        if (current) {
          e.preventDefault();
          setInspectedTender(current);
        }
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [filteredTenders, selectedIndex, tab, inspectedTender]);

  const columns = useMemo<ColumnDef<RegionalTenderRow>[]>(
    () => [
      {
        id: "compare_select",
        header: () => <span className="sr-only">Comparar</span>,
        cell: ({ row }) => {
          const nc = row.original.numero_controle_pncp;
          const checked = compareIds.includes(nc);
          return (
            <button
              type="button"
              aria-label={`Selecionar ${row.original.orgao_razao_social} para comparar`}
              onClick={(e) => {
                e.stopPropagation();
                toggleCompare(nc);
              }}
              className={cn(
                "inline-flex h-4 w-4 items-center justify-center rounded border transition-colors cursor-pointer",
                checked
                  ? "border-action bg-action text-canvas"
                  : "border-border-strong bg-canvas text-transparent hover:border-action",
              )}
            >
              <Check size={11} strokeWidth={2.5} />
            </button>
          );
        },
      },
      {
        accessorKey: "orgao_razao_social",
        header: "Órgão / Município",
        cell: ({ row }) => (
          <div className="flex items-center gap-2 min-w-[200px]">
            <Landmark size={14} strokeWidth={1.5} className="shrink-0 text-text-muted" />
            <div className="min-w-0">
              <div className="truncate font-medium text-text-primary max-w-[260px]">
                {row.original.orgao_razao_social}
              </div>
              <div className="font-mono-num text-[11px] text-text-muted">
                {row.original.municipio_nome || "—"} · {row.original.uf} · {row.original.codigo_ibge}
              </div>
            </div>
          </div>
        ),
      },
      {
        accessorKey: "objeto_compra",
        header: "Objeto da Contratação",
        cell: ({ row }) => {
          const dec = decisionsMap.get(row.original.numero_controle_pncp);
          const decMeta = dec ? decisionBadgeMeta(dec.status) : null;
          return (
            <div className="max-w-[420px]">
              <div className="truncate text-text-primary" title={row.original.objeto_compra}>
                {row.original.objeto_compra}
              </div>
              <div className="mt-0.5 flex flex-wrap items-center gap-1.5 font-mono-num text-[11px] text-text-muted">
                {decMeta ? (
                  <Badge variant={decMeta.variant} className="px-1.5 py-0 text-[10px]">
                    {decMeta.label}
                  </Badge>
                ) : null}
                {row.original.nicho ? (
                  <Badge variant="action" className="px-1.5 py-0 text-[10px]">
                    {row.original.nicho_label || row.original.nicho}
                  </Badge>
                ) : null}
                {row.original.has_me_epp_benefit ? (
                  <Badge variant="positive" className="px-1.5 py-0 text-[10px]">
                    <ShieldCheck size={10} strokeWidth={1.5} />
                    {row.original.me_epp_benefit_label || "ME/EPP"}
                  </Badge>
                ) : null}
                {row.original.has_orcamento_sigiloso ? (
                  <Badge variant="warning" className="px-1.5 py-0 text-[10px]">
                    <Lock size={10} strokeWidth={1.5} />
                    Orçamento sigiloso
                  </Badge>
                ) : null}
                <span>{row.original.numero_controle_pncp}</span>
              </div>
            </div>
          );
        },
      },
      {
        accessorKey: "modalidade_nome",
        header: "Modalidade",
        cell: ({ row }) => (
          <Badge variant="neutral">{row.original.modalidade_nome || "—"}</Badge>
        ),
      },
      {
        accessorKey: "valor_total_estimado",
        header: () => (
          <span className="inline-flex items-center justify-end gap-1">
            Estimado
            <ArrowUpDown size={11} strokeWidth={1.5} />
          </span>
        ),
        meta: { numeric: true },
        cell: ({ row }) => (
          <div>
            <div className="font-mono-num font-medium text-text-primary">
              {formatBRL(row.original.valor_total_estimado)}
            </div>
            {row.original.valor_total_homologado > 0 ? (
              <div className="font-mono-num text-[10px] text-positive">
                Homol. {formatCompactBRL(row.original.valor_total_homologado)}
              </div>
            ) : null}
          </div>
        ),
      },
      {
        accessorKey: "data_publicacao",
        header: () => (
          <span className="inline-flex items-center justify-end gap-1">
            Publicação
            <ArrowUpDown size={11} strokeWidth={1.5} />
          </span>
        ),
        meta: { numeric: true },
        cell: ({ row }) => (
          <div className="flex items-center justify-end gap-2">
            <span className="inline-flex items-center gap-1 font-mono-num text-text-secondary">
              <Clock size={12} strokeWidth={1.5} className="text-text-muted" />
              {formatDateBR(row.original.data_publicacao)}
            </span>
            <Link
              href={`/analyze/?id=${encodeURIComponent(row.original.numero_controle_pncp)}`}
              onClick={(e) => e.stopPropagation()}
              className="rounded border border-border-default bg-canvas px-2 py-0.5 text-[11px] font-medium text-action transition-colors hover:border-action hover:bg-action/10"
            >
              Analisar
            </Link>
          </div>
        ),
      },
    ],
    [decisionsMap, compareIds, toggleCompare],
  );

  const table = useReactTable({
    data: filteredTenders,
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
  });

  const kpis = tendersQuery.data?.kpis;
  const totalEditais = Number(kpis?.total_editais ?? 0);
  const volumeEstimado = kpis?.volume_estimado ?? 0;
  const ticketMedio = totalEditais > 0 ? volumeEstimado / totalEditais : 0;
  const expiringList = preEditalQuery.data?.contracts ?? [];
  const ceisOrphansCount = expiringList.filter((c) => c.contrato_orfao_ceis).length;

  const onboardingSteps = useMemo(() => {
    const decisionsList = decisionsQuery.data?.decisions ?? [];
    const hasConfigured = !workspace.is_default;
    const hasAnalyzed = decisionsList.length > 0;
    const hasProposal = decisionsList.some(
      (d) => d.status === "bidding" || d.status === "won",
    );
    return [
      {
        id: "workspace",
        label: "Definir sua região e nichos de atuação",
        done: hasConfigured,
        href: "/settings/",
      },
      {
        id: "analyze",
        label: "Avaliar uma oportunidade na Análise Guiada",
        done: hasAnalyzed,
        href: "/analyze/",
      },
      {
        id: "pipeline",
        label: "Mover 1 edital para Em Proposta no Funil",
        done: hasProposal,
        href: "/pipeline/",
      },
    ];
  }, [workspace.is_default, decisionsQuery.data]);

  const completedOnboarding = onboardingSteps.filter((s) => s.done).length;
  const showOnboarding = !hideChecklist && completedOnboarding < onboardingSteps.length;

  return (
    <div className="flex flex-col gap-4">
      {/* Checklist Discreto de Primeiros Passos (some ao completar 3/3) */}
      {showOnboarding ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-border-default bg-surface px-4 py-2.5">
          <div className="flex flex-wrap items-center gap-3">
            <span className="font-mono-num text-[11px] font-medium uppercase tracking-wider text-action">
              Primeiros Passos ({completedOnboarding}/3)
            </span>
            <div className="flex flex-wrap items-center gap-2">
              {onboardingSteps.map((st) => (
                <Link
                  key={st.id}
                  href={st.href}
                  className={cn(
                    "inline-flex items-center gap-1.5 rounded border px-2 py-1 text-[11px] transition-colors",
                    st.done
                      ? "border-positive/30 bg-positive/10 text-positive line-through"
                      : "border-border-default bg-canvas text-text-secondary hover:border-action hover:text-text-primary",
                  )}
                >
                  {st.done ? (
                    <CheckCircle2 size={12} strokeWidth={1.75} />
                  ) : (
                    <Circle size={12} strokeWidth={1.5} />
                  )}
                  <span>{st.label}</span>
                </Link>
              ))}
            </div>
          </div>
          <button
            type="button"
            onClick={() => setHideChecklist(true)}
            aria-label="Ocultar primeiros passos"
            className="rounded p-1 text-text-muted hover:bg-elevated hover:text-text-primary cursor-pointer"
          >
            <X size={13} strokeWidth={1.5} />
          </button>
        </div>
      ) : null}
      {/* Header + Abas Operacionais (1 Tela = 1 Pergunta) */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
            <Radar size={16} strokeWidth={1.5} className="text-action" />
          </span>
          <div>
            <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
              Radar Regional · {workspace.region_name}
            </h1>
            <div className="flex flex-wrap items-center gap-2 font-mono-num text-[11px] text-text-muted">
              <span>TRIAGEM · j/k NAVEGAM · ENTER INSPECIONA · / BUSCA</span>
              <DomainTooltip term="PNCP" label="PNCP" />
              <DomainTooltip term="LIQUIDEZ_FISCAL" label="Liquidez" />
              <DomainTooltip term="CEIS" label="CEIS" />
              <Link
                href="/settings/"
                className="inline-flex items-center gap-1 text-action hover:underline"
              >
                <SlidersHorizontal size={10} strokeWidth={1.5} />
                Personalizar região/nichos
              </Link>
            </div>
          </div>
        </div>

        <div className="flex items-center gap-2">
          {/* Abas: Editais Abertos | Pré-Edital & CEIS */}
          <div className="inline-flex rounded-md border border-border-default bg-surface p-0.5">
            <button
              type="button"
              onClick={() => updateParams({ tab: "" })}
              className={cn(
                "inline-flex h-7 items-center gap-1.5 rounded px-2.5 text-[12px] font-medium transition-colors cursor-pointer",
                tab === "open"
                  ? "bg-elevated text-text-primary"
                  : "text-text-secondary hover:text-text-primary",
              )}
            >
              <FileText size={13} strokeWidth={1.5} />
              Editais Abertos
              <span className="font-mono-num text-[11px] text-text-muted">
                {formatInteger(totalEditais)}
              </span>
            </button>
            <button
              type="button"
              onClick={() => updateParams({ tab: "pipeline" })}
              className={cn(
                "inline-flex h-7 items-center gap-1.5 rounded px-2.5 text-[12px] font-medium transition-colors cursor-pointer",
                tab === "pipeline"
                  ? "bg-elevated text-text-primary"
                  : "text-text-secondary hover:text-text-primary",
              )}
            >
              <Bookmark size={13} strokeWidth={1.5} />
              Minha Esteira
              <span className="font-mono-num text-[11px] text-positive">
                {formatInteger(activePipelineCount)}
              </span>
            </button>
            <button
              type="button"
              onClick={() => updateParams({ tab: "pre-edital" })}
              className={cn(
                "inline-flex h-7 items-center gap-1.5 rounded px-2.5 text-[12px] font-medium transition-colors cursor-pointer",
                tab === "pre-edital"
                  ? "bg-elevated text-text-primary"
                  : "text-text-secondary hover:text-text-primary",
              )}
            >
              <CalendarClock size={13} strokeWidth={1.5} />
              Pré-Edital & CEIS
              <span className="font-mono-num text-[11px] text-warning">
                {formatInteger(expiringList.length)}
              </span>
            </button>
          </div>

          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              void tendersQuery.refetch();
              void preEditalQuery.refetch();
            }}
          >
            <RefreshCw
              size={13}
              strokeWidth={1.5}
              className={tendersQuery.isFetching ? "animate-spin" : undefined}
            />
            Atualizar
          </Button>
        </div>
      </div>

      {/* 4 KPIs Clicáveis */}
      <section className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {tendersQuery.isLoading ? (
          Array.from({ length: 4 }).map((_, idx) => (
            <div
              key={idx}
              className="flex flex-col gap-2 rounded-md border border-border-default bg-surface p-4"
            >
              <Skeleton className="h-3 w-24" />
              <Skeleton className="h-7 w-32" />
              <Skeleton className="h-3 w-28" />
            </div>
          ))
        ) : (
          <>
            <KPICard
              label="Volume Estimado"
              value={formatCompactBRL(volumeEstimado)}
              title={formatBRL(volumeEstimado)}
              meta={`${formatInteger(Number(kpis?.orgaos_ativos ?? 0))} órgãos · ${formatInteger(Number(kpis?.municipios_ativos ?? 0))} mun.`}
              icon={Landmark}
              tone="action"
              active={tab === "open" && chip === "high_value"}
              onClick={() =>
                updateParams({
                  tab: "",
                  chip: chip === "high_value" ? "all" : "high_value",
                })
              }
            />
            <KPICard
              label="Editais no Período"
              value={formatInteger(totalEditais)}
              meta="Clique para limpar filtros"
              icon={FileText}
              tone="neutral"
              active={tab === "open" && chip === "all" && !ibge && !modalidade && !activeNiche}
              onClick={() =>
                updateParams({ tab: "", chip: "all", ibge: "", mod: "", q: "", niche: "" })
              }
            />
            <KPICard
              label="Ticket Médio"
              value={formatCompactBRL(ticketMedio)}
              title={formatBRL(ticketMedio)}
              meta={`Homol. ${formatCompactBRL(kpis?.volume_homologado ?? 0)}`}
              icon={TrendingUp}
              tone="positive"
              active={tab === "open" && chip === "homologated"}
              onClick={() =>
                updateParams({
                  tab: "",
                  chip: chip === "homologated" ? "all" : "homologated",
                })
              }
            />
            <KPICard
              label="Pré-Edital / Órfãos CEIS"
              value={`${formatInteger(expiringList.length)} / ${formatInteger(ceisOrphansCount)}`}
              meta="Vencendo em 120d · clique p/ abrir"
              icon={ShieldAlert}
              tone={ceisOrphansCount > 0 ? "critical" : "warning"}
              active={tab === "pre-edital"}
              onClick={() => updateParams({ tab: "pre-edital" })}
            />
          </>
        )}
      </section>

      {/* Corpo Principal (~70% da viewport): Tabela de Triagem ou Minha Esteira */}
      {tab === "open" || tab === "pipeline" ? (
        <Card>
          <CardHeader className="flex-wrap gap-3 border-b border-border-default pb-3">
            {/* Cidades + Chips rápidos */}
            <div className="flex flex-wrap items-center gap-1.5">
              <MapPin size={13} strokeWidth={1.5} className="text-text-muted mr-0.5" />
              {CAMPOS_GERAIS_CITIES.map((c) => (
                <button
                  key={c.label}
                  type="button"
                  onClick={() => updateParams({ ibge: c.ibge })}
                  className={cn(
                    "h-7 rounded-md border px-2.5 text-[12px] transition-colors cursor-pointer",
                    ibge === c.ibge
                      ? "border-action/50 bg-action/12 font-medium text-action"
                      : "border-border-default bg-canvas text-text-secondary hover:border-border-strong hover:text-text-primary",
                  )}
                >
                  {c.label}
                </button>
              ))}

              <span className="mx-1 h-4 w-px bg-border-default" />

              {(
                [
                  { id: "all", label: "Todos" },
                  { id: "high_value", label: "≥ R$ 500k" },
                  { id: "homologated", label: "Com Homologado" },
                  { id: "me_epp", label: "Vantagem ME/EPP", hasIcon: true },
                ] as const
              ).map((ch) => (
                <button
                  key={ch.id}
                  type="button"
                  onClick={() => updateParams({ chip: ch.id })}
                  className={cn(
                    "inline-flex h-7 items-center gap-1 rounded-md border px-2.5 text-[12px] transition-colors cursor-pointer",
                    chip === ch.id
                      ? "border-positive/40 bg-positive/12 font-medium text-positive"
                      : "border-border-default bg-canvas text-text-secondary hover:text-text-primary",
                  )}
                >
                  {"hasIcon" in ch && ch.hasIcon ? (
                    <ShieldCheck size={12} strokeWidth={1.5} />
                  ) : null}
                  {ch.label}
                </button>
              ))}
            </div>

            {/* Busca + Modalidade + Query MS */}
            <div className="flex flex-wrap items-center gap-2">
              {modalidades.length > 0 ? (
                <select
                  aria-label="Filtrar modalidade"
                  value={modalidade}
                  onChange={(e) => updateParams({ mod: e.target.value })}
                  className="h-8 rounded-md border border-border-default bg-canvas px-2.5 text-[12px] text-text-primary focus:border-action focus:outline-none"
                >
                  <option value="">Todas modalidades</option>
                  {modalidades.map((m) => (
                    <option key={m} value={m}>
                      {m}
                    </option>
                  ))}
                </select>
              ) : null}

              <button
                type="button"
                aria-pressed={includeInex}
                onClick={() => {
                  const nextInex = !includeInex;
                  updateParams({
                    inex: nextInex ? "1" : "",
                    ...(!nextInex && modalidade === "Inexigibilidade" ? { mod: "" } : {}),
                  });
                }}
                className={cn(
                  "inline-flex h-8 items-center gap-1.5 rounded-md border px-2.5 text-[12px] transition-colors cursor-pointer",
                  includeInex
                    ? "border-action/50 bg-action/12 font-medium text-action"
                    : "border-border-default bg-canvas text-text-secondary hover:border-border-strong hover:text-text-primary",
                )}
              >
                <span
                  className={cn(
                    "h-1.5 w-1.5 rounded-full",
                    includeInex ? "bg-action" : "bg-text-muted",
                  )}
                />
                Incluir inexigibilidades
              </button>

              <div className="relative w-64">
                <Search
                  size={14}
                  strokeWidth={1.5}
                  className="pointer-events-none absolute left-2.5 top-2 text-text-muted"
                />
                <Input
                  ref={searchInputRef}
                  value={searchDraft}
                  onChange={(e) => setSearchDraft(e.target.value)}
                  placeholder="Buscar objeto ou órgão... (/)"
                  className="pl-8"
                />
              </div>

              {tendersQuery.data ? (
                <Badge variant="neutral">
                  {filteredTenders.length} ex. · {tendersQuery.data.query_ms.toFixed(1)}ms
                </Badge>
              ) : null}
            </div>

            {/* Chips de Nichos B2B com volume estimado na macrorregião */}
            {tendersQuery.data?.niche_breakdown && tendersQuery.data.niche_breakdown.length > 0 ? (
              <div className="flex w-full flex-wrap items-center gap-1.5 border-t border-border-default/60 pt-2.5">
                <Tag size={12} strokeWidth={1.5} className="mr-0.5 text-text-muted" />
                <button
                  type="button"
                  onClick={() => updateParams({ niche: "" })}
                  className={cn(
                    "h-6 rounded border px-2 text-[11px] transition-colors cursor-pointer",
                    !activeNiche
                      ? "border-action/50 bg-action/12 font-medium text-action"
                      : "border-border-default bg-canvas text-text-secondary hover:text-text-primary",
                  )}
                >
                  {workspace.enabled_niches.length < 8
                    ? `Meus Nichos (${workspace.enabled_niches.length})`
                    : "Todos os Nichos"}
                </button>
                {tendersQuery.data.niche_breakdown.map((nb) => {
                  const selected = activeNiche === nb.slug;
                  return (
                    <button
                      key={nb.slug}
                      type="button"
                      onClick={() =>
                        updateParams({ niche: selected ? "" : nb.slug })
                      }
                      className={cn(
                        "inline-flex h-6 items-center gap-1.5 rounded border px-2 text-[11px] transition-colors cursor-pointer",
                        selected
                          ? "border-action bg-action/15 font-medium text-action"
                          : "border-border-default bg-canvas text-text-secondary hover:border-border-strong hover:text-text-primary",
                      )}
                    >
                      <span>{nb.label.split(",")[0]}</span>
                      <span className="font-mono-num text-[10px] text-text-muted">
                        {nb.count} · {formatCompactBRL(nb.volume_estimado)}
                      </span>
                    </button>
                  );
                })}
              </div>
            ) : null}
          </CardHeader>

          {/* Estados: Loading / Error / Empty / Data */}
          {tendersQuery.isLoading ? (
            <CardContent className="flex flex-col gap-2.5 pt-4">
              {Array.from({ length: 8 }).map((_, i) => (
                <Skeleton key={i} className="h-9 w-full" />
              ))}
            </CardContent>
          ) : tendersQuery.isError ? (
            <CardContent className="flex flex-col items-start gap-3 py-8">
              <div className="flex items-center gap-2 text-[13px] text-critical">
                <AlertTriangle size={15} strokeWidth={1.5} />
                <span>
                  Falha ao consultar GET /api/v1/region/tenders:{" "}
                  {tendersQuery.error instanceof Error
                    ? tendersQuery.error.message
                    : "erro desconhecido"}
                </span>
              </div>
              <Button
                variant="outline"
                size="sm"
                onClick={() => void tendersQuery.refetch()}
              >
                <RefreshCw size={13} strokeWidth={1.5} />
                Tentar novamente
              </Button>
            </CardContent>
          ) : filteredTenders.length === 0 ? (
            <CardContent className="flex flex-col items-start gap-3 py-8">
              <p className="text-[13px] text-text-secondary">
                Nenhum edital encontrado para os filtros aplicados em {uf}.
              </p>
              <Button
                variant="outline"
                size="sm"
                onClick={() => updateParams({ ibge: "", mod: "", q: "", chip: "all" })}
              >
                Limpar filtros
              </Button>
            </CardContent>
          ) : (
            <Table>
              <TableHeader>
                {table.getHeaderGroups().map((hg) => (
                  <TableRow key={hg.id} className="hover:bg-transparent">
                    {hg.headers.map((header) => {
                      const isNumeric = Boolean(
                        (header.column.columnDef.meta as { numeric?: boolean } | undefined)
                          ?.numeric,
                      );
                      return (
                        <TableHead
                          key={header.id}
                          align={isNumeric ? "right" : "left"}
                          onClick={header.column.getToggleSortingHandler()}
                          className={
                            header.column.getCanSort()
                              ? "cursor-pointer select-none hover:text-text-primary"
                              : undefined
                          }
                        >
                          {flexRender(header.column.columnDef.header, header.getContext())}
                        </TableHead>
                      );
                    })}
                  </TableRow>
                ))}
              </TableHeader>
              <TableBody>
                {table.getRowModel().rows.map((row, idx) => (
                  <TableRow
                    key={row.id}
                    selected={idx === selectedIndex}
                    onClick={() => {
                      setSelectedIndex(idx);
                      setInspectedTender(row.original);
                    }}
                    className="cursor-pointer"
                  >
                    {row.getVisibleCells().map((cell) => {
                      const isNumeric = Boolean(
                        (cell.column.columnDef.meta as { numeric?: boolean } | undefined)
                          ?.numeric,
                      );
                      return (
                        <TableCell key={cell.id} numeric={isNumeric}>
                          {flexRender(cell.column.columnDef.cell, cell.getContext())}
                        </TableCell>
                      );
                    })}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Card>
      ) : (
        <Card>
          <CardHeader className="border-b border-border-default pb-3">
            <div className="flex items-center gap-2">
              <CalendarClock size={15} strokeWidth={1.5} className="text-warning" />
              <span className="text-sm font-semibold text-text-primary">
                Contratos Vencendo (120d) & Órfãos CEIS · {uf}
              </span>
            </div>
            <Badge variant="neutral">{expiringList.length} contratos</Badge>
          </CardHeader>
          {preEditalQuery.isLoading ? (
            <CardContent className="flex flex-col gap-2.5 pt-4">
              {Array.from({ length: 5 }).map((_, i) => (
                <Skeleton key={i} className="h-9 w-full" />
              ))}
            </CardContent>
          ) : expiringList.length === 0 ? (
            <CardContent className="py-8 text-[13px] text-text-secondary">
              Nenhum contrato vencendo nos próximos 120 dias cadastrado para {uf}.
            </CardContent>
          ) : (
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead>Órgão</TableHead>
                  <TableHead>Objeto / Fornecedor Atual</TableHead>
                  <TableHead align="right">Valor Global</TableHead>
                  <TableHead align="right">Vencimento</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {expiringList.map((c) => (
                  <TableRow key={c.numero_controle_contrato}>
                    <TableCell>
                      <div className="font-medium text-text-primary">
                        {c.orgao_razao_social}
                      </div>
                      <div className="font-mono-num text-[11px] text-text-muted">
                        IBGE {c.codigo_ibge} · {c.uf}
                      </div>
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
                      <div className="font-mono-num text-[11px] text-text-muted">
                        Incumbente: {c.razao_social_fornecedor}
                      </div>
                    </TableCell>
                    <TableCell numeric>{formatBRL(c.valor_global)}</TableCell>
                    <TableCell numeric>
                      <Badge variant={(c.dias_para_vencer ?? 90) <= 60 ? "critical" : "warning"}>
                        {c.dias_para_vencer !== undefined ? `${c.dias_para_vencer}d · ` : ""}
                        {formatDateBR(c.data_vigencia_fim)}
                      </Badge>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Card>
      )}

      <TenderDrawer
        tender={inspectedTender}
        decisionRecord={
          inspectedTender ? decisionsMap.get(inspectedTender.numero_controle_pncp) : undefined
        }
        onClose={() => setInspectedTender(null)}
      />

      {/* Barra Flutuante de Comparação Múltipla (2 a 4 editais) */}
      {compareIds.length > 0 ? (
        <div className="fixed bottom-5 left-1/2 z-30 flex -translate-x-1/2 items-center gap-3 rounded-lg border border-action/50 bg-surface/95 px-4 py-2.5 shadow-xl backdrop-blur">
          <div className="flex items-center gap-2 text-[12px] text-text-primary">
            <GitCompareArrows size={15} strokeWidth={1.5} className="text-action" />
            <span className="font-medium">
              {compareIds.length} selecionada{compareIds.length > 1 ? "s" : ""}
            </span>
            <span className="hidden font-mono-num text-[11px] text-text-muted sm:inline">
              (selecione de 2 a 4)
            </span>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => setCompareIds([])}
            className="h-7 px-2 text-[11px]"
          >
            Limpar
          </Button>
          <Button
            type="button"
            size="sm"
            disabled={compareIds.length < 2}
            onClick={() =>
              router.push(
                `/compare/?ids=${compareIds.map((id) => encodeURIComponent(id)).join(",")}`,
              )
            }
            className="h-7 px-3 text-[12px]"
          >
            Comparar {compareIds.length} selecionadas
            <ArrowRight size={12} strokeWidth={1.5} />
          </Button>
        </div>
      ) : null}
    </div>
  );
}
