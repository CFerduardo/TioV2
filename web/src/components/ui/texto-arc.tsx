import { motion, useReducedMotion } from "motion/react";
import { Fragment } from "react";
import { motionTokens } from "@/components/arc/lib/motion-tokens";

const { duration, ease, stagger, blur } = motionTokens;

/**
 * Texto que entra como lo hacen los componentes de Arc: cada palabra sube 0.3em y se aclara desde un
 * desenfoque suave, escalonada por `stagger.word`. `retraso` (segundos) lo sincroniza con la entrada de
 * su tarjeta. Entre palabras quedan espacios reales, así que el texto se ajusta, se lee y se copia
 * como una frase normal. Sin animación cuando la persona prefiere reducir el movimiento.
 */
export function TextoArc({ texto, retraso = 0, className }: { texto: string; retraso?: number; className?: string }) {
  const reduce = useReducedMotion();
  if (reduce) return <span className={className}>{texto}</span>;
  const palabras = texto.split(" ");
  return (
    <span className={className}>
      {palabras.map((p, i) => (
        <Fragment key={`${p}-${i}`}>
          <motion.span
            className="inline-block"
            initial={{ opacity: 0, y: "0.3em", filter: `blur(${blur.soft}px)` }}
            animate={{ opacity: 1, y: "0em", filter: "blur(0px)" }}
            transition={{ duration: duration.considered, ease: [...ease.enter], delay: retraso + Math.min(i, 12) * stagger.word }}
          >
            {p}
          </motion.span>
          {i < palabras.length - 1 && " "}
        </Fragment>
      ))}
    </span>
  );
}
