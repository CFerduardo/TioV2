# TIO AMMI · Operaciones

- Stack decidido: Go (chi + Huma, pgx + sqlc, goose, go-mssqldb) en `api/`; Vite + React + TanStack Router/Query en `web/`, compilado y embebido en el binario Go. No usar Next.js ni shadcn/ui.
- `legacy/` es el sistema Flask anterior y ya no se usa ni se despliega: todo cambio o corrección va en `api/` y `web/`. Sirve solo como referencia de consultas y reglas. No modificarlo ni borrarlo por ahora.
- UI: componentes Arc en `web/src/components/arc` (usar la skill `arc`). Tokens en `web/src/styles/globals.css`. Marca: Blue Whale (azul marino) + Persian Red, Montserrat, barra superior `.on-brand`. Cada área tiene su color (`--area-*`) que siempre acompaña a su nombre y se aplica como fondo tintado (9 %), nunca como filo o borde de color; los colores de estado solo significan estado.
- Skills de frontend en `.claude/skills` (versiones fijadas en `skills-lock.json`): `arc` manda en componentes y tokens; `impeccable` para criticar, auditar y pulir (modo Operate: es una herramienta interna, precisión antes que expresión); `web-design-guidelines` y `accessibility` para revisar; `vercel-react-best-practices` y `vercel-composition-patterns` para el código React (ignorar lo específico de Next.js/RSC). Si chocan, ganan Arc y la marca de este archivo.
- Seguridad: todo endpoint nuevo lleva `Middlewares: g.Require("<permiso>")`; el usuario de auditoría sale de `auth.FromContext(ctx)`; SQL siempre parametrizado.
- Tras cambiar SQL: `make gen-sql`. Tras cambiar endpoints: `make gen-api`. Antes de terminar: `make test`.
- Textos de la interfaz en español, en tono de usted.
