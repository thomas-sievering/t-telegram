package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestParseButtons(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		wantErr bool
		count   int
	}{
		{"valid", `[{"text":"OK","data":"ok"},{"text":"No","data":"no"}]`, false, 2},
		{"single", `[{"text":"Go","data":"go"}]`, false, 1},
		{"empty array", `[]`, true, 0},
		{"bad json", `not json`, true, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			kb, err := parseButtons(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			rows := kb["inline_keyboard"].([]any)
			row := rows[0].([]map[string]string)
			if len(row) != tt.count {
				t.Errorf("got %d buttons, want %d", len(row), tt.count)
			}
		})
	}
}

func TestBuildMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		text          string
		html          string
		replyHint     bool
		replyHintText string
		wantMsg       string
		wantParse     string
	}{
		{"text only", "hello", "", false, "", "hello", ""},
		{"html only", "", "<b>hi</b>", false, "", "<b>hi</b>", "HTML"},
		{"html wins", "hello", "<b>hi</b>", false, "", "<b>hi</b>", "HTML"},
		{"text with default hint", "hello", "", true, "", "hello\n\n" + defaultReplyHint, ""},
		{"html with custom hint", "", "<b>hi</b>", true, "Reply with changes", "<b>hi</b>\n\n<i>Reply with changes</i>", "HTML"},
		{"empty", "", "", false, "", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			msg, pm := buildMessage(tt.text, tt.html, tt.replyHint, tt.replyHintText)
			if msg != tt.wantMsg {
				t.Errorf("msg = %q, want %q", msg, tt.wantMsg)
			}
			if pm != tt.wantParse {
				t.Errorf("parseMode = %q, want %q", pm, tt.wantParse)
			}
		})
	}
}

func TestFirstNonEmpty(t *testing.T) {
	t.Parallel()

	if got := firstNonEmpty("", "  ", "hi"); got != "hi" {
		t.Errorf("got %q, want %q", got, "hi")
	}
	if got := firstNonEmpty("first", "second"); got != "first" {
		t.Errorf("got %q, want %q", got, "first")
	}
	if got := firstNonEmpty("", ""); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	t.Parallel()

	cfg := Config{BotToken: "123:ABC", ChatID: 42}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}

	var got Config
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.BotToken != cfg.BotToken || got.ChatID != cfg.ChatID {
		t.Errorf("got %+v, want %+v", got, cfg)
	}
}

func TestResponseRoundTrip(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	resp := Response{
		MessageID: 42,
		Callback:  "approve",
		Timestamp: "2026-03-14T20:00:00Z",
	}

	if err := writeResponse(dir, resp); err != nil {
		t.Fatal(err)
	}

	p := filepath.Join(dir, "42.json")
	got, err := readResponse(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.MessageID != 42 || got.Callback != "approve" {
		t.Errorf("got %+v, want message_id=42 callback=approve", got)
	}

	// verify file exists
	if _, err := os.Stat(p); err != nil {
		t.Errorf("response file should exist: %v", err)
	}
}

func TestResponseReadMissing(t *testing.T) {
	t.Parallel()

	_, err := readResponse(filepath.Join(t.TempDir(), "999.json"))
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}
