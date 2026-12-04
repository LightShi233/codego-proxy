package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// normalizeToolContent makes tool-role messages acceptable to the gateway and
// keeps images visible to the model.
//
// Qoder emits a tool message's content as an array only when the tool result
// carries an image. The DeepSeek backend rejects that with
// "messages.N.tool.content.str: Input should be a valid string", failing the
// whole turn. Rewriting the array to plain text would fix the request but drop
// the image, so images are moved into a user message right after the run of
// tool results; the tool message itself keeps only its text plus a marker.
//
// Bodies with no such message are returned untouched, so healthy requests keep
// their exact bytes. The rewrite is deterministic, so later turns of the same
// conversation re-create the same message sequence and keep the prefix stable.
func normalizeToolContent(body []byte) []byte {
	if !bytes.Contains(body, []byte(`"messages"`)) || !bytes.Contains(body, []byte(`"tool"`)) {
		return body
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(body, &doc); err != nil {
		return body
	}
	rawMessages, ok := doc["messages"]
	if !ok {
		return body
	}
	var messages []map[string]json.RawMessage
	if err := json.Unmarshal(rawMessages, &messages); err != nil {
		return body
	}

	changed := false
	out := make([]map[string]json.RawMessage, 0, len(messages))
	var pendingImages []json.RawMessage

	flushImages := func() {
		if len(pendingImages) == 0 {
			return
		}
		content := make([]any, 0, len(pendingImages)+1)
		content = append(content, map[string]any{
			"type": "text",
			"text": "Images returned by tool calls:",
		})
		for _, image := range pendingImages {
			content = append(content, image)
		}
		rawContent, err := json.Marshal(content)
		if err == nil {
			out = append(out, map[string]json.RawMessage{
				"role":    json.RawMessage(`"user"`),
				"content": rawContent,
			})
			changed = true
		}
		pendingImages = nil
	}

	for _, message := range messages {
		if roleOf(message) != "tool" {
			flushImages()
			out = append(out, message)
			continue
		}
		raw, ok := message["content"]
		if !ok || len(bytes.TrimSpace(raw)) == 0 || bytes.TrimSpace(raw)[0] != '[' {
			flushImages()
			out = append(out, message)
			continue
		}
		var parts []any
		if json.Unmarshal(raw, &parts) != nil {
			flushImages()
			out = append(out, message)
			continue
		}
		text, images := splitToolParts(parts)
		if len(images) > 0 {
			if text != "" {
				text += "\n"
			}
			text += fmt.Sprintf("[%d image(s) attached in the following user message]", len(images))
		}
		joined, err := json.Marshal(text)
		if err != nil {
			flushImages()
			out = append(out, message)
			continue
		}
		message["content"] = joined
		pendingImages = append(pendingImages, images...)
		changed = true
		out = append(out, message)
	}
	flushImages()

	if !changed {
		return body
	}
	encodedMessages, err := json.Marshal(out)
	if err != nil {
		return body
	}
	doc["messages"] = encodedMessages
	result, err := json.Marshal(doc)
	if err != nil {
		return body
	}
	return result
}

func roleOf(message map[string]json.RawMessage) string {
	var role string
	_ = json.Unmarshal(message["role"], &role)
	return role
}

// splitToolParts separates the text a tool result carries from its images.
// Images keep their original OpenAI shape; an Anthropic-style base64 source is
// converted into a data URI so the OpenAI-compatible request stays valid.
func splitToolParts(parts []any) (string, []json.RawMessage) {
	var texts []string
	var images []json.RawMessage
	for _, part := range parts {
		switch value := part.(type) {
		case string:
			if value != "" {
				texts = append(texts, value)
			}
		case map[string]any:
			kind, _ := value["type"].(string)
			switch kind {
			case "image_url":
				if raw, err := json.Marshal(value); err == nil {
					images = append(images, raw)
				}
			case "image", "input_image":
				if raw, ok := imageFromSource(value); ok {
					images = append(images, raw)
				}
			default:
				if text, ok := value["text"].(string); ok && text != "" {
					texts = append(texts, text)
				}
			}
		}
	}
	return strings.Join(texts, "\n"), images
}

func imageFromSource(part map[string]any) (json.RawMessage, bool) {
	source, _ := part["source"].(map[string]any)
	if source == nil {
		if url, ok := part["image_url"].(map[string]any); ok {
			raw, err := json.Marshal(map[string]any{"type": "image_url", "image_url": url})
			return raw, err == nil
		}
		return nil, false
	}
	var url string
	switch source["type"] {
	case "base64":
		media, _ := source["media_type"].(string)
		data, _ := source["data"].(string)
		if data == "" {
			return nil, false
		}
		if media == "" {
			media = "image/png"
		}
		url = "data:" + media + ";base64," + data
	case "url":
		url, _ = source["url"].(string)
	}
	if url == "" {
		return nil, false
	}
	raw, err := json.Marshal(map[string]any{
		"type":      "image_url",
		"image_url": map[string]any{"url": url},
	})
	return raw, err == nil
}
