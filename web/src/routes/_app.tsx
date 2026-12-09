import { createFileRoute, Outlet, redirect } from "@tanstack/react-router";
import { AppShell } from "@/components/shell/app-shell";
import { BrandLogo } from "@/components/ui/brand-logo";
import { CambiarClaveForm } from "@/components/ui/cambiar-clave-form";
import { meQuery, useMe } from "@/lib/session";

export const Route = createFileRoute("/_app")({
  beforeLoad: async ({ context, location }) => {
    const me = await context.queryClient.ensureQueryData(meQuery);
    if (!me) throw redirect({ to: "/login", search: { volver: location.href } });
  },
  component: AppLayout,
});

function AppLayout() {
  const me = useMe();
  if (me.debeCambiarClave) return <ClaveObligatoria nombre={me.nombre} />;
  return (
    <AppShell>
      <Outlet />
    </AppShell>
  );
}

/** Primer ingreso (o clave restablecida): no se puede usar el sistema hasta definir una clave propia. */
function ClaveObligatoria({ nombre }: { nombre: string }) {
  return (
    <main className="grid min-h-svh place-items-center bg-background px-4 py-12">
      <div className="w-full max-w-[24rem]">
        <div className="mb-8 flex flex-col items-center text-center">
          <BrandLogo className="mb-6 h-14" />
          <h1 className="text-[length:var(--text-xl)] font-medium tracking-[-0.02em]">Defina su clave, {nombre.split(" ")[0]}</h1>
          <p className="mt-1 text-[13px] text-secondary">Es su primer ingreso o su clave fue restablecida. Elija una clave que solo usted conozca.</p>
        </div>
        <div className="rounded-xl border border-border bg-surface p-6 shadow-[var(--shadow-raised)]">
          <CambiarClaveForm />
        </div>
      </div>
    </main>
  );
}
