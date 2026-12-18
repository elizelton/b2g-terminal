"use client";

import { useState, type ReactNode } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { LogOut } from "lucide-react";
import { CommandPalette } from "@/components/layout/command-palette";
import { useAuth } from "@/components/providers/auth-provider";
import { useWorkspace } from "@/components/providers/workspace-provider";
import { b2gApi } from "@/lib/api";
import { cn } from "@/lib/utils";

const FULLSCREEN_PATHS = ["/login", "/styleguide"];

function cleanPath(p: string): string {
  return p.replace(/\/+$/, "") || "/";
}

function formatTaxRate(rate: number): string {
  if (!Number.isFinite(rate)) return "6";
  const rounded = Math.round(rate * 100) / 100;
  return Number.isInteger(rounded)
    ? String(rounded)
    : String(rounded).replace(".", ",");
}

export function AppShell({ children }: { children: ReactNode }) {
  const pathname = usePathname() ?? "/";
  const current = cleanPath(pathname);
  const [cmdOpen, setCmdOpen] = useState(false);
  const { user, isLoading, logout } = useAuth();
  const { workspace } = useWorkspace();

  const decisionsQuery = useQuery({
    queryKey: ["tenant-decisions", user?.tenant_id ?? ""],
    queryFn: () => b2gApi.listDecisions(user!.tenant_id),
    enabled: Boolean(user?.tenant_id),
  });

  if (FULLSCREEN_PATHS.includes(current)) {
    return <>{children}</>;
  }

  const activeDecisionsCount = (decisionsQuery.data?.decisions ?? []).filter(
    (d) => d.status !== "discarded",
  ).length;

  const isOpportunitiesActive = current === "/" || current === "/analyze";
  const isPipelineActive = current === "/pipeline";
  const taxRateLabel = formatTaxRate(workspace.tax_rate_pct ?? 6);
  const ufLabel = (workspace.uf || "PR").toUpperCase();

  return (
    <div className="flex min-h-screen flex-col bg-[#FFFFFF] text-[#0B0C0C]">
      <header className="border-b border-[#8EB8DC] bg-[#FFFFFF]">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between gap-4 px-6">
          {/* Esquerda: Marca */}
          <Link
            href="/"
            className="flex h-16 shrink-0 flex-col justify-center leading-none"
          >
            <span className="text-[14px] font-bold tracking-tight text-[#0B0C0C]">
              B2G INTELLIGENCE
            </span>
            <span className="mt-1 text-[11px] font-medium uppercase tracking-[0.06em] text-[#484949]">
              SUPRIMENTOS ME/EPP
            </span>
          </Link>

          {/* Centro: 2 abas */}
          <nav
            aria-label="Navegação principal"
            className="flex h-16 items-stretch gap-6 overflow-x-auto"
          >
            <Link
              href="/"
              aria-current={isOpportunitiesActive ? "page" : undefined}
              className={cn(
                "inline-flex shrink-0 items-center border-b-[3px] px-1 text-[14px] whitespace-nowrap transition-colors",
                isOpportunitiesActive
                  ? "border-[#1D70B8] font-semibold text-[#1A65A6]"
                  : "border-transparent font-medium text-[#484949] hover:border-[#CECECE] hover:text-[#0B0C0C]",
              )}
            >
              Oportunidades
            </Link>

            <Link
              href="/pipeline/"
              aria-current={isPipelineActive ? "page" : undefined}
              className={cn(
                "inline-flex shrink-0 items-center border-b-[3px] px-1 text-[14px] whitespace-nowrap transition-colors",
                isPipelineActive
                  ? "border-[#1D70B8] font-semibold text-[#1A65A6]"
                  : "border-transparent font-medium text-[#484949] hover:border-[#CECECE] hover:text-[#0B0C0C]",
              )}
            >
              <span>Meu Funil ({activeDecisionsCount})</span>
            </Link>
          </nav>

          {/* Direita: Perfil fiscal + Sair */}
          <div className="flex shrink-0 items-center gap-4">
            <Link
              href="/settings/"
              className="text-[13px] font-medium text-[#1A65A6] underline underline-offset-4 hover:text-[#0B0C0C] whitespace-nowrap"
            >
              {ufLabel} · Simples {taxRateLabel}%
            </Link>

            {isLoading ? null : user ? (
              <button
                type="button"
                onClick={() => void logout()}
                title="Sair"
                aria-label="Sair"
                className="inline-flex h-8 items-center gap-1 rounded px-2 text-[12px] font-medium text-[#484949] transition-colors hover:bg-[#F3F3F3] hover:text-[#0B0C0C] cursor-pointer"
              >
                <LogOut size={13} strokeWidth={1.5} />
                <span className="hidden sm:inline">Sair</span>
              </button>
            ) : (
              <Link
                href="/login/"
                className="inline-flex h-8 items-center border border-[#CECECE] px-2.5 text-[12px] font-medium text-[#0B0C0C] hover:border-[#0B0C0C]"
              >
                Entrar
              </Link>
            )}
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-6xl flex-1 px-6 py-8">
        {children}
      </main>

      <CommandPalette open={cmdOpen} onOpenChange={setCmdOpen} />
    </div>
  );
}
