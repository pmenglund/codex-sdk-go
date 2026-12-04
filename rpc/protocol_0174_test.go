package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/pmenglund/codex-sdk-go/protocol"
)

func TestProtocol0174GatewayOAuthOptionalParams(t *testing.T) {
	transport := newScriptedTransport()
	client := NewClient(transport, ClientOptions{})
	defer client.Close()
	ctx := context.Background()
	provider := "gateway"
	deviceAuth := true

	transport.enqueueResult(json.RawMessage(`{"supportsDeviceAuth":true}`))
	status, err := client.AccountGatewayOAuthReadWithParams(ctx, &protocol.GatewayOAuthReadParams{ModelProvider: &provider})
	if err != nil || !status.SupportsDeviceAuth {
		t.Fatalf("gateway status = %#v, %v", status, err)
	}
	transport.enqueueResult(json.RawMessage(`{"prompt":{"loginId":"login-1","verificationUrl":"https://example.test/device","userCode":"TEST-CODE"}}`))
	login, err := client.AccountGatewayOAuthLoginWithParams(ctx, &protocol.GatewayOAuthLoginParams{
		DeviceAuth: &deviceAuth, ModelProvider: &provider,
	})
	if err != nil {
		t.Fatal(err)
	}
	prompt, err := login.DevicePrompt()
	if err != nil || prompt == nil || prompt.LoginID != "login-1" || prompt.UserCode != "TEST-CODE" {
		t.Fatalf("device prompt = %#v, %v", prompt, err)
	}
	transport.enqueueResult(json.RawMessage(`{}`))
	login, err = client.AccountGatewayOauthLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if prompt, err := login.DevicePrompt(); err != nil || prompt != nil {
		t.Fatalf("legacy browser login prompt = %#v, %v", prompt, err)
	}
	wantMethods := []string{"account/gatewayOAuth/read", "account/gatewayOAuth/login", "account/gatewayOAuth/login"}
	wantParams := []string{`{"modelProvider":"gateway"}`, `{"deviceAuth":true,"modelProvider":"gateway"}`, ""}
	requests := transport.writtenRequests()
	if len(requests) != len(wantMethods) {
		t.Fatalf("wrote %d requests", len(requests))
	}
	for i, request := range requests {
		if request.Method != wantMethods[i] || string(request.Params) != wantParams[i] {
			t.Errorf("request %d = %s %s", i, request.Method, request.Params)
		}
	}
}

func TestProtocol0174ModelProviderAndSecuritySetup(t *testing.T) {
	transport := newScriptedTransport()
	client := NewClient(transport, ClientOptions{})
	defer client.Close()
	ctx := context.Background()

	transport.enqueueResult(json.RawMessage(`{"notice":null}`))
	setup, err := client.AccountSecuritySetupRead(ctx)
	if err != nil || setup.Notice != nil {
		t.Fatalf("security setup = %#v, %v", setup, err)
	}
	transport.enqueueResult(json.RawMessage(`{"defaultProviderId":"gateway","canChangeDefault":true,"data":[]}`))
	list, err := client.ModelProviderList(ctx, protocol.ModelProviderListParams{})
	if err != nil || list.DefaultProviderID != "gateway" || !list.CanChangeDefault {
		t.Fatalf("provider list = %#v, %v", list, err)
	}
	patch, err := protocol.NewProviderSettingsPatch(json.RawMessage(`{"type":"customGateway","name":"Gateway","envKey":null}`))
	if err != nil {
		t.Fatal(err)
	}
	transport.enqueueResult(json.RawMessage(`{"provider":{"id":"gateway","name":"Gateway","settings":{"type":"customGateway","auth":{"mode":"none"}}}}`))
	if _, err := client.ModelProviderConfigWrite(ctx, protocol.ModelProviderConfigWriteParams{Settings: patch}); err != nil {
		t.Fatal(err)
	}
	transport.enqueueResult(json.RawMessage(`{}`))
	if _, err := client.ModelProviderDefaultSet(ctx, protocol.ModelProviderDefaultSetParams{ProviderID: "gateway"}); err != nil {
		t.Fatal(err)
	}
	wantMethods := []string{"account/securitySetup/read", "modelProvider/list", "modelProvider/config/write", "modelProvider/default/set"}
	wantParams := []string{"", "{}", `{"settings":{"type":"customGateway","name":"Gateway","envKey":null}}`, `{"providerId":"gateway"}`}
	requests := transport.writtenRequests()
	if len(requests) != len(wantMethods) {
		t.Fatalf("wrote %d requests", len(requests))
	}
	for i, request := range requests {
		if request.Method != wantMethods[i] || string(request.Params) != wantParams[i] {
			t.Errorf("request %d = %s %s", i, request.Method, request.Params)
		}
	}
}

func TestProtocol0174PartialThreadSearch(t *testing.T) {
	for _, id := range []string{`"search-1"`, "9007199254740993", "-9223372036854775808", "9223372036854775807"} {
		payload := json.RawMessage(`{"requestId":` + id + `,"data":[{"snippet":"match","thread":{"id":"thread"}}]}`)
		note, err := parseServerNotification("thread/search/partial", payload)
		if err != nil {
			t.Fatal(err)
		}
		partial, ok := note.Params.(protocol.ThreadSearchPartialNotification)
		if !ok || string(partial.RequestID) != id || len(partial.Data) != 1 ||
			partial.Data[0].Thread.ID != "thread" || partial.Data[0].Snippet != "match" || string(note.Raw) != string(payload) {
			t.Fatalf("partial search = %#v", note)
		}
	}
	for _, id := range []string{"null", "{}", "false", "1.5", "9223372036854775808"} {
		payload := json.RawMessage(`{"requestId":` + id + `,"data":[]}`)
		if _, err := parseServerNotification("thread/search/partial", payload); err == nil {
			t.Errorf("accepted request ID %s", id)
		}
	}
	if _, err := parseServerNotification("thread/search/partial", json.RawMessage(`{"data":[]}`)); err == nil {
		t.Error("accepted missing request ID")
	}
	if _, err := parseServerNotification("thread/search/partial", json.RawMessage(`{"requestId":"search","data":null}`)); err == nil {
		t.Error("accepted a null result page")
	}
}

func TestDispatchToolCallPreservesArgumentNumbers(t *testing.T) {
	const arguments = `{"nested":[{"value":9007199254740993}],"small":2}`
	handler := &dynamicToolReplyHandler{}
	_, err := dispatchServerRequest(context.Background(), handler, JSONRPCRequest{
		ID: NewIntRequestID(11), Method: "item/tool/call",
		Params: json.RawMessage(`{"threadId":"thread","turnId":"turn","callId":"call","tool":"lookup","arguments":` + arguments + `}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(handler.params.Arguments)
	if err != nil || string(encoded) != arguments {
		t.Fatalf("callback arguments = %s, %v; want %s", encoded, err, arguments)
	}
}

func TestProtocol0174DynamicToolCallbackReplies(t *testing.T) {
	message := "unavailable"
	tests := []struct {
		name   string
		result protocol.DynamicToolCallResponse
		want   string
	}{
		{"content", protocol.DynamicToolCallResponse{ContentItems: []protocol.DynamicToolCallOutputContentItem{}, Success: true}, `{"contentItems":[],"success":true}`},
		{"structured", protocol.DynamicToolCallResponse{StructuredContent: json.RawMessage(`{"number":9007199254740993}`), Success: true}, `{"structuredContent":{"number":9007199254740993},"success":true}`},
		{"error", protocol.DynamicToolCallResponse{ErrorMessage: &message}, `{"errorMessage":"unavailable","success":false}`},
		{"invalid", protocol.DynamicToolCallResponse{ErrorMessage: &message, Success: true}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				transport := newChannelTransport()
				handler := &dynamicToolReplyHandler{reply: test.result}
				client := NewClient(transport, ClientOptions{RequestHandler: handler})
				defer client.Close()
				transport.pushReadLine(mustJSON(JSONRPCRequest{
					ID: NewIntRequestID(11), Method: "item/tool/call",
					Params: json.RawMessage(`{"threadId":"thread","turnId":"turn","callId":"call","tool":"lookup","arguments":{},"supportedResultFormat":"structuredContent"}`),
				}))
				if test.want == "" {
					synctest.Wait()
					var marshalErr *json.MarshalerError
					if err := client.ensureOpen(); !errors.As(err, &marshalErr) {
						t.Fatalf("invalid callback reply should cause the existing terminal encoding error, got %v", err)
					}
				} else {
					writes := transport.waitForWrites(t, 1)
					want := mustJSON(JSONRPCResponse{ID: NewIntRequestID(11), Result: json.RawMessage(test.want)})
					if writes[0] != want {
						t.Fatalf("reply = %s; want %s", writes[0], want)
					}
				}
				params := handler.params
				if params.CallID != "call" || params.ThreadID != "thread" || params.TurnID != "turn" || params.Tool != "lookup" ||
					params.SupportedResultFormat == nil || *params.SupportedResultFormat != protocol.DynamicToolResultFormatStructuredContent {
					t.Fatalf("callback params = %#v", params)
				}
			})
		})
	}
}

type dynamicToolReplyHandler struct {
	UnimplementedServerRequestHandler
	params protocol.DynamicToolCallParams
	reply  protocol.DynamicToolCallResponse
}

func (handler *dynamicToolReplyHandler) ItemToolCall(_ context.Context, params protocol.DynamicToolCallParams) (*protocol.DynamicToolCallResponse, error) {
	handler.params = params
	return &handler.reply, nil
}
