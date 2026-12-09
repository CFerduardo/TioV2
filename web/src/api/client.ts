import createClient from "openapi-fetch";
import type { components, paths } from "./schema";

export type Schemas = components["schemas"];
export type Me = Schemas["Me"];

/** Cliente tipado generado desde el OpenAPI del backend Go (`pnpm gen:api`). Mismo origen: la cookie viaja sola. */
export const api = createClient<paths>({ baseUrl: "", credentials: "same-origin" });

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

type Result<T> = { data?: T; error?: unknown; response: Response };

/** Devuelve los datos o lanza ApiError con el `detail` del problema (RFC 9457) que responde Huma. */
export async function unwrap<T>(promise: Promise<Result<T>>): Promise<T> {
  let result: Result<T>;
  try {
    result = await promise;
  } catch {
    throw new ApiError(0, "No hay conexión con el servidor");
  }
  const { data, error, response } = result;
  if (error !== undefined || !response.ok) {
    const detail = (error as { detail?: string } | undefined)?.detail;
    throw new ApiError(response.status, detail ?? `Error ${response.status}`);
  }
  return data as T;
}

export const isUnauthorized = (e: unknown) => e instanceof ApiError && e.status === 401;
