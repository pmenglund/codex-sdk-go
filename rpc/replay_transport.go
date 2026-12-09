package rpc

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

// TranscriptDirection describes the direction of a recorded line.
type TranscriptDirection string

const (
	// TranscriptRead marks a line received from the app-server.
	TranscriptRead TranscriptDirection = "read"
	// TranscriptWrite marks a line sent to the app-server.
	TranscriptWrite TranscriptDirection = "write"
)

// TranscriptEntry stores a single JSON-RPC line and its direction.
type TranscriptEntry struct {
	Direction TranscriptDirection `json:"direction"`
	Line      string              `json:"line"`
}

// ReplayTransport replays a transcript of line-delimited JSON-RPC payloads.
// JSON writes are compared by value (after normalization) to tolerate key ordering differences.
type ReplayTransport struct {
	mu         sync.Mutex
	cond       *sync.Cond
	transcript []TranscriptEntry
	index      int
	closed     bool
}

// NewReplayTransport creates a ReplayTransport for a transcript. It panics if
// the transcript contains an unsupported direction.
func NewReplayTransport(transcript []TranscriptEntry) *ReplayTransport {
	replay, err := NewReplayTransportChecked(transcript)
	if err != nil {
		panic(err)
	}
	return replay
}

// NewReplayTransportChecked creates a ReplayTransport after validating every
// transcript entry.
func NewReplayTransportChecked(transcript []TranscriptEntry) (*ReplayTransport, error) {
	for index, entry := range transcript {
		if entry.Direction != TranscriptRead && entry.Direction != TranscriptWrite {
			return nil, fmt.Errorf("transcript entry %d has invalid direction %q", index, entry.Direction)
		}
	}
	copyTranscript := make([]TranscriptEntry, len(transcript))
	copy(copyTranscript, transcript)
	replay := &ReplayTransport{transcript: copyTranscript}
	replay.cond = sync.NewCond(&replay.mu)
	return replay, nil
}

// ReadLine returns the next recorded read line.
func (t *ReplayTransport) ReadLine() (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	for {
		if t.closed {
			return "", io.EOF
		}
		if t.index < len(t.transcript) {
			entry := t.transcript[t.index]
			if entry.Direction == TranscriptRead {
				t.index++
				t.cond.Broadcast()
				return entry.Line, nil
			}
		}
		t.cond.Wait()
	}
}

// WriteLine validates the next recorded write line.
func (t *ReplayTransport) WriteLine(line string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	for {
		if t.closed {
			return errors.New("replay transport closed")
		}
		if t.index >= len(t.transcript) {
			return fmt.Errorf("unexpected WriteLine: no transcript entries left")
		}
		entry := t.transcript[t.index]
		if entry.Direction == TranscriptWrite {
			if entry.Line != line && !equalJSONLine(entry.Line, line) {
				return fmt.Errorf("unexpected WriteLine: got %q, want %q", line, entry.Line)
			}
			t.index++
			t.cond.Broadcast()
			return nil
		}
		t.cond.Wait()
	}
}

// Close stops the replay transport.
func (t *ReplayTransport) Close() error {
	t.mu.Lock()
	t.closed = true
	t.cond.Broadcast()
	t.mu.Unlock()
	return nil
}

// RecordTransport records all JSON-RPC traffic to a transcript.
type RecordTransport struct {
	transport  Transport
	mu         sync.Mutex
	transcript []TranscriptEntry
}

// RercordTransport is a misspelled alias for RecordTransport.
//
// Deprecated: use RecordTransport.
type RercordTransport = RecordTransport

// NewRecordTransport wraps a transport and records traffic. It panics if
// transport is nil. Use NewRecordTransportChecked when the dependency is not
// statically known.
func NewRecordTransport(transport Transport) *RecordTransport {
	recorder, err := NewRecordTransportChecked(transport)
	if err != nil {
		panic(err)
	}
	return recorder
}

// NewRecordTransportChecked wraps a validated transport and records traffic.
func NewRecordTransportChecked(transport Transport) (*RecordTransport, error) {
	if isNilInterface(transport) {
		return nil, errors.New("rpc transport is nil")
	}
	return &RecordTransport{transport: transport}, nil
}

// NewRercordTransport wraps a transport and records traffic.
//
// Deprecated: use NewRecordTransport.
//
//go:fix inline
func NewRercordTransport(transport Transport) *RecordTransport {
	return NewRecordTransport(transport)
}

// ReadLine reads from the underlying transport and records the line.
func (t *RecordTransport) ReadLine() (string, error) {
	line, err := t.transport.ReadLine()
	if line != "" {
		t.append(TranscriptEntry{Direction: TranscriptRead, Line: line})
	}
	return line, err
}

// WriteLine writes to the underlying transport and records the line.
func (t *RecordTransport) WriteLine(line string) error {
	if err := t.transport.WriteLine(line); err != nil {
		return err
	}
	t.append(TranscriptEntry{Direction: TranscriptWrite, Line: line})
	return nil
}

// Close closes the underlying transport.
func (t *RecordTransport) Close() error {
	return t.transport.Close()
}

// Transcript returns a copy of the recorded transcript.
func (t *RecordTransport) Transcript() []TranscriptEntry {
	t.mu.Lock()
	defer t.mu.Unlock()

	out := make([]TranscriptEntry, len(t.transcript))
	copy(out, t.transcript)
	return out
}

func (t *RecordTransport) append(entry TranscriptEntry) {
	t.mu.Lock()
	t.transcript = append(t.transcript, entry)
	t.mu.Unlock()
}

func equalJSONLine(expected, actual string) bool {
	expectedNorm, ok := normalizeJSONLine(expected)
	if !ok {
		return false
	}
	actualNorm, ok := normalizeJSONLine(actual)
	if !ok {
		return false
	}
	return expectedNorm == actualNorm
}

func normalizeJSONLine(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return "", false
	}
	var payload any
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return "", false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return "", false
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", false
	}
	return string(data), true
}
