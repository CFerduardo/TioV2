import { useState, type FormEvent } from "react";
import { Alert } from "@/components/arc/alert/alert";
import { Button } from "@/components/arc/button/button";
import { PasswordField } from "@/components/arc/password-field/password-field";
import { useCambiarClave } from "@/lib/session";

const mensajes = { showPassword: "Mostrar clave", hidePassword: "Ocultar clave" };

export function CambiarClaveForm({ onDone }: { onDone?: () => void }) {
  const cambiar = useCambiarClave();
  const [error, setError] = useState<string | null>(null);
  const [listo, setListo] = useState(false);

  async function onSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    const actual = String(f.get("actual") ?? "");
    const nueva = String(f.get("nueva") ?? "");
    if (nueva.length < 10) return setError("La clave nueva debe tener al menos 10 caracteres.");
    if (nueva !== f.get("confirmar")) return setError("La confirmación no coincide con la clave nueva.");
    setError(null);
    try {
      await cambiar.mutateAsync({ actual, nueva });
      setListo(true);
      e.currentTarget?.reset();
      onDone?.();
    } catch (err) {
      setError(err instanceof Error ? err.message : "No se pudo cambiar la clave.");
    }
  }

  return (
    <form onSubmit={onSubmit} className="grid gap-5" noValidate>
      <PasswordField label="Clave actual" name="actual" autoComplete="current-password" required messages={mensajes} />
      <PasswordField label="Clave nueva" name="nueva" autoComplete="new-password" description="Al menos 10 caracteres." required minLength={10} messages={mensajes} />
      <PasswordField label="Confirmar clave nueva" name="confirmar" autoComplete="new-password" required messages={mensajes} />
      {error && <Alert tone="danger" title="No se cambió la clave">{error}</Alert>}
      {listo && !error && <Alert tone="success" title="Clave actualizada">Las otras sesiones abiertas con su usuario se cerraron.</Alert>}
      <Button type="submit" size="lg" loading={cambiar.isPending}>
        Guardar clave nueva
      </Button>
    </form>
  );
}
