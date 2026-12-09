#!/bin/sh
set -eu
test ! -e /var/run/secrets/kubernetes.io/serviceaccount/token
path="$PARADISE_CHECKPOINT_DIR/fixture"
if test -f "$path"; then
  test "$(cat "$path")" = "$PARADISE_SESSION_ID:checkpoint-v1"
  echo resumed-from-checkpoint
else
  printf '%s:checkpoint-v1' "$PARADISE_SESSION_ID" > "$path.tmp"
  mv "$path.tmp" "$path"
  echo published-checkpoint
fi
exec sleep 300
