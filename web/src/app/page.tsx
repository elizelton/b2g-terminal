"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { ArrowRight, Terminal } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { b2gApi } from "@/lib/api";

export default function HomePage() {
  const health = useQuery({
    queryKey: ["healthz"],
    queryFn: () => b2gApi.health(),
  });

  return (
    <main className="flex min-h-screen flex-col items-center justify-center bg-canvas p-6">
      <Card className="w-full max-w-lg">
        <CardHeader className="border-b border-border-default pb-3">
          <div className="flex items-center gap-2">
            <Terminal size={16} strokeWidth={1.5} className="text-text-secondary" />
            <CardTitle>B2G Intelligence Terminal</CardTitle>
          </div>
          {health.isSuccess ? (
            <Badge variant="positive">API OK</Badge>
          ) : health.isLoading ? (
            <Badge variant="neutral">Verificando API...</Badge>
          ) : (
            <Badge variant="warning">API Offline (modo estático)</Badge>
          )}
        </CardHeader>
        <CardContent className="flex flex-col gap-4 pt-4">
          <p className="text-[13px] leading-relaxed text-text-secondary">
            Fundação Next.js Static Export + Design System{" "}
            <span className="font-mono-num text-text-primary">Precision Terminal</span>{" "}
            (M5.1 / SPE-37). Valide os tokens, tipografia tabular e componentes no
            Styleguide antes de escalar para o App Shell e telas de negócio.
          </p>
          <div className="flex items-center justify-between gap-2">
            <span className="font-mono-num text-[11px] text-text-muted">
              Inter · JetBrains Mono · Lucide
            </span>
            <Link href="/styleguide">
              <Button variant="primary" size="md">
                Abrir Styleguide
                <ArrowRight size={14} strokeWidth={1.5} />
              </Button>
            </Link>
          </div>
        </CardContent>
      </Card>
    </main>
  );
}
