import { Link, useNavigate } from "@tanstack/react-router";
import { ArrowLeft, ArrowRight, ExternalLink } from "lucide-react";
import type { CSSProperties } from "react";
import { Button } from "@/components/arc/button/button";
import { EmptyState } from "@/components/arc/empty-state/empty-state";
import { AreaDot } from "@/components/ui/area-dot";
import { Entrada } from "@/components/ui/tareas";
import { FUERTE, TarjetaOpcion } from "@/components/ui/tarjeta-opcion";
import { TextoArc } from "@/components/ui/texto-arc";
import { accion, type Area, type Modulo, type Tarea } from "@/lib/modulos";
import { cn } from "@/lib/utils";

const SISTEMA_ANTERIOR = import.meta.env.VITE_SISTEMA_ANTERIOR_URL as string | undefined;

const titular = "font-[family-name:var(--font-display)] text-[length:var(--text-3xl)] leading-tight font-normal tracking-[var(--tracking-display)] text-balance";

type Props = { m: Modulo; area: Area; permitido: boolean; otras: Tarea[] };

/** Botones de Arc teñidos con el tono fuerte del área (Arc pinta el primario con --foreground). */
function Acciones({ permitido }: { permitido: boolean }) {
  const navigate = useNavigate();
  return (
    <div className="flex flex-wrap justify-center gap-2" style={{ "--foreground": FUERTE, "--background": "var(--sobre-fuerte)" } as CSSProperties}>
      {permitido && SISTEMA_ANTERIOR && (
        <Button variant="primary" onClick={() => window.open(SISTEMA_ANTERIOR, "_blank", "noopener")}>
          <ExternalLink size={16} aria-hidden />
          Abrir el sistema anterior
        </Button>
      )}
      <Button variant={permitido && SISTEMA_ANTERIOR ? "secondary" : "primary"} onClick={() => void navigate({ to: "/" })}>
        <ArrowLeft size={16} aria-hidden />
        Volver al inicio
      </Button>
    </div>
  );
}

function Estado({ m, permitido }: { m: Modulo; permitido: boolean }) {
  return permitido ? (
    <EmptyState
      label="Estado de la tarea"
      icon={<m.icon style={{ color: FUERTE }} />}
      title="Esta tarea se está trasladando al sistema nuevo"
      description="Mientras tanto, siga haciéndola en el sistema anterior. Aparecerá aquí, en el mismo lugar, en cuanto esté lista."
      action={<Acciones permitido />}
    />
  ) : (
    <EmptyState
      label="Sin acceso"
      title="No tiene acceso a esta tarea"
      description="Su rol no incluye esta tarea. Si la necesita, pídala al departamento de Tecnología."
      action={<Acciones permitido={false} />}
    />
  );
}

function TituloOtras({ area }: { area: Area }) {
  return (
    <h2 id="otras" className="flex items-center gap-2.5 text-[length:var(--text-lg)] font-medium">
      <AreaDot color={area.color} className="size-3 rounded-[4px]" />
      <TextoArc texto={`Otras tareas de ${area.nombre}`} retraso={0.3} />
    </h2>
  );
}

/**
 * Página de una tarea en migración: estructura clara y el color de su área en los detalles (pastilla
 * del área, titular e icono, panel de estado tintado, botones y fichas de las otras tareas del área).
 * Todo el texto entra con la animación palabra por palabra de Arc.
 */

/** Encabezado de una tarea: pastilla del área, icono y nombre en su tono fuerte, descripción. */
export function EncabezadoTarea({ m, area }: { m: Modulo; area: Area }) {
  return (
      <Entrada indice={0} elevar={false} className="grid gap-3">
        <span className="flex w-fit items-center gap-2 rounded-full bg-[color-mix(in_oklab,var(--area)_16%,var(--surface))] px-3 py-1 text-sm" style={{ color: FUERTE }}>
          <AreaDot color={area.color} className="size-2" />
          <TextoArc texto={area.nombre} retraso={0.05} />
        </span>
        <h1 className={cn(titular, "flex items-center gap-4")} style={{ color: FUERTE }}>
          <m.icon className="size-10 shrink-0" strokeWidth={1.4} aria-hidden />
          <TextoArc texto={accion(m)} retraso={0.1} />
        </h1>
        <p className="max-w-[60ch] text-secondary">
          <TextoArc texto={m.descripcion} retraso={0.2} />
        </p>
      </Entrada>
  );
}

/** Las demás tareas del área como fichas, con enlace a la página del área. */
export function OtrasTareas({ area, otras, indice = 2 }: { area: Area; otras: Tarea[]; indice?: number }) {
  if (otras.length === 0) return null;
  return (
        <section aria-labelledby="otras" className="grid gap-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <TituloOtras area={area} />
            <Link to="/$area" params={{ area: area.id }} className="flex items-center gap-1.5 text-sm font-medium hover:underline" style={{ color: FUERTE }}>
            Todas las tareas de {area.nombre}
            <ArrowRight className="size-4" aria-hidden />
          </Link>
          </div>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {otras.map((t, i) => (
              <TarjetaOpcion key={t.m.id} tarea={t} indice={indice + i} retrasoTexto={0.35 + i * 0.06} />
            ))}
          </div>
        </section>
  );
}

export function PaginaTarea({ m, area, permitido, otras }: Props) {
  return (
    <div className="grid gap-10" style={{ "--area": area.color } as CSSProperties}>
      <EncabezadoTarea m={m} area={area} />

      <Entrada indice={1} elevar={false} className="rounded-[var(--radius-surface)] bg-[color-mix(in_oklab,var(--area)_11%,var(--surface))] p-6 sm:p-10">
        <Estado m={m} permitido={permitido} />
      </Entrada>

      {permitido && <OtrasTareas area={area} otras={otras} />}
    </div>
  );
}
