---
name: t-telegram
version: "1.0"
description: Send Telegram messages and wait for approval/decline via inline buttons. Use for any workflow that needs human confirmation before acting.
user-invocable: false
allowed-tools: Bash
---

# t-telegram Skill

Use `t-telegram.exe` when a workflow needs human approval via Telegram — post approvals, action confirmations, notifications with response.

## Mental model

Three parts: **send** (fire-and-forget), **listen** (daemon), **wait** (blocking reader).

- `send` pushes a message with optional inline buttons — returns immediately with `message_id`
- `listen` runs as a daemon, receives all button taps and text replies, writes them to disk
- `wait` blocks until a specific `message_id` gets a response

Multiple callers can `send` + `wait` in parallel. The daemon routes responses by message ID.

## Prerequisites

The listener must be running before `wait` is called:

```bash
t-telegram.exe listen   # run in a separate terminal or background
```

## Core workflows

### Send a notification (no response needed)

```bash
t-telegram.exe send --text "Deploy finished"
t-telegram.exe send --html "<b>Build passed</b> — 42 tests green"
```

### Ask for approval (parallel-safe)

```bash
# send returns immediately
id=$(t-telegram.exe send \
  --html "<b>Post to X?</b>\nNice tool, I built something similar..." \
  --buttons '[{"text":"Post","data":"approve"},{"text":"Edit","data":"edit"},{"text":"Skip","data":"skip"}]' \
  | jq .message_id)

# wait blocks until the user taps a button
result=$(t-telegram.exe wait --message-id $id --timeout 5m)
callback=$(echo "$result" | jq -r .callback)

if [ "$callback" = "approve" ]; then
  xpostctl.exe post "$draft_id"
fi
```

### Draft review with quoted reply feedback

```bash
id=$(t-telegram.exe send \
  --html "<b>Draft for @alice</b>\n\nHello Alice — here is the draft..." \
  --buttons '[{"text":"Approve","data":"approve"},{"text":"Skip","data":"skip"}]' \
  --reply-hint \
  | jq .message_id)

result=$(t-telegram.exe wait --message-id $id --timeout 10m)
callback=$(echo "$result" | jq -r .callback)

if [ "$callback" = "text_reply" ]; then
  feedback=$(echo "$result" | jq -r .text)
  # generate a new draft, send it as a NEW message, then wait on that new message_id
fi
```

### Parallel approval queue

```bash
# send 3 questions at once
id1=$(t-telegram.exe send --text "Reply to @alice?" --buttons '[{"text":"Yes","data":"yes"},{"text":"No","data":"no"}]' | jq .message_id)
id2=$(t-telegram.exe send --text "Reply to @bob?" --buttons '[{"text":"Yes","data":"yes"},{"text":"No","data":"no"}]' | jq .message_id)
id3=$(t-telegram.exe send --text "Reply to @carol?" --buttons '[{"text":"Yes","data":"yes"},{"text":"No","data":"no"}]' | jq .message_id)

# wait for each independently (in parallel subshells, or sequentially)
t-telegram.exe wait --message-id $id1 --timeout 10m
t-telegram.exe wait --message-id $id2 --timeout 10m
t-telegram.exe wait --message-id $id3 --timeout 10m
```

User answers in any order — each `wait` picks up its own response.

### Text reply (user replies to message instead of tapping button)

If user swipe-replies to the bot message instead of tapping a button:

```json
{"message_id":42,"callback":"text_reply","text":"Actually reword it to..."}
```

## When to use

- Before posting to X or LinkedIn on behalf of user
- Before any irreversible action in an automation
- To notify user of completed async work
- To collect edits or rewording from user

## Auth

```bash
t-telegram.exe auth setup    # shows step-by-step checklist
t-telegram.exe auth login --token <BOT_TOKEN> --chat-id <CHAT_ID>
t-telegram.exe auth status
```
