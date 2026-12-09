import { useMutation } from "@tanstack/react-query";
import { isoDia } from "@/lib/reportes";

export interface ColumnaExcel {
  titulo: string;
  /** Formato de Excel para los números, por ejemplo "#,##0.00". Lo demás se guarda como texto. */
  formato?: string;
}
export interface LibroExcel {
  hoja: string;
  archivo: string;
  columnas: ColumnaExcel[];
  filas: unknown[][];
}

/** Descarga un .xlsx. La librería se carga solo al exportar. */
export async function exportarExcel({ hoja, archivo, columnas, filas }: LibroExcel) {
  const { default: escribir } = await import("write-excel-file/browser");
  const cuerpo = filas.map((f) =>
    columnas.map((c, i) => {
      const v = f[i];
      if (v === null || v === undefined || v === "") return null;
      if (typeof v === "number" && Number.isFinite(v)) return { value: v, type: Number, ...(c.formato ? { format: c.formato } : {}) };
      return { value: String(v), type: String }; // como texto: conserva los ceros de los códigos
    }),
  );
  const anchos = columnas.map((c, i) => ({
    width: Math.min(60, filas.reduce((n, f) => Math.max(n, String(f[i] ?? "").length + 2), Math.max(10, c.titulo.length + 2))),
  }));
  const cabecera = columnas.map((c) => ({ value: c.titulo, type: String, fontWeight: "bold" as const }));
  await escribir([cabecera, ...cuerpo], {
    sheet: hoja.replace(/[\\/?*[\]:]/g, " ").slice(0, 31),
    columns: anchos,
    stickyRowsCount: 1,
  }).toFile(`${archivo}-${isoDia(new Date())}.xlsx`);
}

export const useExportarExcel = () => useMutation({ mutationFn: exportarExcel, networkMode: "always" });
