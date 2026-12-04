package protocol

import (
	"encoding/json"
	"errors"
)

type dynamicToolCallResponseWire struct {
	ContentItems      json.RawMessage `json:"contentItems,omitempty"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	ErrorMessage      json.RawMessage `json:"errorMessage,omitempty"`
	Success           *bool           `json:"success"`
}

// MarshalJSON encodes a single result and preserves explicit structured null.
func (response DynamicToolCallResponse) MarshalJSON() ([]byte, error) {
	if response.StructuredContent != nil && !json.Valid(response.StructuredContent) {
		return nil, errors.New("dynamic tool structuredContent must be valid JSON")
	}
	wire := dynamicToolCallResponseWire{
		StructuredContent: response.StructuredContent,
		Success:           &response.Success,
	}
	if response.ErrorMessage != nil {
		wire.ErrorMessage, _ = json.Marshal(*response.ErrorMessage)
	}
	if response.ContentItems != nil {
		content, err := json.Marshal(response.ContentItems)
		if err != nil {
			return nil, err
		}
		wire.ContentItems = content
	}
	if wire.ContentItems == nil && wire.StructuredContent == nil && wire.ErrorMessage == nil {
		wire.ContentItems = json.RawMessage("[]")
	}
	if err := wire.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(wire)
}

// UnmarshalJSON decodes one result shape, retaining structured JSON verbatim.
func (response *DynamicToolCallResponse) UnmarshalJSON(data []byte) error {
	var wire dynamicToolCallResponseWire
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	if err := wire.validate(); err != nil {
		return err
	}
	result := DynamicToolCallResponse{Success: *wire.Success, StructuredContent: wire.StructuredContent}
	if wire.ContentItems != nil {
		if err := json.Unmarshal(wire.ContentItems, &result.ContentItems); err != nil {
			return err
		}
		if result.ContentItems == nil {
			return errors.New("dynamic tool contentItems must be an array")
		}
	}
	if wire.ErrorMessage != nil {
		if err := json.Unmarshal(wire.ErrorMessage, &result.ErrorMessage); err != nil {
			return err
		}
		if result.ErrorMessage == nil {
			return errors.New("dynamic tool errorMessage must be a string")
		}
	}
	*response = result
	return nil
}

func (wire dynamicToolCallResponseWire) validate() error {
	if wire.Success == nil {
		return errors.New("dynamic tool result requires success")
	}
	count := 0
	for _, field := range []json.RawMessage{wire.ContentItems, wire.StructuredContent, wire.ErrorMessage} {
		if field != nil {
			count++
		}
	}
	if count != 1 {
		return errors.New("dynamic tool result requires exactly one of contentItems, structuredContent or errorMessage")
	}
	if wire.ErrorMessage != nil && *wire.Success {
		return errors.New("dynamic tool error requires success: false")
	}
	return nil
}
