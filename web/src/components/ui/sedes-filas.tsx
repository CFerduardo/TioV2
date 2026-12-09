import { ArrowDownUp } from "lucide-react";
import { Badge } from "@/components/arc/badge/badge";
import { EmptyState } from "@/components/arc/empty-state/empty-state";
import SegmentedControl from "@/components/arc/segmented-control/segmented-control";
import { Controles, Pie, type Control, type Estado } from "@/components/ui/sedes-control";
import { Entrada } from "@/components/ui/tareas";
import { TextoArc } from "@/components/ui/texto-arc";
import { ESTADO, TIPO } from "@/lib/sedes";

const ORDENES = [
  { value: "estado", label: "Estado" },
  { value: "nombre", label: "Nombre" },
  { value: "latenciaMs", label: "Latencia" },
];

function Orden({ c }: { c: Control }) {
  return (
    <div className="flex items-center gap-2">
      <ArrowDownUp className="size-4 text-secondary" aria-hidden />
      <SegmentedControl label="Ordenar por" value={c.sort.key} onValueChange={(k) => c.setSort({ key: k, direction: k === "latenciaMs" ? "desc" : "asc" })} options={ORDENES} />
    </div>
  );
}

const Vacio = ({ c }: { c: Control }) =>
  c.total === 0 ? <EmptyState title="Ninguna sede coincide" description="Cambie la búsqueda o quite algún filtro para ver más sedes." /> : null;

const Punto = ({ estado }: { estado: Estado }) => (
  <span aria-hidden className="size-3 shrink-0 rounded-full" style={{ background: ESTADO[estado].color, boxShadow: `0 0 0 4px color-mix(in oklab, ${ESTADO[estado].color} 22%, transparent)` }} />
);

/** Lista de sedes sin contenedor: barra de controles fija arriba y cada sede como fila blanca flotante sobre el fondo. */

export function ListaFlotante({ c }: { c: Control }) {
  return (
    <section aria-label="Sedes" className="grid gap-4">
      <div className="sticky top-16 z-10 -mx-2 grid gap-3 rounded-[var(--radius-surface)] bg-background/85 px-2 py-3 backdrop-blur">
        <Controles c={c}>
          <Orden c={c} />
        </Controles>
      </div>
      <Vacio c={c} />
      <ul className="grid gap-2">
        {c.filas.map((s, i) => (
          <li key={s.codigo}>
            <Entrada
              indice={i}
              className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-4 rounded-2xl bg-surface px-5 py-4 shadow-[0_1px_2px_rgb(3_47_75/0.06)] transition-shadow duration-200 hover:shadow-[0_14px_30px_-20px_rgb(3_47_75/0.45)] sm:grid-cols-[auto_minmax(10rem,1.2fr)_minmax(8rem,1fr)_minmax(0,1.6fr)_auto]"
            >
              <Punto estado={s.estado} />
              <span className="grid min-w-0">
                <span className="truncate font-medium">
                  <TextoArc texto={s.nombre} retraso={0.05 + i * 0.03} />
                </span>
                <span className="code text-xs text-muted">
                  {s.codigo} · {TIPO[s.tipo] ?? s.tipo}
                </span>
              </span>
              <span className="code hidden text-sm text-secondary sm:block">{s.host}</span>
              <span className="hidden truncate text-sm text-secondary sm:block" title={s.detalle ?? ""}>
                {s.detalle ?? ""}
              </span>
              <span className="flex items-center gap-3 justify-self-end">
                <span className="num text-sm text-secondary">{s.latenciaMs == null ? "—" : `${s.latenciaMs} ms`}</span>
                <Badge size="sm" tone={ESTADO[s.estado].tone}>
                  {ESTADO[s.estado].label}
                </Badge>
              </span>
            </Entrada>
          </li>
        ))}
      </ul>
      <Pie c={c} />
    </section>
  );
}
