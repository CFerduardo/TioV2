import { createFileRoute, notFound } from "@tanstack/react-router";
import { PaginaTarea } from "@/components/ui/pagina-tarea";
import { ReporteDescarga, ReportePagina } from "@/components/ui/reporte-pagina";
import { areaById, moduloById, tareasVisibles } from "@/lib/modulos";
import { REPORTES, VER_REGISTROS } from "@/lib/reportes";
import { useMe } from "@/lib/session";

export const Route = createFileRoute("/_app/reporte/$modulo")({
  beforeLoad: ({ params }) => {
    if (!REPORTES[params.modulo] || !moduloById(params.modulo)) throw notFound();
  },
  component: RutaReporte,
});

/** Un reporte por módulo: con tabla para quien ve registros, solo descarga para los demás. Sin permiso se muestra la página de tarea con el aviso de acceso. */
function RutaReporte() {
  const { modulo } = Route.useParams();
  const me = useMe();
  const m = moduloById(modulo)!;
  const area = areaById(m.area)!;
  const otras = tareasVisibles(me.permisos).filter((t) => t.area.id === area.id && t.m.id !== m.id);
  if (!me.permisos.includes(m.permiso)) {
    return <PaginaTarea m={m} area={area} permitido={false} otras={otras} />;
  }
  // Sin permiso de ver registros: solo filtros y descarga del Excel.
  const Vista = me.permisos.includes(VER_REGISTROS) ? ReportePagina : ReporteDescarga;
  // key: al cambiar de reporte se reinician filtros y tabla.
  return <Vista key={modulo} r={REPORTES[modulo]!} m={m} area={area} otras={otras} />;
}
