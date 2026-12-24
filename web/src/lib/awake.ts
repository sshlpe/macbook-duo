// Mantiene encendida la pantalla del teléfono (Screen Wake Lock). Si iOS la bloquea, suspende la PWA y la sesión
// se corta. El sistema suelta el bloqueo cada vez que la app pasa a segundo plano: al volver se pide de nuevo.

export class ScreenAwake {
  private wanted = false;
  private lock: WakeLockSentinel | null = null;
  private asking = false;

  constructor() {
    document.addEventListener("visibilitychange", () => this.apply());
  }

  set(on: boolean) { this.wanted = on; this.apply(); }

  private async apply() {
    if (!this.wanted) { this.lock?.release().catch(() => {}); this.lock = null; return; }
    if (this.asking || (this.lock && !this.lock.released) || document.visibilityState !== "visible" || !("wakeLock" in navigator)) return;
    this.asking = true;
    try { this.lock = await navigator.wakeLock.request("screen"); }
    catch (e) { console.warn("no se pudo mantener la pantalla encendida", e); } // p. ej. modo de bajo consumo
    finally { this.asking = false; }
    if (!this.wanted) this.apply(); // se soltó mientras se pedía
  }
}
