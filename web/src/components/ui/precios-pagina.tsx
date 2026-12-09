import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { RotateCcw } from "lucide-react";
import { useMemo, useState, type CSSProperties } from "react";
import { Alert } from "@/components/arc/alert/alert";
import { Badge } from "@/components/arc/badge/badge";
import { Button } from "@/components/arc/button/button";
import { Checkbox } from "@/components/arc/checkbox/checkbox";
import { ConfirmMorph } from "@/components/arc/confirm-morph/confirm-morph";
import { FileDropzone } from "@/components/arc/file-dropzone/file-dropzone";
import { Pagination } from "@/components/arc/pagination/pagination";
import SegmentedControl from "@/components/arc/segmented-control/segmented-control";
import { EncabezadoTarea, OtrasTareas } from "@/components/ui/pagina-tarea";
import { analizarPrecios, aplicarPrecios, leerTexto, lotesQuery, reintentarLote, type Analisis, type ItemAnalisis, type Lote } from "@/lib/costos";
import { formatear } from "@/lib/reportes";
import { cn } from "@/lib/utils";
import type { Area, Modulo, Tarea } from "@/lib/modulos";
import styles from "./costos.module.css";

const POR_PAGINA = 50;
const usd = (v: number) => formatear(v, "moneda");
const n = (v: number) => v.toLocaleString("es-VE");
const pct = (v: number) => v.toLocaleString("es-VE", { maximumFractionDigits: 2 });

type Filtro = "todos" | "alertas" | "faltan";

const conAlerta = (it: ItemAnalisis) => it.perdida || !!it.promocion;

function Alertas({ it }: { it: ItemAnalisis }) {
  return (
    <div className={styles.alertas}>
      {!it.encontrado && <Badge size="sm" tone="danger">No existe en Central</Badge>}
      {it.perdida && <Badge size="sm" tone="warning">Precio bajo el costo</Badge>}
      {it.promocion && (
        <Badge size="sm" tone="warning" title={it.promocion}>
          En promoción
        </Badge>
      )}
      {it.padre && <Badge size="sm" tone="info">{it.hijos === 1 ? "1 variante" : `${n(it.hijos)} variantes`}</Badge>}
    </div>
  );
}

function Revision({ items, elegidos, setElegidos }: { items: ItemAnalisis[]; elegidos: Set<string>; setElegidos: (s: Set<string>) => void }) {
  const [filtro, setFiltro] = useState<Filtro>("todos");
  const [pagina, setPagina] = useState(1);
  const filas = useMemo(
    () => items.filter((it) => (filtro === "alertas" ? conAlerta(it) : filtro === "faltan" ? !it.encontrado : true)),
    [items, filtro],
  );
  const paginas = Math.max(1, Math.ceil(filas.length / POR_PAGINA));
  const visibles = filas.slice((pagina - 1) * POR_PAGINA, pagina * POR_PAGINA);
  const elegibles = filas.filter((it) => it.encontrado);
  const todos = elegibles.length > 0 && elegibles.every((it) => elegidos.has(it.codigo));

  function marcar(codigos: string[], si: boolean) {
    const s = new Set(elegidos);
    for (const c of codigos) {
      if (si) s.add(c);
      else s.delete(c);
    }
    setElegidos(s);
  }

  return (
    <section className={styles.bloque} aria-labelledby="revision-titulo">
      <div className={styles.barra}>
        <h2 id="revision-titulo">Revisión</h2>
        <SegmentedControl
          label="Filtrar productos"
          value={filtro}
          onValueChange={(v: string) => {
            setFiltro(v as Filtro);
            setPagina(1);
          }}
          options={[
            { value: "todos", label: `Todos (${n(items.length)})` },
            { value: "alertas", label: `Con alertas (${n(items.filter(conAlerta).length)})` },
            { value: "faltan", label: `No encontrados (${n(items.filter((it) => !it.encontrado).length)})` },
          ]}
        />
      </div>
      <div className={styles.tabla}>
        <table>
          <caption className="sr-only">Productos del archivo con sus valores nuevos y actuales</caption>
          <thead>
            <tr>
              <th scope="col">
                <Checkbox
                  aria-label={todos ? "Quitar todos los de esta vista" : "Incluir todos los de esta vista"}
                  checked={todos ? true : elegibles.some((it) => elegidos.has(it.codigo)) ? "indeterminate" : false}
                  disabled={elegibles.length === 0}
                  onCheckedChange={() => marcar(elegibles.map((it) => it.codigo), !todos)}
                />
              </th>
              <th scope="col">Código</th>
              <th scope="col">Descripción</th>
              <th scope="col" data-num>Costo USD</th>
              <th scope="col" data-num>Precio USD</th>
              <th scope="col" data-num>Impuesto %</th>
              <th scope="col" data-num>Precio sin impuesto</th>
              <th scope="col">Alertas</th>
            </tr>
          </thead>
          <tbody>
            {visibles.map((it) => {
              const dentro = elegidos.has(it.codigo);
              return (
                <tr key={it.codigo} data-fuera={dentro ? undefined : ""}>
                  <td>
                    <Checkbox
                      aria-label={`Incluir ${it.codigo}`}
                      checked={dentro}
                      disabled={!it.encontrado}
                      onCheckedChange={(v) => marcar([it.codigo], v === true)}
                    />
                  </td>
                  <td className="code">{it.codigo}</td>
                  <td>
                    {it.descripcionBD || it.descripcion}
                    {it.descripcionBD && it.descripcion && it.descripcion !== it.descripcionBD && <span className={styles.antes}>En el archivo: {it.descripcion}</span>}
                  </td>
                  <td data-num>
                    {usd(it.costo)}
                    {it.encontrado && <span className={styles.antes}>Hoy {usd(it.costoActual)}</span>}
                  </td>
                  <td data-num>
                    {usd(it.precio)}
                    {it.encontrado && <span className={styles.antes}>Hoy {usd(it.precioActual)}</span>}
                  </td>
                  <td data-num>
                    {pct(it.impuesto)}
                    {it.encontrado && <span className={styles.antes}>Hoy {pct(it.impuestoActual)}</span>}
                  </td>
                  <td data-num>{usd(it.precioNeto)}</td>
                  <td>
                    <Alertas it={it} />
                    {it.promocion && <span className={styles.antes}>{it.promocion}</span>}
                  </td>
                </tr>
              );
            })}
            {visibles.length === 0 && (
              <tr>
                <td colSpan={8} className={styles.nota}>
                  No hay productos en esta vista.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
      {paginas > 1 && (
        <div className="flex justify-end">
          <Pagination page={pagina} pageCount={paginas} onPageChange={setPagina} label="Páginas de la revisión" texts={{ previous: "Página anterior", next: "Página siguiente", page: "Página" }} />
        </div>
      )}
    </section>
  );
}

const ESTADO: Record<string, { tono: "success" | "danger" | "neutral"; texto: string }> = {
  aplicado: { tono: "success", texto: "aplicado" },
  error: { tono: "danger", texto: "con error" },
  pendiente: { tono: "neutral", texto: "pendiente" },
};

const nombreServidor = (s: string) => (s === "CENTRAL" ? "Central" : s === "IMPORTADORA" ? "Importadora" : s);

function FilaLote({ l, onReintentar, reintentando }: { l: Lote; onReintentar: (id: number) => void; reintentando: boolean }) {
  const fallidos = l.servidores.filter((s) => s.estado !== "aplicado");
  const fecha = new Date(l.creadoEn).toLocaleString("es-VE", { dateStyle: "medium", timeStyle: "short" });
  return (
    <div className={styles.lote}>
      <div className={styles.loteDatos}>
        <strong>
          Lote {l.id}: {l.archivo || "sin nombre"}
        </strong>
        <span>
          {n(l.productos)} {l.productos === 1 ? "producto" : "productos"} · {l.usuario} · {fecha}
        </span>
      </div>
      <div className={styles.servidores}>
        {l.servidores.map((s) => (
          <Badge key={s.servidor} size="sm" tone={ESTADO[s.estado]?.tono ?? "neutral"} title={s.estado === "aplicado" ? `${n(s.filas)} filas modificadas` : s.error}>
            {nombreServidor(s.servidor)} {ESTADO[s.estado]?.texto ?? s.estado}
          </Badge>
        ))}
        {fallidos.length > 0 && (
          <Button size="sm" variant="secondary" loading={reintentando} onClick={() => onReintentar(l.id)}>
            <RotateCcw className="size-4" aria-hidden />
            Reintentar
          </Button>
        )}
      </div>
      {fallidos.map((s) =>
        s.error ? (
          <p key={s.servidor} className={styles.error}>
            {nombreServidor(s.servidor)}: {s.error}
          </p>
        ) : null,
      )}
    </div>
  );
}

function Lotes() {
  const qc = useQueryClient();
  const lotes = useQuery(lotesQuery);
  const reintento = useMutation({
    mutationFn: reintentarLote,
    onSettled: () => qc.invalidateQueries({ queryKey: lotesQuery.queryKey }),
  });
  if (!lotes.data?.length) return null;
  return (
    <section className={styles.bloque} aria-labelledby="lotes-titulo">
      <h2 id="lotes-titulo">Últimos lotes aplicados</h2>
      {reintento.isError && (
        <Alert tone="danger" title="No se pudo reintentar el lote">
          {reintento.error.message}
        </Alert>
      )}
      <div className={styles.lotes}>
        {lotes.data.map((l) => (
          <FilaLote key={l.id} l={l} onReintentar={(id) => reintento.mutate(id)} reintentando={reintento.isPending && reintento.variables === l.id} />
        ))}
      </div>
    </section>
  );
}

/**
 * Actualización de precios: se carga el TXT, el servidor lo valida contra Central (existencia, variantes,
 * promociones y venta a pérdida), se revisa y se aplica en Central e Importadora como un lote registrado.
 */
export function PreciosPagina({ m, area, otras }: { m: Modulo; area: Area; otras: Tarea[] }) {
  const qc = useQueryClient();
  const [archivo, setArchivo] = useState("");
  const [analisis, setAnalisis] = useState<Analisis | null>(null);
  const [elegidos, setElegidos] = useState<Set<string>>(new Set());
  const [resultado, setResultado] = useState<Lote | null>(null);
  const [version, setVersion] = useState(0); // reinicia la revisión al cargar otro archivo

  const analizar = useMutation({
    mutationFn: async (f: File) => analizarPrecios(f.name, await leerTexto(f)),
    onSuccess: (a) => {
      setAnalisis(a);
      setElegidos(new Set(a.items.filter((it) => it.encontrado).map((it) => it.codigo)));
      setVersion((v) => v + 1);
    },
  });

  const items = analisis?.items ?? [];
  const seleccion = items.filter((it) => it.encontrado && elegidos.has(it.codigo));
  const alertasElegidas = seleccion.filter(conAlerta).length;

  async function aplicar() {
    const lote = await aplicarPrecios(
      archivo,
      seleccion.map((it) => ({ codigo: it.codigo, costo: it.costo, precio: it.precio, impuesto: it.impuesto })),
    );
    setResultado(lote);
    setAnalisis(null);
    setElegidos(new Set());
    await qc.invalidateQueries({ queryKey: lotesQuery.queryKey });
  }

  function cargar(files: File[]) {
    const f = files[0];
    if (!f) return;
    setArchivo(f.name);
    setResultado(null);
    analizar.mutate(f);
  }

  const errores = analisis?.errores ?? [];
  const faltan = items.filter((it) => !it.encontrado).length;
  const fallo = resultado?.servidores.some((s) => s.estado !== "aplicado");

  return (
    <div className={cn("grid", styles.pagina)} style={{ "--area": area.color } as CSSProperties}>
      <EncabezadoTarea m={m} area={area} />

      <section aria-labelledby="precios-titulo" className={styles.tarjeta}>
        <div className={styles.columnaPrincipal}>
          <div className={styles.cabeza}>
            <h2 id="precios-titulo">Archivo de precios</h2>
            <p className={styles.desc}>Cargue el TXT con los nuevos valores. Se valida contra Central antes de aplicar y nada cambia hasta que usted lo confirme.</p>
          </div>
          <FileDropzone
            key={version}
            accept=".txt,.csv,text/plain"
            multiple={false}
            maxFiles={1}
            onFilesChange={cargar}
            label="Cargar archivo"
            description="Arrastre el TXT aquí o elíjalo desde su equipo"
            dropLabel="Suelte el archivo"
            note="Archivo .txt"
          />
          <div className={styles.formato}>
            <span>Una línea por producto: código, descripción, costo, precio e impuesto, separados por coma y con punto decimal.</span>
            <code>RPDA00200248,Camiseta P/Damas,1.03,6.9,16</code>
            <span>Los códigos con letras son códigos padre: el precio se aplica también a todas sus variantes.</span>
          </div>
        </div>

        <div className={styles.lateral}>
          <h3>Resumen</h3>
          <dl className={styles.resumen}>
            <div>
              <dt>Productos en el archivo</dt>
              <dd className="num">{n(items.length)}</dd>
            </div>
            <div>
              <dt>Para aplicar</dt>
              <dd className="num">{n(seleccion.length)}</dd>
            </div>
            <div>
              <dt>Con alertas</dt>
              <dd className="num">{n(items.filter(conAlerta).length)}</dd>
            </div>
            <div>
              <dt>No se aplicarán</dt>
              <dd className="num">{n(errores.length + faltan)}</dd>
            </div>
          </dl>
          <div className={styles.acciones}>
            <ConfirmMorph
              key={`${version}-${seleccion.length}`}
              label={seleccion.length ? `Aplicar ${n(seleccion.length)} ${seleccion.length === 1 ? "precio" : "precios"}` : "Aplicar precios"}
              prompt={`¿Actualizar ${n(seleccion.length)} ${seleccion.length === 1 ? "producto" : "productos"} en Central e Importadora?`}
              confirmLabel="Mantenga para aplicar"
              cancelLabel="Cancelar"
              pendingLabel="Aplicando…"
              doneLabel="Aplicado"
              errorLabel="No se pudo aplicar"
              retryLabel="Reintentar"
              tone="neutral"
              confirmMode="hold"
              disabled={seleccion.length === 0 || analizar.isPending}
              onConfirm={aplicar}
            />
            <p className={styles.estado} role="status">
              {analizar.isPending
                ? "Validando contra Central…"
                : alertasElegidas > 0
                  ? `${n(alertasElegidas)} de los productos elegidos tienen alertas: revíselos antes de aplicar.`
                  : ""}
            </p>
          </div>
        </div>
      </section>

      {analizar.isError && (
        <Alert tone="danger" title="No se pudo validar el archivo">
          {analizar.error.message}
        </Alert>
      )}
      {analisis?.avisos.map((a) => (
        <Alert key={a} tone="warning" title="Revise antes de aplicar">
          {a}
        </Alert>
      ))}
      {errores.length > 0 && (
        <Alert tone="warning" title={`${n(errores.length)} ${errores.length === 1 ? "línea no se puede leer" : "líneas no se pueden leer"} y no se aplicarán`}>
          <ul className="grid gap-1">
            {errores.slice(0, 8).map((e) => (
              <li key={e.linea}>
                Línea {e.linea}: {e.mensaje}
              </li>
            ))}
            {errores.length > 8 && <li>Y {n(errores.length - 8)} más. Corrija el archivo y vuelva a cargarlo.</li>}
          </ul>
        </Alert>
      )}
      {resultado && (
        <Alert tone={fallo ? "danger" : "success"} title={fallo ? `El lote ${resultado.id} no quedó aplicado en todos los servidores` : `Lote ${resultado.id} aplicado en Central e Importadora`}>
          {resultado.servidores
            .map((s) => `${nombreServidor(s.servidor)}: ${s.estado === "aplicado" ? `${n(s.productos)} productos, ${n(s.filas)} filas` : s.error || s.estado}`)
            .join(". ")}
          {fallo ? ". Puede reintentarlo desde la lista de lotes." : "."}
        </Alert>
      )}

      {analisis && items.length > 0 && <Revision key={version} items={items} elegidos={elegidos} setElegidos={setElegidos} />}

      <Lotes />

      <OtrasTareas area={area} otras={otras} indice={3} />
    </div>
  );
}
