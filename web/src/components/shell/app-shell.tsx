import { Link, useNavigate, useRouterState } from "@tanstack/react-router";
import { ArrowLeft, House, KeyRound, LogOut, Moon, Search, Sun } from "lucide-react";
import { useEffect, useMemo, useState, type ReactNode } from "react";
import type { CommandItem } from "@/components/arc/command-palette/command-palette";
import { UserMenu } from "@/components/arc/user-menu/user-menu";
import { AreaDot } from "@/components/ui/area-dot";
import { BrandLogo } from "@/components/ui/brand-logo";
import { accion, areasVisibles, destino, tareasVisibles } from "@/lib/modulos";
import { registrarVisita } from "@/lib/recientes";
import { useLogout, useMe } from "@/lib/session";
import { setTheme, useTheme } from "@/lib/theme";
import { CommandDialog } from "./command-dialog";

const coincide = (path: string, ruta?: string) => !!ruta && (path === ruta || path.startsWith(`${ruta}/`));

function isTyping(target: EventTarget | null) {
  const el = target as HTMLElement | null;
  return !!el && (el.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName));
}

/**
 * Estructura de la app como lanzador de tareas: sin menú de áreas permanente. El inicio (ruta "/")
 * dibuja su propia cabecera a todo el ancho; en cualquier otra página la barra dice dónde está la
 * persona y cómo volver, y "Ir a otra tarea" (Ctrl K) lleva a cualquier módulo.
 */
export function AppShell({ children }: { children: ReactNode }) {
  const me = useMe();
  const theme = useTheme();
  const logout = useLogout();
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const [palette, setPalette] = useState(false);

  const tareas = useMemo(() => tareasVisibles(me.permisos), [me.permisos]);
  const actual = tareas.find((t) => coincide(pathname, destino(t.m)));
  const areaActual = actual?.area ?? areasVisibles(me.permisos).find((v) => pathname === `/${v.area.id}`)?.area;
  const enInicio = pathname === "/";

  useEffect(() => {
    if (actual) registrarVisita(actual.m.id);
  }, [actual?.m.id]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPalette((o) => !o);
      } else if (e.key === "/" && !isTyping(e.target) && !document.querySelector("[role=dialog]")) {
        e.preventDefault();
        setPalette(true);
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const signOut = () => logout.mutateAsync().finally(() => navigate({ to: "/login" }));

    const commands: CommandItem[] = [
    { id: "go:/", label: "Inicio", group: "Ir a", icon: <House size={16} aria-hidden /> },
    ...tareas.map((t) => ({
      id: `go:${destino(t.m)}`,
      label: accion(t.m),
      description: t.m.ruta ? t.area.nombre : `${t.area.nombre} · todavía en el sistema anterior`,
      group: "Ir a",
      keywords: [t.m.nombre, t.area.nombre, t.m.descripcion],
      icon: <AreaDot color={t.area.color} />,
    })),
    { id: "theme", label: theme === "dark" ? "Usar tema claro" : "Usar tema oscuro", group: "Cuenta", icon: theme === "dark" ? <Sun size={16} aria-hidden /> : <Moon size={16} aria-hidden /> },
    { id: "clave", label: "Cambiar mi clave", group: "Cuenta", icon: <KeyRound size={16} aria-hidden /> },
    { id: "logout", label: "Cerrar sesión", group: "Cuenta", icon: <LogOut size={16} aria-hidden /> },
  ].map((c, i) => ({ ...c, id: `${c.id}#${i}` }));

  function run(item: CommandItem) {
    setPalette(false);
    const id = item.id.replace(/#\d+$/, "");
    if (id.startsWith("go:")) void navigate({ to: id.slice(3) });
    else if (id === "theme") setTheme(theme === "dark" ? "light" : "dark");
    else if (id === "clave") void navigate({ to: "/cuenta/clave" });
    else if (id === "logout") void signOut();
  }

  return (
    <>
      <header className="on-brand sticky top-0 z-30 bg-surface text-foreground">
        <div className="mx-auto flex h-16 max-w-[1200px] items-center gap-3 px-4 sm:px-8">
          <Link to="/" aria-label="TIO AMMI, inicio" className="shrink-0">
            <BrandLogo className="h-9" />
          </Link>
          {!enInicio && (
            <>
              <span aria-hidden className="h-7 w-px bg-border-strong" />
              <div className="flex min-w-0 items-center gap-3">
                <Link to="/" className="flex h-10 shrink-0 items-center gap-2 rounded-xl px-3 text-sm text-secondary hover:bg-white/10 hover:text-foreground">
                  <ArrowLeft className="size-4" aria-hidden />
                  <span className="hidden sm:inline">Inicio</span>
                </Link>
                <div className="min-w-0">
                  {areaActual && actual && (
                    <p className="flex items-center gap-1.5 text-xs text-secondary">
                      <AreaDot color={areaActual.color} className="size-2" />
                      {areaActual.nombre}
                    </p>
                  )}
                  <p className="truncate text-sm font-medium">{actual ? accion(actual.m) : (areaActual?.nombre ?? "")}</p>
                </div>
              </div>
            </>
          )}
          <div className="flex-1" />
          <button
            type="button"
            onClick={() => setPalette(true)}
            aria-label="Ir a otra tarea"
            className="flex h-10 items-center gap-2 rounded-xl px-3 text-sm text-secondary transition-colors duration-150 hover:bg-white/10 hover:text-foreground"
          >
            <Search className="size-4" aria-hidden />
            <span className="hidden sm:inline">Ir a otra tarea</span>
            <kbd className="code hidden rounded-md bg-white/10 px-1.5 py-0.5 text-[11px] sm:inline">Ctrl K</kbd>
          </button>
          <UserMenu
            user={{ name: me.nombre, email: me.roles.map((r) => r.nombre).join(", ") || me.usuario }}
            theme={theme}
            labels={{ theme: "Tema", light: "Claro", dark: "Oscuro", system: "Sistema", status: "Estado", signOut: "Cerrar sesión", signingOut: "Cerrando sesión", accountMenu: "Menú de la cuenta" }}
            onThemeChange={(t) => setTheme(t === "dark" ? "dark" : "light")}
            items={[
              { label: "Ir a otra tarea", icon: <Search size={16} />, keys: ["Ctrl", "K"], onSelect: () => setPalette(true) },
              { label: "Cambiar mi clave", icon: <KeyRound size={16} />, onSelect: () => void navigate({ to: "/cuenta/clave" }) },
            ]}
            onSignOut={signOut}
          />
        </div>
      </header>
      {enInicio ? children : <main className="mx-auto w-full max-w-[1200px] px-4 pt-6 pb-8 sm:px-8">{children}</main>}
      <CommandDialog open={palette} onOpenChange={setPalette} items={commands} onSelect={run} />
    </>
  );
}
