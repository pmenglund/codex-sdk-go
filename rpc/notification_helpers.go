package rpc

import (
	"bytes"
	"encoding/json"

	"github.com/pmenglund/codex-sdk-go/protocol"
)

// UnmarshalParams decodes the raw notification params into v.
func (n Notification) UnmarshalParams(v any) error {
	if len(n.Raw) == 0 {
		return nil
	}
	return json.Unmarshal(n.Raw, v)
}

func notificationThreadID(note Notification) (string, bool) {
	if delta, ok := note.Params.(protocol.AgentMessageDeltaNotification); ok {
		return delta.ThreadID, true
	}
	params := bytes.TrimSpace(note.Raw)
	if len(params) == 0 || params[0] != '{' {
		return "", true
	}
	// Decode the routing field independently of the method-specific payload.
	var scope struct {
		ThreadID string `json:"threadId"`
	}
	err := json.Unmarshal(params, &scope)
	return scope.ThreadID, err == nil
}
