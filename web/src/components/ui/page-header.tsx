import type { ReactNode } from "react";
import { AreaDot } from "./area-dot";

interface Props {
  title: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  /** Color del área a la que pertenece la página. */
  color?: string;
}

export function PageHeader({ title, description, actions, color }: Props) {
  return (
    <div className="mb-6 flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
      <div className="min-w-0">
        <h1 className="flex items-center gap-3 font-[family-name:var(--font-display)] text-[length:var(--text-2xl)] leading-tight font-medium tracking-[var(--tracking-display)] text-balance">
          {color && <AreaDot color={color} className="size-3 rounded-[4px]" />}
          {title}
        </h1>
        {description && <p className="mt-1.5 text-[length:var(--text-sm)] text-secondary">{description}</p>}
      </div>
      {actions && <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
}
