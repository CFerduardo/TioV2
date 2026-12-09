import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ArrowRight, ArrowUpRight } from "lucide-react";
import type { CSSProperties, ReactNode } from "react";
import { AnimatedCounter } from "@/components/arc/animated-counter/animated-counter";
import { AreaDot } from "@/components/ui/area-dot";
import { Entrada } from "@/components/ui/tareas";
import { TextoArc } from "@/components/ui/texto-arc";
import { formatFechaLarga, saludo } from "@/lib/format";
import { accion, destino, tareasVisibles, type Area, type Tarea } from "@/lib/modulos";
import { useRecientes } from "@/lib/recientes";
import { estadoSedesQuery } from "@/lib/sedes";
import { useCan, useMe } from "@/lib/session";
import { cn } from "@/lib/utils";

/** Hace clicable toda la superficie del bloque que contiene al enlace. */
const enlaceTotal = "after:absolute after:inset-0 after:rounded-[inherit]";
/** Todos los bloques comparten forma: mismo radio, mismo relleno; nunca dejan salir su contenido. */
const bloque = "relative flex min-h-0 min-w-0 flex-col overflow-hidden rounded-[var(--radius-surface)] p-5";
/** Hasta cuántas tareas se muestran como bloques sueltos; por encima se agrupan por área. */
const MAX_BLOQUES = 9;
/** El texto de un bloque entra justo después que su tarjeta. */
const retraso = (indice: number) => 0.08 + Math.min(indice, 12) * 0.035;

type Grupo = { area: Area; tareas: Tarea[] };
type Celda = { key: string; peso: number; col: number; row: number; nodo: (indice: number, clase: string) => ReactNode };

/**
 * Reparte los bloques de tareas según cuántos ve cada rol, para que la rejilla siempre se vea llena:
 * 1 bloque ocupa todo; 2 y 3 van lado a lado a todo el alto; 4 en 2 × 2; de 5 en adelante en 3
 * columnas. Si sobran celdas, el área con más tareas toma dos filas y luego se ensanchan los bloques
 * con más contenido hasta cubrir el resto.
 */
function distribuir(celdas: Celda[]) {
  const n = celdas.length;
  const cols = n <= 3 ? Math.max(1, n) : n === 4 ? 2 : 3;
  const filas = Math.max(1, Math.ceil(n / cols));
  const total = cols * filas;
  let usadas = n;
  const porPeso = [...celdas].sort((a, b) => b.peso - a.peso);
  if (usadas < total && filas >= 2 && porPeso[0]) {
    porPeso[0].row = 2;
    usadas += 1;
  }
  for (const c of porPeso) {
    if (usadas >= total) break;
    if (c.row === 1 && c.col === 1 && cols > 1) {
      c.col = 2;
      usadas += 1;
    }
  }
  return { cols, filas };
}

/**
 * Orden de los bloques en 3 columnas: el alto (dos filas) va al centro de la primera fila y los
 * anchos (dos columnas) abren la última fila; los demás rellenan en su orden. Así la rejilla queda
 * llena sin depender del orden en que el navegador acomoda los huecos.
 */
function ordenar(celdas: Celda[], cols: number) {
  if (cols !== 3) return celdas;
  const alto = celdas.find((c) => c.row > 1);
  const anchos = celdas.filter((c) => c.col > 1 && c.row === 1);
  const sueltos = celdas.filter((c) => c !== alto && !anchos.includes(c));
  const cierre = anchos.length > 0 ? sueltos.splice(sueltos.length - anchos.length * (cols - 2)) : [];
  const inicio = alto ? [sueltos[0], alto, ...sueltos.slice(1)].filter((c): c is Celda => !!c) : sueltos;
  return [...inicio, ...anchos, ...cierre];
}

const spanCol: Record<number, string> = { 1: "", 2: "lg:col-span-2", 3: "lg:col-span-3" };
const spanRow: Record<number, string> = { 1: "", 2: "lg:row-span-2", 3: "lg:row-span-3" };

/**
 * Inicio en bento a la altura de la ventana (en escritorio no hay desplazamiento): una columna azul
 * a la izquierda con lo personal (saludo, sedes, lo reciente) y las tareas en una rejilla de 3 × 3 que
 * se llena sin huecos. En pantallas menores todo fluye en una o dos columnas con desplazamiento normal.
 */
export function InicioBento() {
  const me = useMe();
  const can = useCan();
  const ahora = new Date();
  const tareas = tareasVisibles(me.permisos);
  const verSedes = can("sedes.ver");
  // El estado de sedes ya se ve en la columna izquierda: no se repite como bloque.
  const enRejilla = tareas.filter((t) => !(t.m.id === "estado-sedes" && verSedes));
  const ids = useRecientes();
  const recientes = ids
    .map((id) => tareas.find((t) => t.m.id === id))
    .filter((t) => !!t)
    .slice(0, 3) as Tarea[];
  const grupos = enRejilla
    .reduce<Grupo[]>((acc, t) => {
      const g = acc.find((x) => x.area.id === t.area.id);
      if (g) g.tareas.push(t);
      else acc.push({ area: t.area, tareas: [t] });
      return acc;
    }, [])
    .sort((a, b) => b.tareas.length - a.tareas.length);

  const nombre = me.nombre.split(" ")[0]!;
  const fecha = `${saludo(ahora)}, ${nombre} · ${formatFechaLarga(ahora)}`;

  // Con pocas tareas cada una es su propio bloque (lo listo primero); con muchas, se agrupan por área
  // (estén listas o no) para que todo quepa a la altura de la ventana.
  const porTarea = enRejilla.length <= MAX_BLOQUES;
  const celdas: Celda[] = porTarea
    ? [...enRejilla.filter((t) => t.m.ruta), ...enRejilla.filter((t) => !t.m.ruta)].map<Celda>((t) => ({
        key: `tarea:${t.m.id}`,
        peso: 1,
        col: 1,
        row: 1,
        nodo: (i, clase) => (t.m.ruta ? <BloqueLista key={t.m.id} tarea={t} indice={i} clase={clase} /> : <BloquePendiente key={t.m.id} tarea={t} indice={i} clase={clase} />),
      }))
    : grupos.map<Celda>((g) => ({ key: `area:${g.area.id}`, peso: g.tareas.length + 1, col: 1, row: 1, nodo: (i, clase) => <BloqueArea key={g.area.id} grupo={g} indice={i} clase={clase} /> }));
  const rejilla = distribuir(celdas);
  const enOrden = ordenar(celdas, rejilla.cols);

  const personal = {
    sedes: verSedes ? (i: number, clase: string, oscuro = false) => <BloqueSedes indice={i} clase={clase} oscuro={oscuro} /> : null,
    recientes: recientes.length > 0 ? (i: number, clase: string, oscuro = false) => <BloqueRecientes recientes={recientes} indice={i} clase={clase} oscuro={oscuro} /> : null,
  };

  const sinTareas = tareas.length === 0 && (
    <p className={cn(bloque, "bg-surface text-secondary sm:col-span-2 lg:col-span-full")}>
      <TextoArc texto="Todavía no tiene tareas asignadas. Pida acceso al departamento de Tecnología." retraso={0.2} />
    </p>
  );
  let i = 0;

  return (
    <main className="mx-auto grid w-full max-w-[1400px] gap-3 px-4 pt-5 pb-5 sm:px-8 lg:h-[calc(100svh-4rem)] lg:grid-cols-[minmax(16rem,22rem)_minmax(0,1fr)]">
      <Entrada indice={i++} elevar={false} className={cn(bloque, "on-brand gap-6 bg-surface text-foreground")}>
        <p className="text-sm text-secondary first-letter:uppercase">
          <TextoArc texto={fecha} retraso={0.05} />
        </p>
        <h1 className="font-[family-name:var(--font-display)] text-[length:var(--text-3xl)] leading-[1.05] font-normal tracking-[var(--tracking-display)] text-balance">
          <TextoArc texto="¿Qué necesita hacer hoy?" retraso={0.1} />
        </h1>
        <div className="mt-auto grid gap-3">
          {personal.sedes?.(i++, "bg-white/6", true)}
          {personal.recientes?.(i++, "bg-white/6", true)}
        </div>
      </Entrada>
      <div
        className="grid min-h-0 auto-rows-[minmax(10rem,auto)] gap-3 sm:grid-cols-2 lg:auto-rows-[minmax(0,1fr)] lg:grid-cols-[repeat(var(--cols),minmax(0,1fr))] lg:grid-rows-[repeat(var(--filas),minmax(0,1fr))]"
        style={{ "--cols": rejilla.cols, "--filas": rejilla.filas } as CSSProperties}
      >
        {sinTareas}
        {enOrden.map((c) => c.nodo(i++, cn(c.col > 1 && "sm:col-span-2", spanCol[c.col], spanRow[c.row])))}
      </div>
    </main>
  );
}

/* ---------- Bloques ---------- */

function BloqueSedes({ indice, clase, oscuro }: { indice: number; clase: string; oscuro?: boolean }) {
  const { data, isError } = useQuery(estadoSedesQuery);
  return (
    <Entrada indice={indice} className={cn(bloque, "group justify-between gap-3", clase)}>
      <h2 className="flex items-center justify-between gap-2 text-sm text-secondary">
        <Link to="/sedes" className={enlaceTotal}>
          <TextoArc texto="Sedes en línea" retraso={retraso(indice)} />
        </Link>
        <ArrowUpRight className="size-4 transition-transform duration-200 group-hover:translate-x-0.5 group-hover:-translate-y-0.5" aria-hidden />
      </h2>
      <p className={cn("flex items-baseline gap-1.5", oscuro && "[&_*]:!text-foreground")}>
        {isError ? <span className="text-secondary">—</span> : <AnimatedCounter value={data?.enLinea ?? 0} locale="es-VE" />}
        {data && <em className="text-[length:var(--text-lg)] text-secondary not-italic">/ {data.sedes.length}</em>}
      </p>
    </Entrada>
  );
}

function BloqueRecientes({ recientes, indice, clase, oscuro }: { recientes: Tarea[]; indice: number; clase: string; oscuro?: boolean }) {
  return (
    <Entrada indice={indice} elevar={false} className={cn(bloque, "gap-2", clase)}>
      <h2 className="text-sm text-secondary">
        <TextoArc texto="Volver a" retraso={retraso(indice)} />
      </h2>
      <ul className="grid min-w-0 gap-0.5">
        {recientes.map(({ m, area }, k) => (
          <li key={m.id} className="min-w-0">
            <Link
              to={destino(m)}
              className={cn("-mx-2 flex min-h-9 min-w-0 items-center gap-2.5 rounded-lg px-2 py-1 text-sm", oscuro ? "hover:bg-white/8" : "hover:bg-[color-mix(in_oklab,var(--foreground)_5%,transparent)]")}
            >
              <m.icon className="size-4 shrink-0" style={{ color: area.color }} strokeWidth={1.7} aria-hidden />
              <TextoArc texto={accion(m)} retraso={retraso(indice) + 0.05 + k * 0.05} className="min-w-0 flex-1" />
            </Link>
          </li>
        ))}
      </ul>
    </Entrada>
  );
}

function BloqueLista({ tarea: t, indice, clase }: { tarea: Tarea; indice: number; clase: string }) {
  return (
    <Entrada
      indice={indice}
      className={cn(bloque, "group justify-between gap-4 bg-[color-mix(in_oklab,var(--area)_16%,var(--surface))] transition-colors duration-200 hover:bg-[color-mix(in_oklab,var(--area)_24%,var(--surface))]", clase)}
      style={{ "--area": t.area.color } as CSSProperties}
    >
      <div className="flex items-start justify-between gap-3">
        <t.m.icon className="size-7" style={{ color: t.area.color }} strokeWidth={1.5} aria-hidden />
        <ArrowUpRight className="size-5 text-secondary transition-transform duration-200 group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-foreground" aria-hidden />
      </div>
      <div className="grid gap-1">
        <p className="text-xs text-secondary">
          <TextoArc texto={t.area.nombre} retraso={retraso(indice)} />
        </p>
        <h2 className="text-[length:var(--text-lg)] leading-snug font-medium text-balance">
          <Link to={destino(t.m)} className={enlaceTotal}>
            <TextoArc texto={accion(t.m)} retraso={retraso(indice) + 0.05} />
          </Link>
        </h2>
      </div>
    </Entrada>
  );
}

/** Tarea que sigue en el sistema anterior, como bloque propio: lleva a su página de estado. */
function BloquePendiente({ tarea: t, indice, clase }: { tarea: Tarea; indice: number; clase: string }) {
  return (
    <Entrada
      indice={indice}
      className={cn(bloque, "group justify-between gap-4 bg-[color-mix(in_oklab,var(--area)_10%,var(--surface))] transition-colors duration-200 hover:bg-[color-mix(in_oklab,var(--area)_15%,var(--surface))]", clase)}
      style={{ "--area": t.area.color } as CSSProperties}
    >
      <div className="flex items-start justify-between gap-3">
        <t.m.icon className="size-7" style={{ color: t.area.color }} strokeWidth={1.5} aria-hidden />
        <span className="text-xs text-muted">
          <TextoArc texto="En migración" retraso={retraso(indice)} />
        </span>
      </div>
      <div className="grid gap-1">
        <p className="flex items-center gap-1.5 text-xs text-secondary">
          <AreaDot color={t.area.color} className="size-2" />
          <TextoArc texto={t.area.nombre} retraso={retraso(indice)} />
        </p>
        <h2 className="text-[length:var(--text-lg)] leading-snug font-medium text-balance">
          <Link to={destino(t.m)} className={enlaceTotal}>
            <TextoArc texto={accion(t.m)} retraso={retraso(indice) + 0.05} />
          </Link>
        </h2>
        <p className="line-clamp-2 text-sm text-secondary">{t.m.descripcion}</p>
      </div>
    </Entrada>
  );
}

function BloqueArea({ grupo: g, indice, clase }: { grupo: Grupo; indice: number; clase: string }) {
  return (
    <Entrada indice={indice} elevar={false} className={cn(bloque, "gap-3 bg-surface", clase)}>
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <h2 className="flex items-center gap-2 font-medium">
          <AreaDot color={g.area.color} className="size-2.5" />
          <TextoArc texto={g.area.nombre} retraso={retraso(indice)} />
        </h2>
        {g.tareas.every((t) => !t.m.ruta) && (
          <span className="text-xs text-muted">
            <TextoArc texto="En migración" retraso={retraso(indice) + 0.04} />
          </span>
        )}
      </div>
      <ul className="-mx-2 grid min-h-0 content-start gap-0.5 overflow-y-auto px-2 [scrollbar-width:thin]">
        {g.tareas.map(({ m }, k) => (
          <li key={m.id} className="min-w-0">
            <Link
              to={destino(m)}
              className="group -mx-2 flex min-h-10 min-w-0 items-center gap-2.5 rounded-lg px-2 py-1.5 text-sm text-secondary hover:bg-[color-mix(in_oklab,var(--foreground)_5%,transparent)] hover:text-foreground"
            >
              <m.icon className="size-4 shrink-0" style={{ color: g.area.color }} strokeWidth={1.7} aria-hidden />
              <TextoArc texto={accion(m)} retraso={retraso(indice) + 0.08 + k * 0.05} className="min-w-0 flex-1" />
              {!m.ruta && !g.tareas.every((t) => !t.m.ruta) && <span className="shrink-0 text-xs text-muted">En migración</span>}
              <ArrowRight className="size-3.5 shrink-0 opacity-0 transition-[opacity,transform] duration-150 group-hover:translate-x-0.5 group-hover:opacity-100" aria-hidden />
            </Link>
          </li>
        ))}
      </ul>
    </Entrada>
  );
}
