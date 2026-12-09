import { createFileRoute } from "@tanstack/react-router";
import { PaginaTarea } from "@/components/ui/pagina-tarea";
import { PreciosPagina } from "@/components/ui/precios-pagina";
import { areaById, moduloById, tareasVisibles } from "@/lib/modulos";
import { useMe } from "@/lib/session";

export const Route = createFileRoute("/_app/costos/precios")({ component: RutaPrecios });

function RutaPrecios() {
  const me = useMe();
  const m = moduloById("precios")!;
  const area = areaById(m.area)!;
  const otras = tareasVisibles(me.permisos).filter((t) => t.area.id === area.id && t.m.id !== m.id);
  if (!me.permisos.includes(m.permiso)) return <PaginaTarea m={m} area={area} permitido={false} otras={otras} />;
  return <PreciosPagina m={m} area={area} otras={otras} />;
}
