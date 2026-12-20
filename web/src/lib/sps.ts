// Reescribe el SPS de H.264 para declarar que no hay cuadros a reordenar (VUI bitstream_restriction con
// max_num_reorder_frames = 0), como hace libwebrtc (SpsVuiRewriter) en la ruta de WebRTC.
//
// Sin eso, el VideoDecoder de Safari retiene la salida por si llegan cuadros B: ~17 cuadros, 290 ms medidos en
// el banco (2026-12-20), aunque el perfil sea Constrained High o Baseline. VideoToolbox no escribe esa parte.

class BitReader {
  private i = 0;
  constructor(private b: Uint8Array) {}
  get pos() { return this.i; }
  u(n: number) {
    let v = 0;
    for (let k = 0; k < n; k++) {
      const byte = this.b[this.i >> 3];
      if (byte === undefined) throw new Error("SPS corto");
      v = v * 2 + ((byte >> (7 - (this.i & 7))) & 1);
      this.i++;
    }
    return v;
  }
  ue() { let z = 0; while (this.u(1) === 0) { if (++z > 31) throw new Error("SPS: ue inválido"); } return z ? 2 ** z - 1 + this.u(z) : 0; }
  se() { const k = this.ue(); return k & 1 ? (k + 1) / 2 : -(k / 2); }
}

class BitWriter {
  bits: number[] = [];
  u(n: number, v: number) { for (let k = n - 1; k >= 0; k--) this.bits.push(Math.floor(v / 2 ** k) & 1); }
  ue(v: number) { const x = v + 1, n = Math.floor(Math.log2(x)); this.u(n, 0); this.u(n + 1, x); }
  copy(src: Uint8Array, from: number, to: number) { for (let i = from; i < to; i++) this.bits.push((src[i >> 3] >> (7 - (i & 7))) & 1); }
  bytes() {
    this.bits.push(1); // rbsp_stop_one_bit
    while (this.bits.length % 8) this.bits.push(0);
    const out = new Uint8Array(this.bits.length / 8);
    for (let i = 0; i < this.bits.length; i++) out[i >> 3] |= this.bits[i] << (7 - (i & 7));
    return out;
  }
}

const unescape = (b: Uint8Array) => {
  const out: number[] = [];
  for (let i = 0; i < b.length; i++) {
    if (i >= 2 && b[i] === 3 && b[i - 1] === 0 && b[i - 2] === 0) continue; // emulation_prevention_three_byte
    out.push(b[i]);
  }
  return new Uint8Array(out);
};
const escape = (b: Uint8Array) => {
  const out: number[] = [];
  let zeros = 0;
  for (const x of b) {
    if (zeros >= 2 && x <= 3) { out.push(3); zeros = 0; }
    out.push(x);
    zeros = x === 0 ? zeros + 1 : 0;
  }
  return new Uint8Array(out);
};

function skipHrd(r: BitReader) {
  const cnt = r.ue();
  r.u(4); r.u(4);
  for (let i = 0; i <= cnt; i++) { r.ue(); r.ue(); r.u(1); }
  r.u(5); r.u(5); r.u(5); r.u(5);
}

/** nal: el NAL del SPS sin código de inicio (empieza con el byte de cabecera, tipo 7). */
export function rewriteSps(nal: Uint8Array): Uint8Array {
  const rbsp = unescape(nal.subarray(1));
  const r = new BitReader(rbsp);
  const profile = r.u(8); r.u(8); r.u(8); r.ue(); // profile, constraints, level, sps_id
  if ([100, 110, 122, 244, 44, 83, 86, 118, 128, 138, 139, 134, 135].includes(profile)) {
    if (r.ue() === 3) r.u(1);
    r.ue(); r.ue(); r.u(1);
    if (r.u(1)) throw new Error("SPS con matrices de escala"); // VideoToolbox no las usa
  }
  r.ue(); // log2_max_frame_num
  const poc = r.ue();
  if (poc === 0) r.ue();
  else if (poc === 1) { r.u(1); r.se(); r.se(); const n = r.ue(); for (let i = 0; i < n; i++) r.se(); }
  const refs = r.ue();
  r.u(1); r.ue(); r.ue();
  if (!r.u(1)) r.u(1); // frame_mbs_only → mb_adaptive
  r.u(1);
  if (r.u(1)) { r.ue(); r.ue(); r.ue(); r.ue(); }

  const w = new BitWriter();
  const vuiFlagAt = r.pos;
  const vui = r.u(1);
  if (!vui) {
    w.copy(rbsp, 0, vuiFlagAt);
    w.u(1, 1);              // vui_parameters_present_flag
    w.u(1, 0); w.u(1, 0); w.u(1, 0); w.u(1, 0); w.u(1, 0); // aspect, overscan, signal, chroma_loc, timing
    w.u(1, 0); w.u(1, 0);   // nal_hrd, vcl_hrd
    w.u(1, 0);              // pic_struct_present
  } else {
    if (r.u(1)) { if (r.u(8) === 255) { r.u(16); r.u(16); } }
    if (r.u(1)) r.u(1);
    if (r.u(1)) { r.u(3); r.u(1); if (r.u(1)) { r.u(8); r.u(8); r.u(8); } }
    if (r.u(1)) { r.ue(); r.ue(); }
    if (r.u(1)) { r.u(32); r.u(32); r.u(1); }
    const nal = r.u(1); if (nal) skipHrd(r);
    const vcl = r.u(1); if (vcl) skipHrd(r);
    if (nal || vcl) r.u(1);
    r.u(1); // pic_struct_present
    w.copy(rbsp, 0, r.pos); // todo hasta bitstream_restriction_flag (lo que venga después se reemplaza)
  }
  w.u(1, 1);   // bitstream_restriction_flag
  w.u(1, 1);   // motion_vectors_over_pic_boundaries
  w.ue(2); w.ue(1); w.ue(16); w.ue(16); // max_bytes_per_pic_denom, max_bits_per_mb_denom, log2 mv h/v
  w.ue(0);     // max_num_reorder_frames
  w.ue(Math.max(refs, 1)); // max_dec_frame_buffering
  const body = escape(w.bytes());
  const out = new Uint8Array(1 + body.length);
  out[0] = nal[0];
  out.set(body, 1);
  return out;
}

/** Reescribe el SPS dentro de un acceso Annex B (keyframe con SPS/PPS). Si algo falla, devuelve el original. */
export function rewriteSpsInAnnexB(d: Uint8Array): { data: Uint8Array; ok: boolean } {
  const starts: number[] = [];
  for (let i = 0; i + 3 < d.length; i++) if (d[i] === 0 && d[i + 1] === 0 && d[i + 2] === 1) { starts.push(i + 3); i += 2; }
  const parts: Uint8Array[] = [];
  let ok = false;
  for (let k = 0; k < starts.length; k++) {
    let end = k + 1 < starts.length ? starts[k + 1] - 3 : d.length;
    if (k + 1 < starts.length && d[end - 1] === 0) end--; // código de inicio de 4 bytes
    let nal = d.subarray(starts[k], end);
    if ((nal[0] & 0x1f) === 7) {
      try { nal = rewriteSps(nal); ok = true; } catch (e) { console.warn("SPS", e); return { data: d, ok: false }; }
    }
    parts.push(new Uint8Array([0, 0, 0, 1]), nal);
  }
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let o = 0;
  for (const p of parts) { out.set(p, o); o += p.length; }
  return { data: out, ok };
}
