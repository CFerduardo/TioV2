import { useMemo, useState, type ReactNode } from "react";
import type { FilterChip } from "@/components/arc/filter-toolbar/filter-toolbar";
import { Pagination } from "@/components/arc/pagination/pagination";
import type { SortState } from "@/components/arc/sortable-data-table/sortable-data-table";
import { BarraControl } from "@/components/ui/barra-control";
import { useExportarExcel } from "@/lib/excel";
import { formatFechaHora } from "@/lib/format";
import { ESTADO, TIPO, type EstadoSede } from "@/lib/sedes";

/* Control de datos de la lista de sedes: búsqueda, filtros, orden, paginación y exportación a Excel. */

export type Fila = EstadoSede & Record<string, unknown>;
export type Estado = EstadoSede["estado"];

const ORDEN_ESTADO: Record<Estado, number> = { fuera_de_linea: 0, en_pausa: 1, sin_configurar: 2, en_linea: 3 };
const collator = new Intl.Collator("es", { numeric: true, sensitivity: "base" });
const normal = (t: string) => t.normalize("NFD").replace(/\p{Diacritic}/gu, "").toLowerCase();

/* ---------- Control de datos: búsqueda, filtros, orden, paginación y exportación ---------- */

export function useControlSedes(sedes: EstadoSede[]) {
  const [q, setQ] = useState("");
  const [estados, setEstados] = useState<Estado[]>([]);
  const [tipos, setTipos] = useState<string[]>([]);
  const [sort, setSort] = useState<SortState>({ key: "estado", direction: "asc" });
  const [pagina, setPagina] = useState(1);
  const [porPagina, setPorPagina] = useState(10);

  const filtradas = useMemo(() => {
    const t = normal(q.trim());
    return sedes.filter(
      (s) =>
        (!t || normal(`${s.nombre} ${s.codigo} ${s.host} ${s.detalle ?? ""}`).includes(t)) &&
        (estados.length === 0 || estados.includes(s.estado)) &&
        (tipos.length === 0 || tipos.includes(s.tipo)),
    );
  }, [sedes, q, estados, tipos]);

  // El orden se aplica a todas las filas antes de paginar; la tabla repite el mismo orden en la página.
  const ordenadas = useMemo(() => {
    const valor = (s: EstadoSede) => (sort.key === "estado" ? ORDEN_ESTADO[s.estado] : (s as Fila)[sort.key]);
    return filtradas
      .map((s, i) => ({ s, i }))
      .sort((a, b) => {
        const l = valor(a.s), r = valor(b.s);
        const vl = l == null || l === "", vr = r == null || r === "";
        if (vl || vr) return vl === vr ? a.i - b.i : vl ? 1 : -1;
        const res = typeof l === "number" && typeof r === "number" ? l - r : collator.compare(String(l), String(r));
        return (sort.direction === "asc" ? res : -res) || a.i - b.i;
      })
      .map((x) => x.s);
  }, [filtradas, sort]);

  const paginas = Math.max(1, Math.ceil(ordenadas.length / porPagina));
  const actual = Math.min(pagina, paginas);
  const desde = (actual - 1) * porPagina;
  const filas = ordenadas.slice(desde, desde + porPagina) as Fila[];

  const reiniciar = <T,>(fn: (v: T) => void) => (v: T) => {
    fn(v);
    setPagina(1);
  };

  const chips: FilterChip[] = [
    ...estados.map((e) => ({ id: `estado:${e}`, label: "Estado", value: ESTADO[e].label })),
    ...tipos.map((t) => ({ id: `tipo:${t}`, label: "Tipo", value: TIPO[t] ?? t })),
  ];

  const excel = useExportarExcel();
  const exportar = () =>
    excel.mutate({
      hoja: "Estado de sedes",
      archivo: "estado-sedes",
      columnas: [{ titulo: "Código" }, { titulo: "Sede" }, { titulo: "Tipo" }, { titulo: "Servidor" }, { titulo: "Estado" }, { titulo: "Latencia (ms)", formato: "#,##0" }, { titulo: "Detalle" }, { titulo: "Revisado" }],
      filas: ordenadas.map((s) => [s.codigo, s.nombre, TIPO[s.tipo] ?? s.tipo, s.host, ESTADO[s.estado].label, s.latenciaMs, s.detalle, s.revisado ? formatFechaHora(s.revisado) : ""]),
    });

  return {
    q,
    setQ: reiniciar(setQ),
    estados,
    alternarEstado: reiniciar((e: Estado) => setEstados((xs) => (xs.includes(e) ? xs.filter((x) => x !== e) : [...xs, e]))),
    soloEstados: reiniciar((es: Estado[]) => setEstados(es)),
    tipos,
    alternarTipo: reiniciar((t: string) => setTipos((xs) => (xs.includes(t) ? xs.filter((x) => x !== t) : [...xs, t]))),
    chips,
    quitarChip: reiniciar((id: string) => {
      const [k, v] = id.split(":") as [string, string];
      if (k === "estado") setEstados((xs) => xs.filter((x) => x !== v));
      else setTipos((xs) => xs.filter((x) => x !== v));
    }),
    limpiar: () => {
      setEstados([]);
      setTipos([]);
      setQ("");
      setPagina(1);
    },
    sort,
    setSort,
    pagina: actual,
    setPagina,
    paginas,
    porPagina,
    setPorPagina: reiniciar(setPorPagina),
    total: ordenadas.length,
    desde,
    filas,
    exportar,
    exportando: excel.isPending,
    errorExportar: excel.isError,
  };
}
export type Control = ReturnType<typeof useControlSedes>;

const CAMPOS = [
  { id: "estado", label: "Estado", options: (Object.keys(ESTADO) as Estado[]).map((e) => ({ value: e, label: ESTADO[e].label })) },
  { id: "tipo", label: "Tipo", options: Object.entries(TIPO).map(([value, label]) => ({ value, label })) },
];

/** Barra de control de la lista de sedes. */
export function Controles({ c, children }: { c: Control; children?: ReactNode }) {
  return (
    <BarraControl
      busqueda={{ label: "Buscar sede, código o servidor", placeholder: "Ej.: Cumaná, 0214, 10.23…", valor: c.q, cambiar: c.setQ }}
      porPagina={{ valor: c.porPagina, opciones: [10, 20, 50, 100], cambiar: c.setPorPagina }}
      campos={CAMPOS}
      chips={c.chips}
      quitar={c.quitarChip}
      limpiar={c.limpiar}
      agregar={(campo, v) => {
        if (campo === "estado" && !c.estados.includes(v as Estado)) c.alternarEstado(v as Estado);
        if (campo === "tipo" && !c.tipos.includes(v)) c.alternarTipo(v);
      }}
    >
      {children}
    </BarraControl>
  );
}

/** Pie de la lista: rango mostrado y paginación de Arc. */
export function Pie({ c }: { c: Control }) {
  if (c.total === 0) return null;
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 text-sm text-secondary">
      <p className="num">
        Mostrando {c.desde + 1}–{Math.min(c.desde + c.porPagina, c.total)} de {c.total} {c.total === 1 ? "sede" : "sedes"}
      </p>
      {c.paginas > 1 && <Pagination page={c.pagina} pageCount={c.paginas} onPageChange={c.setPagina} label="Páginas de sedes" texts={{ previous: "Página anterior", next: "Página siguiente", page: "Página" }} />}
    </div>
  );
}
