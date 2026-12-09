import { createFileRoute, redirect } from "@tanstack/react-router";
import { CargasPanel } from "@/components/ui/cargas-panel";
import { meQuery } from "@/lib/session";

export const Route = createFileRoute("/_app/cargas")({
  beforeLoad: async ({ context }) => {
    const me = await context.queryClient.ensureQueryData(meQuery);
    if (!me?.permisos.includes("sedes.ver")) throw redirect({ to: "/" });
  },
  component: CargasPanel,
});
