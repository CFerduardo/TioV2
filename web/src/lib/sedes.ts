import { queryOptions } from "@tanstack/react-query";
import type { BadgeTone } from "@/components/arc/badge/badge";
import { api, unwrap, type Schemas } from "@/api/client";

export type EstadoSede = Schemas["Estado"];
export type ResumenSedes = Schemas["Resumen"];

export const estadoSedesQuery = queryOptions({
  queryKey: ["sedes", "estado"],
  queryFn: () => unwrap(api.GET("/api/sedes/estado")),
  refetchInterval: 60_000,
});

export const refrescarEstadoSedes = () => unwrap(api.GET("/api/sedes/estado", { params: { query: { refrescar: true } } }));

export const ESTADO: Record<EstadoSede["estado"], { label: string; tone: BadgeTone; color: string }> = {
  en_linea: { label: "En línea", tone: "success", color: "var(--success)" },
  fuera_de_linea: { label: "Sin respuesta", tone: "danger", color: "var(--danger)" },
  en_pausa: { label: "En pausa", tone: "warning", color: "var(--warning)" },
  sin_configurar: { label: "Sin configurar", tone: "neutral", color: "var(--border-strong)" },
};

export const TIPO: Record<string, string> = { tienda: "Tienda", importadora: "Importadora", central: "Central", ecommerce: "E-commerce" };
