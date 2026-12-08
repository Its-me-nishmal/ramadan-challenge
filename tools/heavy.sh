#!/bin/sh
# Serialize heavy jobs (8 GB machine). Usage: tools/heavy.sh <command...>
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
LOCK="$ROOT/.locks/heavy.lock"
mkdir -p "$ROOT/.locks"
# Remove stale lock older than 10 minutes
if [ -d "$LOCK" ] && [ -n "$(find "$LOCK" -maxdepth 0 -mmin +10 2>/dev/null)" ]; then
  rmdir "$LOCK" 2>/dev/null
fi
while ! mkdir "$LOCK" 2>/dev/null; do sleep 2; done
trap 'rmdir "$LOCK" 2>/dev/null' EXIT INT TERM
"$@"
