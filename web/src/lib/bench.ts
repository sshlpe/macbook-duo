// Banco de pruebas (bench/ en la raíz): Safari del Mac hace de teléfono, manejado por safaridriver.
// Solo en el Worker local (127.0.0.1/localhost) y con ?bench en la URL: nunca se activa en el sitio publicado.
// Sin bloqueo con Face ID/Touch ID (el script no puede tocarlo) y con la pantalla que pide el Duo real.
const local = typeof location !== "undefined" && ["127.0.0.1", "localhost"].includes(location.hostname);
if (local && new URLSearchParams(location.search).has("bench")) sessionStorage.setItem("bench", "1");

export const BENCH = local && sessionStorage.getItem("bench") === "1";

/** Lo que pide el iPhone Duo abierto con el teclado a la vista (host.log: captura 2044×1204). */
export const BENCH_PX = { w: 2044, h: 1204 };
