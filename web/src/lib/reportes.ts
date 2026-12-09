import { queryOptions } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/api/client";

export type Tabla = Schemas["Tabla"];
export type Columna = Schemas["Columna"];
export type Cobertura = Schemas["Cobertura"];
export type SedeOpcion = Schemas["SedeOpcion"];

type Filtro = "rango" | "sede" | "sedeTodas" | "moneda" | "departamento";
type TipoCarga = "ventas" | "pos" | "cashea" | "tributos" | "movimientos" | "stock";

export interface Metrica {
  clave: string;
  etiqueta: string;
  contexto: string;
  moneda?: boolean;
}

/** Configuración de cada reporte: endpoint, filtros que pide y cifras que destaca. */
export interface Reporte {
  id: string;
  path: string;
  filtros: Filtro[];
  sedes?: TipoCarga;
  metricas: Metrica[];
  /** Texto del botón de exportación y nombre base del archivo. */
  archivo: string;
}

export const REPORTES: Record<string, Reporte> = {
  detalladas: {
    id: "detalladas", path: "/api/reportes/ventas/detalladas", filtros: ["rango", "sedeTodas", "moneda"], sedes: "ventas", archivo: "ventas-detalladas",
    metricas: [
      { clave: "total", etiqueta: "Ventas netas", contexto: "Ventas menos devoluciones", moneda: true },
      { clave: "cantidad", etiqueta: "Unidades", contexto: "Vendidas en el período" },
      { clave: "impuesto", etiqueta: "Impuesto", contexto: "Incluido en las ventas", moneda: true },
    ],
  },
  pos: {
    id: "pos", path: "/api/reportes/ventas/pos", filtros: ["rango", "moneda"], archivo: "efectividad-pos",
    metricas: [
      { clave: "total", etiqueta: "Total vendido", contexto: "Todas las tiendas", moneda: true },
      { clave: "facturas", etiqueta: "Facturas", contexto: "Emitidas en el período" },
      { clave: "promedio", etiqueta: "Promedio por factura", contexto: "Total entre facturas", moneda: true },
    ],
  },
  cashea: {
    id: "cashea", path: "/api/reportes/ventas/cashea", filtros: ["rango"], archivo: "pagos-cashea",
    metricas: [
      { clave: "total", etiqueta: "Total con Cashea", contexto: "Incluye IGTF", moneda: true },
      { clave: "operaciones", etiqueta: "Operaciones", contexto: "Ventas pagadas con Cashea" },
      { clave: "cancelado", etiqueta: "Cancelado", contexto: "Neto de devoluciones", moneda: true },
    ],
  },
  cierres: {
    id: "cierres", path: "/api/reportes/tributos/cierres", filtros: ["rango"], archivo: "cierres-tributarios",
    metricas: [
      { clave: "total", etiqueta: "Total", contexto: "Convertido con la tasa de cada pago", moneda: true },
      { clave: "impuesto", etiqueta: "Impuesto", contexto: "Todas las cajas", moneda: true },
      { clave: "facturas", etiqueta: "Facturas", contexto: "Cajas 1 a 40" },
    ],
  },
  existencias: {
    id: "existencias", path: "/api/reportes/inventario/existencias", filtros: ["rango", "sede"], sedes: "stock", archivo: "inventario",
    metricas: [
      { clave: "stock", etiqueta: "Stock", contexto: "Unidades en todos los depósitos" },
      { clave: "entradas", etiqueta: "Entradas", contexto: "Recibidas en el período" },
      { clave: "salidas", etiqueta: "Salidas", contexto: "Despachadas en el período" },
    ],
  },
  reposicion: {
    id: "reposicion", path: "/api/reportes/inventario/reposicion", filtros: ["rango", "sede"], sedes: "stock", archivo: "sugerido-reposicion",
    metricas: [
      { clave: "sugerido", etiqueta: "Sugerido", contexto: "Unidades a reponer" },
      { clave: "salidas", etiqueta: "Salidas", contexto: "De estos productos" },
      { clave: "stock", etiqueta: "Stock", contexto: "Disponible hoy" },
    ],
  },
  stock: {
    id: "stock", path: "/api/reportes/inventario/stock", filtros: ["sede", "departamento"], sedes: "stock", archivo: "stock",
    metricas: [{ clave: "stock", etiqueta: "Stock", contexto: "Unidades en el piso de venta" }],
  },
  compras: {
    id: "compras", path: "/api/reportes/compras/reposicion", filtros: ["rango", "sedeTodas"], sedes: "stock", archivo: "reposicion-compras",
    metricas: [
      { clave: "sugerido", etiqueta: "Sugerido a reponer", contexto: "Unidades de la lista de compras" },
      { clave: "stock", etiqueta: "Stock en tiendas", contexto: "Productos de la lista" },
      { clave: "importadora", etiqueta: "Stock en Importadora", contexto: "Depósito 0118" },
    ],
  },
  yaguara: {
    id: "yaguara", path: "/api/reportes/recepciones/yaguara", filtros: ["rango"], archivo: "recepciones-yaguara", metricas: [],
  },
  recepciones: {
    id: "recepciones", path: "/api/reportes/recepciones/tiendas", filtros: ["rango"], archivo: "recepciones-tiendas", metricas: [],
  },
};

/** Permiso para ver tablas y cifras en pantalla (solo Tecnología). Sin él, los reportes solo se descargan. */
export const VER_REGISTROS = "reportes.registros";

export interface Parametros {
  desde?: string;
  hasta?: string;
  sede?: string;
  moneda?: "USD" | "VES";
  departamento?: string;
}

export const reporteQuery = (r: Reporte, p: Parametros) =>
  queryOptions({
    queryKey: ["reporte", r.id, p],
    // El path sale de REPORTES (lista cerrada); todos responden una Tabla.
    queryFn: ({ signal }) => unwrap<Tabla>(api.GET(r.path as "/api/reportes/ventas/pos", { params: { query: p as never }, signal })),
    staleTime: 5 * 60_000,
  });

export const sedesQuery = (tipo: TipoCarga) =>
  queryOptions({
    queryKey: ["reportes", "sedes", tipo],
    queryFn: () => unwrap(api.GET("/api/reportes/sedes", { params: { query: { tipo } } })),
    staleTime: 30 * 60_000,
  });

export const departamentosQuery = queryOptions({
  queryKey: ["reportes", "departamentos"],
  queryFn: () => unwrap(api.GET("/api/reportes/departamentos")),
  staleTime: 30 * 60_000,
});

const num2 = new Intl.NumberFormat("es-VE", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const num0 = new Intl.NumberFormat("es-VE", { maximumFractionDigits: 0 });
const numN = new Intl.NumberFormat("es-VE", { maximumFractionDigits: 2 });

export function formatear(v: unknown, tipo: Columna["tipo"], moneda?: string): string {
  if (v === null || v === undefined || v === "") return "";
  if (typeof v !== "number") return String(v);
  switch (tipo) {
    case "moneda":
      return (moneda === "VES" ? "Bs " : moneda === "USD" ? "$ " : "") + num2.format(v);
    case "entero":
      return num0.format(v);
    case "porcentaje":
      return numN.format(v) + " %";
    default:
      return numN.format(v);
  }
}

/** Fecha local AAAA-MM-DD (sin pasar por UTC). */
export const isoDia = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
export const desdeIso = (s: string) => {
  const [y, m, d] = s.split("-").map(Number);
  return new Date(y!, m! - 1, d!);
};
