import { Link } from "@tanstack/react-router";
import { ArrowRight } from "lucide-react";
import type { CSSProperties } from "react";
import { Badge } from "@/components/arc/badge/badge";
import { Entrada } from "@/components/ui/tareas";
import { TextoArc } from "@/components/ui/texto-arc";
import { accion, destino, type Tarea } from "@/lib/modulos";

/**
 * Tono fuerte del área para texto, iconos y botones: se oscurece en modo claro y se aclara en modo
 * oscuro (token --tinta-fuerte), así siempre contrasta con la superficie.
 */
export const FUERTE = "color-mix(in oklab, var(--area) 72%, var(--tinta-fuerte))";
/** Relleno en tono fuerte con texto blanco encima: oscuro en ambos modos. */
export const RELLENO = "color-mix(in oklab, var(--area) 72%, black)";

/**
 * Tarjeta grande de una tarea: tinte del área, icono en su tono fuerte, estado con etiqueta de Arc,
 * nombre animado, descripción y acción. Toda la tarjeta es clicable y entra escalonada según `indice`.
 */
export function TarjetaOpcion({ tarea: t, indice, retrasoTexto = 0.35 }: { tarea: Tarea; indice: number; retrasoTexto?: number }) {
  return (
    <Entrada
      indice={indice}
      className="group relative flex min-h-48 flex-col gap-4 rounded-[var(--radius-surface)] bg-[color-mix(in_oklab,var(--area)_12%,var(--surface))] p-5 transition-colors duration-200 hover:bg-[color-mix(in_oklab,var(--area)_20%,var(--surface))]"
      style={{ "--area": t.area.color } as CSSProperties}
    >
      <div className="flex items-start justify-between gap-3">
        <t.m.icon className="size-8" style={{ color: FUERTE }} strokeWidth={1.4} aria-hidden />
        {t.m.ruta ? (
          <Badge size="sm" tone="success">
            Lista
          </Badge>
        ) : (
          <Badge size="sm" tone="neutral">
            En desarrollo
          </Badge>
        )}
      </div>
      <div className="grid gap-1">
        <h3 className="text-[length:var(--text-lg)] leading-snug font-medium">
          <Link to={destino(t.m)} className="after:absolute after:inset-0 after:rounded-[inherit]">
            <TextoArc texto={accion(t.m)} retraso={retrasoTexto} />
          </Link>
        </h3>
        <p className="text-sm text-secondary">{t.m.descripcion}</p>
      </div>
      <span aria-hidden className="mt-auto flex items-center gap-1 text-sm font-medium transition-[gap] duration-200 group-hover:gap-2" style={{ color: FUERTE }}>
        {t.m.ruta ? "Abrir" : "Ver estado"} <ArrowRight className="size-4" />
      </span>
    </Entrada>
  );
}
