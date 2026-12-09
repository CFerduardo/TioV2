import { createFileRoute, notFound, redirect } from "@tanstack/react-router";
import { PaginaTarea } from "@/components/ui/pagina-tarea";
import { areaById, moduloById, tareasVisibles } from "@/lib/modulos";
import { useMe } from "@/lib/session";

export const Route = createFileRoute("/_app/tarea/$modulo")({
  beforeLoad: ({ params }) => {
    const m = moduloById(params.modulo);
    if (!m) throw notFound();
    // Si ya está migrada, su página de tarea es la pantalla real.
    if (m.ruta) throw redirect({ to: m.ruta, replace: true });
  },
  component: RutaTarea,
});

/** Página de una tarea que todavía vive en el sistema anterior. */
function RutaTarea() {
  const { modulo } = Route.useParams();
  const me = useMe();
  const m = moduloById(modulo)!;
  const area = areaById(m.area)!;
  const otras = tareasVisibles(me.permisos).filter((t) => t.area.id === area.id && t.m.id !== m.id);
  return <PaginaTarea m={m} area={area} permitido={me.permisos.includes(m.permiso)} otras={otras} />;
}
