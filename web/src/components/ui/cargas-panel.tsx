import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, RotateCw } from "lucide-react";
import { useMemo, useState, type CSSProperties } from "react";
import { Alert } from "@/components/arc/alert/alert";
import { AnimatedCounter } from "@/components/arc/animated-counter/animated-counter";
import { Badge, type BadgeTone } from "@/components/arc/badge/badge";
import { Button } from "@/components/arc/button/button";
import { EmptyState } from "@/components/arc/empty-state/empty-state";
import { Skeleton } from "@/components/arc/skeleton/skeleton";
import { SortableDataTable, type DataColumn } from "@/components/arc/sortable-data-table/sortable-data-table";
import { Tooltip } from "@/components/arc/tooltip/tooltip";
import { api, unwrap, type Schemas } from "@/api/client";
import { Entrada } from "@/components/ui/tareas";
import { TextoArc } from "@/components/ui/texto-arc";
import { formatFechaHora, haceCuanto } from "@/lib/format";
import { desdeIso, isoDia } from "@/lib/reportes";

type FilaCarga = Schemas["Fila"];
type Estado = FilaCarga["estado"];

/** Relleno del encabezado (texto blanco encima): oscuro en ambos modos. */
const RELLENO = "color-mix(in oklab, var(--area-sedes) 72%, black)";

const TIPO: Record<string, string> = {
  productos: "Productos",
  ventas: "Ventas",
  pos: "POS",
  cashea: "Cashea",
  tributos: "Tributos",
  movimientos: "Movimientos",
  stock: "Stock",
};
const ESTADO: Record<Estado, { label: string; tone: BadgeTone }> = {
  lista: { label: "Lista", tone: "success" },
  pendiente: { label: "Reintentando", tone: "warning" },
  en_curso: { label: "En curso", tone: "info" },
  abandonada: { label: "Sin datos", tone: "danger" },
};

const ayer = () => {
  const d = new Date();
  d.setDate(d.getDate() - 1);
  return isoDia(d);
};
const moverDia = (iso: string, n: number) => {
  const d = desdeIso(iso);
  d.setDate(d.getDate() + n);
  return isoDia(d);
};
const fechaLarga = (iso: string) => desdeIso(iso).toLocaleDateString("es-VE", { weekday: "long", day: "numeric", month: "long" });

function Celda({ c }: { c?: FilaCarga }) {
  if (!c) return <span className="text-secondary">No aplica</span>;
  const e = ESTADO[c.estado];
  const detalle =
    c.estado === "lista"
      ? `${c.filas.toLocaleString("es-VE")} filas${c.terminadaEn ? ` · ${formatFechaHora(c.terminadaEn)}` : ""}`
      : `${c.intentos} ${c.intentos === 1 ? "intento" : "intentos"}${c.error ? ` · ${c.error}` : ""}${c.estado === "pendiente" ? ` · próximo ${haceCuanto(c.proximoIntento)}` : ""}`;
  return (
    <Tooltip content={detalle}>
      <span tabIndex={0} className="inline-flex">
        <Badge size="sm" tone={e.tone}>
          {e.label}
        </Badge>
      </span>
    </Tooltip>
  );
}

function Cifra({ valor, etiqueta }: { valor: number; etiqueta: string }) {
  return (
    <div className="grid gap-0.5" style={{ "--foreground": "#fff", color: "#fff" } as CSSProperties}>
      <span className="num text-[length:var(--text-2xl)] leading-none">
        <AnimatedCounter value={valor} locale="es-VE" />
      </span>
      <span className="text-sm text-white/75">{etiqueta}</span>
    </div>
  );
}

/**
 * Estado de la carga nocturna: por día, qué tipo de dato de cada sede ya entró, cuál se está
 * reintentando y por qué; más las cargas atrasadas de otros días. Permite reintentar al momento.
 */
export function CargasPanel() {
  const [fecha, setFecha] = useState(ayer);
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["cargas", fecha],
    queryFn: () => unwrap(api.GET("/api/cargas", { params: { query: { fecha } } })),
    refetchInterval: 30_000,
  });
  const reintentar = useMutation({
    mutationFn: (body: { tipo?: string; sede?: string; fecha?: string }) => unwrap(api.POST("/api/cargas/reintentar", { body })),
    onSuccess: () => setTimeout(() => qc.invalidateQueries({ queryKey: ["cargas"] }), 1500),
  });

  const tipos = q.data?.tipos ?? [];
  const filas = useMemo(() => {
    const por = new Map<string, Record<string, unknown>>();
    for (const c of q.data?.del ?? []) {
      const f = por.get(c.sede) ?? { sede: c.sede, nombre: c.nombre };
      f[c.tipo] = c;
      por.set(c.sede, f);
    }
    return [...por.values()].sort((a, b) => String(a.nombre).localeCompare(String(b.nombre), "es"));
  }, [q.data]);
  const cuenta = (e: Estado) => (q.data?.del ?? []).filter((c) => c.estado === e).length;
  const pendientes = (q.data?.del ?? []).filter((c) => c.estado !== "lista").length + (q.data?.atrasadas.length ?? 0);

  const columnas: DataColumn<Record<string, unknown>>[] = [
    { key: "nombre", label: "Sede", sortable: true, render: (v) => <span className="font-medium">{String(v)}</span> },
    ...tipos.map((t) => ({ key: t, label: TIPO[t] ?? t, render: (v: unknown) => <Celda c={v as FilaCarga | undefined} /> })),
  ];
  const colsAtrasadas: DataColumn<FilaCarga & Record<string, unknown>>[] = [
    { key: "fecha", label: "Fecha", sortable: true, width: 130, render: (v) => <span className="num whitespace-nowrap">{String(v)}</span> },
    { key: "nombre", label: "Sede", sortable: true },
    { key: "tipo", label: "Dato", sortable: true, render: (v) => TIPO[String(v)] ?? String(v) },
    { key: "estado", label: "Estado", render: (v) => <Badge size="sm" tone={ESTADO[v as Estado].tone}>{ESTADO[v as Estado].label}</Badge> },
    { key: "intentos", label: "Intentos", numeric: true, render: (v) => <span className="num">{String(v)}</span> },
    { key: "error", label: "Último error", render: (v) => <span className="line-clamp-2 text-secondary">{String(v || "")}</span> },
  ];

  return (
    <div className="grid gap-4" style={{ "--area": "var(--area-sedes)" } as CSSProperties}>
      <Entrada indice={0} elevar={false} className="grid gap-6 rounded-[var(--radius-surface)] p-6 text-white sm:p-8" style={{ background: RELLENO }}>
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div className="grid gap-1.5">
            <p className="text-sm text-white/75">
              <TextoArc texto={q.data ? (q.data.activa ? `Se carga cada noche a las ${q.data.hora}` : "La carga nocturna está desactivada") : "Sedes"} retraso={0.05} />
            </p>
            <h1 className="font-[family-name:var(--font-display)] text-[length:var(--text-4xl)] leading-[1.05] font-normal tracking-[var(--tracking-display)]">
              <TextoArc texto="Carga nocturna" retraso={0.1} />
            </h1>
            <p className="max-w-[60ch] text-sm text-white/85">
              <TextoArc texto="Los reportes usan estos datos. Si una sede no responde, se reintenta sola, solo esa sede, hasta que entre." retraso={0.18} />
            </p>
          </div>
          <div style={{ "--foreground": "#fff", "--background": RELLENO, "--surface": "transparent", "--surface-muted": "rgb(255 255 255 / 0.12)", "--border": "rgb(255 255 255 / 0.45)" } as unknown as CSSProperties}>
            <Button variant="secondary" onClick={() => reintentar.mutate({})} loading={reintentar.isPending} disabled={pendientes === 0}>
              <RotateCw className="size-4" aria-hidden />
              Reintentar ahora
            </Button>
          </div>
        </div>
        <div className="flex flex-wrap items-end justify-between gap-6">
          <div className="flex flex-wrap gap-8">
            <Cifra valor={cuenta("lista")} etiqueta="listas" />
            <Cifra valor={cuenta("pendiente") + cuenta("en_curso")} etiqueta="reintentando" />
            <Cifra valor={cuenta("abandonada")} etiqueta="sin datos" />
            <Cifra valor={q.data?.atrasadas.length ?? 0} etiqueta="atrasadas de otros días" />
          </div>
          <div className="flex items-center gap-2" style={{ "--foreground": "#fff", "--surface-muted": "rgb(255 255 255 / 0.12)" } as unknown as CSSProperties}>
            <Button variant="ghost" size="sm" aria-label="Día anterior" onClick={() => setFecha((f) => moverDia(f, -1))}>
              <ChevronLeft className="size-4 text-white" aria-hidden />
            </Button>
            <span className="min-w-48 text-center text-sm first-letter:uppercase">{fechaLarga(fecha)}</span>
            <Button variant="ghost" size="sm" aria-label="Día siguiente" onClick={() => setFecha((f) => moverDia(f, 1))} disabled={fecha >= ayer()}>
              <ChevronRight className="size-4 text-white" aria-hidden />
            </Button>
          </div>
        </div>
      </Entrada>

      {reintentar.isSuccess && (
        <Alert tone="success" title="Reintento pedido">
          {reintentar.data.reprogramadas === 0 ? "No había cargas pendientes." : `${reintentar.data.reprogramadas} cargas se vuelven a intentar ahora.`}
        </Alert>
      )}
      {q.isError ? (
        <Alert tone="danger" title="No se pudo leer el estado de la carga">
          {q.error.message}
        </Alert>
      ) : q.isPending ? (
        <Skeleton lines={10} label="Cargando estado" className="rounded-[var(--radius-surface)] bg-surface p-5" />
      ) : (
        <>
          <section className="grid gap-3" aria-label="Cargas del día">
            <h2 className="text-[length:var(--text-lg)]">Datos del {fechaLarga(fecha)}</h2>
            {filas.length === 0 ? (
              <EmptyState title="Este día no tiene cargas programadas" description="La carga de un día se programa a la medianoche siguiente. Para días anteriores al inicio del sistema, programe una carga inicial." />
            ) : (
              <div className="overflow-x-auto">
                <SortableDataTable rows={filas} columns={columnas} rowKey="sede" caption="Estado de cada dato por sede" itemName={{ one: "sede", other: "sedes" }} />
              </div>
            )}
            <p className="text-sm text-secondary">Productos y Stock son fotos tomadas en la carga de la noche siguiente; el resto son los movimientos de ese día.</p>
          </section>

          {q.data.atrasadas.length > 0 && (
            <section className="grid gap-3" aria-label="Cargas atrasadas">
              <h2 className="text-[length:var(--text-lg)]">Atrasadas de otros días</h2>
              <div className="overflow-x-auto">
                <SortableDataTable
                  rows={q.data.atrasadas as (FilaCarga & Record<string, unknown>)[]}
                  columns={colsAtrasadas}
                  rowKey={(f) => `${f.tipo}|${f.sede}|${f.fecha}`}
                  caption="Cargas atrasadas"
                  itemName={{ one: "carga", other: "cargas" }}
                />
              </div>
            </section>
          )}
        </>
      )}
    </div>
  );
}
