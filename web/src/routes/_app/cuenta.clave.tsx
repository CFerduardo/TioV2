import { createFileRoute } from "@tanstack/react-router";
import { CambiarClaveForm } from "@/components/ui/cambiar-clave-form";
import { PageHeader } from "@/components/ui/page-header";

export const Route = createFileRoute("/_app/cuenta/clave")({ component: ClavePage });

function ClavePage() {
  return (
    <div className="max-w-[30rem]">
      <PageHeader title="Cambiar mi clave" description="Al guardar, se cierran las demás sesiones abiertas con su usuario." />
      <div className="rounded-xl border border-border bg-surface p-6">
        <CambiarClaveForm />
      </div>
    </div>
  );
}
