package server

import (
	"encoding/json"
	"strings"
	"testing"
)

type decodedBody struct {
	Messages []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
}

func decode(t *testing.T, body []byte) decodedBody {
	t.Helper()
	var doc decodedBody
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, body)
	}
	return doc
}

func TestNormalizeToolContentMovesImageToUserMessage(t *testing.T) {
	body := []byte(`{"model":"m","messages":[
		{"role":"user","content":"hi"},
		{"role":"tool","tool_call_id":"c1","content":[
			{"type":"text","text":"line1"},
			{"type":"image_url","image_url":{"url":"data:image/png;base64,AA"}},
			{"type":"text","text":"line2"}
		]},
		{"role":"assistant","content":"ok"}
	]}`)
	out := normalizeToolContent(body)
	if string(out) == string(body) {
		t.Fatal("expected the tool message to be rewritten")
	}
	doc := decode(t, out)
	if len(doc.Messages) != 4 {
		t.Fatalf("messages = %d, want 4: %s", len(doc.Messages), out)
	}
	if doc.Messages[1].Role != "tool" || doc.Messages[2].Role != "user" || doc.Messages[3].Role != "assistant" {
		t.Fatalf("ordering wrong: %+v", doc.Messages)
	}
	var text string
	if err := json.Unmarshal(doc.Messages[1].Content, &text); err != nil {
		t.Fatalf("tool content is not a string: %s", doc.Messages[1].Content)
	}
	if !strings.Contains(text, "line1\nline2") || !strings.Contains(text, "1 image(s)") {
		t.Fatalf("tool text = %q", text)
	}
	var parts []struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		ImageURL struct {
			URL string `json:"url"`
		} `json:"image_url"`
	}
	if err := json.Unmarshal(doc.Messages[2].Content, &parts); err != nil {
		t.Fatalf("image message content: %v", err)
	}
	if len(parts) != 2 || parts[1].Type != "image_url" || parts[1].ImageURL.URL != "data:image/png;base64,AA" {
		t.Fatalf("image not preserved: %+v", parts)
	}
}

func TestNormalizeToolContentGroupsImagesAfterToolRun(t *testing.T) {
	body := []byte(`{"model":"m","messages":[
		{"role":"tool","tool_call_id":"a","content":[{"type":"image_url","image_url":{"url":"u1"}}]},
		{"role":"tool","tool_call_id":"b","content":[{"type":"text","text":"ok"},{"type":"image_url","image_url":{"url":"u2"}}]},
		{"role":"assistant","content":"done"}
	]}`)
	doc := decode(t, normalizeToolContent(body))
	if len(doc.Messages) != 4 {
		t.Fatalf("messages = %d, want 4: %+v", len(doc.Messages), doc.Messages)
	}
	if doc.Messages[0].Role != "tool" || doc.Messages[1].Role != "tool" || doc.Messages[2].Role != "user" {
		t.Fatalf("image message must follow the whole tool run: %+v", doc.Messages)
	}
	var parts []any
	_ = json.Unmarshal(doc.Messages[2].Content, &parts)
	if len(parts) != 3 {
		t.Fatalf("expected text + 2 images, got %+v", parts)
	}
}

func TestNormalizeToolContentTextOnlyArray(t *testing.T) {
	body := []byte(`{"model":"m","messages":[{"role":"tool","tool_call_id":"c","content":[{"type":"text","text":"a"},{"type":"text","text":"b"}]}]}`)
	doc := decode(t, normalizeToolContent(body))
	if len(doc.Messages) != 1 {
		t.Fatalf("text-only tool result must not add a user message: %+v", doc.Messages)
	}
	var text string
	if err := json.Unmarshal(doc.Messages[0].Content, &text); err != nil || text != "a\nb" {
		t.Fatalf("content = %q (%v)", text, err)
	}
}

func TestNormalizeToolContentConvertsBase64Source(t *testing.T) {
	body := []byte(`{"model":"m","messages":[{"role":"tool","tool_call_id":"c","content":[
		{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"QUJD"}}
	]}]}`)
	doc := decode(t, normalizeToolContent(body))
	if len(doc.Messages) != 2 || doc.Messages[1].Role != "user" {
		t.Fatalf("expected image user message: %+v", doc.Messages)
	}
	if !strings.Contains(string(doc.Messages[1].Content), "data:image/jpeg;base64,QUJD") {
		t.Fatalf("converted image missing: %s", doc.Messages[1].Content)
	}
}

func TestNormalizeToolContentLeavesHealthyBodyAlone(t *testing.T) {
	bodies := []string{
		`{"model":"m","messages":[{"role":"user","content":"hi"}]}`,
		`{"model":"m","messages":[{"role":"tool","tool_call_id":"c","content":"plain"}]}`,
		`{"model":"m","messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}]}`,
	}
	for _, body := range bodies {
		if got := string(normalizeToolContent([]byte(body))); got != body {
			t.Fatalf("body changed:\n got %s\nwant %s", got, body)
		}
	}
}

func TestNormalizeToolContentKeepsOldFields(t *testing.T) {
	body := []byte(`{"model":"m","temperature":0.3,"messages":[{"role":"tool","tool_call_id":"c","content":[{"type":"text","text":"x"}]}]}`)
	out := normalizeToolContent(body)
	if !strings.Contains(string(out), `"temperature":0.3`) || !strings.Contains(string(out), `"tool_call_id":"c"`) {
		t.Fatalf("fields lost: %s", out)
	}
}
