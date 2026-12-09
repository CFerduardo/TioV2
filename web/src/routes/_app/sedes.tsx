import { useQuery, useQueryClient } from "@tanstack/react-query";
import { createFileRoute, redirect } from "@tanstack/react-router";
import { useState } from "react";
import { Alert } from "@/components/arc/alert/alert";
import { Skeleton } from "@/components/arc/skeleton/skeleton";
import { SedesLista } from "@/components/ui/sedes-lista";
import { estadoSedesQuery, refrescarEstadoSedes } from "@/lib/sedes";
import { meQuery } from "@/lib/session";

export const Route = createFileRoute("/_app/sedes")({
  beforeLoad: async ({ context }) => {
    const me = await context.queryClient.ensureQueryData(meQuery);
    if (!me?.permisos.includes("sedes.ver")) throw redirect({ to: "/" });
  },
  component: SedesPage,
});

function SedesPage() {
  const qc = useQueryClient();
  const { data, isPending, isError, error, refetch } = useQuery(estadoSedesQuery);
  const [refrescando, setRefrescando] = useState(false);

  async function refrescar() {
    setRefrescando(true);
    try {
      qc.setQueryData(estadoSedesQuery.queryKey, await refrescarEstadoSedes());
    } finally {
      setRefrescando(false);
    }
  }

  if (isError) {
    return (
      <Alert tone="danger" title="No se pudo revisar las sedes">
        {error.message}{" "}
        <button type="button" className="text-link underline" onClick={() => refetch()}>
          Reintentar
        </button>
      </Alert>
    );
  }

  if (isPending || !data) {
    return (
      <div aria-busy className="grid gap-4">
        <Skeleton lines={3} label="Cargando" className="rounded-[var(--radius-surface)] bg-surface p-6" />
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} lines={2} label="Cargando" className="rounded-[var(--radius-panel)] bg-surface p-5" />
          ))}
        </div>
        <Skeleton lines={8} label="Revisando sedes" className="rounded-[var(--radius-surface)] bg-surface p-5" />
      </div>
    );
  }

  return <SedesLista data={data} refrescar={refrescar} refrescando={refrescando} />;
}
