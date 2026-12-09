import { useMutation, useQuery } from "@tanstack/react-query";
import { Download, Search } from "lucide-react";
import { useEffect, useMemo, useState, type CSSProperties } from "react";
import { Alert } from "@/components/arc/alert/alert";
import { Badge } from "@/components/arc/badge/badge";
import { Button } from "@/components/arc/button/button";
import { FileDropzone } from "@/components/arc/file-dropzone/file-dropzone";
import { Pagination } from "@/components/arc/pagination/pagination";
import { SortableDataTable, type DataColumn } from "@/components/arc/sortable-data-table/sortable-data-table";
import { Textarea } from "@/components/arc/textarea/textarea";
import { EncabezadoTarea, OtrasTareas } from "@/components/ui/pagina-tarea";
import { buscarFichas, buscarImagenes, leerTexto, separarCodigos, type Ficha } from "@/lib/costos";
import { formatear, isoDia } from "@/lib/reportes";
import { cn } from "@/lib/utils";
import type { Area, Modulo, Tarea } from "@/lib/modulos";
import styles from "./costos.module.css";

const POR_PAGINA = 25;
const LADO_IMAGEN = 90; // px dentro de la celda del Excel

type Fila = Ficha & Record<string, unknown>;

/** Mide la imagen y la ajusta a un cuadrado de LADO_IMAGEN sin deformarla. */
async function medida(blob: Blob) {
  try {
    const bmp = await createImageBitmap(blob);
    const escala = Math.min(LADO_IMAGEN / bmp.width, LADO_IMAGEN / bmp.height, 1);
    const m = { width: Math.round(bmp.width * escala), height: Math.round(bmp.height * escala) };
    bmp.close();
    return m;
  } catch {
    return null; // formato que el navegador no puede leer: va sin imagen
  }
}

/** Arma el Excel con una fila por código (en el orden de la lista) y la imagen en la primera columna. */
async function exportarFichas(fichas: Ficha[], imagenes: Map<string, Blob>) {
  const { default: escribir } = await import("write-excel-file/browser");
  const titulos = ["Imagen", "Código", "Descripción", "Marca", "Modelo", "Costo USD", "Precio USD", "Impuesto %", "Precio total USD"];
  const cabecera = titulos.map((t) => ({ value: t, type: String, fontWeight: "bold" as const }));
  const num = (v: number) => ({ value: v, type: Number, format: "#,##0.00" });
  const images = [];
  const filas = [];
  for (const [i, f] of fichas.entries()) {
    const blob = imagenes.get(f.codigo);
    const m = blob ? await medida(blob) : null;
    if (blob && m) {
      images.push({ content: blob, contentType: blob.type, width: m.width, height: m.height, dpi: 96, anchor: { row: i + 2, column: 1 }, offsetX: 4, offsetY: 4 });
    }
    const sinImagen = f.encontrado ? (f.conImagen ? "Formato no compatible" : "Sin imagen") : "No existe en Central";
    filas.push([
      { value: blob && m ? "" : sinImagen, type: String, height: 72 },
      { value: f.codigo, type: String },
      { value: f.encontrado ? f.descripcion : "Producto no encontrado", type: String },
      { value: f.marca || (f.encontrado ? "No tiene" : "-"), type: String },
      { value: f.modelo || (f.encontrado ? "No tiene" : "-"), type: String },
      num(f.costo),
      num(f.precio),
      num(f.impuesto),
      num(f.precioTotal),
    ]);
  }
  await escribir([cabecera, ...filas], {
    sheet: "Fichas de productos",
    columns: [{ width: 15 }, { width: 16 }, { width: 44 }, { width: 18 }, { width: 18 }, { width: 12 }, { width: 12 }, { width: 11 }, { width: 16 }],
    images,
    stickyRowsCount: 1,
  }).toFile(`fichas-productos-${isoDia(new Date())}.xlsx`);
}

/** Miniatura de la vista previa: pide las imágenes de la página visible. */
function useMiniaturas(codigos: string[]) {
  const clave = codigos.join("|");
  const q = useQuery({
    queryKey: ["fichas", "miniaturas", clave],
    queryFn: async ({ signal }) => {
      const blobs = await buscarImagenes(codigos, undefined, signal);
      return new Map([...blobs].map(([c, b]) => [c, URL.createObjectURL(b)]));
    },
    enabled: codigos.length > 0,
    staleTime: Infinity,
    gcTime: 60_000,
  });
  useEffect(() => () => q.data?.forEach((u) => URL.revokeObjectURL(u)), [q.data]);
  return q;
}

function VistaPrevia({ fichas }: { fichas: Ficha[] }) {
  const [pagina, setPagina] = useState(1);
  const paginas = Math.max(1, Math.ceil(fichas.length / POR_PAGINA));
  const visibles = fichas.slice((pagina - 1) * POR_PAGINA, pagina * POR_PAGINA);
  const miniaturas = useMiniaturas(visibles.filter((f) => f.conImagen).map((f) => f.codigo));
  const columnas = useMemo<DataColumn<Fila>[]>(
    () => [
      {
        key: "imagen",
        label: "Imagen",
        render: (_v, f) => {
          const url = miniaturas.data?.get(f.codigo);
          if (url) return <img src={url} alt={f.descripcion} className={styles.miniatura} loading="lazy" />;
          if (f.conImagen && miniaturas.isPending) return <span className={cn(styles.miniatura, styles.cargando)} aria-label="Cargando imagen" />;
          return <span className="text-sm text-muted">{f.encontrado ? "Sin imagen" : "-"}</span>;
        },
      },
      { key: "codigo", label: "Código", sortable: true, render: (v) => <span className="code">{String(v)}</span> },
      {
        key: "descripcion",
        label: "Descripción",
        sortable: true,
        render: (v, f) => (f.encontrado ? String(v) : <Badge size="sm" tone="warning">No existe en Central</Badge>),
      },
      { key: "marca", label: "Marca", sortable: true },
      { key: "costo", label: "Costo USD", numeric: true, sortable: true, render: (v, f) => <span className="num">{f.encontrado ? formatear(v, "moneda") : "-"}</span> },
      { key: "precio", label: "Precio USD", numeric: true, sortable: true, render: (v, f) => <span className="num">{f.encontrado ? formatear(v, "moneda") : "-"}</span> },
      { key: "precioTotal", label: "Precio total USD", numeric: true, sortable: true, render: (v, f) => <span className="num">{f.encontrado ? formatear(v, "moneda") : "-"}</span> },
    ],
    [miniaturas.data, miniaturas.isPending],
  );
  return (
    <section className="grid gap-3" aria-label="Vista previa de las fichas">
      <div className="overflow-x-auto">
        <SortableDataTable<Fila>
          key={pagina}
          rows={visibles as Fila[]}
          columns={columnas}
          rowKey="codigo"
          caption="Vista previa de las fichas"
          emptyMessage="Sin productos"
          itemName={{ one: "producto", other: "productos" }}
        />
      </div>
      {paginas > 1 && (
        <div className="flex justify-end">
          <Pagination page={pagina} pageCount={paginas} onPageChange={setPagina} label="Páginas de la vista previa" texts={{ previous: "Página anterior", next: "Página siguiente", page: "Página" }} />
        </div>
      )}
    </section>
  );
}

/**
 * Ficha de productos: una lista de códigos (pegada o en TXT) se busca en Central y se descarga en Excel
 * con imagen, costo y precio. La vista previa solo la ve quien puede ver registros en pantalla.
 */
export function FichasPagina({ m, area, otras, verRegistros }: { m: Modulo; area: Area; otras: Tarea[]; verRegistros: boolean }) {
  const [texto, setTexto] = useState("");
  const codigos = useMemo(() => separarCodigos(texto), [texto]);
  const [avance, setAvance] = useState<{ listas: number; total: number } | null>(null);

  const busqueda = useMutation({ mutationFn: buscarFichas });
  const fichas = busqueda.data;
  const encontrados = fichas?.filter((f) => f.encontrado).length ?? 0;
  const faltan = fichas?.filter((f) => !f.encontrado) ?? [];

  const excel = useMutation({
    networkMode: "always",
    mutationFn: async (lista: Ficha[]) => {
      const conImagen = lista.filter((f) => f.conImagen).map((f) => f.codigo);
      setAvance({ listas: 0, total: conImagen.length });
      try {
        const imagenes = await buscarImagenes(conImagen, (listas, total) => setAvance({ listas, total }));
        await exportarFichas(lista, imagenes);
      } finally {
        setAvance(null);
      }
    },
  });

  async function cargarArchivo(files: File[]) {
    const f = files[0];
    if (!f) return;
    setTexto(separarCodigos(await leerTexto(f)).join("\n"));
    busqueda.reset();
  }

  const estado = excel.isPending
    ? avance && avance.total > 0
      ? `Descargando imágenes: ${avance.listas.toLocaleString("es-VE")} de ${avance.total.toLocaleString("es-VE")}`
      : "Armando el archivo…"
    : excel.isSuccess
      ? "Archivo descargado."
      : "";

  return (
    <div className={cn("grid", styles.pagina)} style={{ "--area": area.color } as CSSProperties}>
      <EncabezadoTarea m={m} area={area} />

      <section aria-labelledby="fichas-titulo" className={styles.tarjeta}>
        <div className={styles.columnaPrincipal}>
          <div className={styles.cabeza}>
            <h2 id="fichas-titulo">Lista de códigos</h2>
            <p className={styles.desc}>Pegue los códigos, uno por línea, o cargue un archivo TXT con la lista.</p>
          </div>
          <Textarea
            label="Códigos"
            rows={8}
            value={texto}
            onChange={(e) => {
              setTexto(e.target.value);
              busqueda.reset();
            }}
            placeholder={"RPDA00200248\nCZDA01900160"}
            spellCheck={false}
            className="code"
          />
          <FileDropzone accept=".txt,.csv,text/plain" multiple={false} maxFiles={1} onFilesChange={cargarArchivo} label="Cargar TXT" description="Arrastre el archivo aquí o elíjalo desde su equipo" dropLabel="Suelte el archivo" note="Archivo .txt con un código por línea" />
        </div>

        <div className={styles.lateral}>
          <h3>Resumen</h3>
          <dl className={styles.resumen}>
            <div>
              <dt>Códigos en la lista</dt>
              <dd className="num">{codigos.length.toLocaleString("es-VE")}</dd>
            </div>
            {fichas && (
              <>
                <div>
                  <dt>Encontrados en Central</dt>
                  <dd className="num">{encontrados.toLocaleString("es-VE")}</dd>
                </div>
                <div>
                  <dt>No encontrados</dt>
                  <dd className="num">{faltan.length.toLocaleString("es-VE")}</dd>
                </div>
              </>
            )}
          </dl>
          <div className={styles.acciones}>
            {!fichas ? (
              <Button variant="primary" size="lg" onClick={() => busqueda.mutate(codigos)} loading={busqueda.isPending} disabled={codigos.length === 0}>
                <Search className="size-4" aria-hidden />
                Buscar productos
              </Button>
            ) : (
              <Button variant="primary" size="lg" onClick={() => excel.mutate(fichas)} loading={excel.isPending} disabled={encontrados === 0}>
                <Download className="size-4" aria-hidden />
                Descargar Excel con imágenes
              </Button>
            )}
            <p className={styles.estado} role="status">
              {codigos.length > 3000 ? "La lista tiene más de 3.000 códigos: divídala en partes." : estado}
            </p>
          </div>
        </div>
      </section>

      {busqueda.isError && (
        <Alert tone="danger" title="No se pudo buscar en Central">
          {busqueda.error.message}
        </Alert>
      )}
      {excel.isError && (
        <Alert tone="danger" title="No se pudo crear el archivo de Excel">
          {excel.error.message || "Intente de nuevo."}
        </Alert>
      )}
      {faltan.length > 0 && (
        <Alert tone="warning" title={`${faltan.length} ${faltan.length === 1 ? "código no existe" : "códigos no existen"} en Central`}>
          <span className="code">{faltan.slice(0, 30).map((f) => f.codigo).join(", ")}</span>
          {faltan.length > 30 ? ` y ${faltan.length - 30} más` : ""}. Igual aparecen en el Excel, marcados como no encontrados.
        </Alert>
      )}

      {verRegistros && fichas && encontrados > 0 && <VistaPrevia fichas={fichas} />}

      <OtrasTareas area={area} otras={otras} indice={3} />
    </div>
  );
}
