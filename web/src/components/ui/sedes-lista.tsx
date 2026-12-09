import { Download, RefreshCw } from "lucide-react";
import type { CSSProperties } from "react";
import { Alert } from "@/components/arc/alert/alert";
import { Button } from "@/components/arc/button/button";
import { useControlSedes, type Control } from "@/components/ui/sedes-control";
import { ListaFlotante } from "@/components/ui/sedes-filas";
import { Entrada } from "@/components/ui/tareas";
import { TextoArc } from "@/components/ui/texto-arc";
import { haceCuanto } from "@/lib/format";
import type { ResumenSedes } from "@/lib/sedes";

/** Relleno del encabezado (texto blanco encima): oscuro en ambos modos. */
const FUERTE = "color-mix(in oklab, var(--area-sedes) 72%, black)";
type P = { data: ResumenSedes; refrescar: () => void; refrescando: boolean };


function Acciones({ c, refrescar, refrescando, oscuro = false }: { c: Control; refrescar: () => void; refrescando: boolean; oscuro?: boolean }) {
  return (
    <div className="flex flex-wrap items-center gap-2" style={(oscuro
          ? { "--foreground": "#fff", "--background": FUERTE, "--surface": "transparent", "--surface-muted": "rgb(255 255 255 / 0.12)", "--border": "rgb(255 255 255 / 0.45)" }
          : { "--foreground": FUERTE, "--background": "#fff" }) as unknown as CSSProperties}>
      <Button variant="secondary" onClick={c.exportar} loading={c.exportando} disabled={c.total === 0}>
        <Download className="size-4" aria-hidden />
        Exportar Excel
      </Button>
      <Button variant="primary" onClick={refrescar} loading={refrescando}>
        <RefreshCw className="size-4" aria-hidden strokeWidth={1.75} />
        Revisar ahora
      </Button>
    </div>
  );
}

/**
 * Estado de sedes como lista moderna: encabezado en el tono fuerte de Sedes con resumen y acciones;
 * búsqueda, filtros, orden rápido y una fila amplia por sede con su estado en color; paginada.
 */


export function SedesLista({ data, refrescar, refrescando }: P) {
  const c = useControlSedes(data.sedes);
  return (
    <div className="grid gap-4">
      <Entrada indice={0} elevar={false} className="flex flex-wrap items-end justify-between gap-4 rounded-[var(--radius-surface)] p-6 text-white sm:p-8" style={{ background: FUERTE }}>
        <div className="grid gap-1.5">
          <p className="text-sm text-white/75">
            <TextoArc texto={`Revisado ${haceCuanto(data.revisado)}`} retraso={0.05} />
          </p>
          <h1 className="font-[family-name:var(--font-display)] text-[length:var(--text-4xl)] leading-[1.05] font-normal tracking-[var(--tracking-display)]">
            <TextoArc texto="Estado de sedes" retraso={0.1} />
          </h1>
          <p className="num text-sm text-white/85">
            {data.enLinea} en línea · {data.fueraDeLinea} con problemas · {data.sedes.length} en total
          </p>
        </div>
        <Acciones c={c} refrescar={refrescar} refrescando={refrescando} oscuro />
      </Entrada>

      {c.errorExportar && (
        <Alert tone="danger" title="No se pudo crear el archivo de Excel">
          Intente de nuevo. Si continúa, recargue la página.
        </Alert>
      )}

      <ListaFlotante c={c} />
    </div>
  );
}
