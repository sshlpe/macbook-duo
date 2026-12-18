// Señalización mínima: un Durable Object por sala reenvía cada mensaje al otro par.
// Un solo socket por rol ("mac" | "duo"): si entra uno nuevo, se cierra el anterior.

export class Room {
  constructor(state) {
    this.state = state;
  }

  async fetch(req) {
    const role = new URL(req.url).searchParams.get("role");
    for (const old of this.state.getWebSockets(role)) {
      try { old.close(4000, "reemplazado"); } catch {}
    }
    const [client, server] = Object.values(new WebSocketPair());
    this.state.acceptWebSocket(server, [role]);
    return new Response(null, { status: 101, webSocket: client });
  }

  webSocketMessage(ws, msg) {
    if (typeof msg !== "string" || msg.length > 64 * 1024) return;
    for (const other of this.state.getWebSockets()) {
      if (other !== ws) {
        try { other.send(msg); } catch {}
      }
    }
  }

  webSocketClose(ws, code) {
    try { ws.close(code, "cerrado"); } catch {}
  }
}

export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    if (url.pathname !== "/ws") return env.ASSETS.fetch(req);

    const room = url.searchParams.get("room") || "";
    const role = url.searchParams.get("role") || "";
    if (!/^[A-HJ-NP-Z2-9]{6}$/.test(room) || !["mac", "duo"].includes(role)) {
      return new Response("sala o rol inválido", { status: 400 });
    }
    if (req.headers.get("Upgrade") !== "websocket") {
      return new Response("se esperaba WebSocket", { status: 426 });
    }
    return env.ROOM.get(env.ROOM.idFromName(room)).fetch(req);
  },
};
