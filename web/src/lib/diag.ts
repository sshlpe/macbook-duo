// Bitácora del teléfono: por qué se cortó la conexión, visto desde este lado. Se guarda en localStorage (sobrevive a
// que iOS cierre la PWA) y se le manda al computador al reconectar, que la copia a su registro.
// Solo estados de la conexión: nunca texto escrito ni portapapeles (seguridad.md).

const MAX = 60;

export class Diag {
  private key: string;
  constructor(macId: string) { this.key = `tinybook.diag.${macId}`; }

  add(event: string) {
    const d = new Date(), p = (n: number) => String(n).padStart(2, "0");
    const at = `${p(d.getDate())}/${p(d.getMonth() + 1)} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
    try { localStorage.setItem(this.key, JSON.stringify([...this.read(), `${at} ${event}`].slice(-MAX))); } catch {}
  }

  flush(send: (events: string[]) => void) {
    const events = this.read();
    if (!events.length) return;
    send(events);
    try { localStorage.removeItem(this.key); } catch {}
  }

  private read(): string[] {
    try { const v = JSON.parse(localStorage.getItem(this.key) ?? "[]"); return Array.isArray(v) ? v : []; } catch { return []; }
  }
}
