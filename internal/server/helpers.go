package server

import "encoding/json"

// errorBody mirrors the OpenAI error envelope clients already parse.
func errorBody(message, typ string) map[string]any {
	return map[string]any{"error": map[string]any{"message": message, "type": typ}}
}

// messagesOf pulls the messages array for session-key derivation. A body that
// fails to decode yields nil, and sessionpin.Key then falls back to a content
// hash.
func messagesOf(body []byte) []map[string]any {
	var probe struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return nil
	}
	return probe.Messages
}
