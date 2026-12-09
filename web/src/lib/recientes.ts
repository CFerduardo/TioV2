import { useEffect, useState } from "react";

const CLAVE = "tio-recientes";
const MAX = 4;

function leer(): string[] {
  try {
    const v: unknown = JSON.parse(localStorage.getItem(CLAVE) ?? "[]");
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return [];
  }
}

const oyentes = new Set<(ids: string[]) => void>();

/** Anota una visita a un módulo. Es una comodidad por navegador: si no hay almacenamiento, no pasa nada. */
export function registrarVisita(id: string) {
  const next = [id, ...leer().filter((x) => x !== id)].slice(0, MAX);
  try {
    localStorage.setItem(CLAVE, JSON.stringify(next));
  } catch {
    /* sin almacenamiento */
  }
  oyentes.forEach((fn) => fn(next));
}

/** Ids de los últimos módulos visitados, del más reciente al más antiguo. Vacío en el primer render. */
export function useRecientes() {
  const [ids, setIds] = useState<string[]>([]);
  useEffect(() => {
    setIds(leer());
    oyentes.add(setIds);
    return () => void oyentes.delete(setIds);
  }, []);
  return ids;
}
