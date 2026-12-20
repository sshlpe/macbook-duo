#!/bin/sh
# Simula una red Wi-Fi en el tráfico UDP *local* (lo0) para el banco: el WebRTC entre Safari y el host de este Mac.
# No toca el tráfico hacia internet ni otras interfaces.
#
#   sudo bench/netem.sh wifi     # 5 ms por sentido (~10 ms de RTT), 40 Mbps compartidos, 0,5 % de pérdida
#   sudo bench/netem.sh malo     # 10 ms por sentido, 25 Mbps, 2 % de pérdida (un mal momento del Wi-Fi)
#   sudo bench/netem.sh off      # quita todo
#
# Usa dummynet de macOS (dnctl + pf, lo mismo que el Network Link Conditioner) en un anchor propio de pf.
set -eu
ANCHOR="com.apple/duo-bench"
TOKEN_FILE="/tmp/duo-bench-pf.token"

apply() {
  # pf no carga /etc/pf.conf solo: sin el conjunto principal, los anchors com.apple/* nunca se evalúan.
  pfctl -q -f /etc/pf.conf 2>/dev/null || true
  dnctl pipe 1 config bw "$1" delay "$2" plr "$3"
  echo "dummynet in quick on lo0 proto udp from any to any pipe 1" | pfctl -q -a "$ANCHOR" -f -
  if [ ! -s "$TOKEN_FILE" ]; then pfctl -E 2>&1 | sed -n 's/.*Token : //p' > "$TOKEN_FILE" || true; fi
  echo "red simulada: $1, $2 ms por sentido, pérdida $3 (solo UDP local)"
  echo "--- comprobación"
  pfctl -s info 2>/dev/null | head -1
  pfctl -a "$ANCHOR" -s dummynet 2>/dev/null
  dnctl list 2>/dev/null | head -2
}

case "${1:-}" in
  wifi) apply 40Mbit/s 5 0.005 ;;
  malo) apply 25Mbit/s 10 0.02 ;;
  off)
    pfctl -q -a "$ANCHOR" -F all 2>/dev/null || true
    dnctl -q flush 2>/dev/null || true
    if [ -s "$TOKEN_FILE" ]; then pfctl -X "$(cat "$TOKEN_FILE")" >/dev/null 2>&1 || true; rm -f "$TOKEN_FILE"; fi
    echo "red simulada: apagada"
    ;;
  *) echo "uso: sudo $0 wifi|malo|off"; exit 1 ;;
esac
