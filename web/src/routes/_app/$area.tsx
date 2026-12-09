import { createFileRoute, notFound } from "@tanstack/react-router";
import type { CSSProperties } from "react";
import { AreaDot } from "@/components/ui/area-dot";
import { Entrada } from "@/components/ui/tareas";
import { FUERTE, TarjetaOpcion } from "@/components/ui/tarjeta-opcion";
import { TextoArc } from "@/components/ui/texto-arc";
import { areaById, tareasVisibles, type Area, type Tarea } from "@/lib/modulos";
import { useMe } from "@/lib/session";
import { cn } from "@/lib/utils";

export const Route = createFileRoute("/_app/$area")({
  beforeLoad: ({ params }) => {
    if (!areaById(params.area)) throw notFound();
  },
  component: AreaPage,
});

const titular = "font-[family-name:var(--font-display)] text-[length:var(--text-4xl)] leading-[1.05] font-normal tracking-[var(--tracking-display)] text-balance";

/** Una marca por tarea del área; en el tono fuerte las que ya están listas. El total también va en texto. */
function Avance({ area, tareas, className }: { area: Area; tareas: Tarea[]; className?: string }) {
  const listas = tareas.filter((t) => t.m.ruta).length;
  return (
    <div className={cn("grid gap-2", className)}>
      <div role="img" aria-label={`${listas} de ${tareas.length} tareas listas`} className="flex gap-1">
        {tareas.map((t) => (
          <span key={t.m.id} className="h-2 flex-1 rounded-full" style={{ background: t.m.ruta ? FUERTE : `color-mix(in oklab, ${area.color} 22%, transparent)` }} />
        ))}
      </div>
      <p className="num text-sm text-secondary">
        <TextoArc texto={`${listas} de ${tareas.length} ${tareas.length === 1 ? "tarea lista" : "tareas listas"} en el sistema nuevo`} retraso={0.25} />
      </p>
    </div>
  );
}

/**
 * Reparte las tareas en 4 columnas × 2 filas para llenar el alto de la página: la primera ocupa un
 * bloque de 2 × 2 y las demás se ensanchan hasta cubrir el resto. Con más de 5 tareas se agregan filas.
 */
function tamano(i: number, n: number) {
  if (n === 1) return "sm:col-span-2 lg:col-span-4 lg:row-span-2";
  if (i === 0) return "sm:col-span-2 lg:row-span-2";
  const resto = n - 1;
  if (resto === 1) return "sm:col-span-2 lg:col-span-2 lg:row-span-2";
  if (resto === 2) return "lg:col-span-2";
  if (resto === 3 && i === 1) return "lg:col-span-2";
  return "";
}

const vacio = (
  <p className="rounded-[var(--radius-surface)] bg-surface p-6 text-secondary">No tiene tareas asignadas en esta área. Pídalas al departamento de Tecnología.</p>
);

/** Página de un área: banda tintada con su nombre y avance; sus tareas en bento con las tarjetas grandes (listas primero). */
function AreaPage() {
  const { area: id } = Route.useParams();
  const me = useMe();
  const area = areaById(id)!;
  const tareas = tareasVisibles(me.permisos)
    .filter((t) => t.area.id === area.id)
    .sort((a, b) => Number(!!b.m.ruta) - Number(!!a.m.ruta));

  return (
    <div className="grid gap-4 lg:min-h-[calc(100svh-7.5rem)] lg:grid-rows-[auto_minmax(0,1fr)]" style={{ "--area": area.color } as CSSProperties}>
      <Entrada indice={0} elevar={false} className="grid gap-6 rounded-[var(--radius-surface)] bg-[color-mix(in_oklab,var(--area)_16%,var(--surface))] p-6 sm:p-10 lg:grid-cols-[minmax(0,1fr)_minmax(16rem,22rem)] lg:py-8 lg:items-end">
        <div className="grid gap-3">
          <p className="flex items-center gap-2 text-sm" style={{ color: FUERTE }}>
            <AreaDot color={area.color} className="size-2.5" />
            <TextoArc texto="Área" retraso={0.05} />
          </p>
          <h1 className={titular} style={{ color: FUERTE }}>
            <TextoArc texto={area.nombre} retraso={0.1} />
          </h1>
          <p className="max-w-[56ch] text-secondary">
            <TextoArc texto={area.descripcion} retraso={0.18} />
          </p>
        </div>
        {tareas.length > 0 && <Avance area={area} tareas={tareas} />}
      </Entrada>
      {tareas.length === 0 ? (
        vacio
      ) : (
        <div className="grid grid-flow-dense gap-3 sm:grid-cols-2 lg:auto-rows-[minmax(10rem,1fr)] lg:grid-cols-4">
          {tareas.map((t, i) => (
            <div key={t.m.id} className={cn("grid", tamano(i, tareas.length))}>
              <TarjetaOpcion tarea={t} indice={1 + i} retrasoTexto={0.3 + i * 0.06} />
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
