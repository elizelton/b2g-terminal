"use client";

import { createContext, useCallback, useContext, useMemo, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAuth } from "@/components/providers/auth-provider";
import {
  b2gApi,
  type NicheDefinition,
  type TenantWorkspace,
  type TenantWorkspaceInput,
} from "@/lib/api";

const DEFAULT_NICHES = [
  "saude",
  "obras_engenharia",
  "alimentacao",
  "frota_logistica",
  "ti_software",
  "educacao",
  "facilities",
  "suprimentos",
];

const FALLBACK_WORKSPACE: TenantWorkspace = {
  tenant_id: "default",
  region_name: "Campos Gerais · PR",
  uf: "PR",
  ibge_codes: [],
  enabled_niches: DEFAULT_NICHES,
  tax_rate_pct: 6,
  is_default: true,
};

interface WorkspaceContextValue {
  workspace: TenantWorkspace;
  niches: NicheDefinition[];
  isLoading: boolean;
  isSaving: boolean;
  isNicheEnabled: (slug: string) => boolean;
  saveWorkspace: (input: TenantWorkspaceInput) => Promise<TenantWorkspace>;
}

const WorkspaceContext = createContext<WorkspaceContextValue | null>(null);

export function WorkspaceProvider({ children }: { children: ReactNode }) {
  const { user } = useAuth();
  const queryClient = useQueryClient();
  const tenantId = user?.tenant_id ?? "";

  const nichesQuery = useQuery({
    queryKey: ["taxonomy-niches"],
    queryFn: () => b2gApi.taxonomyNiches(),
    enabled: Boolean(user),
    staleTime: 10 * 60_000,
  });

  const workspaceQuery = useQuery({
    queryKey: ["tenant-workspace", tenantId],
    queryFn: () => b2gApi.getWorkspace(tenantId),
    enabled: Boolean(tenantId),
    staleTime: 60_000,
  });

  const saveMutation = useMutation({
    mutationFn: (input: TenantWorkspaceInput) => b2gApi.putWorkspace(tenantId, input),
    onSuccess: (saved) => {
      queryClient.setQueryData(["tenant-workspace", tenantId], saved);
      void queryClient.invalidateQueries({ queryKey: ["region-tenders"] });
      void queryClient.invalidateQueries({ queryKey: ["pre-edital-expiring"] });
    },
  });

  const workspace = useMemo<TenantWorkspace>(
    () =>
      workspaceQuery.data ?? {
        ...FALLBACK_WORKSPACE,
        tenant_id: tenantId || "default",
      },
    [workspaceQuery.data, tenantId],
  );

  const enabledSet = useMemo(
    () => new Set(workspace.enabled_niches.length > 0 ? workspace.enabled_niches : DEFAULT_NICHES),
    [workspace.enabled_niches],
  );

  const isNicheEnabled = useCallback(
    (slug: string) => enabledSet.has(slug),
    [enabledSet],
  );

  const saveWorkspace = useCallback(
    (input: TenantWorkspaceInput) => saveMutation.mutateAsync(input),
    [saveMutation],
  );

  const value = useMemo<WorkspaceContextValue>(
    () => ({
      workspace,
      niches: nichesQuery.data?.niches ?? [],
      isLoading: workspaceQuery.isLoading || nichesQuery.isLoading,
      isSaving: saveMutation.isPending,
      isNicheEnabled,
      saveWorkspace,
    }),
    [
      workspace,
      nichesQuery.data,
      workspaceQuery.isLoading,
      nichesQuery.isLoading,
      saveMutation.isPending,
      isNicheEnabled,
      saveWorkspace,
    ],
  );

  return (
    <WorkspaceContext.Provider value={value}>{children}</WorkspaceContext.Provider>
  );
}

export function useWorkspace() {
  const ctx = useContext(WorkspaceContext);
  if (!ctx) {
    throw new Error("useWorkspace deve ser usado dentro de WorkspaceProvider");
  }
  return ctx;
}
