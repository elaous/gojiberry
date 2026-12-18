#!/usr/bin/env bash
# Seal fixtures for the verifier page: build | start | stop | all.
#   SEAL_SRC=/path/to/seal fixtures.sh build [--big] OUT
#   fixtures.sh start OUT      prints the base URL
#   fixtures.sh stop OUT
# Exit 3 when SEAL_SRC, ffmpeg or python3 is missing, so callers can skip.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
cmd=${1:?usage: fixtures.sh build|start|stop|all [--big] OUT}
shift
big=0
if [ "${1:-}" = "--big" ]; then big=1; shift; fi
out=${1:?usage: fixtures.sh $cmd [--big] OUT}
mkdir -p "$out"
out=$(cd "$out" && pwd)

need() { command -v "$1" >/dev/null || { echo "fixtures: $1 is required" >&2; exit 3; }; }

build() {
  need ffmpeg; need python3; need go
  [ -n "${SEAL_SRC:-}" ] && [ -d "$SEAL_SRC/cmd/seal" ] || { echo "fixtures: set SEAL_SRC to a seal checkout" >&2; exit 3; }
  rm -rf "$out/store" "$out/t" "$out/wrong" "$out"/key*.pem "$out"/*.receipt.json "$out/big.bin" "$out/routes.json" "$out/fixtures.json"
  mkdir -p "$out/bin"
  (cd "$SEAL_SRC" && go build -o "$out/bin/seal" ./cmd/seal && go build -o "$out/bin/testtsa" ./internal/testtsa/cmd/testtsa)
  ffmpeg -v error -y -f lavfi -i testsrc=duration=3:size=160x120:rate=10 -pix_fmt yuv420p "$out/clip.mp4"
  ffmpeg -v error -y -f lavfi -i testsrc2=duration=3:size=160x120:rate=10 -pix_fmt yuv420p "$out/clip2.mp4"
  for f in clip.mp4 clip2.mp4; do
    [ "$(stat -c %s "$out/$f")" -le 1000000 ] || { echo "fixtures: $f is over 1 MB" >&2; exit 1; }
  done
  port=$(python3 -I -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1])')
  echo "$port" >"$out/port"
  tsa_log="$out/testtsa.out"
  "$out/bin/testtsa" >"$tsa_log" &
  tsa_pid=$!
  trap 'kill "$tsa_pid" 2>/dev/null || true' EXIT
  for _ in $(seq 50); do [ -s "$tsa_log" ] && break; sleep 0.1; done
  tsa=$(head -n1 "$tsa_log")
  seal="$out/bin/seal"
  "$seal" keygen -out "$out/key" >/dev/null
  "$seal" keygen -out "$out/key2" >/dev/null
  seal_file() {
    "$seal" seal -key "$out/key.pem" -dest "$out/store" -retain 7d -public-base-url "http://127.0.0.1:$port/store" \
      -tsa "$tsa" -chunk "$1" "$2" >/dev/null 2>"$out/seal.err" || { cat "$out/seal.err" >&2; exit 1; }
  }
  seal_file 8KiB "$out/clip.mp4"
  seal_file 8KiB "$out/clip2.mp4"
  sha=$(sha256sum "$out/clip.mp4" | cut -d' ' -f1)
  sha2=$(sha256sum "$out/clip2.mp4" | cut -d' ' -f1)
  args=("$out" "$sha" "$sha2" "$port")
  if [ "$big" = 1 ]; then
    truncate -s 1G "$out/big.bin"
    for mb in 1 100 300 511 700 1023; do
      printf 'seal-%s' "$mb" | dd of="$out/big.bin" bs=1 seek=$((mb * 1048576 + 17)) conv=notrunc status=none
    done
    seal_file 4MiB "$out/big.bin"
    args+=("$(sha256sum "$out/big.bin" | cut -d' ' -f1)" big.bin)
  fi
  python3 -I "$here/tamper.py" "${args[@]}"
  kill "$tsa_pid" 2>/dev/null || true
  wait "$tsa_pid" 2>/dev/null || true
  trap - EXIT
}

start() {
  need go
  [ -f "$out/port" ] || { echo "fixtures: run build first" >&2; exit 1; }
  (cd "$here" && go build -o "$out/bin/serve" serve.go)
  "$out/bin/serve" -root "$out" -addr "127.0.0.1:$(cat "$out/port")" >"$out/server.out" 2>"$out/server.err" &
  echo $! >"$out/server.pid"
  for _ in $(seq 50); do [ -s "$out/server.out" ] && break; sleep 0.1; done
  head -n1 "$out/server.out"
}

stop() {
  [ -f "$out/server.pid" ] || return 0
  pid=$(cat "$out/server.pid")
  kill "$pid" 2>/dev/null || true
  rm -f "$out/server.pid"
}

case "$cmd" in
  build) build ;;
  start) start ;;
  stop) stop ;;
  all) build; start ;;
  *) echo "usage: fixtures.sh build|start|stop|all [--big] OUT" >&2; exit 2 ;;
esac
