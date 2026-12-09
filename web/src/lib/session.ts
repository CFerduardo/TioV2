import { queryOptions, useMutation, useQueryClient, useSuspenseQuery } from "@tanstack/react-query";
import { api, ApiError, unwrap, type Me } from "@/api/client";

/** Sesión actual. `null` = sin sesión (401); cualquier otro error se propaga. */
export const meQuery = queryOptions({
  queryKey: ["me"],
  queryFn: async (): Promise<Me | null> => {
    try {
      return await unwrap(api.GET("/api/me"));
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) return null;
      throw e;
    }
  },
  staleTime: 60_000,
});

export function useMe(): Me {
  const { data } = useSuspenseQuery(meQuery);
  if (!data) throw new ApiError(401, "Sin sesión");
  return data;
}

export function useCan() {
  const me = useMe();
  return (permiso: string) => me.permisos.includes(permiso);
}

export function useLogin() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { usuario: string; clave: string }) => unwrap(api.POST("/api/auth/login", { body })),
    onSuccess: (me) => qc.setQueryData(meQuery.queryKey, me),
  });
}

export function useLogout() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => unwrap(api.POST("/api/auth/logout")),
    onSettled: () => {
      qc.clear();
      qc.setQueryData(meQuery.queryKey, null);
    },
  });
}

export function useCambiarClave() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { actual: string; nueva: string }) => unwrap(api.POST("/api/me/clave", { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: meQuery.queryKey }),
  });
}

/** Iniciales para el avatar. */
export function iniciales(nombre: string) {
  return nombre
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0]!.toUpperCase())
    .join("");
}
