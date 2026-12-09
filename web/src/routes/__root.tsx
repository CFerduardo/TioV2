import type { QueryClient } from "@tanstack/react-query";
import { createRootRouteWithContext, Link, Outlet } from "@tanstack/react-router";
import { EmptyState } from "@/components/arc/empty-state/empty-state";
import { ToastStack, ToastStackProvider } from "@/components/arc/toast-stack/toast-stack";

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: () => (
    <ToastStackProvider duration={4000}>
      <Outlet />
      <ToastStack label="Notificaciones" position="bottom-right" />
    </ToastStackProvider>
  ),
  notFoundComponent: () => (
    <div className="mx-auto max-w-xl px-4 py-24">
      <EmptyState
        title="Esta página no existe"
        description="Puede que el enlace esté mal escrito o que el módulo todavía no esté disponible."
        action={
          <Link to="/" className="text-link underline-offset-4 hover:underline">
            Volver al inicio
          </Link>
        }
      />
    </div>
  ),
});
