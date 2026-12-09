import { createFileRoute, redirect } from "@tanstack/react-router";
import { AuditoriaResumen } from "@/components/ui/auditoria";
import { meQuery } from "@/lib/session";

export const Route = createFileRoute("/_app/auditoria")({
  beforeLoad: async ({ context }) => {
    const me = await context.queryClient.ensureQueryData(meQuery);
    if (!me?.permisos.includes("admin.auditoria")) throw redirect({ to: "/" });
  },
  component: AuditoriaResumen,
});
