import { useSyncExternalStore } from "react";

export type Theme = "light" | "dark";
const KEY = "tio-tema";
const listeners = new Set<() => void>();

function read(): Theme {
  return document.documentElement.dataset.theme === "dark" ? "dark" : "light";
}

export function setTheme(t: Theme) {
  document.documentElement.dataset.theme = t;
  try {
    localStorage.setItem(KEY, t);
  } catch {
    /* almacenamiento bloqueado: el tema vale solo para esta pestaña */
  }
  listeners.forEach((l) => l());
}

/** Tema actual. Claro por defecto (uso diurno en oficina); se elige desde el menú de usuario. */
export function useTheme(): Theme {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    read,
    () => "light",
  );
}
