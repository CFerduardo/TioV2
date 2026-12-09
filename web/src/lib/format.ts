const rtf = new Intl.RelativeTimeFormat("es", { numeric: "auto" });
const fechaHora = new Intl.DateTimeFormat("es-VE", { dateStyle: "short", timeStyle: "short", timeZone: "America/Caracas" });
const fechaLarga = new Intl.DateTimeFormat("es-VE", { weekday: "long", day: "numeric", month: "long", timeZone: "America/Caracas" });
const entero = new Intl.NumberFormat("es-VE");

export const formatEntero = (n: number) => entero.format(n);
export const formatFechaHora = (iso: string) => fechaHora.format(new Date(iso));
export const formatFechaLarga = (d: Date) => fechaLarga.format(d);

export function haceCuanto(iso: string, ahora = Date.now()) {
  const s = Math.round((new Date(iso).getTime() - ahora) / 1000);
  if (Math.abs(s) < 45) return "hace un momento";
  const m = Math.round(s / 60);
  if (Math.abs(m) < 60) return rtf.format(m, "minute");
  const h = Math.round(m / 60);
  if (Math.abs(h) < 24) return rtf.format(h, "hour");
  return rtf.format(Math.round(h / 24), "day");
}

export function saludo(d: Date) {
  const h = Number(new Intl.DateTimeFormat("es-VE", { hour: "numeric", hourCycle: "h23", timeZone: "America/Caracas" }).format(d));
  return h < 12 ? "Buenos días" : h < 19 ? "Buenas tardes" : "Buenas noches";
}
