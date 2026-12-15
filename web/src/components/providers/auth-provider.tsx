"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  type ReactNode,
} from "react";
import { usePathname, useRouter } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, b2gApi, type AuthPrincipal, type Role } from "@/lib/api";

interface AuthContextValue {
  user: AuthPrincipal | null;
  isLoading: boolean;
  isAuthenticated: boolean;
  hasRole: (...roles: Role[]) => boolean;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

const PUBLIC_PATHS = ["/login", "/styleguide"];

function isPublicPath(pathname: string): boolean {
  const clean = pathname.replace(/\/+$/, "") || "/";
  return PUBLIC_PATHS.includes(clean);
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const pathname = usePathname() ?? "/";
  const router = useRouter();
  const queryClient = useQueryClient();
  const publicRoute = isPublicPath(pathname);

  const meQuery = useQuery({
    queryKey: ["auth", "me"],
    queryFn: async () => {
      const res = await b2gApi.auth.me();
      return res.user;
    },
    retry: false,
    staleTime: 60_000,
    enabled: !publicRoute,
  });

  useEffect(() => {
    if (publicRoute) return;
    if (meQuery.isError && meQuery.error instanceof ApiError && meQuery.error.status === 401) {
      router.replace("/login/");
    }
  }, [publicRoute, meQuery.isError, meQuery.error, router]);

  const user = meQuery.data ?? null;

  const hasRole = useCallback(
    (...roles: Role[]) => {
      if (!user) return false;
      return roles.includes(user.role);
    },
    [user],
  );

  const logout = useCallback(async () => {
    try {
      await b2gApi.auth.logout();
    } finally {
      queryClient.removeQueries({ queryKey: ["auth", "me"] });
      router.replace("/login/");
    }
  }, [queryClient, router]);

  return (
    <AuthContext.Provider
      value={{
        user,
        isLoading: !publicRoute && meQuery.isLoading,
        isAuthenticated: user !== null,
        hasRole,
        logout,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth deve ser usado dentro de AuthProvider");
  }
  return ctx;
}
