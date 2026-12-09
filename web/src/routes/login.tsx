import { createFileRoute, redirect, useNavigate } from "@tanstack/react-router";
import { useState, type FormEvent } from "react";
import { Alert } from "@/components/arc/alert/alert";
import { Button } from "@/components/arc/button/button";
import { Input } from "@/components/arc/input/input";
import { PasswordField } from "@/components/arc/password-field/password-field";
import { AreaDot } from "@/components/ui/area-dot";
import { BrandLogo } from "@/components/ui/brand-logo";
import { AREAS } from "@/lib/modulos";
import { meQuery, useLogin } from "@/lib/session";

/** Solo rutas internas: evita redirigir fuera del sistema con un enlace manipulado. */
const destinoSeguro = (v?: string) => (v && v.startsWith("/") && !v.startsWith("//") ? v : "/");

export const Route = createFileRoute("/login")({
  validateSearch: (s: Record<string, unknown>): { volver?: string } => (typeof s.volver === "string" ? { volver: s.volver } : {}),
  beforeLoad: async ({ context, search }) => {
    const me = await context.queryClient.ensureQueryData(meQuery).catch(() => null);
    if (me) throw redirect({ to: destinoSeguro(search.volver) });
  },
  component: LoginPage,
});

function LoginPage() {
  const { volver } = Route.useSearch();
  const navigate = useNavigate();
  const login = useLogin();
  const [error, setError] = useState<string | null>(null);

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    setError(null);
    try {
      await login.mutateAsync({ usuario: String(f.get("usuario") ?? ""), clave: String(f.get("clave") ?? "") });
      await navigate({ to: destinoSeguro(volver) });
    } catch (err) {
      setError(err instanceof Error ? err.message : "No se pudo iniciar sesión");
    }
  }

  return (
    <main className="grid min-h-svh lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)]">
      <section className="on-brand relative hidden flex-col justify-between overflow-hidden p-12 lg:flex" aria-label="TIO AMMI">
        <BrandLogo className="h-14 self-start" />
        <div className="max-w-md">
          <h1 className="font-[family-name:var(--font-display)] text-[length:var(--text-3xl)] leading-[1.1] font-medium tracking-[var(--tracking-display)]">
            Operaciones de todas las sedes, en un solo lugar
          </h1>
          <p className="mt-4 text-[length:var(--text-base)] text-secondary">
            Inventario, ventas, compras, precios y tributos de las tiendas, Central e Importadora.
          </p>
        </div>
        <ul className="grid grid-cols-2 gap-x-6 gap-y-2.5 text-[13px] text-secondary" aria-label="Áreas del sistema">
          {AREAS.map((a) => (
            <li key={a.id} className="flex items-center gap-2.5">
              <AreaDot color={a.color} className="size-2.5" />
              {a.nombre}
            </li>
          ))}
        </ul>
        {/* Franja con los colores de las áreas al pie del panel de marca. */}
        <div aria-hidden className="absolute inset-x-0 bottom-0 flex h-1.5">
          {AREAS.map((a) => (
            <span key={a.id} className="flex-1" style={{ background: a.color }} />
          ))}
        </div>
      </section>

      <section className="grid place-items-center bg-background px-4 py-12">
        <div className="w-full max-w-[22rem]">
          <div className="mb-8 flex flex-col items-center text-center lg:items-start lg:text-left">
            <BrandLogo className="mb-6 h-16 lg:hidden" />
            <h2 className="text-[length:var(--text-xl)] font-medium tracking-[-0.02em]">Iniciar sesión</h2>
            <p className="mt-1 text-[13px] text-secondary">Use el usuario que le asignó Tecnología.</p>
          </div>
          <div className="rounded-xl border border-border bg-surface p-6 shadow-[var(--shadow-raised)]">
            <form onSubmit={onSubmit} className="grid gap-5">
              <Input label="Usuario" name="usuario" autoComplete="username" autoFocus required />
              <PasswordField label="Clave" name="clave" autoComplete="current-password" required messages={{ showPassword: "Mostrar clave", hidePassword: "Ocultar clave" }} />
              {error && (
                <Alert tone="danger" title="No se pudo entrar">
                  {error}
                </Alert>
              )}
              <Button type="submit" size="lg" loading={login.isPending}>
                Entrar
              </Button>
            </form>
          </div>
          <p className="mt-6 text-center text-xs text-muted lg:text-left">¿Olvidó su clave? Pida a Tecnología que la restablezca.</p>
        </div>
      </section>
    </main>
  );
}
