#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m)
if [ "$OS" = "linux" ]; then
  BIN="./bin/server-linux-amd64"
else
  BIN="./bin/server-darwin-arm64"
fi

PID_FILE="data/server.pid"
LOG_FILE="data/server.log"

case "${1:-start}" in
  start)
    if [ -f "$PID_FILE" ] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null; then
      echo "[njhuanwu] 已在运行中 (PID $(cat "$PID_FILE"))"
      exit 0
    fi
    chmod +x "$BIN"
    nohup "$BIN" >> "$LOG_FILE" 2>&1 &
    echo $! > "$PID_FILE"
    echo "[njhuanwu] 启动成功 (PID $(cat "$PID_FILE")), 监听端口 ${PORT:-8081}"
    ;;
  stop)
    if [ -f "$PID_FILE" ]; then
      kill "$(cat "$PID_FILE")" 2>/dev/null || true
      rm -f "$PID_FILE"
      echo "[njhuanwu] 已停止"
    else
      echo "[njhuanwu] 未运行"
    fi
    ;;
  restart)
    "$0" stop
    sleep 1
    "$0" start
    ;;
  status)
    if [ -f "$PID_FILE" ] && kill -0 "$(cat "$PID_FILE")" 2>/dev/null; then
      echo "[njhuanwu] 运行中 (PID $(cat "$PID_FILE"))"
    else
      echo "[njhuanwu] 未运行"
    fi
    ;;
  *)
    echo "用法: $0 {start|stop|restart|status}"
    exit 1
    ;;
esac
