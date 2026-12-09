package consumer

import (
	"context"
	"testing"

	codex "github.com/pmenglund/codex-sdk-go"
	"github.com/pmenglund/codex-sdk-go/protocol"
	"github.com/pmenglund/codex-sdk-go/rpc"
)

type threadLister interface {
	ThreadList(context.Context, protocol.ThreadListParams) (*protocol.ThreadListResponse, error)
}

var _ threadLister = (*rpc.Client)(nil)
var _ rpc.ServerRequestHandler = codex.RejectingApprovalHandler{}

type embedded struct {
	protocol.ListMcpServerStatusParams
}

func TestConsumer(t *testing.T) {
	var e embedded
	_ = e.ListMcpServerStatusParams
	_ = protocol.SanitizedWarningNotificationJSON{}
	_ = protocol.WarningNotification{}
	// migrate rpc.NewRercordTransport
	tr := rpc.NewRercordTransport(rpc.NewReplayTransport(nil))
	if err := tr.Close(); err != nil {
		t.Fatal(err)
	}
	// migrate protocol.ClientRequestKindConfigMcpServerReload
	if protocol.ClientRequestKindConfigMcpServerReload != protocol.ClientRequestKindConfigMCPServerReload {
		t.Fatal("changed wire constant")
	}
	ctx := context.Background()
	params := protocol.MCPServerElicitationRequestParams{}
	a := codex.AutoApproveHandler{}
	r := codex.RejectingApprovalHandler{}
	h := codex.ServerRequestCallbacks{}
	// migrate codex.AutoApproveHandler.McpServerElicitationRequest
	_, err1 := a.McpServerElicitationRequest(ctx, params)
	// migrate codex.RejectingApprovalHandler.McpServerElicitationRequest
	_, err2 := r.McpServerElicitationRequest(ctx, params)
	// migrate codex.ServerRequestCallbacks.McpServerElicitationRequest
	_, err3 := h.McpServerElicitationRequest(ctx, params)
	if err1 == nil || err2 == nil || err3 == nil {
		t.Fatal("unexpected elicitation result")
	}
}

func TestForwardedCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := rpc.NewClient(rpc.NewReplayTransport(nil), rpc.ClientOptions{})
	defer c.Close()
	_ = c.AccountGatewayOauthCancel
	// migrate rpc.Client.AccountGatewayOauthCancel
	if _, err := c.AccountGatewayOauthCancel(ctx); err != context.Canceled {
		t.Fatal("lost cancellation", err)
	}
	// migrate rpc.Client.AccountGatewayOauthLogin
	_, _ = c.AccountGatewayOauthLogin(ctx)
	// migrate rpc.Client.AccountGatewayOauthLoginWithParams
	_, _ = c.AccountGatewayOauthLoginWithParams(ctx, nil)
	// migrate rpc.Client.AccountGatewayOauthRead
	_, _ = c.AccountGatewayOauthRead(ctx)
	// migrate rpc.Client.AccountGatewayOauthReadWithParams
	_, _ = c.AccountGatewayOauthReadWithParams(ctx, nil)
	// migrate rpc.Client.ConfigMcpServerReload
	_, _ = c.ConfigMcpServerReload(ctx)
	// migrate rpc.Client.McpServerOauthLogin
	_, _ = c.McpServerOauthLogin(ctx, protocol.MCPServerOAuthLoginParams{})
	// migrate rpc.Client.McpServerResourceRead
	_, _ = c.McpServerResourceRead(ctx, protocol.MCPResourceReadParams{})
	// migrate rpc.Client.McpServerToolCall
	_, _ = c.McpServerToolCall(ctx, protocol.MCPServerToolCallParams{})
	// migrate rpc.Client.McpServerStatusList
	_, _ = c.McpServerStatusList(ctx, protocol.ListMCPServerStatusParams{})
	// migrate protocol.ClientRequestKindMcpServerOauthLogin
	_ = protocol.ClientRequestKindMcpServerOauthLogin
	// migrate protocol.ClientRequestKindMcpServerResourceRead
	_ = protocol.ClientRequestKindMcpServerResourceRead
	// migrate protocol.ClientRequestKindMcpServerStatusList
	_ = protocol.ClientRequestKindMcpServerStatusList
	// migrate protocol.ClientRequestKindMcpServerToolCall
	_ = protocol.ClientRequestKindMcpServerToolCall
	// migrate protocol.GuardianApprovalReviewActionKindMcpToolCall
	_ = protocol.GuardianApprovalReviewActionKindMcpToolCall
	// migrate protocol.ServerNotificationKindItemMcpToolCallProgress
	_ = protocol.ServerNotificationKindItemMcpToolCallProgress
	// migrate protocol.ServerNotificationKindMcpServerOauthLoginCompleted
	_ = protocol.ServerNotificationKindMcpServerOauthLoginCompleted
	// migrate protocol.ServerNotificationKindMcpServerStartupStatusUpdated
	_ = protocol.ServerNotificationKindMcpServerStartupStatusUpdated
	// migrate protocol.ServerRequestKindMcpServerElicitationRequest
	_ = protocol.ServerRequestKindMcpServerElicitationRequest
	// migrate protocol.ThreadItemKindMcpToolCall
	_ = protocol.ThreadItemKindMcpToolCall
}
