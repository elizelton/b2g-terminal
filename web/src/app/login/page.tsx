"use client";

import { useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Lock, Radar } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { ApiError, b2gApi } from "@/lib/api";

export default function LoginPage() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      const res = await b2gApi.auth.login(email.trim(), password);
      queryClient.setQueryData(["auth", "me"], res.user);
      router.replace("/");
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError("Falha de conexão com a b2g-api");
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main className="flex min-h-screen items-center justify-center bg-canvas p-6">
      <Card className="w-full max-w-sm">
        <CardHeader className="border-b border-border-default pb-3">
          <div className="flex items-center gap-2">
            <Radar size={16} strokeWidth={1.5} className="text-action" />
            <CardTitle>B2G Intelligence Terminal</CardTitle>
          </div>
          <span className="font-mono-num text-[11px] text-text-muted">AUTH · RBAC</span>
        </CardHeader>

        <CardContent className="pt-4">
          <form onSubmit={(e) => void onSubmit(e)} className="flex flex-col gap-3">
            <div className="flex flex-col gap-1.5">
              <label
                htmlFor="email"
                className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-secondary"
              >
                E-mail
              </label>
              <Input
                id="email"
                type="email"
                autoComplete="email"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="admin@b2g.io"
              />
            </div>

            <div className="flex flex-col gap-1.5">
              <label
                htmlFor="password"
                className="text-[11px] font-medium uppercase tracking-[0.05em] text-text-secondary"
              >
                Senha
              </label>
              <Input
                id="password"
                type="password"
                autoComplete="current-password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="••••••••"
              />
            </div>

            {error ? (
              <div className="flex items-center gap-1.5 rounded-md border border-critical/30 bg-critical/10 px-2.5 py-2 text-[12px] text-critical">
                <AlertTriangle size={14} strokeWidth={1.5} className="shrink-0" />
                <span>{error}</span>
              </div>
            ) : null}

            <Button
              type="submit"
              variant="primary"
              size="lg"
              disabled={submitting}
              className="mt-1 w-full"
            >
              <Lock size={14} strokeWidth={1.5} />
              {submitting ? "Autenticando..." : "Entrar no Terminal"}
            </Button>
          </form>
        </CardContent>
      </Card>
    </main>
  );
}
