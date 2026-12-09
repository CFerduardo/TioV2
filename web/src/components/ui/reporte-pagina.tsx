import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download } from "lucide-react";
import { useEffect, useMemo, useState, type CSSProperties, type ReactNode } from "react";
import { Alert } from "@/components/arc/alert/alert";
import { Badge, type BadgeTone } from "@/components/arc/badge/badge";
import { Button } from "@/components/arc/button/button";
import { DateRangePicker, type DateRange } from "@/components/arc/date-range-picker/date-range-picker";
import { EmptyState } from "@/components/arc/empty-state/empty-state";
import type { FilterChip } from "@/components/arc/filter-toolbar/filter-toolbar";
import { MetricCard } from "@/components/arc/metric-card/metric-card";
import { Pagination } from "@/components/arc/pagination/pagination";
import SegmentedControl from "@/components/arc/segmented-control/segmented-control";
import { Select } from "@/components/arc/select/select";
import { Skeleton } from "@/components/arc/skeleton/skeleton";
import { SortableDataTable, type DataColumn, type SortState } from "@/components/arc/sortable-data-table/sortable-data-table";
import { BarraControl, type CampoFiltro } from "@/components/ui/barra-control";
import { EncabezadoTarea, OtrasTareas } from "@/components/ui/pagina-tarea";
import { Entrada } from "@/components/ui/tareas";
import { exportarExcel, useExportarExcel, type LibroExcel } from "@/lib/excel";
import { formatFechaHora } from "@/lib/format";
import { cn } from "@/lib/utils";
import styles from "./reporte-pagina.module.css";
import type { Area, Modulo, Tarea } from "@/lib/modulos";
import { departamentosQuery, desdeIso, formatear, isoDia, reporteQuery, sedesQuery, type Cobertura, type Columna, type Parametros, type Reporte, type Tabla } from "@/lib/reportes";

const TODAS = "__todas";
const normal = (t: string) => t.normalize("NFD").replace(/\p{Diacritic}/gu, "").toLowerCase();

const TONO_ESTADO: Record<string, BadgeTone> = {
  Completo: "success",
  Agotado: "danger",
  "Stock bajo": "warning",
  Preventiva: "info",
  "No necesita": "neutral",
};
const tonoEstado = (v: string): BadgeTone => TONO_ESTADO[v] ?? (v.startsWith("Falta") ? "warning" : "neutral");

function ayer() {
  const d = new Date();
  d.setDate(d.getDate() - 1);
  return d;
}
function haceDias(n: number, base = ayer()) {
  const d = new Date(base);
  d.setDate(d.getDate() - n);
  return d;
}

const PRESETS = [
  { label: "Ayer", range: () => ({ start: ayer(), end: ayer() }) },
  { label: "Últimos 7 días", range: () => ({ start: haceDias(6), end: ayer() }) },
  { label: "Últimos 30 días", range: () => ({ start: haceDias(29), end: ayer() }) },
  {
    label: "Este mes",
    range: (hoy: Date) => ({ start: new Date(hoy.getFullYear(), hoy.getMonth(), 1), end: ayer() < new Date(hoy.getFullYear(), hoy.getMonth(), 1) ? new Date(hoy.getFullYear(), hoy.getMonth(), 1) : ayer() }),
  },
  { label: "Mes anterior", range: (hoy: Date) => ({ start: new Date(hoy.getFullYear(), hoy.getMonth() - 1, 1), end: new Date(hoy.getFullYear(), hoy.getMonth(), 0) }) },
];

const MENSAJES_FECHA = {
  apply: "Aplicar",
  cancel: "Cancelar",
  noDates: "Sin fechas",
  pickEnd: "Elija la fecha final",
  previousMonth: "Mes anterior",
  nextMonth: "Mes siguiente",
  presets: "Atajos",
  days: (n: number) => `${n} ${n === 1 ? "día" : "días"}`,
  start: (d: string) => `Desde ${d}. Elija la fecha final.`,
};

const MONEDAS = [
  { value: "USD", label: "Dólares" },
  { value: "VES", label: "Bolívares" },
];

/** Filtros del reporte. El rango por defecto es la última semana cerrada (hasta ayer). */
function useFiltros(r: Reporte) {
  const [rango, setRango] = useState<DateRange>(() => ({ start: haceDias(6), end: ayer() }));
  const [sede, setSede] = useState<string>(r.filtros.includes("sedeTodas") ? TODAS : "");
  const [moneda, setMoneda] = useState<"USD" | "VES">("USD");
  const [departamento, setDepartamento] = useState<string>(TODAS);

  const p: Parametros = {};
  if (r.filtros.includes("rango")) Object.assign(p, { desde: isoDia(rango.start), hasta: isoDia(rango.end) });
  if (r.filtros.includes("sede") || r.filtros.includes("sedeTodas")) if (sede && sede !== TODAS) p.sede = sede;
  if (r.filtros.includes("moneda")) p.moneda = moneda;
  if (r.filtros.includes("departamento") && departamento !== TODAS) p.departamento = departamento;
  const listo = !r.filtros.includes("sede") || !!sede;
  return { rango, setRango, sede, setSede, moneda, setMoneda, departamento, setDepartamento, p, listo };
}
type Filtros = ReturnType<typeof useFiltros>;

function BarraFiltros({ r, f, tb, exportar, exportando }: { r: Reporte; f: Filtros; tb: ControlTabla; exportar: () => void; exportando: boolean }) {
  const conRango = r.filtros.includes("rango");
  const conSede = r.filtros.includes("sede") || r.filtros.includes("sedeTodas");
  const conDepartamento = r.filtros.includes("departamento");
  const conMoneda = r.filtros.includes("moneda");
  const sedes = useQuery({ ...sedesQuery(r.sedes ?? "ventas"), enabled: !!r.sedes });
  const deps = useQuery({ ...departamentosQuery, enabled: conDepartamento });
  const opcionesSede = (sedes.data ?? []).map((s) => ({ value: s.codigo, label: s.nombre }));

  const campos: CampoFiltro[] = [];
  if (conSede) campos.push({ id: "sede", label: "Sede", options: opcionesSede });
  if (conDepartamento) campos.push({ id: "departamento", label: "Departamento", options: (deps.data ?? []).map((d) => ({ value: d, label: d })) });
  if (conMoneda) campos.push({ id: "moneda", label: "Moneda", options: MONEDAS });

  // Solo lo que se aparta de los valores iniciales aparece como chip.
  const chips: FilterChip[] = [];
  if (conSede && f.sede && f.sede !== TODAS) chips.push({ id: "sede", label: "Sede", value: opcionesSede.find((o) => o.value === f.sede)?.label ?? f.sede });
  if (conDepartamento && f.departamento !== TODAS) chips.push({ id: "departamento", label: "Departamento", value: f.departamento });
  if (conMoneda && f.moneda !== "USD") chips.push({ id: "moneda", label: "Moneda", value: "Bolívares" });

  const agregar = (campo: string, v: string) => {
    if (campo === "sede") f.setSede(v);
    else if (campo === "departamento") f.setDepartamento(v);
    else f.setMoneda(v as "USD" | "VES");
  };
  const quitar = (id: string) => {
    if (id === "sede") f.setSede(r.filtros.includes("sedeTodas") ? TODAS : "");
    else if (id === "departamento") f.setDepartamento(TODAS);
    else f.setMoneda("USD");
  };

  return (
    <BarraControl
      busqueda={{ label: "Buscar en el reporte", placeholder: "Código, descripción, tienda…", valor: tb.q, cambiar: tb.setQ }}
      porPagina={{ valor: tb.porPagina, opciones: [10, 25, 50, 100, 250], cambiar: tb.setPorPagina }}
      campos={campos}
      chips={chips}
      agregar={agregar}
      quitar={quitar}
      limpiar={() => {
        chips.forEach((c) => quitar(c.id));
        tb.setQ("");
      }}
    >
      {conRango && (
        <DateRangePicker
          value={f.rango}
          onChange={f.setRango}
          label="Período del reporte"
          align="end"
          presets={PRESETS}
          maxDate={ayer()}
          weekStartsOn={1}
          locale="es-VE"
          messages={MENSAJES_FECHA}
        />
      )}
      <Button variant="secondary" onClick={exportar} loading={exportando} disabled={tb.todas.length === 0}>
        <Download className="size-4" aria-hidden />
        Exportar Excel
      </Button>
    </BarraControl>
  );
}

const fechaCorta = (s: string) => desdeIso(s).toLocaleDateString("es-VE", { day: "numeric", month: "short" });

/** Qué parte del período ya está cargada: aviso solo cuando falta algo. */
function AvisoCobertura({ c }: { c?: Cobertura | null }) {
  if (!c) return null;
  const foto = c.foto ? ` Stock tomado el ${formatFechaHora(c.foto)}` : "";
  if (c.faltantes.length === 0) {
    return foto ? <p className="text-sm text-secondary">{foto.trim()}</p> : null;
  }
  const lista = c.faltantes
    .slice(0, 6)
    .map((f) => `${f.nombre} (${f.fechas.length > 3 ? `${f.fechas.length} días` : f.fechas.map((x) => (x === "stock" ? "sin foto de stock" : fechaCorta(x))).join(", ")})`)
    .join(" · ");
  const resto = c.faltantes.length > 6 ? ` y ${c.faltantes.length - 6} sedes más` : "";
  return (
    <Alert tone="warning" title={`Faltan datos de ${c.faltantes.length} ${c.faltantes.length === 1 ? "sede" : "sedes"}`}>
      {lista}
      {resto}. Esas sedes no respondieron en la carga nocturna y se siguen reintentando solas; el reporte se completa cuando entren.{foto}
    </Alert>
  );
}

const FORMATO_EXCEL: Partial<Record<Columna["tipo"], string>> = { moneda: "#,##0.00", numero: "#,##0.00", entero: "#,##0", porcentaje: '0.00" %"' };

function libroExcel(t: Tabla, filas: Fila[], archivo: string): LibroExcel {
  return {
    hoja: t.titulo,
    archivo,
    columnas: t.columnas.map((c) => ({ titulo: c.tipo === "moneda" && t.moneda ? `${c.titulo} (${t.moneda})` : c.titulo, formato: FORMATO_EXCEL[c.tipo] })),
    filas: filas.map((f) => t.columnas.map((c) => f[c.clave])),
  };
}

type Fila = Record<string, unknown>;

/** Búsqueda, orden y paginación sobre todas las filas (el orden se aplica antes de paginar). */
function useTabla(t?: Tabla) {
  const [q, setQ] = useState("");
  const [sort, setSort] = useState<SortState | null>(null);
  const [pagina, setPagina] = useState(1);
  const [porPagina, setPorPagina] = useState(10);
  const textos = useMemo(() => (t?.columnas ?? []).filter((c) => c.tipo === "texto" || c.tipo === "codigo" || c.tipo === "estado").map((c) => c.clave), [t]);
  const filtradas = useMemo(() => {
    const filas = (t?.filas ?? []) as Fila[];
    const b = normal(q.trim());
    if (!b) return filas;
    return filas.filter((f) => normal(textos.map((k) => String(f[k] ?? "")).join(" ")).includes(b));
  }, [t, q, textos]);
  const ordenadas = useMemo(() => {
    if (!sort) return filtradas;
    const dir = sort.direction === "asc" ? 1 : -1;
    return filtradas
      .map((f, i) => ({ f, i }))
      .sort((a, b) => {
        const x = a.f[sort.key], y = b.f[sort.key];
        const r = typeof x === "number" && typeof y === "number" ? x - y : String(x ?? "").localeCompare(String(y ?? ""), "es", { numeric: true });
        return r * dir || a.i - b.i;
      })
      .map((x) => x.f);
  }, [filtradas, sort]);
  useEffect(() => setPagina(1), [t, q, porPagina, sort]);
  const paginas = Math.max(1, Math.ceil(ordenadas.length / porPagina));
  const actual = Math.min(pagina, paginas);
  const desde = (actual - 1) * porPagina;
  return { q, setQ, sort, setSort, pagina: actual, setPagina, paginas, porPagina, setPorPagina, desde, filas: ordenadas.slice(desde, desde + porPagina), todas: ordenadas };
}

type ControlTabla = ReturnType<typeof useTabla>;

function columnas(t: Tabla): DataColumn<Fila>[] {
  return t.columnas.map((c) => {
    const numerico = c.tipo === "numero" || c.tipo === "entero" || c.tipo === "moneda" || c.tipo === "porcentaje";
    return {
      key: c.clave,
      label: c.tipo === "moneda" && t.moneda ? `${c.titulo} (${t.moneda})` : c.titulo,
      sortable: true,
      numeric: numerico,
      render: (v: unknown) => {
        if (c.tipo === "estado" && v) return <Badge size="sm" tone={tonoEstado(String(v))}>{String(v)}</Badge>;
        if (c.tipo === "codigo") return <span className="code">{String(v ?? "")}</span>;
        if (numerico) return <span className={typeof v === "number" && v < 0 ? "num text-[var(--danger)]" : "num"}>{formatear(v, c.tipo, t.moneda)}</span>;
        return String(v ?? "");
      },
    };
  });
}

/** Cifras clave. Mientras carga reserva su lugar para que los filtros de debajo no se muevan. */
function Metricas({ r, t, actualizando }: { r: Reporte; t?: Tabla; actualizando: boolean }) {
  const metricas = t ? r.metricas.filter((m) => t.totales[m.clave] !== undefined) : r.metricas;
  if (metricas.length === 0) return null;
  return (
    <div className={cn("grid gap-3 sm:grid-cols-3", t && styles.cifras)} aria-busy={actualizando}>
      {metricas.map((m, i) =>
        t ? (
          <Entrada key={m.clave} indice={1 + i} elevar={false}>
            <MetricCard
              label={m.moneda && t.moneda ? `${m.etiqueta} (${t.moneda})` : m.etiqueta}
              value={Math.round(t.totales[m.clave] ?? 0)}
              locale="es-VE"
              context={m.clave === "importadora" ? m.contexto : `${m.contexto} · ${t.filas.length.toLocaleString("es-VE")} filas`}
            />
          </Entrada>
        ) : (
          <Skeleton key={m.clave} lines={3} label={`Cargando ${m.etiqueta}`} className="min-h-44 rounded-[var(--radius-surface)] bg-surface p-6" />
        ),
      )}
    </div>
  );
}

function Resultado({ t, tb, actualizando }: { t: Tabla; tb: ControlTabla; actualizando: boolean }) {
  const cols = useMemo(() => columnas(t), [t]);
  return (
    <div className="grid gap-4" aria-busy={actualizando}>
      <AvisoCobertura c={t.cobertura} />
      {t.avisos.map((a) => (
        <p key={a} className="text-sm text-secondary">
          {a}
        </p>
      ))}

      <section className="grid gap-3" aria-label={t.titulo}>
        {tb.todas.length === 0 ? (
          t.filas.length === 0 ? (
            <EmptyState title="Sin datos en este período" description="No hay movimientos cargados para los filtros elegidos. Pruebe otro período u otra sede." />
          ) : (
            <EmptyState title="Ninguna fila coincide" description="Cambie o quite la búsqueda." action={<Button variant="secondary" onClick={() => tb.setQ("")}>Quitar búsqueda</Button>} />
          )
        ) : (
          <div className="overflow-x-auto">
            <SortableDataTable<Fila>
              key={`${tb.pagina}-${tb.porPagina}`}
              rows={tb.filas}
              columns={cols}
              rowKey={(f) => t.columnas.map((c) => String(f[c.clave] ?? "")).join("|")}
              caption={t.titulo}
              emptyMessage="Sin filas"
              defaultSort={tb.sort ?? undefined}
              onSortChange={tb.setSort}
              itemName={{ one: "fila", other: "filas" }}
            />
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-3 text-sm text-secondary">
          <div className="flex flex-wrap items-center gap-3">
            <p className="num">{tb.todas.length === 0 ? "Sin filas" : `Mostrando ${tb.desde + 1}–${tb.desde + tb.filas.length} de ${tb.todas.length.toLocaleString("es-VE")}`}</p>
          </div>
          {tb.paginas > 1 && <Pagination page={tb.pagina} pageCount={tb.paginas} onPageChange={tb.setPagina} label="Páginas del reporte" texts={{ previous: "Página anterior", next: "Página siguiente", page: "Página" }} />}
        </div>
      </section>
    </div>
  );
}

/**
 * Página de un reporte: título, cifras clave, barra de control (búsqueda, filtros y exportación),
 * aviso de cobertura y la tabla completa con orden y paginación. Los datos vienen de la carga nocturna.
 */
export function ReportePagina({ r, m, area, otras }: { r: Reporte; m: Modulo; area: Area; otras: Tarea[] }) {
  const f = useFiltros(r);
  const q = useQuery({ ...reporteQuery(r, f.p), enabled: f.listo, placeholderData: keepPreviousData });
  const visible = f.listo && !q.isError ? q.data : undefined;
  const tb = useTabla(visible);
  const excel = useExportarExcel();

  return (
    <div className={cn("grid", styles.pagina)} style={{ "--area": area.color } as CSSProperties}>
      <EncabezadoTarea m={m} area={area} />

      <div className="grid gap-4">
        {f.listo && !q.isError && <Metricas r={r} t={q.data} actualizando={q.isFetching} />}

        {/* z: el calendario y el menú de filtros quedan por encima de lo que sigue. */}
        <div className="relative z-20 -mx-2 rounded-[var(--radius-surface)] bg-background/85 px-2 py-3 backdrop-blur sm:sticky sm:top-16">
          <BarraFiltros r={r} f={f} tb={tb} exportar={() => visible && excel.mutate(libroExcel(visible, tb.todas, r.archivo))} exportando={excel.isPending} />
        </div>
        {excel.isError && (
          <Alert tone="danger" title="No se pudo crear el archivo de Excel">
            Intente de nuevo. Si continúa, recargue la página.
          </Alert>
        )}

        {!f.listo ? (
          <EmptyState title="Elija una sede" description="Este reporte se arma por sede. Elíjala arriba, en Agregar filtro, para ver sus datos." />
        ) : q.isError ? (
          <Alert tone="danger" title="No se pudo armar el reporte">
            {q.error.message}
          </Alert>
        ) : q.isPending ? (
          <Skeleton lines={10} label="Armando el reporte" className="rounded-[var(--radius-surface)] bg-surface p-5" />
        ) : (
          <Resultado t={q.data} tb={tb} actualizando={q.isFetching} />
        )}
      </div>

      <OtrasTareas area={area} otras={otras} indice={5} />
    </div>
  );
}

/** Etiqueta visible para los controles que solo traen nombre accesible. */
function Campo({ etiqueta, children }: { etiqueta: string; children: ReactNode }) {
  return (
    <div className="grid content-start gap-2">
      <span className="text-sm font-medium">{etiqueta}</span>
      {children}
    </div>
  );
}

/** Resultado de una descarga: la tabla usada (para el aviso de cobertura) y si se generó el archivo. */
type Descarga = { t: Tabla; descargado: boolean; clave: string };

/**
 * Reporte en modo descarga, para quien no tiene permiso de ver registros: filtros visibles y un
 * botón que arma el reporte y entrega el Excel. No muestra tabla ni cifras.
 */
export function ReporteDescarga({ r, m, area, otras }: { r: Reporte; m: Modulo; area: Area; otras: Tarea[] }) {
  const f = useFiltros(r);
  const qc = useQueryClient();
  const conRango = r.filtros.includes("rango");
  const conSede = r.filtros.includes("sede") || r.filtros.includes("sedeTodas");
  const sedeObligatoria = r.filtros.includes("sede");
  const conDepartamento = r.filtros.includes("departamento");
  const conMoneda = r.filtros.includes("moneda");
  const sedes = useQuery({ ...sedesQuery(r.sedes ?? "ventas"), enabled: conSede && !!r.sedes });
  const deps = useQuery({ ...departamentosQuery, enabled: conDepartamento });
  const clave = JSON.stringify(f.p);

  const descarga = useMutation({
    networkMode: "always",
    mutationFn: async (): Promise<Descarga> => {
      const t = await qc.fetchQuery(reporteQuery(r, f.p));
      if (t.filas.length === 0) return { t, descargado: false, clave };
      await exportarExcel(libroExcel(t, t.filas as Fila[], r.archivo));
      return { t, descargado: true, clave };
    },
  });
  // El resultado solo vale para los filtros con que se pidió.
  const hecho = descarga.data?.clave === clave ? descarga.data : undefined;

  const opcionesSede = [
    ...(sedeObligatoria ? [] : [{ value: TODAS, label: "Todas las sedes" }]),
    ...(sedes.data ?? []).map((s) => ({ value: s.codigo, label: s.nombre })),
  ];

  return (
    <div className={cn("grid", styles.pagina)} style={{ "--area": area.color } as CSSProperties}>
      <EncabezadoTarea m={m} area={area} />

      <section aria-labelledby="descarga-titulo" className={styles.descarga}>
        <div className={styles.filtros}>
          <div className={styles.arriba}>
            <div className={styles.cabeza}>
              <h2 id="descarga-titulo">Descargar el reporte</h2>
              <p className={styles.desc}>Elija los filtros y descargue el archivo de Excel con los registros que coincidan.</p>
            </div>
            {conMoneda && <SegmentedControl label="Moneda" options={MONEDAS} value={f.moneda} onValueChange={(v) => f.setMoneda(v as "USD" | "VES")} />}
          </div>
          <div className={styles.campos}>
            {conRango && (
              <Campo etiqueta="Período">
                <DateRangePicker value={f.rango} onChange={f.setRango} label="Período del reporte" presets={PRESETS} maxDate={ayer()} weekStartsOn={1} locale="es-VE" messages={MENSAJES_FECHA} />
              </Campo>
            )}
            {conSede && (
              <Select label="Sede" placeholder={sedes.isPending ? "Cargando sedes…" : "Elija una sede"} options={opcionesSede} value={f.sede || undefined} onValueChange={f.setSede} disabled={sedes.isPending} />
            )}
            {conDepartamento && (
              <Select
                label="Departamento"
                placeholder={deps.isPending ? "Cargando departamentos…" : "Elija un departamento"}
                options={[{ value: TODAS, label: "Todos los departamentos" }, ...(deps.data ?? []).map((d) => ({ value: d, label: d }))]}
                value={f.departamento}
                onValueChange={f.setDepartamento}
                disabled={deps.isPending}
              />
            )}
          </div>
        </div>
        <div className={styles.lateral}>
          <h3>Se descargará</h3>
          <dl className={styles.resumen}>
            {conRango && (
              <div>
                <dt>Período</dt>
                <dd>{f.rango.start.toLocaleDateString("es-VE", { day: "numeric", month: "short" })} al {f.rango.end.toLocaleDateString("es-VE", { day: "numeric", month: "short", year: "numeric" })}</dd>
              </div>
            )}
            {conSede && (
              <div>
                <dt>Sede</dt>
                <dd>{opcionesSede.find((o) => o.value === f.sede)?.label ?? "Sin elegir"}</dd>
              </div>
            )}
            {conDepartamento && (
              <div>
                <dt>Departamento</dt>
                <dd>{f.departamento === TODAS ? "Todos los departamentos" : f.departamento}</dd>
              </div>
            )}
            {conMoneda && (
              <div>
                <dt>Moneda</dt>
                <dd>{f.moneda === "USD" ? "Dólares" : "Bolívares"}</dd>
              </div>
            )}
          </dl>
          <div className={styles.accion}>
            <Button variant="primary" size="lg" onClick={() => descarga.mutate()} loading={descarga.isPending} disabled={!f.listo}>
              <Download className="size-4" aria-hidden />
              Descargar Excel
            </Button>
            <p className={styles.estado} role="status">
              {!f.listo
                ? "Elija una sede para descargar."
                : descarga.isPending
                  ? "Armando el reporte…"
                  : hecho?.descargado
                    ? `Archivo descargado con ${hecho.t.filas.length.toLocaleString("es-VE")} ${hecho.t.filas.length === 1 ? "registro" : "registros"}.`
                    : ""}
            </p>
          </div>
        </div>
        <div className={styles.avisos}>
          {descarga.isError && (
            <Alert tone="danger" title="No se pudo descargar el reporte">
              {descarga.error.message || "Intente de nuevo. Si continúa, recargue la página."}
            </Alert>
          )}
          {hecho && !hecho.descargado && (
            <Alert tone="info" title="Sin datos para estos filtros">
              No se descargó ningún archivo. Pruebe otro período u otra sede.
            </Alert>
          )}
          {hecho && <AvisoCobertura c={hecho.t.cobertura} />}
        </div>
      </section>

      <OtrasTareas area={area} otras={otras} indice={2} />
    </div>
  );
}
