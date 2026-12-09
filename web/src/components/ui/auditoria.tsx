import { useInfiniteQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState, type CSSProperties, type ReactNode } from "react";
import { Alert } from "@/components/arc/alert/alert";
import { AnimatedCounter } from "@/components/arc/animated-counter/animated-counter";
import { Badge } from "@/components/arc/badge/badge";
import { Button } from "@/components/arc/button/button";
import { EmptyState } from "@/components/arc/empty-state/empty-state";
import { Pagination } from "@/components/arc/pagination/pagination";
import { Skeleton } from "@/components/arc/skeleton/skeleton";
import { SortableDataTable, type DataColumn } from "@/components/arc/sortable-data-table/sortable-data-table";
import { api, unwrap, type Schemas } from "@/api/client";
import { BarraControl } from "@/components/ui/barra-control";
import { Entrada } from "@/components/ui/tareas";
import { TextoArc } from "@/components/ui/texto-arc";
import { formatFechaHora, haceCuanto } from "@/lib/format";
import { cn } from "@/lib/utils";

type Item = Schemas["Item"];
/** Relleno del encabezado (texto blanco encima): oscuro en ambos modos. */
const FUERTE = "color-mix(in oklab, var(--area-admin) 72%, black)";
const ZONA = "America/Caracas";
const claveDia = new Intl.DateTimeFormat("en-CA", { timeZone: ZONA, year: "numeric", month: "2-digit", day: "2-digit" });
const normal = (t: string) => t.normalize("NFD").replace(/\p{Diacritic}/gu, "").toLowerCase();

/** Bitácora paginada por cursor; el módulo se filtra en el servidor, la búsqueda en lo ya cargado. */
function useBitacora() {
  const [modulo, setModulo] = useState("todos");
  const [q, setQ] = useState("");
  const query = useInfiniteQuery({
    queryKey: ["auditoria", modulo],
    initialPageParam: 0,
    queryFn: ({ pageParam }) =>
      unwrap(api.GET("/api/auditoria", { params: { query: { limite: 50, antesDe: pageParam || undefined, modulo: modulo === "todos" ? undefined : modulo } } })),
    getNextPageParam: (last) => last.siguiente ?? undefined,
  });
  const todos = useMemo(() => query.data?.pages.flatMap((p) => p.items) ?? [], [query.data]);
  const items = useMemo(() => {
    const t = normal(q.trim());
    return t ? todos.filter((x) => normal(`${x.usuario} ${x.accion} ${x.modulo} ${x.ip}`).includes(t)) : todos;
  }, [todos, q]);
  const [modulosVistos] = useState(() => new Set<string>());
  todos.forEach((x) => modulosVistos.add(x.modulo));
  const modulos = ["todos", ...[...modulosVistos].sort()];
  return { query, items, total: todos.length, modulo, setModulo, q, setQ, modulos };
}
type Bitacora = ReturnType<typeof useBitacora>;

function Encabezado({ b, children }: { b: Bitacora; children?: ReactNode }) {
  const ultimo = b.query.data?.pages[0]?.items[0];
  return (
    <Entrada indice={0} elevar={false} className="grid gap-4 rounded-[var(--radius-surface)] p-6 text-white sm:p-8" style={{ background: FUERTE }}>
      <div className="grid gap-1.5">
        <p className="text-sm text-white/75">
          <TextoArc texto={ultimo ? `Último registro ${haceCuanto(ultimo.creadoEn)}` : "Administración"} retraso={0.05} />
        </p>
        <h1 className="font-[family-name:var(--font-display)] text-[length:var(--text-4xl)] leading-[1.05] font-normal tracking-[var(--tracking-display)]">
          <TextoArc texto="Auditoría" retraso={0.1} />
        </h1>
        <p className="max-w-[60ch] text-sm text-white/85">
          <TextoArc texto="Cada inicio de sesión, cambio de clave y operación queda registrado con el usuario de la sesión." retraso={0.18} />
        </p>
      </div>
      {children}
    </Entrada>
  );
}

function Controles({ b, p }: { b: Bitacora; p: ReturnType<typeof usePaginas> }) {
  return (
    <div className="z-10 -mx-2 rounded-[var(--radius-surface)] bg-background/85 px-2 py-3 backdrop-blur sm:sticky sm:top-16">
      <BarraControl
        busqueda={{ label: "Buscar por usuario, acción o IP", placeholder: "Ej.: admin, clave, 10.2…", valor: b.q, cambiar: b.setQ }}
        porPagina={{ valor: p.porPagina, opciones: [10, 20, 50, 100], cambiar: p.setPorPagina }}
        campos={[{ id: "modulo", label: "Módulo", options: b.modulos.filter((m) => m !== "todos").map((m) => ({ value: m, label: m })) }]}
        chips={b.modulo === "todos" ? [] : [{ id: "modulo", label: "Módulo", value: b.modulo }]}
        agregar={(_, v) => b.setModulo(v)}
        quitar={() => b.setModulo("todos")}
        limpiar={() => {
          b.setModulo("todos");
          b.setQ("");
        }}
      />
    </div>
  );
}

function Estados({ b, children }: { b: Bitacora; children: ReactNode }) {
  if (b.query.isError) return <Alert tone="danger" title="No se pudo cargar la bitácora">{b.query.error.message}</Alert>;
  if (b.query.isPending) return <Skeleton lines={10} label="Cargando bitácora" className="rounded-[var(--radius-surface)] bg-surface p-5" />;
  if (b.items.length === 0)
    return b.total === 0 ? (
      <EmptyState title="Sin registros todavía" description="La bitácora se llena a medida que los usuarios trabajan en el sistema." />
    ) : (
      <EmptyState title="Ningún registro coincide" description="Cambie la búsqueda o elija otro módulo." action={<Button variant="secondary" onClick={() => b.setQ("")}>Quitar búsqueda</Button>} />
    );
  return <>{children}</>;
}

/**
 * Paginación de la bitácora: pasa por lo ya cargado y, al llegar a la última página, pide al servidor
 * el siguiente bloque (cursor) para que siempre haya una página más mientras existan registros anteriores.
 */
function usePaginas(b: Bitacora) {
  const [pagina, setPagina] = useState(1);
  const [porPagina, setPorPagina] = useState(10);
  const cargadas = Math.max(1, Math.ceil(b.items.length / porPagina));
  const paginas = cargadas + (b.query.hasNextPage ? 1 : 0);
  const actual = Math.min(pagina, paginas);
  const desde = (actual - 1) * porPagina;
  const filas = b.items.slice(desde, desde + porPagina);
  const pendiente = filas.length < porPagina && b.query.hasNextPage;

  useEffect(() => {
    if (pendiente && !b.query.isFetchingNextPage) void b.query.fetchNextPage();
  }, [pendiente, b.query]);
  // Volver a la primera página cuando cambia lo que se filtra.
  useEffect(() => setPagina(1), [b.q, b.modulo, porPagina]);

  return { pagina: actual, setPagina, paginas, porPagina, setPorPagina, desde, filas, cargando: pendiente && b.query.isFetchingNextPage };
}

function PiePaginas({ b, p }: { b: Bitacora; p: ReturnType<typeof usePaginas> }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 text-sm text-secondary">
      <div className="flex flex-wrap items-center gap-3">
        <p className="num">
          {b.items.length === 0 ? "Sin registros" : `Mostrando ${p.desde + 1}–${p.desde + p.filas.length} de ${b.items.length}${b.query.hasNextPage ? "+" : ""}`}
        </p>
      </div>
      {p.paginas > 1 && <Pagination page={p.pagina} pageCount={p.paginas} onPageChange={p.setPagina} label="Páginas de la bitácora" texts={{ previous: "Página anterior", next: "Página siguiente", page: "Página" }} />}
    </div>
  );
}

type Fila = Item & Record<string, unknown>;
const columnas: DataColumn<Fila>[] = [
  { key: "creadoEn", label: "Fecha", sortable: true, width: 190, render: (v) => <span className="num">{formatFechaHora(String(v))}</span> },
  { key: "usuario", label: "Usuario", sortable: true, width: 170, render: (v) => <span className="font-medium">{String(v)}</span> },
  { key: "modulo", label: "Módulo", sortable: true, width: 140, render: (v) => <Badge size="sm" tone="neutral">{String(v)}</Badge> },
  { key: "accion", label: "Acción" },
  { key: "ip", label: "IP", width: 140, render: (v) => <span className="code text-secondary">{String(v)}</span> },
];

function Cifra({ valor, etiqueta }: { valor: number; etiqueta: string }) {
  return (
    <div className="grid gap-1 rounded-2xl bg-white/10 px-4 py-3">
      <span className="[&_*]:!text-white">
        <AnimatedCounter value={valor} locale="es-VE" />
      </span>
      <span className="text-sm text-white/80">{etiqueta}</span>
    </div>
  );
}

export function AuditoriaResumen() {
  const b = useBitacora();
  const p = usePaginas(b);
  const todos = b.query.data?.pages.flatMap((p) => p.items) ?? [];
  const usuarios = new Set(todos.map((x) => x.usuario)).size;
  const hoy = todos.filter((x) => claveDia.format(new Date(x.creadoEn)) === claveDia.format(new Date())).length;
  return (
    <div className="grid gap-4">
      <Encabezado b={b}>
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4" style={{ "--foreground": "#fff" } as CSSProperties}>
          <Cifra valor={todos.length} etiqueta="registros cargados" />
          <Cifra valor={hoy} etiqueta="de hoy" />
          <Cifra valor={usuarios} etiqueta={usuarios === 1 ? "usuario distinto" : "usuarios distintos"} />
          <Cifra valor={b.modulos.length - 1} etiqueta={b.modulos.length - 1 === 1 ? "módulo" : "módulos"} />
        </div>
      </Encabezado>
      <section aria-label="Bitácora" className="grid gap-4">
        <Controles b={b} p={p} />
        <Estados b={b}>
          <div aria-busy={p.cargando} className={cn("transition-opacity duration-150", p.cargando && "opacity-60")}>
            <SortableDataTable rows={p.filas as Fila[]} columns={columnas} rowKey={(r) => String(r.id)} caption="Bitácora de auditoría" itemName={{ one: "registro", other: "registros" }} />
          </div>
          <PiePaginas b={b} p={p} />
        </Estados>
      </section>
    </div>
  );
}
