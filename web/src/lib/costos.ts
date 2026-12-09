import { queryOptions } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/api/client";

export type Analisis = Schemas["Analisis"];
export type ItemAnalisis = Schemas["ItemAnalisis"];
export type ItemAplicar = Schemas["ItemAplicar"];
export type Lote = Schemas["Lote"];
export type ResultadoServidor = Schemas["ResultadoServidor"];
export type Ficha = Schemas["Ficha"];
export type Imagen = Schemas["Imagen"];

/** Los TXT de Stellar vienen en Windows-1252 (latin1); así se leen bien las tildes y la ñ. */
export async function leerTexto(file: File): Promise<string> {
  const buf = await file.arrayBuffer();
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(buf);
  } catch {
    return new TextDecoder("windows-1252").decode(buf);
  }
}

/** Códigos de una lista pegada o de un TXT: uno por línea (también acepta comas o punto y coma). */
export function separarCodigos(texto: string): string[] {
  const vistos = new Set<string>();
  for (const c of texto.split(/[\r\n,;\t]+/)) {
    const v = c.trim();
    if (v) vistos.add(v);
  }
  return [...vistos];
}

export const analizarPrecios = (archivo: string, contenido: string) =>
  unwrap(api.POST("/api/costos/precios/analisis", { body: { archivo, contenido } }));

export const aplicarPrecios = (archivo: string, items: ItemAplicar[]) =>
  unwrap(api.POST("/api/costos/precios/lotes", { body: { archivo, items } }));

export const reintentarLote = (id: number) =>
  unwrap(api.POST("/api/costos/precios/lotes/{id}/reintento", { params: { path: { id } } }));

export const lotesQuery = queryOptions({
  queryKey: ["precios", "lotes"],
  queryFn: () => unwrap(api.GET("/api/costos/precios/lotes", { params: { query: { limite: 15 } } })),
  staleTime: 30_000,
});

export const buscarFichas = (codigos: string[]) => unwrap(api.POST("/api/costos/fichas", { body: { codigos } }));

const POR_PEDIDO = 40;

/**
 * Pide las imágenes en bloques de 40, de a 3 bloques a la vez, y avisa el avance.
 * Devuelve un mapa código → Blob listo para el Excel o para mostrar.
 */
export async function buscarImagenes(codigos: string[], avance?: (listas: number, total: number) => void, signal?: AbortSignal) {
  const bloques: string[][] = [];
  for (let i = 0; i < codigos.length; i += POR_PEDIDO) bloques.push(codigos.slice(i, i + POR_PEDIDO));
  const out = new Map<string, Blob>();
  let listas = 0;
  let siguiente = 0;
  async function trabajador() {
    while (siguiente < bloques.length) {
      if (signal?.aborted) throw new DOMException("Cancelado", "AbortError");
      const bloque = bloques[siguiente++]!;
      const imgs = await unwrap(api.POST("/api/costos/fichas/imagenes", { body: { codigos: bloque }, signal }));
      for (const img of imgs) out.set(img.codigo, aBlob(img));
      listas += bloque.length;
      avance?.(listas, codigos.length);
    }
  }
  await Promise.all(Array.from({ length: Math.min(3, bloques.length) }, trabajador));
  return out;
}

function aBlob(img: Imagen): Blob {
  const bin = atob(img.datos);
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return new Blob([bytes], { type: img.tipo });
}
