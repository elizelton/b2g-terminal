"use client";

import { useMemo, useState, type FormEvent } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  AlertTriangle,
  ArrowUpRight,
  Bell,
  CheckCircle2,
  Lock,
  PackageCheck,
  Plus,
  RefreshCw,
} from "lucide-react";
import { useAuth } from "@/components/providers/auth-provider";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError, b2gApi } from "@/lib/api";
import { formatBRL, formatDateBR, formatPercent } from "@/lib/format";

export function CatalogAlertsView() {
  const { user, hasRole } = useAuth();
  const queryClient = useQueryClient();

  const defaultTenant = user?.tenant_id || "default";
  const [tenantOverride, setTenantOverride] = useState("");
  const activeTenant = hasRole("admin") && tenantOverride.trim() ? tenantOverride.trim() : defaultTenant;
  const canEdit = hasRole("analyst", "admin");

  const [skuCode, setSkuCode] = useState("");
  const [catmat, setCatmat] = useState("");
  const [descricao, setDescricao] = useState("");
  const [custo, setCusto] = useState("");
  const [margemMin, setMargemMin] = useState("18");
  const [minScore, setMinScore] = useState("60");
  const [sortBy, setSortBy] = useState<"margin" | "fiscal">("margin");
  const [feedback, setFeedback] = useState<{ ok: boolean; text: string } | null>(null);

  const alertsQuery = useQuery({
    queryKey: ["tenant-alerts", activeTenant],
    queryFn: () => b2gApi.listAlerts(activeTenant),
    enabled: Boolean(activeTenant),
  });

  const upsertMutation = useMutation({
    mutationFn: () =>
      b2gApi.upsertCatalog(activeTenant, [
        {
          sku_code: skuCode.trim().toUpperCase(),
          codigo_catmat: catmat.trim(),
          descricao_norm: descricao.trim(),
          custo_unitario: Number(custo.replace(",", ".")),
          margem_minima_pct: Number(margemMin.replace(",", ".")) || 15,
          min_score_fiscal: Number(minScore.replace(",", ".")) || 50,
        },
      ]),
    onSuccess: (res) => {
      setFeedback({
        ok: true,
        text: `SKU salvo no catálogo de ${res.tenant_id} (${res.upserted} atualizado).`,
      });
      setSkuCode("");
      setCatmat("");
      setDescricao("");
      setCusto("");
      void queryClient.invalidateQueries({ queryKey: ["tenant-alerts", activeTenant] });
    },
    onError: (err) => {
      setFeedback({
        ok: false,
        text: err instanceof ApiError ? err.message : "Falha ao salvar SKU no Postgres.",
      });
    },
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setFeedback(null);
    if (!skuCode.trim() || !descricao.trim() || !(Number(custo.replace(",", ".")) > 0)) {
      setFeedback({ ok: false, text: "Preencha SKU, descrição e custo unitário válido." });
      return;
    }
    upsertMutation.mutate();
  };

  const sortedAlerts = useMemo(() => {
    const list = [...(alertsQuery.data?.alerts ?? [])];
    return list.sort((a, b) =>
      sortBy === "margin"
        ? b.margem_estimada_pct - a.margem_estimada_pct
        : b.score_fiscal - a.score_fiscal,
    );
  }, [alertsQuery.data, sortBy]);

  return (
    <div className="flex flex-col gap-4">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-md border border-border-default bg-surface">
            <PackageCheck size={16} strokeWidth={1.5} className="text-positive" />
          </span>
          <div>
            <h1 className="text-lg font-semibold leading-tight tracking-[-0.02em] text-text-primary">
              Catálogo de Margem & Central de Alertas
            </h1>
            <span className="font-mono-num text-[11px] text-text-muted">
              TENANT: {activeTenant} · MATCH AUTOMÁTICO (EDITAL × MARGEM × LIQUIDEZ)
            </span>
          </div>
        </div>

        <div className="flex items-center gap-2">
          {hasRole("admin") ? (
            <Input
              value={tenantOverride}
              onChange={(e) => setTenantOverride(e.target.value)}
              placeholder={`Tenant (${defaultTenant})`}
              className="w-40 font-mono-num"
            />
          ) : null}
          {alertsQuery.data ? (
            <Badge variant="positive">
              <Activity size={11} strokeWidth={1.75} />
              {alertsQuery.data.query_ms.toFixed(1)}ms
            </Badge>
          ) : null}
        </div>
      </div>

      {/* Bento 12 Colunas: Cadastro SKU (5) + Feed de Alertas (7) */}
      <section className="grid grid-cols-1 gap-3 lg:grid-cols-12">
        {/* Form Catálogo */}
        <Card className="lg:col-span-5">
          <CardHeader className="border-b border-border-default pb-3">
            <div className="flex items-center gap-2">
              <Plus size={15} strokeWidth={1.5} className="text-action" />
              <CardTitle>Cadastrar / Atualizar SKU</CardTitle>
            </div>
            <Badge variant={canEdit ? "positive" : "neutral"}>
              {canEdit ? "Edição ativa" : "Somente leitura"}
            </Badge>
          </CardHeader>

          <CardContent className="pt-4">
            {!canEdit ? (
              <div className="flex items-center gap-2 rounded-md border border-border-default bg-canvas/80 p-3 text-[12px] text-text-secondary">
                <Lock size={14} strokeWidth={1.5} className="shrink-0 text-text-muted" />
                <span>
                  Sua role (<span className="font-mono-num text-text-primary">{user?.role ?? "viewer"}</span>) permite
                  apenas leitura dos alertas. Solicite permissão <span className="font-mono-num">analyst</span> ao admin.
                </span>
              </div>
            ) : (
              <form onSubmit={handleSubmit} className="flex flex-col gap-3">
                <div className="grid grid-cols-2 gap-2.5">
                  <div className="flex flex-col gap-1">
                    <label className="text-[11px] uppercase tracking-[0.05em] text-text-secondary">
                      Código SKU
                    </label>
                    <Input
                      value={skuCode}
                      onChange={(e) => setSkuCode(e.target.value)}
                      placeholder="SKU-DIP-500"
                      className="font-mono-num"
                      required
                    />
                  </div>
                  <div className="flex flex-col gap-1">
                    <label className="text-[11px] uppercase tracking-[0.05em] text-text-secondary">
                      CATMAT
                    </label>
                    <Input
                      value={catmat}
                      onChange={(e) => setCatmat(e.target.value)}
                      placeholder="267203"
                      className="font-mono-num"
                    />
                  </div>
                </div>

                <div className="flex flex-col gap-1">
                  <label className="text-[11px] uppercase tracking-[0.05em] text-text-secondary">
                    Descrição do Item
                  </label>
                  <Input
                    value={descricao}
                    onChange={(e) => setDescricao(e.target.value)}
                    placeholder="Dipirona Sódica 500mg Comprimido"
                    required
                  />
                </div>

                <div className="grid grid-cols-3 gap-2.5">
                  <div className="flex flex-col gap-1">
                    <label className="text-[11px] uppercase tracking-[0.05em] text-text-secondary">
                      Custo (R$)
                    </label>
                    <Input
                      type="number"
                      step="0.01"
                      min="0.01"
                      value={custo}
                      onChange={(e) => setCusto(e.target.value)}
                      placeholder="0.16"
                      className="font-mono-num"
                      required
                    />
                  </div>
                  <div className="flex flex-col gap-1">
                    <label className="text-[11px] uppercase tracking-[0.05em] text-text-secondary">
                      Margem Mín %
                    </label>
                    <Input
                      type="number"
                      step="1"
                      min="1"
                      value={margemMin}
                      onChange={(e) => setMargemMin(e.target.value)}
                      className="font-mono-num"
                    />
                  </div>
                  <div className="flex flex-col gap-1">
                    <label className="text-[11px] uppercase tracking-[0.05em] text-text-secondary">
                      Score Mín
                    </label>
                    <Input
                      type="number"
                      step="1"
                      min="0"
                      max="100"
                      value={minScore}
                      onChange={(e) => setMinScore(e.target.value)}
                      className="font-mono-num"
                    />
                  </div>
                </div>

                {feedback ? (
                  <div
                    className={`flex items-center gap-1.5 rounded-md border px-2.5 py-2 text-[12px] ${
                      feedback.ok
                        ? "border-positive/30 bg-positive/10 text-positive"
                        : "border-critical/30 bg-critical/10 text-critical"
                    }`}
                  >
                    {feedback.ok ? (
                      <CheckCircle2 size={14} strokeWidth={1.5} />
                    ) : (
                      <AlertTriangle size={14} strokeWidth={1.5} />
                    )}
                    <span>{feedback.text}</span>
                  </div>
                ) : null}

                <Button
                  type="submit"
                  variant="primary"
                  size="md"
                  disabled={upsertMutation.isPending}
                >
                  <Plus size={14} strokeWidth={1.5} />
                  {upsertMutation.isPending ? "Salvando..." : "Salvar SKU no Catálogo"}
                </Button>
              </form>
            )}
          </CardContent>
        </Card>

        {/* Feed de Alertas de Match */}
        <Card className="lg:col-span-7">
          <CardHeader className="flex-wrap border-b border-border-default pb-3">
            <div className="flex items-center gap-2">
              <Bell size={15} strokeWidth={1.5} className="text-action" />
              <CardTitle>Alertas de Match ({sortedAlerts.length})</CardTitle>
            </div>
            <div className="flex items-center gap-1.5">
              <Button
                variant={sortBy === "margin" ? "action" : "outline"}
                size="sm"
                onClick={() => setSortBy("margin")}
              >
                Maior Margem
              </Button>
              <Button
                variant={sortBy === "fiscal" ? "action" : "outline"}
                size="sm"
                onClick={() => setSortBy("fiscal")}
              >
                Maior Liquidez
              </Button>
              <Button
                variant="ghost"
                size="icon"
                onClick={() => void alertsQuery.refetch()}
                aria-label="Atualizar alertas"
              >
                <RefreshCw size={13} strokeWidth={1.5} />
              </Button>
            </div>
          </CardHeader>

          <CardContent className="flex flex-col gap-2.5 pt-4">
            {alertsQuery.isLoading ? (
              Array.from({ length: 4 }).map((_, i) => (
                <Skeleton key={i} className="h-20 w-full" />
              ))
            ) : alertsQuery.isError ? (
              <div className="flex items-center gap-2 text-[13px] text-critical">
                <AlertTriangle size={15} strokeWidth={1.5} />
                <span>Falha ao carregar alertas do tenant {activeTenant}.</span>
              </div>
            ) : sortedAlerts.length === 0 ? (
              <div className="py-6 text-[13px] text-text-secondary">
                Nenhum alerta de match gerado para <span className="font-mono-num text-text-primary">{activeTenant}</span> ainda.
                Cadastre seus SKUs ao lado para ativar o matcher automático.
              </div>
            ) : (
              sortedAlerts.map((a) => {
                const marginBadge =
                  a.margem_estimada_pct >= 20
                    ? { label: "Margem Viável", variant: "positive" as const }
                    : { label: "Margem Apertada", variant: "warning" as const };
                const riskBad = a.score_fiscal < 50;

                return (
                  <div
                    key={a.alert_key}
                    className="flex flex-col gap-2 rounded-md border border-border-default bg-canvas/70 p-3.5"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-1.5">
                        <Badge variant="neutral">{a.sku_code}</Badge>
                        <Badge variant={marginBadge.variant}>
                          {marginBadge.label} · {formatPercent(a.margem_estimada_pct, true)}
                        </Badge>
                        {riskBad ? (
                          <Badge variant="critical">Órgão Risco Fiscal</Badge>
                        ) : (
                          <Badge variant="action">
                            Liquidez {a.score_fiscal.toFixed(0)} · {a.faixa_risco}
                          </Badge>
                        )}
                      </div>
                      <span className="font-mono-num text-[11px] text-text-muted">
                        {formatDateBR(a.created_at)}
                      </span>
                    </div>

                    <div className="text-[13px] font-medium text-text-primary">
                      {a.descricao_item}
                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-2 font-mono-num text-[11px] text-text-secondary">
                      <span>
                        Ref. {formatBRL(a.preco_referencia)} · Custo {formatBRL(a.custo_unitario)} ·{" "}
                        {a.uf} ({a.codigo_ibge})
                      </span>
                      <div className="flex items-center gap-2">
                        <Link
                          href={`/fiscal/?ibge=${a.codigo_ibge}`}
                          className="inline-flex items-center gap-0.5 text-action hover:underline"
                        >
                          Órgão <ArrowUpRight size={11} strokeWidth={1.5} />
                        </Link>
                        <Link
                          href="/prices/"
                          className="inline-flex items-center gap-0.5 text-text-primary hover:underline"
                        >
                          Simular <ArrowUpRight size={11} strokeWidth={1.5} />
                        </Link>
                      </div>
                    </div>
                  </div>
                );
              })
            )}
          </CardContent>
        </Card>
      </section>
    </div>
  );
}
