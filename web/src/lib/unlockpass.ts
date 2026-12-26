// La contraseña de cada computador (Mac o Windows), para el botón Desbloquear. La guarda el administrador de contraseñas
// del teléfono, no Tinybook: con la API de credenciales donde existe (Chrome en Android), y si no, con el
// autocompletado del formulario (iPhone).
import type { Pairing } from "./pairing";
import { displayName } from "./pairing";

interface PassCred extends Credential { password?: string }
type PassCtor = new (d: { id: string; name: string; password: string }) => PassCred;
const ctor = () => (window as unknown as { PasswordCredential?: PassCtor }).PasswordCredential;

/** ¿Se le puede pedir la contraseña al administrador desde el código? */
export const canReadSaved = () => !!ctor();

const tag = (p: Pairing) => p.macId.slice(0, 8);
/** El "usuario" con que se ve en el administrador. El final no cambia aunque se le cambie el nombre al computador. */
export const passUser = (p: Pairing) => `${displayName(p)} · ${tag(p)}`;

/** La guardada para este computador; null si no hay, se canceló o se eligió la de otro. */
export async function savedPassword(p: Pairing): Promise<string | null> {
  if (!ctor()) return null;
  try {
    const c = (await navigator.credentials.get({ password: true, mediation: "required" } as CredentialRequestOptions)) as PassCred | null;
    return c?.type === "password" && c.id.endsWith(tag(p)) && c.password ? c.password : null;
  } catch { return null; }
}

/** El teléfono pregunta si guardarla. */
export async function offerToSave(p: Pairing, password: string) {
  const C = ctor();
  if (!C) return;
  try { await navigator.credentials.store(new C({ id: passUser(p), name: displayName(p), password })); } catch { /* no quiso */ }
}
