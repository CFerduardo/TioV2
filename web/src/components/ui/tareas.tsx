import { motion, useReducedMotion } from "motion/react";
import type { CSSProperties, ReactNode } from "react";
import { motionTokens } from "@/components/arc/lib/motion-tokens";

const { duration, ease, stagger, spring, blur } = motionTokens;

/** Entrada escalonada: sube y se aclara según `indice`; opcionalmente se eleva al pasar el puntero. Sin movimiento si se prefiere reducirlo. */
export function Entrada({ indice, className, style, children, elevar = true }: { indice: number; className?: string; style?: CSSProperties; children: ReactNode; elevar?: boolean }) {
  const reduce = useReducedMotion();
  return (
    <motion.div
      initial={reduce ? false : { opacity: 0, y: 16, filter: `blur(${blur.subtle}px)` }}
      animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
      transition={reduce ? { duration: 0 } : { duration: duration.considered, ease: [...ease.enter], delay: Math.min(indice, 12) * stagger.item }}
      whileHover={reduce || !elevar ? undefined : { y: -3, transition: spring.snappy }}
      whileTap={reduce || !elevar ? undefined : { scale: 0.985, transition: spring.snappy }}
      className={className}
      style={style}
    >
      {children}
    </motion.div>
  );
}
