# t-telegram

[![CI](https://github.com/thomas-sievering/t-telegram/actions/workflows/ci.yml/badge.svg)](https://github.com/thomas-sievering/t-telegram/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/go-1.23%2B-00ADD8?logo=go)](https://go.dev/)
[![Release](https://img.shields.io/github/v/release/thomas-sievering/t-telegram?display_name=tag)](https://github.com/thomas-sievering/t-telegram/releases)
[![Platforms](https://img.shields.io/badge/platforms-windows%20%7C%20linux%20%7C%20macOS-6f42c1)](#install)

Go CLI that sends Telegram messages with inline buttons and waits for human responses. Built for approval workflows — post a question, wait for a button tap or text reply.

## Quick Start

```bash
# Send a message
t-telegram send --text "Deploy to production?"

# Send with approval buttons and wait for response
id=$(t-telegram send --text "Ship it?" --buttons '[{"text":"Yes","data":"yes"},{"text":"No","data":"no"}]' | jq .message_id)
t-telegram wait --message-id $id --timeout 5m
```

## Install

### Option A: Download Binary (recommended for users)

Use the GitHub Release asset for your OS and run `t-telegram` directly.

### Option B: Build from source (dev)

```bash
go install github.com/thomas-sievering/t-telegram@latest
```

Requires Go 1.23+.

## Setup

```bash
t-telegram auth setup    # step-by-step checklist
t-telegram auth login --token <BOT_TOKEN> --chat-id <CHAT_ID>
t-telegram auth status
```

You need a Telegram bot token (from @BotFather) and your chat ID. Run `auth setup` for full instructions.

## Commands

```
t-telegram auth setup                Show setup checklist
t-telegram auth login                Save bot token and chat ID
    --token TOKEN                    Bot token
    --chat-id ID                     Your Telegram chat ID
t-telegram auth status [--json]      Verify bot connection
t-telegram auth logout               Remove credentials
t-telegram send                      Send a message (returns immediately)
    --text "..."                     Plain text message
    --html "..."                     HTML formatted message
    --buttons '[...]'                Inline keyboard buttons as JSON
    --reply-hint                     Append reply-with-feedback hint
    --reply-hint-text "..."          Custom hint text
t-telegram listen                    Run daemon to receive button taps and replies
t-telegram wait                      Block until a specific message gets a response
    --message-id 42                  Message ID to wait for (from send output)
    --timeout 5m                     How long to wait (default: 5m)
t-telegram version                   Print version
t-telegram help                      Show help
```

## How it works

Three parts: **send** (fire-and-forget), **listen** (daemon), **wait** (blocking reader).

1. `send` pushes a message with optional inline buttons — returns `message_id` as JSON
2. `listen` runs as a long-lived daemon, receives button taps and text replies, writes them to disk
3. `wait` blocks until a specific `message_id` gets a response (or times out)

The listener must be running before `wait` is called:

```bash
t-telegram listen   # run in a separate terminal or background
```

Multiple callers can `send` + `wait` in parallel. The daemon routes responses by message ID.

### Text replies

If a user swipe-replies to the bot message instead of tapping a button, the response includes the reply text:

```json
{"message_id": 42, "callback": "text_reply", "text": "Actually reword it to..."}
```

## Environment Variables

| Variable | Effect |
|----------|--------|
| `T_TELEGRAM_BOT_TOKEN` | Bot token (fallback for `--token`) |
| `T_TELEGRAM_CHAT_ID` | Chat ID (fallback for `--chat-id`) |
| `T_TELEGRAM_JSON_PRETTY=1` | Pretty-print JSON output |
| `T_TELEGRAM_JSON_ENVELOPE=1` | Wrap output in `{"ok":true,"data":...}` envelope |

## Automated Releases

This repo includes `.github/workflows/release.yml`.

On tag push (`v*`), GitHub Actions will build versioned releases. On main push, prereleases are published automatically.

- Build binaries for Windows/Linux/macOS (amd64 + arm64)
- Publish them to the GitHub Release

Publish a release:

```bash
git tag v0.1.0
git push origin v0.1.0
```

## License

[MIT](LICENSE)
