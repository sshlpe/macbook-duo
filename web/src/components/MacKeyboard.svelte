<script lang="ts">
  import { haptic, hapticByTouch, tick } from "../lib/feedback";
  import { dropTouch, LETTER, loadWords, resolve, type KeyBox } from "../lib/predict";
  // K2: teclado español dibujado en la web, de Mac (ISO) o de Windows según kb.win. Multitáctil: se puede mantener ⌘ con un dedo y tocar ⇥ con otro.
  import { onDestroy } from "svelte";
  import { local, rectOf, stageSize } from "../lib/coords";
  import { ROWS, ROWS_WIN, type KeyDef } from "../lib/keys";
  import type { Keyboard } from "../lib/keyboard";
  import type { KeyPad } from "../lib/keypad";

  /** `vibrate`: interruptor invisible sobre cada tecla (ver feedback.ts: en iOS solo vibra un toque real). */
  let { kb, version, fill = false, keyH, vibrate = false, pad = null }: { kb: Keyboard; version: number; fill?: boolean; keyH?: number; vibrate?: boolean;
    /** Teclado como trackpad (lib/keypad.ts); null = teclado normal. */ pad?: KeyPad | null } = $props();

  /** Teclas con dos símbolos (5 y %): se muestran los dos, como en un teclado físico. */
  const dual = (k: KeyDef) => !!k.base && !!k.shift && k.shift !== k.base.toUpperCase() && k.base !== " ";
  /** Con ⌘ o ⌃ activos se manda la tecla física: se resalta el símbolo de abajo (el "5" de ⌘⇧5). */
  const shiftLit = () => { void version; return kb.has("shift") && !kb.combo() && !kb.symbols(); };

  const HOLD_MS = 320;      // mantener un modificador = presionarlo de verdad
  const REPEAT_DELAY = 420;
  const REPEAT_EVERY = 65;

  let pressed = $state<Record<number, string>>({}); // pointerId → code (para iluminar)
  let popup = $state<{ x: number; y: number; text: string } | null>(null);
  /** Menú de mantener: los caracteres de la tecla (2 → 2 " @). El dedo se desliza de lado para elegir. */
  /** `left`: borde izquierdo de la fila; `x0`/`sel0`: dónde estaba el dedo y qué opción tenía al abrirse. */
  let menu = $state<{ left: number; y: number; w: number; opts: string[]; sel: number; sel0: number; x0: number; pid: number } | null>(null);
  const MENU_MS = 380;
  /** Opciones del menú: sin repetidos; las letras sin ⌥ útil no tienen menú (para la mayúscula está deslizar). */
  const options = (k: KeyDef) => k.alt ? [...new Set([k.base!, k.shift!, k.alt].filter(Boolean))] : [];
  type Press = { hold?: ReturnType<typeof setTimeout>; rep?: ReturnType<typeof setInterval>; mod?: boolean; held?: boolean; key: KeyDef;
    /** Tecla con símbolo arriba: se escribe al soltar; deslizar hacia abajo escribe el de arriba (como en iPad). */
    flick?: { y0: number; done: boolean; el: HTMLElement }; menuT?: ReturnType<typeof setTimeout>;
    /** Teclado como trackpad: `ready` = ya se mantuvo lo suficiente (o se venía moviendo el mouse) y moverse mueve el cursor. */
    pad?: { x: number; y: number; at: { pointerId: number; clientX: number; clientY: number }; t0: number; slop: number; ready: boolean; t?: ReturnType<typeof setTimeout> } };
  const timers = new Map<number, Press>();
  const FLICK_PX = 20; // al escribir rápido el dedo resbala un poco: menos que esto no es deslizar
  const Y = (e: PointerEvent) => local(e.clientX, e.clientY).y;
  /** Teclas de texto con símbolo arriba (2 y ", o letra y mayúscula). Con ⌘/⌃ son atajos: sin deslizar. */
  const flickable = (k: KeyDef) => !!k.base && !!k.shift && k.base !== " " && !k.dead && !kb.combo() && !kb.symbols();

  // ---- teclado como trackpad ----
  // Mantener una letra PAD_HOLD_MS y mover = mover el cursor; soltarla sin mover la escribe igual (no se pierde ninguna).
  // Al levantar el dedo, por un momento (`after`) un toque ahí mismo es clic y deslizar desde cualquier letra sigue
  // moviendo. Tocar otra tecla escribe. Después de un clic el margen es más corto y solo ahí mismo (doble clic):
  // lo normal es hacer clic en un campo y ponerse a escribir.
  const PAD_HOLD_MS = 280;
  const PAD_AFTER_MS = 900, PAD_NEAR = 90;
  const CLICK_AFTER_MS = 450, CLICK_NEAR = 40;
  const padFingers = new Set<number>();
  let padGesture = { x: 0, y: 0, t: 0, moved: false };
  let after: { x: number; y: number; click: boolean; timer: ReturnType<typeof setTimeout> } | null = null;
  /** El teclado está haciendo de trackpad: se atenúa. */
  let padOn = $state(false);

  function endAfter() {
    if (after) clearTimeout(after.timer);
    after = null;
    padOn = padFingers.size > 0;
  }

  /** Un dedo que apretaba una letra pasa al trackpad: esa letra ya no se escribe. */
  function leaveKey(id: number, t: Press) {
    clearTimeout(t.menuT); clearTimeout(t.hold); clearInterval(t.rep); clearTimeout(t.pad?.t);
    timers.delete(id);
    const { [id]: _, ...rest } = pressed;
    pressed = rest;
    popup = null;
    dropTouch();
    padFingers.add(id);
    padGesture.moved = true;
    padOn = true;
  }

  /** El dedo de la letra se movió: mueve el cursor. */
  function toPad(e: PointerEvent, t: Press) {
    leaveKey(e.pointerId, t);
    pad!.down(e, true);
  }

  /** Un toque nuevo: ¿es del trackpad y no de una tecla? */
  function padDown(e: PointerEvent, p: { x: number; y: number }) {
    // Un dedo lleva rato sobre una letra (teclas apagadas): ya es el trackpad, y este otro toque es un clic.
    const holder = pad && !padFingers.size
      ? [...timers].find(([, h]) => h.pad?.ready && performance.now() - h.pad.t0 >= PAD_HOLD_MS) : undefined;
    if (holder) { leaveKey(...holder); pad!.down(holder[1].pad!.at, true); }
    const near = after && Math.hypot(p.x - after.x, p.y - after.y) < (after.click ? CLICK_NEAR : PAD_NEAR);
    if (!pad || !(padFingers.size || near)) return false;
    e.preventDefault();
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    if (!padFingers.size) padGesture = { ...p, t: performance.now(), moved: false };
    padFingers.add(e.pointerId);
    endAfter();
    pad.down(e);
    return true;
  }

  function padMove(e: PointerEvent) {
    if (!padFingers.has(e.pointerId)) return;
    const p = local(e.clientX, e.clientY);
    if (padFingers.size === 1 && Math.hypot(p.x - padGesture.x, p.y - padGesture.y) > 8) padGesture.moved = true;
    pad?.move(e);
  }

  function padUp(e: PointerEvent) {
    if (!padFingers.delete(e.pointerId)) return;
    pad?.up(e);
    if (padFingers.size) return;
    const p = local(e.clientX, e.clientY), 
      // Recién se hizo clic (también con otro dedo): lo siguiente suele ser escribir.
      click = (!padGesture.moved && performance.now() - padGesture.t < 350) || performance.now() - (pad?.clickedAt ?? 0) < 700;
    after = { ...p, click, timer: setTimeout(endAfter, click ? CLICK_AFTER_MS : PAD_AFTER_MS) };
  }

  // Al cambiar de modo no queda nada a medias.
  $effect(() => { void pad; return () => {
    padFingers.clear(); endAfter();
    for (const t of timers.values()) { clearTimeout(t.pad?.t); t.pad = undefined; }
  }; });

  function label(k: KeyDef) {
    void version;
    if (k.label !== undefined) return k.label;
    if (kb.symbols() && k.alt) return k.alt;
    const upper = kb.has("shift") !== (kb.caps && /^[a-zñç]$/.test(k.base ?? ""));
    return upper ? k.shift ?? k.base : k.base;
  }

  /**
   * Todos los toques del teclado pasan por aquí (no por la tecla que iOS dice que se tocó): la tecla se decide por
   * coordenadas, con la corrección de puntería y la predicción (lib/predict.ts). Un toque en un hueco va a la
   * tecla más cercana; sin esto, escribir sin mirar perdía letras.
   */
  function resolveDown(e: PointerEvent) {
    if (padDown(e, local(e.clientX, e.clientY))) return;
    // Otro dedo mientras un modificador está apretado: es una combinación (⊞ E), aunque no haya pasado HOLD_MS.
    // ⇧ no: al escribir rápido se pisa con la letra siguiente.
    for (const t of timers.values()) {
      if (!t.mod || t.held || t.key.mod === "shift") continue;
      clearTimeout(t.hold);
      t.held = true;
      kb.holdMod(t.key.mod!, true);
    }
    const p = local(e.clientX, e.clientY);
    const boxes: KeyBox<{ k: KeyDef; el: HTMLElement }>[] = [];
    for (const el of (e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>(".key")) {
      const r = Number(el.dataset.r), k = rows[r]?.[Number(el.dataset.c)];
      if (!k) continue;
      const b = rectOf(el);
      boxes.push({ key: { k, el }, letter: !k.mod && k.base && LETTER.test(k.base) ? k.base : null, row: r, x: b.left, y: b.top, w: b.width, h: b.height });
    }
    // Letras apretadas que todavía no se escriben (se escriben al soltar): son parte de la palabra.
    const pending = [...timers.values()].filter((t) => t.flick && !t.flick.done && t.key.base && LETTER.test(t.key.base)).map((t) => t.key.base).join("");
    const plain = !kb.combo() && !kb.symbols();
    const hit = resolve(boxes, p.x, p.y, pending, plain);
    if (hit) down(e, hit.key.k, hit.key.el);
  }

  function down(e: PointerEvent, k: KeyDef, el: HTMLElement) {
    e.preventDefault();
    tick((k.w ?? 1) >= 1.5 || k.code === "Space" ? "big" : "small");
    el.setPointerCapture(e.pointerId); // los move/up de este dedo llegan a la tecla, aunque haya caído en un hueco
    pressed = { ...pressed, [e.pointerId]: k.code };
    const t: Press = { key: k };
    timers.set(e.pointerId, t);
    if (k.mod) {
      endAfter();
      t.mod = true;
      t.hold = setTimeout(() => { t.held = true; kb.holdMod(k.mod!, true); }, HOLD_MS);
      return;
    }
    if (flickable(k)) {
      t.flick = { y0: Y(e), done: false, el };
      const opts = options(k);
      const asPad = !!pad && LETTER.test(k.base ?? "");
      if (asPad) {
        const moving = !!after && !after.click; // se venía moviendo el cursor: no hace falta volver a esperar
        const p: NonNullable<Press["pad"]> = { ...local(e.clientX, e.clientY), at: { pointerId: e.pointerId, clientX: e.clientX, clientY: e.clientY }, t0: performance.now(), slop: moving ? 8 : 4, ready: moving };
        t.pad = p;
        if (!moving) p.t = setTimeout(() => { p.ready = true; popup = null; padOn = true; }, PAD_HOLD_MS);
      }
      // Las letras no abren su menú en este modo (mantener ya es otra cosa); números y signos, sí.
      if (opts.length > 1 && !asPad) {
        const pid = e.pointerId;
        const x0 = local(e.clientX, e.clientY).x;
        t.menuT = setTimeout(() => {
          if (t.flick?.done) return;
          const r = rectOf(el);
          const sel = Math.max(0, opts.indexOf(label(k) ?? ""));
          popup = null;
          // La opción actual queda sobre la tecla (antes la fila se centraba y bajo el dedo quedaba la del
          // medio: en "a" se elegía "A" sin mover el dedo). Pegada a los bordes si no cabe.
          const w = Math.max(r.width, 40), total = opts.length * w + 8;
          const left = Math.min(Math.max(r.left + r.width / 2 - (sel + 0.5) * w - 4, 4), stageSize().w - total - 4);
          menu = { left, y: r.top, w, opts, sel, sel0: sel, x0, pid };
          tick(); haptic();
        }, MENU_MS);
      }
    }
    else kb.press(k, true);
    endAfter();
    if (k.base && k.base !== " " && !kb.combo()) {
      const r = rectOf(el); // el escenario puede estar girado
      popup = { x: r.left + r.width / 2, y: r.top, text: label(k) ?? "" };
    }
    if (k.repeat) {
      t.hold = setTimeout(() => { t.rep = setInterval(() => kb.press(k, true, true), REPEAT_EVERY); }, REPEAT_DELAY);
    }
  }

  function move(e: PointerEvent) {
    const t = timers.get(e.pointerId);
    if (menu && menu.pid === e.pointerId) {
      // Elegir por cuánto se desliza el dedo desde donde estaba al abrirse (una opción por celda): sin
      // moverlo queda la letra de la tecla, aunque la fila se haya corrido por estar en un borde.
      const x = local(e.clientX, e.clientY).x;
      const sel = Math.min(menu.opts.length - 1, Math.max(0, menu.sel0 + Math.round((x - menu.x0) / menu.w)));
      if (sel !== menu.sel) { menu = { ...menu, sel }; tick(); }
      return;
    }
    if (t?.pad && !t.flick?.done) {
      const p = local(e.clientX, e.clientY), d = Math.hypot(p.x - t.pad.x, p.y - t.pad.y);
      if (t.pad.ready || padFingers.size) { if (d > t.pad.slop) toPad(e, t); return; }
      // Se movió antes de tiempo: es escribir rápido o deslizar para la mayúscula.
      if (d > 10) { clearTimeout(t.pad.t); t.pad = undefined; }
      else return;
    }
    const f = t?.flick;
    if (!t || !f || f.done || Y(e) - f.y0 < FLICK_PX) return;
    f.done = true;
    kb.flick(t.key);
    tick();
    if (popup) popup = { ...popup, text: t.key.shift ?? "" };
  }

  function up(e: PointerEvent) {
    const t = timers.get(e.pointerId);
    if (!t) return;
    timers.delete(e.pointerId);
    // Al soltar: pointerup activa la página (iOS acepta el tic ahí). El click de la tecla no siempre llega
    // al escribir con dos pulgares, así que no basta con onclick.
    if (e.type === "pointerup") haptic();
    clearTimeout(t.pad?.t);
    if (t.pad && !after) padOn = padFingers.size > 0;
    clearTimeout(t.menuT);
    clearTimeout(t.hold);
    clearInterval(t.rep);
    const { [e.pointerId]: _, ...rest } = pressed;
    pressed = rest;
    popup = null;
    if (menu && menu.pid === e.pointerId) {
      const ch = menu.opts[menu.sel];
      menu = null;
      if (e.type !== "pointercancel") kb.choose(ch); // cancelado con el menú abierto: no se elige nada
      return;
    }
    if (t.mod) {
      if (t.held) kb.holdMod(t.key.mod!, false);
      else kb.tapMod(t.key.mod!);
      return;
    }
    if (t.flick) {
      // También si iOS canceló el toque o quitó la captura (pasa al escribir rápido con dos pulgares): el
      // dedo sí tocó la tecla, y perder la letra es peor que escribirla.
      if (!t.flick.done) { kb.press(t.key, true); kb.press(t.key, false); }
      return;
    }
    kb.press(t.key, false);
  }

  void loadWords();
  onDestroy(() => { for (const t of timers.values()) { clearTimeout(t.hold); clearTimeout(t.menuT); clearTimeout(t.pad?.t); clearInterval(t.rep); } endAfter(); });

  const modClass = (k: KeyDef) => { void version; return k.mod ? kb.mods[k.mod] : k.code === "CapsLock" && kb.caps ? "locked" : "off"; };
  // Sin fila de funciones (F1–F12): lo que aportaba son atajos, y están en la paleta. esc va en la fila de
  // atajos de arriba del teclado (Viewer).
  const rows: KeyDef[][] = $derived((void version, kb.win) ? ROWS_WIN : ROWS);
  const ARROW_DOWN = ROWS[ROWS.length - 1].find((k) => k.code === "ArrowDown")!;
  const isDown = (k: KeyDef) => Object.values(pressed).includes(k.code);
</script>

{#snippet key(k: KeyDef, i: number, j: number, extra = "")}
  <div role="button" tabindex="-1" data-r={i} data-c={j} class="key {modClass(k)} {extra}" class:small={k.small} class:mod={!!k.mod} class:dead={k.dead} class:space={k.code === "Space"} class:home={k.code === "KeyF" || k.code === "KeyJ"}
    class:down={isDown(k)} class:enter-low={k.code === "Enter" && i === 2} class:enter-top={k.code === "Enter" && i === 1}
    style:flex-grow={k.w ?? 1}
    onpointermove={move} onpointerup={up} onpointercancel={up} onlostpointercapture={up} onclick={haptic}>
    {#if k.code === "Space"}
      <span class="space-label">{pad ? "Mantén una letra y mueve" : "Español"}</span>
    {:else if dual(k) && !kb.symbols()}
      <span class="dual"><span class="top" class:lit={shiftLit()}>{k.shift}</span><span class="bot" class:lit={!shiftLit()}>{k.base}</span></span>
    {:else}
      {label(k)}
    {/if}
    {#if k.alt && kb.symbols() === false && !k.mod && k.base && k.base.length === 1 && /[@#\\|[\]{}~]/.test(k.alt)}<sub>{k.alt}</sub>{/if}
    {#if vibrate && hapticByTouch}<input class="hz" type="checkbox" switch tabindex="-1" aria-hidden="true" />{/if}
  </div>
{/snippet}

<div class="kb" class:fill class:large={!!pad && fill} class:pad-on={padOn} style:--kh={keyH ? `${keyH}px` : null} role="group" aria-label={kb.win ? "Teclado Windows" : "Teclado Mac"} onpointerdown={resolveDown}
  onpointermove={padMove} onpointerup={padUp} onpointercancel={padUp} onlostpointercapture={padUp}>
  {#each rows as row, i (i)}
    <div class="row" class:nums={i === 0}>
      {#each row as k, j (k.code + j)}
        {#if k.code === "ArrowUp"}
          <!-- Flechas en T invertida, como en el Mac: ↑ y ↓ apiladas a media altura entre ← y →. -->
          <div class="vstack">{@render key(k, i, j, "half")}{@render key(ARROW_DOWN, i, row.indexOf(ARROW_DOWN), "half")}</div>
        {:else if k.code !== "ArrowDown"}
          {@render key(k, i, j)}
        {/if}
      {/each}
    </div>
  {/each}
  {#if kb.dead}<div class="dead-hint">{kb.dead} …</div>{/if}
</div>

{#if menu}
  <div class="menu" style:left="{menu.left}px" style:top="{menu.y}px">
    {#each menu.opts as o, i (i)}<span class="opt" class:sel={i === menu.sel} style:width="{menu.w}px">{o}</span>{/each}
  </div>
{/if}

{#if popup}
  <div class="popup" style:left="{popup.x}px" style:top="{popup.y}px">{popup.text}</div>
{/if}

<style>
  .kb {
    display: flex; flex-direction: column; gap: 5px; padding: 6px 4px 4px; position: relative;
    touch-action: none; -webkit-user-select: none; user-select: none; -webkit-touch-callout: none;
  }
  .row { display: flex; gap: 4px; }
  .kb.fill { height: 100%; }
  .kb.fill .row { flex: 1 1 0; min-height: 0; }
  .kb.fill .key { height: auto; }
  .kb.fill .key.enter-low { height: auto; margin-top: -5px; }
  .dual { display: flex; flex-direction: column; align-items: center; line-height: 1.05; }
  .dual .top, .dual .bot { font-size: 12px; color: #8e8e93; }
  .dual .lit { font-size: 16px; color: #f2f2f7; }
  /* El interruptor que da la vibración: cubre la tecla, casi transparente, y recibe el toque real. Los eventos
     suben a la tecla, que es la que escribe. (La tecla es un div: un input dentro de un <button> no es válido.) */
  .hz { position: absolute; inset: 0; width: 100%; height: 100%; margin: 0; opacity: .01; z-index: 1; }
  .key {
    font-family: inherit; cursor: pointer; overflow: visible;
    flex: 1 1 0; min-width: 0; height: var(--kh, 40px); padding: 0; border-radius: 8px; position: relative;
    color: #f5f5f7; font-size: 17px; font-weight: 400; line-height: 1; display: grid; place-items: center;
    /* Material de tecla: color sólido (para poder animarlo) + un brillo arriba, el canto de abajo y una sombra
       corta que la despega del fondo. Solo pintura: nada que cambie la caja, que es la que usa la puntería. */
    background-color: var(--key, #38383c);
    background-image: linear-gradient(rgba(255, 255, 255, .045), rgba(255, 255, 255, 0) 55%, rgba(0, 0, 0, .05));
    box-shadow: inset 0 .5px 0 rgba(255, 255, 255, .13), inset 0 -1px 0 rgba(0, 0, 0, .22), 0 1px 0 rgba(0, 0, 0, .85), 0 2px 4px rgba(0, 0, 0, .28);
    /* Al soltar, la luz se apaga en ~180 ms (como una tecla que vuelve); al apretar es instantánea (.down). */
    transition: background-color .18s ease-out, box-shadow .18s ease-out, color .18s ease-out;
  }
  /* ↑ y ↓ a media altura, apiladas. */
  .vstack { flex: 1 1 0; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .key.half { flex: 1 1 0; height: calc((var(--kh, 40px) - 2px) / 2); font-size: 11px; border-radius: 6px; }
  .kb.fill .vstack .key.half { height: auto; }
  /* Teclado como trackpad: sin el trackpad abajo hay más alto, y las letras crecen con él. */
  .kb.large .key { font-size: 23px; }
  /* Los números crecen un poco menos que las letras. */
  .kb.large .row.nums { flex: .86 1 0; }
  .kb.large .key.small, .kb.large .key.mod { font-size: 14px; }
  .kb.large .key.half { font-size: 13px; }
  .kb.large .dual :is(.top, .bot) { font-size: 14px; }
  .kb.large .dual .lit { font-size: 20px; }
  /* Mientras mueve el cursor las teclas se apagan: se ve que ahora no escriben. */
  .kb.pad-on .key { background-color: #1f1f22; color: rgba(235, 235, 245, .22); box-shadow: none; }
  .kb.pad-on .key :global(*) { color: inherit; }
  .space-label { font-size: 10.5px; color: #636366; letter-spacing: .06em; text-transform: uppercase; }
  .key:active { opacity: 1; }
  .key.small, .key.mod { font-size: 13px; color: #aeaeb2; }
  .key.mod { --key: #28282b; }
  /* Apretada: se ilumina y se "hunde" (sombra hacia adentro, sin la de afuera). */
  .key.down {
    transition: none; background-color: #636368; color: #fff;
    box-shadow: inset 0 1px 2px rgba(0, 0, 0, .35), 0 .5px 0 rgba(0, 0, 0, .6);
  }
  /* F y J: en un teclado físico tienen relieve para ubicarlas sin mirar. Aquí, la rayita del relieve en naranja
     (el de Claude). Un borde naranja completo distraía más de lo que ayudaba. */
  .key.home::after {
    content: ""; position: absolute; left: 50%; bottom: 4px; width: 10px; height: 2px; margin-left: -5px;
    border-radius: 1px; background: #d97757; pointer-events: none;
  }
  /* Modificadores: sticky (vale para la próxima tecla) = tinte azul; mantenido = azul lleno; bloqueado (doble
     toque, o bloq mayús) = la lucecita verde del bloq mayús del Mac, que se entiende sin explicación. */
  .key.sticky { --key: #1d3557; color: #64b0ff; box-shadow: inset 0 0 0 1px rgba(10, 132, 255, .55), 0 1px 0 rgba(0, 0, 0, .85); }
  .key.held { background-color: #0a84ff; color: #fff; } /* gana a .down: mantenido siempre está apretado */
  .key.locked { color: #fff; }
  .key.locked::before {
    content: ""; position: absolute; left: 6px; top: 6px; width: 5px; height: 5px; border-radius: 50%;
    background: #32d74b; box-shadow: 0 0 6px rgba(50, 215, 75, .8); pointer-events: none;
  }
  .key.dead { color: #ffd60a; }
  .key.enter-top { border-bottom-left-radius: 0; border-bottom-right-radius: 0; }
  .key.enter-low { border-top-left-radius: 0; border-top-right-radius: 0; margin-top: -5px; height: calc(var(--kh, 40px) + 5px); }
  sub { position: absolute; right: 4px; bottom: 3px; font-size: 9px; color: #8e8e93; }
  .dead-hint { position: absolute; right: 8px; top: -22px; font-size: 12px; color: #ffd60a; }
  .menu {
    position: fixed; transform: translateY(-110%); display: flex; padding: 4px; border-radius: 12px; z-index: 21;
    background: #4a4a4f; pointer-events: none;
    box-shadow: inset 0 .5px 0 rgba(255, 255, 255, .18), 0 0 0 .5px rgba(0, 0, 0, .5), 0 10px 28px rgba(0, 0, 0, .55);
  }
  .opt { height: 48px; display: grid; place-items: center; font-size: 24px; color: #fff; border-radius: 8px; }
  .opt.sel { background: #0a84ff; }
  .popup {
    position: fixed; transform: translate(-50%, -110%); min-width: 44px; padding: 8px 12px; border-radius: 10px; z-index: 20;
    background: #4a4a4f; color: #fff; font-size: 28px; text-align: center; pointer-events: none;
    box-shadow: inset 0 .5px 0 rgba(255, 255, 255, .18), 0 0 0 .5px rgba(0, 0, 0, .5), 0 10px 28px rgba(0, 0, 0, .55);
  }
</style>
