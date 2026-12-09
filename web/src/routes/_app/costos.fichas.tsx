import { createFileRoute } from "@tanstack/react-router";
import { FichasPagina } from "@/components/ui/fichas-pagina";
import { PaginaTarea } from "@/components/ui/pagina-tarea";
import { areaById, moduloById, tareasVisibles } from "@/lib/modulos";
import { VER_REGISTROS } from "@/lib/reportes";
import { useMe } from "@/lib/session";

export const Route = createFileRoute("/_app/costos/fichas")({ component: RutaFichas });

/** Ficha de productos: la vista previa en pantalla solo para quien puede ver registros; los demás, resumen y descarga. */
function RutaFichas() {
  const me = useMe();
  const m = moduloById("catalogo")!;
  const area = areaById(m.area)!;
  const otras = tareasVisibles(me.permisos).filter((t) => t.area.id === area.id && t.m.id !== m.id);
  if (!me.permisos.includes(m.permiso)) return <PaginaTarea m={m} area={area} permitido={false} otras={otras} />;
  return <FichasPagina m={m} area={area} otras={otras} verRegistros={me.permisos.includes(VER_REGISTROS)} />;
}
