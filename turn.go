package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pmenglund/codex-sdk-go/protocol"
	"github.com/pmenglund/codex-sdk-go/rpc"
)

// TurnOptions configures a turn/start request.
type TurnOptions struct {
	ClientUserMessageID string
	Cwd                 string
	// ApprovalPolicy is marshaled as JSON and sent as "approvalPolicy".
	// Prefer ApprovalPolicy* constants for simple policies.
	ApprovalPolicy any
	// SandboxPolicy is marshaled as JSON and sent as "sandboxPolicy".
	// Pass a policy object with a "type" field, e.g.
	// map[string]any{"type": "workspaceWrite", "networkAccess": true}
	// or map[string]any{"type": "readOnly"}.
	// See protocol.SandboxPolicyKind for the valid "type" values.
	// SandboxMode strings ("workspace-write") are not accepted here.
	SandboxPolicy any
	Model         string
	ServiceTier   string
	// Effort is marshaled as JSON and sent as "effort".
	// Prefer ReasoningEffort* constants for standard values.
	Effort any
	// Summary is marshaled as JSON and sent as "summary".
	Summary any
	// OutputSchema is marshaled as JSON and sent as "outputSchema".
	OutputSchema any
	// CollaborationMode is retained for source compatibility, but the current
	// app-server protocol no longer supports this option. Setting it returns an
	// error from buildTurnParams.
	//
	// Deprecated: collaboration mode is no longer supported by the app-server protocol.
	CollaborationMode any
}

// TurnResult holds the outcome of a turn. RunSummary leaves Notifications and Items nil.
type TurnResult struct {
	TurnID        string
	Status        string
	ErrorMessage  string
	Notifications []rpc.Notification
	// Items holds the raw JSON payloads for completed items.
	Items         []json.RawMessage
	FinalResponse string
	TokenUsage    *protocol.ThreadTokenUsage
	CreatedAt     *time.Time
	CompletedAt   *time.Time
}

// ErrTurnFailed identifies a terminal turn failure.
var ErrTurnFailed = errors.New("turn failed")

// TurnError describes a terminal turn failure and retains the partial result
// and complete structured wire details available at failure time.
type TurnError struct {
	Result    *TurnResult
	Method    string
	Detail    *protocol.TurnError
	WillRetry bool
	Raw       json.RawMessage
}

// Error describes the turn failure, falling back to ErrTurnFailed's message.
func (e *TurnError) Error() string {
	if e != nil && e.Detail != nil && e.Detail.Message != "" {
		return e.Detail.Message
	}
	if e != nil && e.Result != nil && e.Result.ErrorMessage != "" {
		return e.Result.ErrorMessage
	}
	if e != nil && e.Method == "error" {
		return "turn error"
	}
	return ErrTurnFailed.Error()
}

// Is allows errors.Is(err, ErrTurnFailed).
func (e *TurnError) Is(target error) bool { return target == ErrTurnFailed }

// TurnStream iterates notifications for a running turn.
// Global notifications are also emitted.
type TurnStream struct {
	iter  *rpc.NotificationIterator
	next  func(context.Context) (rpc.Notification, error)
	close func()
}

// Next returns the next notification for this turn.
func (s *TurnStream) Next(ctx context.Context) (rpc.Notification, error) {
	if s == nil {
		return rpc.Notification{}, errors.New("turn stream is not initialized")
	}
	if s.next != nil {
		return s.next(ctx)
	}
	if s.iter == nil {
		return rpc.Notification{}, errors.New("turn stream is not initialized")
	}

	return s.iter.Next(ctx)
}

// Close stops the iterator.
func (s *TurnStream) Close() {
	if s == nil {
		return
	}
	if s.close != nil {
		s.close()
		return
	}
	if s.iter == nil {
		return
	}
	s.iter.Close()
}

func updateTurnResult(result *TurnResult, note rpc.Notification, retainHistory bool) {
	if note.Method != "item/completed" && note.Method != "turn/started" && note.Method != "turn/completed" && note.Method != "turn/failed" && note.Method != "thread/tokenUsage/updated" {
		return
	}

	// A typed non-message item cannot supply a final response. In summary
	// mode, avoid copying its raw JSON, which can include large tool output.
	if note.Method == "item/completed" && !retainHistory {
		var item protocol.ThreadItem
		switch n := note.Params.(type) {
		case protocol.ItemCompletedNotification:
			item = n.Item
		case *protocol.ItemCompletedNotification:
			if n != nil {
				item = n.Item
			}
		}
		if item.IsKnown() && item.Kind() != protocol.ThreadItemKindAgentMessage {
			return
		}
	}

	payload, err := parseTurnNotification(note)
	if err != nil {
		return
	}

	if note.Method == "item/completed" && len(payload.Item) > 0 {
		if retainHistory {
			result.Items = append(result.Items, payload.Item)
		}
		if text, ok := extractTextFromItemRaw(payload.Item); ok {
			result.FinalResponse = text
		}
	}

	if note.Method == "turn/started" || note.Method == "turn/completed" || note.Method == "turn/failed" {
		if payload.Turn != nil && payload.Turn.Status != "" {
			result.Status = string(payload.Turn.Status)
		}
		if payload.Turn != nil && payload.Turn.StartedAt != nil {
			startedAt := time.Unix(*payload.Turn.StartedAt, 0)
			result.CreatedAt = &startedAt
		}
		if payload.Turn != nil && payload.Turn.CompletedAt != nil {
			completedAt := time.Unix(*payload.Turn.CompletedAt, 0)
			result.CompletedAt = &completedAt
		}
		if message := payloadErrorMessage(payload); message != "" {
			result.ErrorMessage = message
		}
		if payload.CreatedAt != nil {
			result.CreatedAt = payload.CreatedAt
		}
		if payload.CompletedAt != nil {
			result.CompletedAt = payload.CompletedAt
		}
	}

	if note.Method == "thread/tokenUsage/updated" && payload.TokenUsage != nil {
		result.TokenUsage = payload.TokenUsage
	}
}

// TurnOutcome reports whether a notification ends a turn. Completed and
// interrupted turns return (true, nil). Failures and invalid completions
// return (true, *TurnError). Other events, including retrying errors, return
// (false, nil). The error from this streaming helper has no aggregated Result.
func TurnOutcome(note rpc.Notification) (done bool, err error) {
	return turnOutcome(note, nil)
}

func turnOutcome(note rpc.Notification, result *TurnResult) (bool, error) {
	switch note.Method {
	case "turn/completed", "turn/failed", "error":
	default:
		return false, nil
	}
	payload, err := parseTurnNotification(note)
	willRetry := payload.WillRetry != nil && *payload.WillRetry
	switch note.Method {
	case "turn/completed":
		if err == nil && payload.Turn != nil && (payload.Turn.Status == protocol.TurnStatusCompleted || payload.Turn.Status == protocol.TurnStatusInterrupted) {
			return true, nil
		}
	case "error":
		if err == nil && willRetry {
			return false, nil
		}
	}
	turnErr := &TurnError{Result: result, Method: note.Method, Raw: append(json.RawMessage(nil), note.Raw...)}
	if err != nil {
		return true, turnErr
	}
	turnErr.WillRetry = willRetry
	turnErr.Detail = payload.Error
	if turnErr.Detail == nil && payload.Turn != nil {
		turnErr.Detail = payload.Turn.Error
	}
	return true, turnErr
}

func notificationTurnIDs(note rpc.Notification) (threadID, turnID string) {
	if delta, ok := note.Params.(protocol.AgentMessageDeltaNotification); ok {
		// Deltas have flat IDs. A second opening brace could introduce a
		// nested turn.id, which takes precedence in the raw routing rules.
		if bytes.Count(note.Raw, []byte{'{'}) <= 1 {
			return delta.ThreadID, delta.TurnID
		}
	}
	if len(note.Raw) == 0 {
		payload, _ := parseTurnNotification(note)
		if payload.Turn != nil && payload.Turn.ID != "" {
			return payload.ThreadID, payload.Turn.ID
		}
		return payload.ThreadID, payload.TurnID
	}
	var ids struct {
		ThreadID string `json:"threadId"`
		TurnID   string `json:"turnId"`
		Turn     struct {
			ID string `json:"id"`
		} `json:"turn"`
	}
	// A type error in one field can leave the other identifiers intact.
	// Read only the identifiers so a malformed item or turn cannot hide its scope.
	_ = note.UnmarshalParams(&ids)
	if ids.Turn.ID != "" {
		return ids.ThreadID, ids.Turn.ID
	}
	return ids.ThreadID, ids.TurnID
}

func extractTextFromItemRaw(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	decode := func(raw json.RawMessage) (string, bool) {
		var item struct {
			Type  string  `json:"type"`
			Text  string  `json:"text"`
			Phase *string `json:"phase"`
		}
		if err := json.Unmarshal(raw, &item); err != nil || item.Type != "agentMessage" || item.Text == "" {
			return "", false
		}
		if item.Phase == nil || *item.Phase == "final_answer" {
			return item.Text, true
		}
		return "", false
	}
	if text, ok := decode(raw); ok {
		return text, true
	}

	var wrapper map[string]json.RawMessage
	if err := json.Unmarshal(raw, &wrapper); err != nil || len(wrapper) != 1 {
		return "", false
	}
	for _, inner := range wrapper {
		return decode(inner)
	}
	return "", false
}

type turnNotificationPayload struct {
	ThreadID    string                     `json:"threadId,omitempty"`
	TurnID      string                     `json:"turnId,omitempty"`
	Turn        *protocol.Turn             `json:"turn,omitempty"`
	Item        json.RawMessage            `json:"item,omitempty"`
	WillRetry   *bool                      `json:"willRetry,omitempty"`
	Error       *protocol.TurnError        `json:"error,omitempty"`
	TokenUsage  *protocol.ThreadTokenUsage `json:"tokenUsage,omitempty"`
	CreatedAt   *time.Time                 `json:"createdAt,omitempty"`
	CompletedAt *time.Time                 `json:"completedAt,omitempty"`
}

func parseTurnNotification(note rpc.Notification) (turnNotificationPayload, error) {
	if note.Params != nil {
		switch value := note.Params.(type) {
		case protocol.TurnNotification:
			return turnNotificationPayload{ThreadID: value.ThreadID, Turn: value.Turn}, nil
		case *protocol.TurnNotification:
			if value != nil {
				return turnNotificationPayload{ThreadID: value.ThreadID, Turn: value.Turn}, nil
			}
		case protocol.ItemCompletedNotification:
			return turnNotificationPayload{ThreadID: value.ThreadID, TurnID: value.TurnID, Item: value.Item.RawJSON()}, nil
		case *protocol.ItemCompletedNotification:
			if value != nil {
				return turnNotificationPayload{ThreadID: value.ThreadID, TurnID: value.TurnID, Item: value.Item.RawJSON()}, nil
			}
		case protocol.ErrorNotification:
			willRetry := value.WillRetry
			detail := value.Error
			return turnNotificationPayload{ThreadID: value.ThreadID, TurnID: value.TurnID, WillRetry: &willRetry, Error: &detail}, nil
		case *protocol.ErrorNotification:
			if value != nil {
				willRetry := value.WillRetry
				detail := value.Error
				return turnNotificationPayload{ThreadID: value.ThreadID, TurnID: value.TurnID, WillRetry: &willRetry, Error: &detail}, nil
			}
		case protocol.ThreadGoalClearedNotification:
			return turnNotificationPayload{ThreadID: value.ThreadID}, nil
		case *protocol.ThreadGoalClearedNotification:
			if value != nil {
				return turnNotificationPayload{ThreadID: value.ThreadID}, nil
			}
		case protocol.ThreadGoalUpdatedNotification:
			return turnNotificationPayload{ThreadID: value.ThreadID}, nil
		case *protocol.ThreadGoalUpdatedNotification:
			if value != nil {
				return turnNotificationPayload{ThreadID: value.ThreadID}, nil
			}
		case protocol.ThreadTokenUsageUpdatedNotification:
			return turnNotificationPayload{ThreadID: value.ThreadID, TurnID: value.TurnID, TokenUsage: &value.TokenUsage}, nil
		case *protocol.ThreadTokenUsageUpdatedNotification:
			if value != nil {
				return turnNotificationPayload{ThreadID: value.ThreadID, TurnID: value.TurnID, TokenUsage: &value.TokenUsage}, nil
			}
		}
	}

	var payload turnNotificationPayload
	if len(note.Raw) == 0 {
		return payload, nil
	}
	if err := note.UnmarshalParams(&payload); err != nil {
		return payload, err
	}
	return payload, nil
}

func payloadErrorMessage(payload turnNotificationPayload) string {
	if payload.Turn != nil && payload.Turn.Error != nil && payload.Turn.Error.Message != "" {
		return payload.Turn.Error.Message
	}
	if payload.Error != nil && payload.Error.Message != "" {
		return payload.Error.Message
	}
	return ""
}

func buildTurnParams(threadID string, inputs []Input, opts *TurnOptions) (protocol.TurnStartParams, error) {
	params := protocol.TurnStartParams{
		ThreadID: threadID,
		Input:    make([]protocol.TurnStartParamsInputElem, 0, len(inputs)),
	}
	for _, input := range inputs {
		if err := input.validate(); err != nil {
			return params, fmt.Errorf("input: %w", err)
		}
		params.Input = append(params.Input, input)
	}

	if opts == nil {
		return params, nil
	}

	if opts.Cwd != "" {
		params.Cwd = stringPtr(opts.Cwd)
	}
	if opts.ClientUserMessageID != "" {
		params.ClientUserMessageID = stringPtr(opts.ClientUserMessageID)
	}
	if raw, err := normalizeJSONValue("approvalPolicy", opts.ApprovalPolicy); err != nil {
		return params, err
	} else if raw != nil {
		params.ApprovalPolicy = raw
	}
	if raw, err := normalizeJSONValue("sandboxPolicy", opts.SandboxPolicy); err != nil {
		return params, err
	} else if raw != nil {
		params.SandboxPolicy = raw
	}
	if opts.Model != "" {
		params.Model = stringPtr(opts.Model)
	}
	if opts.ServiceTier != "" {
		params.ServiceTier = stringPtr(opts.ServiceTier)
	}
	if raw, err := normalizeJSONValue("effort", opts.Effort); err != nil {
		return params, err
	} else if raw != nil {
		params.Effort = raw
	}
	if raw, err := normalizeJSONValue("summary", opts.Summary); err != nil {
		return params, err
	} else if raw != nil {
		params.Summary = raw
	}
	if raw, err := normalizeJSONValue("outputSchema", opts.OutputSchema); err != nil {
		return params, err
	} else if raw != nil {
		params.OutputSchema = raw
	}
	if opts.CollaborationMode != nil {
		if _, err := normalizeJSONValue("collaborationMode", opts.CollaborationMode); err != nil {
			return params, err
		}
		return params, errors.New("collaboration mode is no longer supported by the current app-server protocol")
	}

	return params, nil
}
