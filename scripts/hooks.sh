#!/usr/bin/env sh
set -eu

MATCH="woof __internal session-start"
CMD='export PATH="$PATH:/usr/local/bin:/opt/homebrew/bin"; command -v woof >/dev/null 2>&1 && woof __internal session-start || true'
CLAUDE_DIR="${CLAUDE_CONFIG_DIR:-$HOME/.claude}"
CODEX_DIR="${CODEX_HOME:-$HOME/.codex}"
AGY_DIR="${AGY_CONFIG_DIR:-$HOME/.gemini/config}"

usage() {
  cat <<'EOF'
Usage: hooks.sh <install|uninstall|status> [claude|codex|agy|all]

Manage the woof SessionStart hook for Claude Code, Codex, and Antigravity (agy).
When no target is specified, installed agent config directories are auto-detected.
EOF
}

ACTION="${1:-}"
TARGET="${2:-auto}"

case "$ACTION" in
  install|uninstall|status) ;;
  -h|--help|"") usage; exit 0 ;;
  *) echo "Unknown action: $ACTION" >&2; usage >&2; exit 2 ;;
esac

case "$TARGET" in
  auto|claude|codex|agy|all) ;;
  *) echo "Unknown target: $TARGET (expected claude, codex, agy, or all)" >&2; exit 2 ;;
esac

find_python3() {
  for p in /opt/homebrew/bin/python3 /usr/local/bin/python3; do
    [ -x "$p" ] && { echo "$p"; return 0; }
  done
  p=$(command -v python3 2>/dev/null || true)
  [ -n "$p" ] || return 1
  if [ "$(uname -s)" = "Darwin" ] && [ "$p" = "/usr/bin/python3" ]; then
    xcode-select -p >/dev/null 2>&1 || return 1
  fi
  echo "$p"
}

agy_detected() {
  [ -d "$AGY_DIR" ] && return 0
  [ -n "${AGY_CONFIG_DIR:-}" ] && return 1
  for d in antigravity antigravity-cli antigravity-ide; do
    [ -d "$HOME/.gemini/$d" ] && return 0
  done
  return 1
}

run_with_jq() {
  jq_atomic() {
    path="$1"
    filter="$2"
    parent=$(dirname "$path")
    mkdir -p "$parent"
    tmp=$(mktemp "$parent/.woof-hooks-XXXXXX")
    if [ -s "$path" ]; then
      if ! jq --arg cmd "$CMD" --arg match "$MATCH" "$filter" "$path" > "$tmp"; then
        rm -f "$tmp"
        return 1
      fi
    else
      if ! printf '{}\n' | jq --arg cmd "$CMD" --arg match "$MATCH" "$filter" > "$tmp"; then
        rm -f "$tmp"
        return 1
      fi
    fi
    if [ -e "$path" ]; then
      chmod --reference="$path" "$tmp" 2>/dev/null || true
    fi
    mv "$tmp" "$path"
  }

  jq_has() {
    path="$1"
    kind="$2"
    [ -s "$path" ] || return 1
    if [ "$kind" = "nested" ]; then
      jq -e --arg match "$MATCH" '
        type == "object" and
        (.hooks? | type == "object") and
        (.hooks.SessionStart? | type == "array") and
        (.hooks.SessionStart | any(
          type == "object" and (.hooks? | type == "array") and
          (.hooks | any(type == "object" and ((.command // "") | tostring | contains($match))))
        ))
      ' "$path" >/dev/null 2>&1
    else
      jq -e --arg match "$MATCH" '
        type == "object" and
        (to_entries | any(
          (.value | type == "object") and (.value.SessionStart? | type == "array") and
          (.value.SessionStart | any(type == "object" and ((.command // "") | tostring | contains($match))))
        ))
      ' "$path" >/dev/null 2>&1
    fi
  }

  jq_validate() {
    path="$1"
    [ -s "$path" ] || return 0
    jq -e 'type == "object"' "$path" >/dev/null
  }

  handle_one() {
    name="$1"
    kind="$2"
    path="$3"
    if ! jq_validate "$path"; then
      echo "$name: error: invalid JSON object in $path" >&2
      FAILED=1
      return
    fi
    case "$ACTION" in
      status)
        if jq_has "$path" "$kind"; then
          echo "$name: installed ($path)"
        else
          echo "$name: not installed ($path)"
        fi
        ;;
      install)
        if jq_has "$path" "$kind"; then
          echo "$name: already installed ($path)"
          return
        fi
        if [ "$kind" = "nested" ]; then
          filter='
            if (.hooks != null and (.hooks | type != "object")) then error("hooks must be an object") else . end
            | if (.hooks.SessionStart != null and (.hooks.SessionStart | type != "array")) then error("hooks.SessionStart must be an array") else . end
            | .hooks = (.hooks // {})
            | .hooks.SessionStart = ((.hooks.SessionStart // []) + [{"hooks": [{"type": "command", "command": $cmd}]}])
          '
        else
          filter='
            if (.woof != null and (.woof | type != "object")) then error("woof must be an object") else . end
            | if (.woof.SessionStart != null and (.woof.SessionStart | type != "array")) then error("woof.SessionStart must be an array") else . end
            | .woof = (.woof // {})
            | .woof.SessionStart = ((.woof.SessionStart // []) + [{"type": "command", "command": $cmd}])
          '
        fi
        if jq_atomic "$path" "$filter"; then
          echo "$name: installed ($path)"
        else
          echo "$name: error: failed to update $path" >&2
          FAILED=1
        fi
        ;;
      uninstall)
        if ! jq_has "$path" "$kind"; then
          echo "$name: not installed ($path)"
          return
        fi
        if [ "$kind" = "nested" ]; then
          filter='
            .hooks.SessionStart = [
              .hooks.SessionStart[] |
              if (type == "object" and (.hooks | type == "array")) then
                .hooks |= map(select((type == "object" and ((.command // "") | tostring | contains($match))) | not))
                | select((.hooks | length) > 0)
              else . end
            ]
            | if (.hooks.SessionStart | length) == 0 then del(.hooks.SessionStart) else . end
            | if (.hooks | length) == 0 then del(.hooks) else . end
          '
        else
          filter='
            with_entries(
              if (.value | type == "object" and (.SessionStart | type == "array")) then
                .value.SessionStart |= map(select((type == "object" and ((.command // "") | tostring | contains($match))) | not))
                | if (.value.SessionStart | length) == 0 then del(.value.SessionStart) else . end
                | select((.value | length) > 0)
              else . end
            )
          '
        fi
        if jq_atomic "$path" "$filter"; then
          echo "$name: uninstalled ($path)"
        else
          echo "$name: error: failed to update $path" >&2
          FAILED=1
        fi
        ;;
    esac
  }

  FAILED=0
  MATCHED=0
  if [ "$TARGET" = "all" ] || [ "$TARGET" = "claude" ] || { [ "$TARGET" = "auto" ] && [ -d "$CLAUDE_DIR" ]; }; then
    MATCHED=1; handle_one "claude" "nested" "$CLAUDE_DIR/settings.json"
  fi
  if [ "$TARGET" = "all" ] || [ "$TARGET" = "codex" ] || { [ "$TARGET" = "auto" ] && [ -d "$CODEX_DIR" ]; }; then
    MATCHED=1; handle_one "codex" "nested" "$CODEX_DIR/hooks.json"
  fi
  if [ "$TARGET" = "all" ] || [ "$TARGET" = "agy" ] || { [ "$TARGET" = "auto" ] && agy_detected; }; then
    MATCHED=1; handle_one "agy" "agy" "$AGY_DIR/hooks.json"
  fi
  if [ "$MATCHED" -eq 0 ]; then
    echo "No Claude Code, Codex, or Antigravity directory found. Pass an explicit target: claude, codex, agy, or all." >&2
    exit 1
  fi
  [ "$FAILED" -eq 0 ] || exit 1
}

run_with_python() {
  PY="$1"
  "$PY" -c '
import json, os, sys, tempfile

action, target, cmd, match, claude_dir, codex_dir, agy_dir = sys.argv[1:8]
home = os.path.expanduser("~")
agy_custom = bool(os.environ.get("AGY_CONFIG_DIR"))

def agy_detected():
    if os.path.isdir(agy_dir):
        return True
    if agy_custom:
        return False
    return any(
        os.path.isdir(os.path.join(home, ".gemini", d))
        for d in ("antigravity", "antigravity-cli", "antigravity-ide")
    )

all_targets = [
    ("claude", "nested", os.path.join(claude_dir, "settings.json"), lambda: os.path.isdir(claude_dir)),
    ("codex", "nested", os.path.join(codex_dir, "hooks.json"), lambda: os.path.isdir(codex_dir)),
    ("agy", "agy", os.path.join(agy_dir, "hooks.json"), agy_detected),
]

if target == "auto":
    selected = [t for t in all_targets if t[3]()]
    if not selected:
        print("No Claude Code, Codex, or Antigravity directory found. Pass an explicit target: claude, codex, agy, or all.", file=sys.stderr)
        sys.exit(1)
elif target == "all":
    selected = all_targets
else:
    selected = [t for t in all_targets if t[0] == target]

def load_json(path):
    if not os.path.exists(path):
        return {}
    with open(path, "r", encoding="utf-8") as f:
        raw = f.read()
    if not raw.strip():
        return {}
    data = json.loads(raw)
    if not isinstance(data, dict):
        raise ValueError(f"{path}: root JSON value must be an object")
    return data

def write_json_atomic(path, data):
    parent = os.path.dirname(path)
    os.makedirs(parent, exist_ok=True)
    mode = os.stat(path).st_mode if os.path.exists(path) else None
    fd, tmp = tempfile.mkstemp(prefix=".woof-hooks-", dir=parent)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            json.dump(data, f, indent=2, ensure_ascii=False)
            f.write("\n")
        if mode is not None:
            os.chmod(tmp, mode)
        os.replace(tmp, path)
    except Exception:
        if os.path.exists(tmp):
            os.unlink(tmp)
        raise

def is_woof(item):
    return isinstance(item, dict) and isinstance(item.get("command"), str) and match in item["command"]

def has_nested(data):
    hooks = data.get("hooks")
    entries = hooks.get("SessionStart") if isinstance(hooks, dict) else None
    return isinstance(entries, list) and any(
        isinstance(e, dict) and isinstance(e.get("hooks"), list) and any(is_woof(h) for h in e["hooks"])
        for e in entries
    )

def install_nested(path):
    data = load_json(path)
    if has_nested(data):
        return "already installed"
    hooks = data.setdefault("hooks", {})
    if not isinstance(hooks, dict):
        raise ValueError(f"{path}: \"hooks\" must be an object")
    entries = hooks.setdefault("SessionStart", [])
    if not isinstance(entries, list):
        raise ValueError(f"{path}: \"hooks.SessionStart\" must be an array")
    entries.append({"hooks": [{"type": "command", "command": cmd}]})
    write_json_atomic(path, data)
    return "installed"

def uninstall_nested(path):
    if not os.path.exists(path):
        return "not installed"
    data = load_json(path)
    if not has_nested(data):
        return "not installed"
    hooks = data["hooks"]
    new_entries = []
    for entry in hooks["SessionStart"]:
        if isinstance(entry, dict) and isinstance(entry.get("hooks"), list):
            kept = [h for h in entry["hooks"] if not is_woof(h)]
            if kept:
                updated = dict(entry)
                updated["hooks"] = kept
                new_entries.append(updated)
        else:
            new_entries.append(entry)
    if new_entries:
        hooks["SessionStart"] = new_entries
    else:
        del hooks["SessionStart"]
    if not hooks:
        del data["hooks"]
    write_json_atomic(path, data)
    return "uninstalled"

def has_agy(data):
    return any(
        isinstance(spec, dict)
        and isinstance(spec.get("SessionStart"), list)
        and any(is_woof(h) for h in spec["SessionStart"])
        for spec in data.values()
    )

def install_agy(path):
    data = load_json(path)
    if has_agy(data):
        return "already installed"
    spec = data.setdefault("woof", {})
    if not isinstance(spec, dict):
        raise ValueError(f"{path}: \"woof\" must be an object")
    entries = spec.setdefault("SessionStart", [])
    if not isinstance(entries, list):
        raise ValueError(f"{path}: \"woof.SessionStart\" must be an array")
    entries.append({"type": "command", "command": cmd})
    write_json_atomic(path, data)
    return "installed"

def uninstall_agy(path):
    if not os.path.exists(path):
        return "not installed"
    data = load_json(path)
    if not has_agy(data):
        return "not installed"
    for key in list(data.keys()):
        spec = data[key]
        if isinstance(spec, dict) and isinstance(spec.get("SessionStart"), list):
            kept = [h for h in spec["SessionStart"] if not is_woof(h)]
            if kept:
                spec["SessionStart"] = kept
            else:
                del spec["SessionStart"]
            if not spec:
                del data[key]
    write_json_atomic(path, data)
    return "uninstalled"

ops = {
    "nested": (has_nested, install_nested, uninstall_nested),
    "agy": (has_agy, install_agy, uninstall_agy),
}

failed = False
for name, kind, path, _ in selected:
    has_fn, install_fn, uninstall_fn = ops[kind]
    try:
        if action == "status":
            state = "installed" if has_fn(load_json(path)) else "not installed"
        elif action == "install":
            state = install_fn(path)
        else:
            state = uninstall_fn(path)
        print(f"{name}: {state} ({path})")
    except Exception as exc:
        print(f"{name}: error: {exc}", file=sys.stderr)
        failed = True

if failed:
    sys.exit(1)
' "$ACTION" "$TARGET" "$CMD" "$MATCH" "$CLAUDE_DIR" "$CODEX_DIR" "$AGY_DIR"
}

if command -v jq >/dev/null 2>&1; then
  run_with_jq
elif PY=$(find_python3); then
  run_with_python "$PY"
else
  echo "jq or python3 is required to safely edit JSON hook configs" >&2
  exit 1
fi
