package rpc

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"testing"
)

func FuzzParseMessage(f *testing.F) {
	for _, seed := range []string{
		`{"id":1,"method":"ping","params":{"ok":true}}`,
		`{"method":"ping"}`,
		`{"id":1,"result":null}`,
		`{"id":1,"error":{"code":-1,"message":"failed"}}`,
		`{"id":null,"method":"ping"}`,
		`{"result":{}}`,
		`{"id":9007199254740992,"result":{}}`,
		`{"id":9007199254740993,"result":{}}`,
		`{"id":"9007199254740993","result":{}}`,
		`{"id":-9223372036854775808,"method":"ping"}`,
		`{"id":9223372036854775807,"method":"ping"}`,
		`{"id":9223372036854775808,"method":"ping"}`,
		`{"id":1e0,"result":{}}`,
		`{"id":{},"method":"ping"}`,
		`{"id":{},"result":{}}`,
		`{"id":{},"error":{"code":-1,"message":"failed"}}`,
		`{"method":"ping","id":1,"result":null,"error":{"code":-1}}`,
		`{}`,
		`{"method":`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := parseMessage(data)
		var wire struct {
			ID     json.RawMessage     `json:"id"`
			Method string              `json:"method"`
			Result json.RawMessage     `json:"result"`
			Error  *JSONRPCErrorDetail `json:"error"`
		}
		if json.Unmarshal(data, &wire) != nil {
			if err == nil {
				t.Fatal("accepted an invalid JSON-RPC envelope")
			}
			return
		}

		var wantKind messageKind
		var gotID RequestID
		switch {
		case wire.Method != "" && wire.ID != nil:
			wantKind, gotID = messageRequest, got.request.ID
		case wire.Method != "":
			wantKind = messageNotification
		case wire.Result != nil:
			wantKind, gotID = messageResponse, got.response.ID
		case wire.Error != nil:
			wantKind, gotID = messageError, got.error.ID
		default:
			if err == nil {
				t.Fatal("accepted an unrecognized JSON-RPC message")
			}
			return
		}

		wantID, wantKey, valid := fuzzRequestID(wire.ID)
		if !valid {
			if err == nil {
				t.Fatalf("accepted invalid request ID %s", wire.ID)
			}
			return
		}
		if err != nil || got.kind != wantKind {
			t.Fatalf("parseMessage kind = %v, error = %v, want kind %v", got.kind, err, wantKind)
		}
		if wantKind == messageNotification {
			return
		}
		gotJSON, err := json.Marshal(gotID)
		if err != nil || string(gotJSON) != wantID || gotID.Key() != wantKey || gotID.IsZero() != (wantKey == "") {
			t.Fatalf("ID %s re-encoded as %s with key %q, error %v, want %s with key %q", wire.ID, gotJSON, gotID.Key(), err, wantID, wantKey)
		}
	})
}

// fuzzRequestID models the wire identity without using the production ID decoder.
func fuzzRequestID(raw json.RawMessage) (encoded, key string, valid bool) {
	var value any
	if raw != nil {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if decoder.Decode(&value) != nil {
			return "", "", false
		}
	}
	switch value := value.(type) {
	case nil:
		return "null", "", true
	case string:
		encoded, _ := json.Marshal(value)
		return string(encoded), "s:" + value, true
	case json.Number:
		number, err := value.Int64()
		if err != nil {
			return "", "", false
		}
		decimal := strconv.FormatInt(number, 10)
		return decimal, "i:" + decimal, true
	default:
		return "", "", false
	}
}

func FuzzReadLineLimited(f *testing.F) {
	f.Add([]byte("1234\n"), int64(4), uint8(2))
	f.Add([]byte("12345\n"), int64(4), uint8(2))
	f.Add([]byte("x\n"), int64(4), uint8(0))
	f.Add([]byte("x\n"), int64(0), uint8(16))
	f.Add([]byte(""), int64(4), uint8(16))
	f.Add([]byte("partial"), int64(7), uint8(16))
	f.Add([]byte("\nsecond\n"), int64(1), uint8(16))
	f.Add([]byte("é\r\nnext"), int64(3), uint8(16))
	f.Add([]byte("0123456789abcdef\nnext\n"), int64(16), uint8(16))
	f.Add([]byte("0123456789abcdef!\nnext\n"), int64(16), uint8(16))
	f.Fuzz(func(t *testing.T, data []byte, limit int64, window uint8) {
		// Use the full native int range with a corpus portable across architectures.
		maxBytes := int(min(int64(math.MaxInt), max(int64(math.MinInt), limit)))
		var reader *bufio.Reader
		if window != 0 {
			reader = bufio.NewReaderSize(bytes.NewReader(data), int(window))
		}
		line, err := ReadLineLimited(reader, maxBytes)
		if reader == nil || maxBytes <= 0 {
			if err == nil || line != "" {
				t.Fatalf("invalid reader configuration returned %q, %v", line, err)
			}
			return
		}

		want, remainder, _ := bytes.Cut(data, []byte{'\n'})
		var wantErr error
		switch {
		case len(data) == 0:
			wantErr = io.EOF
		case len(want) > maxBytes:
			wantErr = ErrMessageTooLarge
		}
		if wantErr != nil {
			if !errors.Is(err, wantErr) || line != "" {
				t.Fatalf("ReadLineLimited returned %q, %v, want empty line and %v", line, err, wantErr)
			}
			return
		}
		if err != nil || line != string(want) {
			t.Fatalf("ReadLineLimited returned %q, %v, want %q", line, err, want)
		}
		unread, err := io.ReadAll(reader)
		if err != nil || !bytes.Equal(unread, remainder) {
			t.Fatalf("unread data = %q, error = %v, want %q", unread, err, remainder)
		}
	})
}
