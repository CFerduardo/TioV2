import type { ReactNode } from "react";
import { FilterToolbar, type FilterChip } from "@/components/arc/filter-toolbar/filter-toolbar";
import { SearchField } from "@/components/arc/search-field/search-field";
import SegmentedControl from "@/components/arc/segmented-control/segmented-control";

export interface CampoFiltro {
  id: string;
  label: string;
  options: { value: string; label: string }[];
}

type Props = {
  busqueda: { label: string; placeholder: string; valor: string; cambiar: (v: string) => void };
  porPagina: { valor: number; opciones: number[]; cambiar: (n: number) => void };
  campos: CampoFiltro[];
  chips: FilterChip[];
  /** Recibe el id del campo y el valor (no el texto) elegido. */
  agregar: (campo: string, valor: string) => void;
  quitar: (id: string) => void;
  limpiar: () => void;
  /** Controles propios de la pantalla, en la misma fila de la búsqueda. */
  children?: ReactNode;
};

/** Barra de control común a todos los módulos: búsqueda, filas por página y filtros como chips. */
export function BarraControl({ busqueda, porPagina, campos, chips, agregar, quitar, limpiar, children }: Props) {
  return (
    <div className="grid gap-3">
      <div className="flex flex-wrap items-end gap-3">
        <div className="min-w-56 flex-1">
          <SearchField label={busqueda.label} value={busqueda.valor} onValueChange={busqueda.cambiar} placeholder={busqueda.placeholder} />
        </div>
        <SegmentedControl
          label="Filas por página"
          value={String(porPagina.valor)}
          onValueChange={(v) => porPagina.cambiar(Number(v))}
          options={porPagina.opciones.map((n) => ({ value: String(n), label: String(n) }))}
        />
        {children}
      </div>
      {campos.length > 0 && (
        <FilterToolbar
          label="Filtros activos"
          texts={{ empty: "Sin filtros aplicados", clearAll: "Quitar todos", remove: "Quitar" }}
          filters={chips}
          onRemove={quitar}
          onClearAll={limpiar}
          addFilter={{
            label: "Agregar filtro",
            fields: campos,
            onAdd: (f, campo) => {
              // Arc entrega el texto visible de la opción; aquí se vuelve a su valor.
              const op = campos.find((c) => c.id === campo.id)?.options.find((o) => o.value === f.value || o.label === f.value);
              if (op) agregar(campo.id, op.value);
            },
          }}
        />
      )}
    </div>
  );
}
