// Relevo TURN de Cloudflare Realtime con tope mensual por Mac (docs/seguridad.md § TURN).
// Cada credencial lleva customIdentifier = macId, así el uso se puede contar por persona en la analítica GraphQL.
// Sin los secretos configurados, TURN queda apagado y todo funciona igual con STUN (conexión directa).

import type { IceServer } from "./protocol.gen";

export interface TurnEnv {
  TURN_KEY_ID?: string;
  TURN_KEY_API_TOKEN?: string;
  CF_ACCOUNT_ID?: string;
  /** Token de API con permiso Account Analytics: Read. Sin él no se puede medir el uso, así que no se da TURN. */
  CF_ANALYTICS_TOKEN?: string;
  /** Tope de relevo por Mac y por mes, en GB (variable de wrangler.jsonc). */
  TURN_MONTHLY_GB?: string;
}

export const STUN_ONLY: IceServer[] = [{ urls: ["stun:stun.cloudflare.com:3478", "stun:stun.cloudflare.com:443"] }];
const RTC = "https://rtc.live.cloudflare.com/v1/turn/keys";

export function turnConfigured(env: TurnEnv): boolean {
  return !!(env.TURN_KEY_ID && env.TURN_KEY_API_TOKEN && env.CF_ACCOUNT_ID && env.CF_ANALYTICS_TOKEN);
}

export function monthlyCapBytes(env: TurnEnv): number {
  const gb = Number(env.TURN_MONTHLY_GB ?? "20");
  return (Number.isFinite(gb) && gb >= 0 ? gb : 20) * 1e9;
}

export interface Credential { iceServers: IceServer[]; username: string; expires: number }

/** Credenciales nuevas (generate-ice-servers). urls se normaliza a lista. */
export async function generateCredential(env: TurnEnv, macId: string, ttlS: number): Promise<Credential> {
  const r = await fetch(`${RTC}/${env.TURN_KEY_ID}/credentials/generate-ice-servers`, {
    method: "POST",
    headers: { Authorization: `Bearer ${env.TURN_KEY_API_TOKEN}`, "Content-Type": "application/json" },
    body: JSON.stringify({ ttl: ttlS, customIdentifier: macId }),
  });
  if (!r.ok) throw new Error(`generate-ice-servers: HTTP ${r.status}`);
  const body = (await r.json()) as { iceServers?: { urls: string | string[]; username?: string; credential?: string }[] };
  const iceServers: IceServer[] = (body.iceServers ?? []).map((s) => ({
    urls: (Array.isArray(s.urls) ? s.urls : [s.urls])
      // Puerto 53: algunos navegadores lo bloquean y solo agrega demora; los demás puertos cubren lo mismo.
      .filter((u) => !/:53(\?|$)/.test(u)),
    ...(s.username ? { username: s.username } : {}),
    ...(s.credential ? { credential: s.credential } : {}),
  })).filter((s) => s.urls.length > 0);
  const username = iceServers.find((s) => s.username)?.username;
  if (!username) throw new Error("generate-ice-servers: respuesta sin credencial");
  return { iceServers, username, expires: Date.now() + ttlS * 1000 };
}

export async function revokeCredential(env: TurnEnv, username: string): Promise<void> {
  const r = await fetch(`${RTC}/${env.TURN_KEY_ID}/credentials/${encodeURIComponent(username)}/revoke`, {
    method: "POST",
    headers: { Authorization: `Bearer ${env.TURN_KEY_API_TOKEN}` },
  });
  if (!r.ok && r.status !== 404) throw new Error(`revoke: HTTP ${r.status}`);
}

/** Bytes de relevo (egress, lo que se cobra) de este Mac en el mes calendario actual (UTC). */
export async function monthEgressBytes(env: TurnEnv, macId: string, now = new Date()): Promise<number> {
  const from = `${now.toISOString().slice(0, 7)}-01`;
  const to = now.toISOString().slice(0, 10);
  const query = `query($account: string!, $id: string!, $from: Date!, $to: Date!) {
    viewer { accounts(filter: { accountTag: $account }) {
      callsTurnUsageAdaptiveGroups(filter: { date_geq: $from, date_leq: $to, customIdentifier: $id }, limit: 1) {
        sum { egressBytes }
      }
    } }
  }`;
  const r = await fetch("https://api.cloudflare.com/client/v4/graphql", {
    method: "POST",
    headers: { Authorization: `Bearer ${env.CF_ANALYTICS_TOKEN}`, "Content-Type": "application/json" },
    body: JSON.stringify({ query, variables: { account: env.CF_ACCOUNT_ID, id: macId, from, to } }),
  });
  if (!r.ok) throw new Error(`graphql: HTTP ${r.status}`);
  const body = (await r.json()) as {
    errors?: { message: string }[] | null;
    data?: { viewer?: { accounts?: { callsTurnUsageAdaptiveGroups?: { sum?: { egressBytes?: number } }[] }[] } };
  };
  if (body.errors?.length) throw new Error(`graphql: ${body.errors.map((e) => e.message).join("; ")}`);
  const groups = body.data?.viewer?.accounts?.[0]?.callsTurnUsageAdaptiveGroups;
  if (!groups) throw new Error("graphql: respuesta sin datos de la cuenta");
  return groups.reduce((acc, g) => acc + (g.sum?.egressBytes ?? 0), 0);
}
