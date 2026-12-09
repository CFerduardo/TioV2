import { cn } from "@/lib/utils";

/** Marca de color de un área. Siempre acompaña a su nombre: nunca identifica solo por color. */
export function AreaDot({ color, className }: { color: string; className?: string }) {
  return <span aria-hidden className={cn("inline-block size-2 shrink-0 rounded-[3px]", className)} style={{ background: color }} />;
}
