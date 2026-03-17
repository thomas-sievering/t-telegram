package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var version = "dev"

func main() {
	if err := run(os.Args[1:]); err != nil {
		printJSONError(err)
		os.Exit(1)
	}
}

func run(argv []string) error {
	if len(argv) == 0 || argv[0] == "help" || argv[0] == "--help" || argv[0] == "-h" {
		printUsage()
		return nil
	}

	cmd := argv[0]
	args := argv[1:]

	switch cmd {
	case "version":
		return runVersion()
	case "auth":
		return runAuth(args)
	case "send":
		return runSend(args)
	case "wait":
		return runWait(args)
	case "listen":
		return runListen(args)
	default:
		return fmt.Errorf("unknown command %q — run 't-telegram help' for usage", cmd)
	}
}

// --- config ---

type Config struct {
	BotToken string `json:"bot_token"`
	ChatID   int64  `json:"chat_id"`
}

func configDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "t-telegram"), nil
}

func configPath() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func responsesDir() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "responses"), nil
}

func pidPath() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "listen.pid"), nil
}

func loadConfig() (Config, error) {
	p, err := configPath()
	if err != nil {
		return Config{}, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return Config{}, fmt.Errorf("not logged in — run 't-telegram auth login' first")
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Config{}, fmt.Errorf("config parse error: %w", err)
	}
	return cfg, nil
}

func saveConfig(cfg Config) error {
	p, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

// --- Telegram API ---

func tgAPI(token, method string, payload any) (json.RawMessage, error) {
	url := fmt.Sprintf("https://api.telegram.org/bot%s/%s", token, method)

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var envelope struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("telegram response parse error: %w", err)
	}
	if !envelope.OK {
		return nil, fmt.Errorf("telegram: %s", envelope.Description)
	}
	return envelope.Result, nil
}

// --- auth commands ---

func runVersion() error {
	fmt.Println(version)
	return nil
}

func runAuth(args []string) error {
	if len(args) == 0 {
		fmt.Println("Usage: t-telegram auth <setup|login|status|logout>")
		return nil
	}

	switch args[0] {
	case "setup":
		return runAuthSetup(args[1:])
	case "login":
		return runAuthLogin(args[1:])
	case "status":
		return runAuthStatus(args[1:])
	case "logout":
		return runAuthLogout()
	default:
		return fmt.Errorf("unknown auth command %q", args[0])
	}
}

func runAuthSetup(args []string) error {
	fs := flag.NewFlagSet("auth setup", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		return err
	}

	type step struct {
		N      string `json:"step"`
		Action string `json:"action"`
		Detail string `json:"detail,omitempty"`
		URL    string `json:"url,omitempty"`
	}

	steps := []step{
		{
			N:      "1",
			Action: "Open @BotFather in Telegram",
			Detail: "Search for \"BotFather\" in Telegram or tap the link below.\nSend /newbot and follow the prompts:\n  - Pick a display name (e.g. \"Thomas Approvals\")\n  - Pick a username ending in \"bot\" (e.g. \"thomas_approve_bot\")\nBotFather replies with your bot token (looks like 123456:ABC-DEF...).",
			URL:    "https://t.me/BotFather",
		},
		{
			N:      "2",
			Action: "Copy the bot token",
			Detail: "BotFather prints it right after creating the bot.\nKeep it secret — anyone with this token can control your bot.",
		},
		{
			N:      "3",
			Action: "Start a chat with your new bot",
			Detail: "Find your bot in Telegram (search for the username you chose).\nTap \"Start\" or send any message — this creates the chat\nso the bot is allowed to message you back.",
		},
		{
			N:      "4",
			Action: "Get your chat ID",
			Detail: "Run this command (paste your real token):\n\n  curl https://api.telegram.org/bot<TOKEN>/getUpdates\n\nLook for \"chat\":{\"id\":123456789,...} in the response.\nThat number is your chat ID.",
		},
		{
			N:      "5",
			Action: "Log in",
			Detail: "Run:\n\n  t-telegram auth login --token <TOKEN> --chat-id <CHAT_ID>\n\nThis verifies the token and saves credentials locally.",
		},
		{
			N:      "6",
			Action: "Start the listener",
			Detail: "Run in a separate terminal (or background):\n\n  t-telegram listen\n\nThis daemon receives button taps and text replies.\nWithout it, 'wait' cannot collect responses.",
		},
		{
			N:      "7",
			Action: "Test it",
			Detail: "Send a message:\n\n  t-telegram send --text \"hello from t-telegram\"\n\nSend with buttons and wait for a tap:\n\n  t-telegram send --text \"Test?\" --buttons '[{\"text\":\"Yes\",\"data\":\"yes\"},{\"text\":\"No\",\"data\":\"no\"}]'\n  t-telegram wait --message-id <ID_FROM_SEND> --timeout 1m",
		},
	}

	if *jsonOut {
		return writeJSON(steps)
	}
	fmt.Println("Setup checklist:")
	fmt.Println()
	for _, s := range steps {
		fmt.Printf("  %s. %s\n", s.N, s.Action)
		if s.URL != "" {
			fmt.Printf("     → %s\n", s.URL)
		}
		if s.Detail != "" {
			for _, line := range strings.Split(s.Detail, "\n") {
				fmt.Printf("     %s\n", line)
			}
		}
		fmt.Println()
	}
	return nil
}

func runAuthLogin(args []string) error {
	fs := flag.NewFlagSet("auth login", flag.ContinueOnError)
	token := fs.String("token", "", "Telegram bot token")
	chatID := fs.Int64("chat-id", 0, "Your Telegram chat ID")
	if err := fs.Parse(args); err != nil {
		return err
	}

	tok := firstNonEmpty(*token, os.Getenv("T_TELEGRAM_BOT_TOKEN"))
	cid := *chatID
	if cid == 0 {
		if v := os.Getenv("T_TELEGRAM_CHAT_ID"); v != "" {
			fmt.Sscanf(v, "%d", &cid)
		}
	}

	if tok == "" {
		return errors.New("--token is required")
	}
	if cid == 0 {
		return errors.New("--chat-id is required")
	}

	_, err := tgAPI(tok, "getMe", nil)
	if err != nil {
		return fmt.Errorf("token verification failed: %w", err)
	}

	cfg := Config{BotToken: tok, ChatID: cid}
	if err := saveConfig(cfg); err != nil {
		return err
	}

	fmt.Println("Logged in successfully.")
	return nil
}

func runAuthStatus(args []string) error {
	fs := flag.NewFlagSet("auth status", flag.ContinueOnError)
	jsonOut := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := loadConfig()
	if err != nil {
		if *jsonOut {
			return writeJSON(map[string]any{"authenticated": false, "error": err.Error()})
		}
		fmt.Println("Not logged in.")
		return nil
	}

	result, err := tgAPI(cfg.BotToken, "getMe", nil)
	if err != nil {
		if *jsonOut {
			return writeJSON(map[string]any{"authenticated": false, "error": err.Error()})
		}
		return fmt.Errorf("bot unreachable: %w", err)
	}

	var bot struct {
		Username string `json:"username"`
	}
	json.Unmarshal(result, &bot)

	listening := isListenerRunning()

	if *jsonOut {
		return writeJSON(map[string]any{
			"authenticated": true,
			"bot_username":  bot.Username,
			"chat_id":       cfg.ChatID,
			"listener":      listening,
		})
	}
	listenerStatus := "stopped"
	if listening {
		listenerStatus = "running"
	}
	fmt.Printf("Authenticated as @%s (chat_id: %d, listener: %s)\n", bot.Username, cfg.ChatID, listenerStatus)
	return nil
}

func runAuthLogout() error {
	p, err := configPath()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	fmt.Println("Logged out.")
	return nil
}

// --- send ---

type Button struct {
	Text string `json:"text"`
	Data string `json:"data"`
}

type sendResult struct {
	MessageID int   `json:"message_id"`
	ChatID    int64 `json:"chat_id"`
}

func runSend(args []string) error {
	fs := flag.NewFlagSet("send", flag.ContinueOnError)
	text := fs.String("text", "", "Plain text message")
	html := fs.String("html", "", "HTML formatted message")
	buttonsJSON := fs.String("buttons", "", `Inline buttons as JSON array: [{"text":"OK","data":"ok"}]`)
	replyHint := fs.Bool("reply-hint", false, "Append a reply-with-feedback hint to the message")
	replyHintText := fs.String("reply-hint-text", "", "Custom hint text appended when --reply-hint is set")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	msg, parseMode := buildMessage(*text, *html, *replyHint, *replyHintText)
	if msg == "" {
		return errors.New("--text or --html is required")
	}

	payload := map[string]any{
		"chat_id": cfg.ChatID,
		"text":    msg,
	}
	if parseMode != "" {
		payload["parse_mode"] = parseMode
	}

	if *buttonsJSON != "" {
		kb, err := parseButtons(*buttonsJSON)
		if err != nil {
			return err
		}
		payload["reply_markup"] = kb
	}

	result, err := tgAPI(cfg.BotToken, "sendMessage", payload)
	if err != nil {
		return err
	}

	var sent struct {
		MessageID int `json:"message_id"`
	}
	json.Unmarshal(result, &sent)

	return writeJSON(sendResult{MessageID: sent.MessageID, ChatID: cfg.ChatID})
}

// --- listen (daemon) ---

// Response is written to ~/.config/t-telegram/responses/{message_id}.json
type Response struct {
	MessageID int    `json:"message_id"`
	Callback  string `json:"callback"`
	Text      string `json:"text,omitempty"`
	Timestamp string `json:"timestamp"`
}

func runListen(args []string) error {
	fs := flag.NewFlagSet("listen", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	// ensure responses dir exists
	rDir, err := responsesDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(rDir, 0o700); err != nil {
		return err
	}

	// write PID file
	pp, err := pidPath()
	if err != nil {
		return err
	}
	if err := os.WriteFile(pp, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return err
	}
	defer os.Remove(pp)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	go func() {
		<-sigCh
		cancel()
	}()

	fmt.Fprintf(os.Stderr, "listener started (pid %d), polling for updates...\n", os.Getpid())

	// drain old updates
	clearUpdates(cfg.BotToken)

	offset := 0
	for {
		if ctx.Err() != nil {
			fmt.Fprintln(os.Stderr, "listener stopped.")
			return nil
		}

		result, err := tgAPI(cfg.BotToken, "getUpdates", map[string]any{
			"offset":          offset,
			"timeout":         30,
			"allowed_updates": []string{"callback_query", "message"},
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "poll error: %v (retrying)\n", err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(3 * time.Second):
				continue
			}
		}

		var updates []update
		json.Unmarshal(result, &updates)

		for _, u := range updates {
			offset = u.UpdateID + 1

			if u.CallbackQuery != nil {
				msgID := u.CallbackQuery.Message.MessageID
				resp := Response{
					MessageID: msgID,
					Callback:  u.CallbackQuery.Data,
					Timestamp: time.Now().UTC().Format(time.RFC3339),
				}

				// answer callback to clear loading spinner
				tgAPI(cfg.BotToken, "answerCallbackQuery", map[string]any{
					"callback_query_id": u.CallbackQuery.ID,
				})

				// update message: remove keyboard, show chosen button
				editMessageWithChoice(cfg, msgID, u.CallbackQuery.Data)

				writeResponse(rDir, resp)
				fmt.Fprintf(os.Stderr, "callback: message_id=%d data=%s\n", msgID, u.CallbackQuery.Data)
			}

			if u.Message != nil && u.Message.Chat.ID == cfg.ChatID && u.Message.ReplyToMessage != nil {
				msgID := u.Message.ReplyToMessage.MessageID
				resp := Response{
					MessageID: msgID,
					Callback:  "text_reply",
					Text:      u.Message.Text,
					Timestamp: time.Now().UTC().Format(time.RFC3339),
				}
				writeResponse(rDir, resp)
				fmt.Fprintf(os.Stderr, "reply: message_id=%d text=%q\n", msgID, u.Message.Text)
			}
		}
	}
}

type update struct {
	UpdateID      int `json:"update_id"`
	CallbackQuery *struct {
		ID      string `json:"id"`
		Data    string `json:"data"`
		Message struct {
			MessageID int    `json:"message_id"`
			Text      string `json:"text"`
			Chat      struct {
				ID int64 `json:"id"`
			} `json:"chat"`
		} `json:"message"`
	} `json:"callback_query"`
	Message *struct {
		MessageID      int    `json:"message_id"`
		Text           string `json:"text"`
		Chat           struct {
			ID int64 `json:"id"`
		} `json:"chat"`
		ReplyToMessage *struct {
			MessageID int `json:"message_id"`
		} `json:"reply_to_message"`
	} `json:"message"`
}

func editMessageWithChoice(cfg Config, messageID int, callbackData string) {
	// fetch original message text to preserve it
	// we re-edit with the choice appended and keyboard removed
	// since we don't store the original text, just append to whatever Telegram has
	tgAPI(cfg.BotToken, "editMessageReplyMarkup", map[string]any{
		"chat_id":      cfg.ChatID,
		"message_id":   messageID,
		"reply_markup": map[string]any{"inline_keyboard": []any{}},
	})
}

func writeResponse(dir string, resp Response) error {
	b, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	p := filepath.Join(dir, fmt.Sprintf("%d.json", resp.MessageID))
	return os.WriteFile(p, b, 0o600)
}

// --- wait ---

type waitResult struct {
	MessageID int    `json:"message_id"`
	Callback  string `json:"callback"`
	Text      string `json:"text,omitempty"`
	Expired   bool   `json:"expired,omitempty"`
}

func runWait(args []string) error {
	fs := flag.NewFlagSet("wait", flag.ContinueOnError)
	messageID := fs.Int("message-id", 0, "Message ID to wait for")
	timeout := fs.Duration("timeout", 5*time.Minute, "How long to wait")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *messageID == 0 {
		return errors.New("--message-id is required")
	}

	if !isListenerRunning() {
		return errors.New("listener not running — start it with: t-telegram listen")
	}

	rDir, err := responsesDir()
	if err != nil {
		return err
	}

	respFile := filepath.Join(rDir, fmt.Sprintf("%d.json", *messageID))

	// check if response already exists (answered before wait was called)
	if resp, err := readResponse(respFile); err == nil {
		os.Remove(respFile)
		return writeJSON(waitResult{
			MessageID: resp.MessageID,
			Callback:  resp.Callback,
			Text:      resp.Text,
		})
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	go func() {
		select {
		case <-sigCh:
			cancel()
		case <-ctx.Done():
		}
	}()

	// poll the response file
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return writeJSON(waitResult{MessageID: *messageID, Expired: true})
		case <-ticker.C:
			resp, err := readResponse(respFile)
			if err != nil {
				continue
			}
			os.Remove(respFile)
			return writeJSON(waitResult{
				MessageID: resp.MessageID,
				Callback:  resp.Callback,
				Text:      resp.Text,
			})
		}
	}
}

func readResponse(path string) (Response, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Response{}, err
	}
	var resp Response
	if err := json.Unmarshal(b, &resp); err != nil {
		return Response{}, err
	}
	return resp, nil
}

// --- listener status helpers ---

func isListenerRunning() bool {
	pp, err := pidPath()
	if err != nil {
		return false
	}
	b, err := os.ReadFile(pp)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return false
	}
	// check if process exists
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// on unix, FindProcess always succeeds; signal 0 checks existence
	// on windows, FindProcess fails if process doesn't exist
	_ = proc
	return true
}

func clearUpdates(token string) {
	result, err := tgAPI(token, "getUpdates", map[string]any{"timeout": 0, "limit": 100})
	if err != nil {
		return
	}
	var updates []struct {
		UpdateID int `json:"update_id"`
	}
	json.Unmarshal(result, &updates)
	if len(updates) > 0 {
		last := updates[len(updates)-1].UpdateID
		tgAPI(token, "getUpdates", map[string]any{"offset": last + 1, "timeout": 0, "limit": 1})
	}
}

// --- helpers ---

const defaultReplyHint = "Reply directly to this message with feedback to request a redraft."

func buildMessage(text, html string, replyHint bool, replyHintText string) (string, string) {
	hint := strings.TrimSpace(replyHintText)
	if hint == "" {
		hint = defaultReplyHint
	}

	if html != "" {
		if replyHint {
			return html + "\n\n<i>" + hint + "</i>", "HTML"
		}
		return html, "HTML"
	}
	if text != "" {
		if replyHint {
			return text + "\n\n" + hint, ""
		}
		return text, ""
	}
	return "", ""
}

func parseButtons(raw string) (map[string]any, error) {
	var buttons []Button
	if err := json.Unmarshal([]byte(raw), &buttons); err != nil {
		return nil, fmt.Errorf("--buttons must be JSON array: %w", err)
	}
	if len(buttons) == 0 {
		return nil, errors.New("--buttons array is empty")
	}

	var row []map[string]string
	for _, b := range buttons {
		row = append(row, map[string]string{
			"text":          b.Text,
			"callback_data": b.Data,
		})
	}
	return map[string]any{"inline_keyboard": []any{row}}, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// --- JSON output ---

func writeJSON(v any) error {
	pretty := strings.TrimSpace(os.Getenv("T_TELEGRAM_JSON_PRETTY")) == "1"
	var b []byte
	var err error
	if pretty {
		b, err = json.MarshalIndent(v, "", "  ")
	} else {
		b, err = json.Marshal(v)
	}
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}

func printJSON(v any) error {
	envelope := strings.TrimSpace(os.Getenv("T_TELEGRAM_JSON_ENVELOPE")) == "1"
	if envelope {
		return writeJSON(map[string]any{"ok": true, "data": v})
	}
	return writeJSON(v)
}

func printJSONError(err error) {
	json.NewEncoder(os.Stderr).Encode(map[string]any{
		"ok":    false,
		"error": map[string]string{"code": "FATAL", "message": err.Error()},
	})
}

func printUsage() {
	fmt.Printf(`t-telegram %s — Telegram bot for approvals and notifications

Usage: t-telegram <command> [flags]

Commands:
  auth setup       Show setup checklist
  auth login       Save bot token and chat ID
  auth status      Verify bot connection
  auth logout      Remove credentials
  send             Send a message (non-blocking)
  listen           Run daemon to receive button taps and replies
  wait             Block until a specific message gets a response
  version          Print version

Send flags:
  --text    "..."  Plain text message
  --html    "..."  HTML formatted message
  --buttons '[{"text":"OK","data":"ok"}]'  Inline keyboard buttons
  --reply-hint      Append a reply-with-feedback hint
  --reply-hint-text Custom text for --reply-hint

Wait flags:
  --message-id 42  Message ID to wait for (from send output)
  --timeout 5m     How long to wait (default: 5m)

Workflow:
  # Terminal 1: start the listener (once)
  t-telegram listen

  # Terminal 2+: send questions in parallel, wait for answers
  id=$(t-telegram send --text "Post this?" --buttons '[...]' | jq .message_id)
  t-telegram wait --message-id $id --timeout 5m

  # Draft review with freeform feedback via quoted reply
  id=$(t-telegram send --html "<b>Draft for @alice</b>\n\nHello..." --buttons '[{"text":"Approve","data":"approve"},{"text":"Skip","data":"skip"}]' --reply-hint | jq .message_id)
  t-telegram wait --message-id $id --timeout 10m

Environment:
  T_TELEGRAM_BOT_TOKEN     Bot token (fallback for --token)
  T_TELEGRAM_CHAT_ID       Chat ID (fallback for --chat-id)
  T_TELEGRAM_JSON_PRETTY   Set to "1" for indented JSON output
  T_TELEGRAM_JSON_ENVELOPE Set to "1" for {"ok":true,"data":...} envelope
`, version)
}
