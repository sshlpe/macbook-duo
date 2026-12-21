#!/usr/bin/env node
// Genera los tipos del protocolo a partir de schema.json (la fuente única):
//   web/src/lib/protocol.gen.ts, cloud/src/protocol.gen.ts y host-mac/Sources/DuoCore/Protocol.gen.swift.
// Soporta el subconjunto de JSON Schema que usa schema.json: objetos planos, string/number/integer/boolean,
// enum de strings, arrays y $ref a $defs. Uso: node shared/protocol/gen.mjs  (o --check para CI).

import { readFileSync, writeFileSync, existsSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, "..", "..");
const schema = JSON.parse(readFileSync(join(here, "schema.json"), "utf8"));
const defs = schema.$defs;

// Constantes compartidas: van a los dos lenguajes para que no diverjan.
const CONSTANTS = {
  PROTOCOL_VERSION: 1,
  // Sube cada vez que el schema agrega mensajes o campos que el host tiene que entender (ver protocolo.md §5).
  // El teléfono compara la suya con la del host (pair.ok.host.rev) y, si el host tiene menos, ofrece actualizarlo.
  PROTOCOL_REVISION: 3,
  SIGNAL_HKDF_INFO: "duo-signal-v1",
  AUTH_CONTEXT: "duo-auth-v1",
  PAIR_CODE_TTL_S: 120,
  SIGNAL_SKEW_S: 60,
};
const CHANNELS = [
  { name: "control", id: 0, ordered: true },
  { name: "input", id: 1, ordered: true },
  { name: "motion", id: 2, ordered: false, maxRetransmits: 0 },
  // Spike WebCodecs: cuadros H.264 en binario (encabezado propio, ver host DirectVideo.swift / web directvideo.ts).
  // Confiable y en orden: el decoder necesita todos los cuadros en orden igual; un trozo perdido se reenvía en ~1 RTT.
  { name: "video", id: 3, ordered: true },
];
const CHANNEL_ORDER = ["signal", "control", "input", "motion"];

const pascal = (s) => s.split(/[.\-_]/).filter(Boolean).map((p) => p[0].toUpperCase() + p.slice(1)).join("");
const camel = (s) => { const p = pascal(s); return p[0].toLowerCase() + p.slice(1); };
const refName = (ref) => ref.split("/").pop();

const messages = Object.entries(defs).filter(([, d]) => d["x-channel"]);
const structs = Object.entries(defs).filter(([, d]) => !d["x-channel"]);
for (const [name, d] of Object.entries(defs)) {
  if (d.type !== "object") throw new Error(`${name}: solo se soportan objetos`);
}

// ---------- TypeScript ----------

function tsType(prop, owner, key) {
  if (prop.$ref) return pascal(refName(prop.$ref));
  if (prop.enum) return `${pascal(owner)}${pascal(key)}`;
  if (prop.type === "array") {
    const items = prop.items;
    if (items.enum) return `${pascal(owner)}${pascal(key)}[]`;
    return `${tsType(items, owner, key)}[]`;
  }
  return { string: "string", number: "number", integer: "number", boolean: "boolean" }[prop.type]
    ?? (() => { throw new Error(`${owner}.${key}: tipo no soportado`); })();
}

function tsEnums(name, d) {
  const out = [];
  for (const [k, p] of Object.entries(d.properties)) {
    const e = p.enum ?? p.items?.enum;
    if (e) out.push(`export type ${pascal(name)}${pascal(k)} = ${e.map((v) => JSON.stringify(v)).join(" | ")};`);
  }
  return out;
}

function tsInterface(name, d, isMessage) {
  const req = new Set(d.required ?? []);
  const lines = [];
  if (d.description) lines.push(`/** ${d.description} */`);
  lines.push(`export interface ${pascal(name)} {`);
  if (isMessage) lines.push(`  t: ${JSON.stringify(name)};`);
  for (const [k, p] of Object.entries(d.properties)) {
    lines.push(`  ${k}${req.has(k) ? "" : "?"}: ${tsType(p, name, k)};`);
  }
  lines.push("}");
  return lines.join("\n");
}

function genTS() {
  const out = [
    "// GENERADO por shared/protocol/gen.mjs a partir de schema.json. No editar a mano.",
    "/* eslint-disable */",
    "",
    ...Object.entries(CONSTANTS).map(([k, v]) => `export const ${k} = ${JSON.stringify(v)};`),
    `export const CHANNELS = ${JSON.stringify(Object.fromEntries(CHANNELS.map((c) => [c.name, c])), null, 2)} as const;`,
    "",
  ];
  for (const [name, d] of structs) out.push(...tsEnums(name, d), tsInterface(name, d, false), "");
  for (const [name, d] of messages) out.push(...tsEnums(name, d), tsInterface(name, d, true), "");
  for (const ch of CHANNEL_ORDER) {
    const members = messages.filter(([, d]) => d["x-channel"] === ch).map(([n]) => pascal(n));
    out.push(`export type ${pascal(ch)}Message = ${members.join(" | ")};`);
    out.push(`export const ${ch.toUpperCase()}_TYPES = ${JSON.stringify(messages.filter(([, d]) => d["x-channel"] === ch).map(([n]) => n))} as const;`);
  }
  out.push("");
  return out.join("\n");
}

// ---------- Swift ----------

const SWIFT_KEYWORDS = new Set(["default", "case", "class", "struct", "enum", "func", "let", "var", "in", "is", "as", "do", "if", "else", "for", "while", "return", "self", "Type", "protocol", "extension", "import", "public", "private", "internal", "static", "true", "false", "nil", "repeat", "switch", "where", "throw", "throws", "try", "catch", "init", "deinit", "subscript", "operator", "inout", "super", "guard", "defer", "break", "continue", "fallthrough", "associatedtype", "typealias"]);
const swiftIdent = (s) => (SWIFT_KEYWORDS.has(s) ? `\`${s}\`` : s);

function swiftType(prop, owner, key) {
  if (prop.$ref) return pascal(refName(prop.$ref));
  if (prop.enum) return `${pascal(owner)}${pascal(key)}`;
  if (prop.type === "array") {
    if (prop.items.enum) return `[${pascal(owner)}${pascal(key)}]`;
    return `[${swiftType(prop.items, owner, key)}]`;
  }
  return { string: "String", number: "Double", integer: "Int", boolean: "Bool" }[prop.type];
}

function swiftEnums(name, d) {
  const out = [];
  for (const [k, p] of Object.entries(d.properties)) {
    const e = p.enum ?? p.items?.enum;
    if (!e) continue;
    out.push(`public enum ${pascal(name)}${pascal(k)}: String, Codable, Equatable, Sendable {`);
    for (const v of e) out.push(`    case ${swiftIdent(camel(v))} = ${JSON.stringify(v)}`);
    out.push("}", "");
  }
  return out;
}

function swiftStruct(name, d, isMessage) {
  const req = new Set(d.required ?? []);
  const props = Object.entries(d.properties).map(([k, p]) => ({ k, type: swiftType(p, name, k) + (req.has(k) ? "" : "?"), opt: !req.has(k) }));
  const T = pascal(name);
  const out = [];
  if (d.description) out.push(`/// ${d.description}`);
  out.push(`public struct ${T}: Codable, Equatable, Sendable {`);
  if (isMessage) out.push(`    public static let type = ${JSON.stringify(name)}`, `    public var t: String = ${JSON.stringify(name)}`);
  for (const p of props) out.push(`    public var ${swiftIdent(p.k)}: ${p.type}`);
  const params = props.map((p) => `${p.k}: ${p.type}${p.opt ? " = nil" : ""}`).join(", ");
  out.push(`    public init(${params}) {`);
  for (const p of props) out.push(`        self.${p.k} = ${swiftIdent(p.k)}`);
  out.push("    }", "}", "");
  return out;
}

function genSwift() {
  const out = [
    "// GENERADO por shared/protocol/gen.mjs a partir de schema.json. No editar a mano.",
    "import Foundation",
    "",
    "public enum Proto {",
    ...Object.entries(CONSTANTS).map(([k, v]) => `    public static let ${camel(k.toLowerCase())} = ${JSON.stringify(v)}`),
    "}",
    "",
    "public struct ChannelSpec: Sendable { public let name: String; public let id: Int32; public let ordered: Bool; public let maxRetransmits: Int32? }",
    "public enum Channels {",
    ...CHANNELS.map((c) => `    public static let ${c.name} = ChannelSpec(name: "${c.name}", id: ${c.id}, ordered: ${c.ordered}, maxRetransmits: ${c.maxRetransmits ?? "nil"})`),
    "}",
    "",
    "private enum MessageTypeKey: String, CodingKey { case t }",
    "",
  ];
  for (const [name, d] of structs) out.push(...swiftEnums(name, d), ...swiftStruct(name, d, false));
  for (const [name, d] of messages) out.push(...swiftEnums(name, d), ...swiftStruct(name, d, true));

  for (const ch of CHANNEL_ORDER) {
    const members = messages.filter(([, d]) => d["x-channel"] === ch);
    const E = `${pascal(ch)}Message`;
    out.push(`public enum ${E}: Codable, Equatable, Sendable {`);
    for (const [n] of members) out.push(`    case ${swiftIdent(camel(n))}(${pascal(n)})`);
    out.push("    /// Un `t` que esta versión no conoce: se ignora (protocolo.md §5).", "    case unknown(String)", "");
    out.push("    public init(from decoder: Decoder) throws {");
    out.push("        let t = try decoder.container(keyedBy: MessageTypeKey.self).decode(String.self, forKey: .t)");
    out.push("        switch t {");
    for (const [n] of members) out.push(`        case ${JSON.stringify(n)}: self = .${swiftIdent(camel(n))}(try ${pascal(n)}(from: decoder))`);
    out.push("        default: self = .unknown(t)", "        }", "    }", "");
    out.push("    public func encode(to encoder: Encoder) throws {", "        switch self {");
    for (const [n] of members) out.push(`        case .${swiftIdent(camel(n))}(let m): try m.encode(to: encoder)`);
    out.push("        case .unknown(let t):", "            var c = encoder.container(keyedBy: MessageTypeKey.self)", "            try c.encode(t, forKey: .t)");
    out.push("        }", "    }", "}", "");
  }
  return out.join("\n");
}

// ---------- Go (host de Windows) ----------
// Opcionales como punteros (o slices) con omitempty: así "no vino" se distingue de cero. Cada mensaje sabe
// escribir su propio "t" (MarshalJSON) y Decode<Canal> elige el tipo por "t"; un "t" desconocido da nil.

const goName = (s) => { const p = pascal(s); return p.replace(/Id$/, "ID").replace(/^Id/, "ID"); };

function goType(prop, owner, key) {
  if (prop.$ref) return pascal(refName(prop.$ref));
  if (prop.enum) return `${pascal(owner)}${pascal(key)}`;
  if (prop.type === "array") {
    if (prop.items.enum) return `[]${pascal(owner)}${pascal(key)}`;
    return `[]${goType(prop.items, owner, key)}`;
  }
  return { string: "string", number: "float64", integer: "int", boolean: "bool" }[prop.type];
}

function goEnums(name, d) {
  const out = [];
  for (const [k, p] of Object.entries(d.properties)) {
    const e = p.enum ?? p.items?.enum;
    if (!e) continue;
    const T = `${pascal(name)}${pascal(k)}`;
    out.push(`type ${T} string`, "", "const (");
    for (const v of e) out.push(`\t${T}${pascal(v)} ${T} = ${JSON.stringify(v)}`);
    out.push(")", "");
  }
  return out;
}

function goStruct(name, d, isMessage) {
  const req = new Set(d.required ?? []);
  const T = pascal(name);
  const out = [];
  if (d.description) out.push(`// ${T}: ${d.description}`);
  out.push(`type ${T} struct {`);
  for (const [k, p] of Object.entries(d.properties)) {
    let t = goType(p, name, k);
    const opt = !req.has(k);
    if (opt && !t.startsWith("[]")) t = "*" + t;
    out.push(`\t${goName(k)} ${t} \`json:"${k}${opt ? ",omitempty" : ""}"\``);
  }
  out.push("}", "");
  if (isMessage) {
    out.push(`func (${T}) Type() string { return ${JSON.stringify(name)} }`, "");
    out.push(`func (m ${T}) MarshalJSON() ([]byte, error) {`);
    out.push(`\ttype plain ${T}`);
    out.push(`\treturn json.Marshal(struct {`, `\t\tT string \`json:"t"\``, `\t\tplain`, `\t}{${JSON.stringify(name)}, plain(m)})`);
    out.push("}", "");
  }
  return out;
}

function genGo() {
  const out = [
    "// GENERADO por shared/protocol/gen.mjs a partir de schema.json. No editar a mano.",
    "",
    "package proto",
    "",
    'import "encoding/json"',
    "",
    "const (",
    ...Object.entries(CONSTANTS).map(([k, v]) => `\t${pascal(k.toLowerCase())} = ${JSON.stringify(v)}`),
    ")",
    "",
    "type ChannelSpec struct {",
    "\tName           string",
    "\tID             uint16",
    "\tOrdered        bool",
    "\tMaxRetransmits *uint16",
    "}",
    "",
    "func u16(v uint16) *uint16 { return &v }",
    "",
    "var (",
    ...CHANNELS.map((c) => `\tChannel${pascal(c.name)} = ChannelSpec{Name: ${JSON.stringify(c.name)}, ID: ${c.id}, Ordered: ${c.ordered}, MaxRetransmits: ${c.maxRetransmits === undefined ? "nil" : `u16(${c.maxRetransmits})`}}`),
    ")",
    "",
    "// Message: cualquier mensaje del protocolo (sabe su propio t).",
    "type Message interface{ Type() string }",
    "",
  ];
  for (const [name, d] of structs) out.push(...goEnums(name, d), ...goStruct(name, d, false));
  for (const [name, d] of messages) out.push(...goEnums(name, d), ...goStruct(name, d, true));
  for (const ch of CHANNEL_ORDER) {
    const members = messages.filter(([, d]) => d["x-channel"] === ch);
    out.push(`// Decode${pascal(ch)} lee un mensaje del canal ${ch}. Un t desconocido devuelve (nil, nil): se ignora (protocolo.md §5).`);
    out.push(`func Decode${pascal(ch)}(data []byte) (Message, error) {`);
    out.push("\tvar head struct {", '\t\tT string `json:"t"`', "\t}");
    out.push("\tif err := json.Unmarshal(data, &head); err != nil {", "\t\treturn nil, err", "\t}");
    out.push("\tswitch head.T {");
    for (const [n] of members) {
      out.push(`\tcase ${JSON.stringify(n)}:`, `\t\tvar m ${pascal(n)}`, "\t\terr := json.Unmarshal(data, &m)", "\t\treturn m, err");
    }
    out.push("\t}", "\treturn nil, nil", "}", "");
  }
  return out.join("\n");
}

const targets = [
  [join(root, "web/src/lib/protocol.gen.ts"), genTS()],
  [join(root, "cloud/src/protocol.gen.ts"), genTS()],
  [join(root, "host-mac/Sources/DuoCore/Protocol.gen.swift"), genSwift()],
  [join(root, "host-win/internal/proto/protocol.gen.go"), genGo()],
];

const check = process.argv.includes("--check");
let stale = false;
for (const [path, content] of targets) {
  if (!existsSync(dirname(path))) { console.log(`omitido (no existe la carpeta): ${path}`); continue; }
  const current = existsSync(path) ? readFileSync(path, "utf8") : "";
  if (current === content) continue;
  if (check) { console.error(`desactualizado: ${path}`); stale = true; continue; }
  writeFileSync(path, content);
  console.log(`escrito: ${path}`);
}
if (stale) process.exit(1);
