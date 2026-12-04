package protocol

import (
	"encoding/json"
	"testing"
)

func TestDynamicToolCallArgumentsPreserveNumbers(t *testing.T) {
	for _, arguments := range []string{
		`9007199254740993`,
		`{"nested":[-9007199254740993,1.234567890123456789,1e400]}`,
	} {
		var params DynamicToolCallParams
		if err := json.Unmarshal([]byte(`{"arguments":`+arguments+`}`), &params); err != nil {
			t.Errorf("decode %s: %v", arguments, err)
			continue
		}
		raw, err := json.Marshal(params.Arguments)
		if err != nil || string(raw) != arguments {
			t.Errorf("arguments = %s, %v; want %s", raw, err, arguments)
		}
	}
}

func TestDynamicToolCallResponseWireForms(t *testing.T) {
	for _, payload := range []string{
		`{"contentItems":[{"type":"inputText","text":"done"}],"success":true}`,
		`{"contentItems":[],"success":false}`,
		`{"structuredContent":{"count":9007199254740993},"success":true}`,
		`{"structuredContent":null,"success":false}`,
		`{"errorMessage":"unavailable","success":false}`,
	} {
		var response DynamicToolCallResponse
		if err := json.Unmarshal([]byte(payload), &response); err != nil {
			t.Fatalf("unmarshal %s: %v", payload, err)
		}
		reencoded, err := json.Marshal(response)
		if err != nil || string(reencoded) != payload {
			t.Errorf("round trip = %s, %v; want %s", reencoded, err, payload)
		}
	}
	legacy := SanitizedDynamicToolCallResponseJSON{Success: true}
	data, err := json.Marshal(legacy)
	if err != nil || string(data) != `{"contentItems":[],"success":true}` {
		t.Fatalf("legacy empty items = %s, %v", data, err)
	}
}

func TestDynamicToolCallResponseRejectsInvalidResult(t *testing.T) {
	for _, payload := range []string{
		`[]`,
		`{"contentItems":[]}`,
		`{"contentItems":[],"success":null}`,
		`{"contentItems":null,"success":false}`,
		`{"contentItems":{},"success":false}`,
		`{"structuredContent":null,"contentItems":[],"success":true}`,
		`{"errorMessage":"failed","success":true}`,
		`{"errorMessage":null,"success":false}`,
		`{"errorMessage":42,"success":false}`,
		`{"success":false}`,
	} {
		var response DynamicToolCallResponse
		if json.Unmarshal([]byte(payload), &response) == nil {
			t.Errorf("accepted %s", payload)
		}
	}
	message := "failed"
	for _, response := range []DynamicToolCallResponse{
		{ErrorMessage: &message, Success: true},
		{ContentItems: []DynamicToolCallOutputContentItem{}, StructuredContent: json.RawMessage("null")},
		{StructuredContent: json.RawMessage{}},
	} {
		if data, err := json.Marshal(response); err == nil {
			t.Errorf("encoded invalid result as %s", data)
		}
	}
}

func TestProtocol0174ThreadFields(t *testing.T) {
	var listing ThreadListParams
	if err := json.Unmarshal([]byte(`{"includedThreadIds":[],"currentAccountOnly":false}`), &listing); err != nil {
		t.Fatal(err)
	}
	if listing.IncludedThreadIDs == nil || len(*listing.IncludedThreadIDs) != 0 ||
		listing.CurrentAccountOnly == nil || *listing.CurrentAccountOnly {
		t.Fatalf("listing = %#v", listing)
	}
	encoded, err := json.Marshal(listing)
	if err != nil || string(encoded) != `{"currentAccountOnly":false,"includedThreadIds":[]}` {
		t.Errorf("listing = %s, %v", encoded, err)
	}

	var items ThreadItemsListParams
	payload := `{"cursor":"cursor","deferOutput":{"future":9007199254740993},"threadId":"thread"}`
	if err := json.Unmarshal([]byte(payload), &items); err != nil {
		t.Fatal(err)
	}
	encoded, err = json.Marshal(items)
	if err != nil || string(encoded) != payload {
		t.Errorf("items = %s, %v", encoded, err)
	}

	var completed ItemCompletedNotification
	if err := json.Unmarshal([]byte(`{"item":{"type":"agentMessage","id":"item","text":"done"},"contentTokenCount":0}`), &completed); err != nil {
		t.Fatal(err)
	}
	if completed.ContentTokenCount == nil || *completed.ContentTokenCount != 0 {
		t.Errorf("content token count = %v", completed.ContentTokenCount)
	}
}

func TestProtocol0174UploadedFunctionOutputAudio(t *testing.T) {
	const payload = `{"type":"input_audio","file_id":"audio-1","future":9007199254740993}`
	var item FunctionCallOutputContentItem
	if err := json.Unmarshal([]byte(payload), &item); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(item)
	if err != nil || string(encoded) != payload || item.Kind() != FunctionCallOutputContentItemKindInputAudio {
		t.Fatalf("audio output = %s, %v, %v", encoded, item.Kind(), err)
	}
	if json.Unmarshal([]byte(`{"type":"input_audio"}`), &item) == nil {
		t.Fatal("accepted an audio output without a URL or a file ID")
	}
}

func TestProtocol0174MCPResourceReadMetadata(t *testing.T) {
	const payload = `{"_meta":{"number":9007199254740993,"future":null},"environmentId":"env","server":"server","uri":"file:///example"}`
	var params MCPResourceReadParams
	if err := json.Unmarshal([]byte(payload), &params); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["_meta"]) != `{"future":null,"number":9007199254740993}` {
		t.Errorf("metadata = %s", fields["_meta"])
	}
}

func TestProtocol0174LegacyRealtimeVoice(t *testing.T) {
	var voice RealtimeVoice = RealtimeVoiceAlloy
	data, err := json.Marshal(voice)
	if err != nil || string(data) != `"alloy"` {
		t.Fatalf("legacy voice = %s, %v", data, err)
	}
}

func TestProtocol0174DecodePartialSearchPage(t *testing.T) {
	for _, id := range []string{`"search"`, "9223372036854775807"} {
		var page ThreadSearchPartialNotification
		payload := `{"data":[],"requestId":` + id + `}`
		if err := json.Unmarshal([]byte(payload), &page); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(page)
		if err != nil || string(data) != payload {
			t.Errorf("partial page = %s, %v; want %s", data, err, payload)
		}
	}
	for _, payload := range []string{
		`[]`,
		`{"data":[],"requestId":9223372036854775808}`,
		`{"data":[],"requestId":null}`,
		`{"data":null,"requestId":"search"}`,
	} {
		var page ThreadSearchPartialNotification
		if json.Unmarshal([]byte(payload), &page) == nil {
			t.Errorf("accepted malformed partial page %s", payload)
		}
	}
}

func TestProtocol0174DecodeGatewayDevicePrompt(t *testing.T) {
	response := GatewayOAuthLoginResponse{"prompt": map[string]any{
		"loginId": "login", "verificationUrl": "https://example.test/device", "userCode": "TEST-CODE",
	}}
	prompt, err := response.DevicePrompt()
	if err != nil || prompt == nil || prompt.LoginID != "login" || prompt.UserCode != "TEST-CODE" {
		t.Fatalf("device prompt = %#v, %v", prompt, err)
	}
	if prompt, err := (GatewayOAuthLoginResponse{}).DevicePrompt(); err != nil || prompt != nil {
		t.Fatalf("empty device prompt = %#v, %v", prompt, err)
	}
	for _, value := range []any{42, make(chan int)} {
		if _, err := (GatewayOAuthLoginResponse{"prompt": value}).DevicePrompt(); err == nil {
			t.Errorf("accepted prompt of type %T", value)
		}
	}
}
