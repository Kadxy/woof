<p>
  <img src="./assets/icon.png" width="56" alt="woof" />
</p>

# woof

Minimal Bark push notifier CLI for humans and AI agents.

## Quick Start

### 1. Install

```bash
curl -fsSL https://raw.githubusercontent.com/Kadxy/woof/main/scripts/install.sh | sh
```

Or download prebuilt binaries from [Releases](https://github.com/Kadxy/woof/releases/latest).

### 2. Configure

```bash
mkdir -p ~/.woof
curl -fsSL https://raw.githubusercontent.com/Kadxy/woof/main/settings.example.toml -o ~/.woof/settings.toml
```

Edit `~/.woof/settings.toml` and set `bark.server` and `bark.device_key` ([`settings.example.toml`](./settings.example.toml), [`schemas/settings.schema.json`](./schemas/settings.schema.json)).

### 3. Install agent hooks

Supports Claude Code, Codex, and Antigravity (`agy`):

```bash
curl -fsSL https://raw.githubusercontent.com/Kadxy/woof/main/scripts/hooks.sh | sh -s -- install
```

Use `status` or `uninstall` to manage hooks (optional target: `claude`, `codex`, `agy`, `all`).

## Usage

```bash
woof send "Deploy done" "v1.2.0 is live"
woof send -u "Need decision" "Drop old table?"
woof send -t "Summary" --markdown "**All 42 tests passed**"
woof send "OTP" "123456" --copy 123456 --ttl 300
woof send "Hello" "World" --dry-run
woof send --help
```

Environment variables: `WOOF_DIR` (config dir, default `~/.woof`), `WOOF_DISABLED=1` (disable `session-start` hook).
