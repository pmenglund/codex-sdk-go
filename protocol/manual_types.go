package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// OtelExporter preserves the mixed string/object OTEL exporter configuration.
// Stable values are "none", "statsig", "gateway", or an object keyed by "otlp-http" or
// "otlp-grpc". Raw JSON retains future exporter shapes and exact numbers.
type OtelExporter = json.RawMessage

// ReviewDeliveryDetached retains the former detached review wire value.
//
// Deprecated: Codex 0.166.x accepts only inline reviews. Start a separate thread
// and pass its ID to review/start instead.
const ReviewDeliveryDetached ReviewDelivery = "detached"

// ReviewDecisionKind identifies a legacy approval-decision variant.
type ReviewDecisionKind string

const (
	// ReviewDecisionKindApproved identifies a one-time approval.
	ReviewDecisionKindApproved ReviewDecisionKind = "approved"
	// ReviewDecisionKindApprovedExecpolicyAmendment identifies approval with a command-policy amendment.
	ReviewDecisionKindApprovedExecpolicyAmendment ReviewDecisionKind = "approved_execpolicy_amendment"
	// ReviewDecisionKindApprovedForSession identifies approval for the session.
	ReviewDecisionKindApprovedForSession ReviewDecisionKind = "approved_for_session"
	// ReviewDecisionKindApprovedMCPPolicyAmendment identifies approval with an MCP-policy amendment.
	ReviewDecisionKindApprovedMCPPolicyAmendment ReviewDecisionKind = "approved_mcp_policy_amendment"
	// ReviewDecisionKindNetworkPolicyAmendment identifies a network-policy amendment.
	ReviewDecisionKindNetworkPolicyAmendment ReviewDecisionKind = "network_policy_amendment"
	// ReviewDecisionKindDenied identifies a rejected request.
	ReviewDecisionKindDenied ReviewDecisionKind = "denied"
	// ReviewDecisionKindTimedOut identifies an approval request that timed out.
	ReviewDecisionKindTimedOut ReviewDecisionKind = "timed_out"
	// ReviewDecisionKindAbort identifies a request to abort the operation.
	ReviewDecisionKindAbort ReviewDecisionKind = "abort"
)

// ReviewDecision preserves simple, structured, and future legacy approval
// decisions. Checked constructors accept only known variants; JSON decoding
// retains well-formed future string or single-key object variants.
type ReviewDecision struct {
	raw   json.RawMessage
	kind  ReviewDecisionKind
	known bool
}

// NewReviewDecision validates and wraps a legacy approval decision.
func NewReviewDecision(value any) (ReviewDecision, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return ReviewDecision{}, err
	}
	var decision ReviewDecision
	if err := decision.decode(data, true); err != nil {
		return ReviewDecision{}, err
	}
	return decision, nil
}

// MustReviewDecision is like NewReviewDecision but panics when value is not a
// known decision. It is intended for constants and static policy configuration.
func MustReviewDecision(value any) ReviewDecision {
	decision, err := NewReviewDecision(value)
	if err != nil {
		panic(err)
	}
	return decision
}

// UnmarshalJSON decodes a decision while preserving well-formed future variants.
func (d *ReviewDecision) UnmarshalJSON(data []byte) error {
	return d.decode(data, false)
}

func (d *ReviewDecision) decode(data []byte, requireKnown bool) error {
	var simple string
	if json.Unmarshal(data, &simple) == nil {
		kind := ReviewDecisionKind(simple)
		known := isSimpleReviewDecisionKind(kind)
		if isStructuredReviewDecisionKind(kind) {
			return fmt.Errorf("review decision %q must use an object representation", simple)
		}
		if requireKnown && !known {
			return fmt.Errorf("unknown review decision %q", simple)
		}
		d.raw, d.kind, d.known = append(json.RawMessage(nil), data...), kind, known
		return nil
	}
	var structured map[string]json.RawMessage
	if err := json.Unmarshal(data, &structured); err != nil || len(structured) != 1 {
		return errors.New("review decision must be a string or single-key object")
	}
	for rawKind, body := range structured {
		kind := ReviewDecisionKind(rawKind)
		known := isStructuredReviewDecisionKind(kind)
		if isSimpleReviewDecisionKind(kind) {
			return fmt.Errorf("review decision %q must use a string representation", kind)
		}
		if requireKnown && !known {
			return fmt.Errorf("unknown review decision %q", kind)
		}
		if known {
			required := "proposed_execpolicy_amendment"
			if kind == ReviewDecisionKindNetworkPolicyAmendment {
				required = "network_policy_amendment"
			}
			var err error
			if kind == ReviewDecisionKindDenied {
				required = "rejection"
				err = requireDecisionStringField(body, required)
			} else {
				err = requireDecisionObjectField(body, required)
			}
			if err != nil {
				return fmt.Errorf("review decision %q: %w", kind, err)
			}
		}
		d.raw, d.kind, d.known = append(json.RawMessage(nil), data...), kind, known
	}
	return nil
}

func isKnownReviewDecisionKind(kind ReviewDecisionKind) bool {
	return isSimpleReviewDecisionKind(kind) || isStructuredReviewDecisionKind(kind)
}

func isSimpleReviewDecisionKind(kind ReviewDecisionKind) bool {
	switch kind {
	case ReviewDecisionKindApproved, ReviewDecisionKindApprovedForSession, ReviewDecisionKindApprovedMCPPolicyAmendment,
		ReviewDecisionKindTimedOut, ReviewDecisionKindAbort:
		return true
	default:
		return false
	}
}

func isStructuredReviewDecisionKind(kind ReviewDecisionKind) bool {
	switch kind {
	case ReviewDecisionKindApprovedExecpolicyAmendment, ReviewDecisionKindNetworkPolicyAmendment,
		ReviewDecisionKindDenied:
		return true
	default:
		return false
	}
}

// Kind returns the decoded wire variant.
func (d ReviewDecision) Kind() ReviewDecisionKind { return d.kind }

// IsKnown reports whether Kind is defined by the pinned protocol.
func (d ReviewDecision) IsKnown() bool { return d.known }

// MarshalJSON returns the original decision JSON, or null for a zero value.
func (d ReviewDecision) MarshalJSON() ([]byte, error) {
	if len(d.raw) == 0 {
		return []byte("null"), nil
	}
	return append([]byte(nil), d.raw...), nil
}

// RawJSON returns a copy of the complete legacy approval decision.
func (d ReviewDecision) RawJSON() json.RawMessage {
	return append(json.RawMessage(nil), d.raw...)
}

// CommandExecutionApprovalDecisionKind identifies a command approval variant.
type CommandExecutionApprovalDecisionKind string

const (
	// CommandExecutionApprovalDecisionKindAccept identifies a one-time approval.
	CommandExecutionApprovalDecisionKindAccept CommandExecutionApprovalDecisionKind = "accept"
	// CommandExecutionApprovalDecisionKindAcceptForSession identifies approval for the session.
	CommandExecutionApprovalDecisionKindAcceptForSession CommandExecutionApprovalDecisionKind = "acceptForSession"
	// CommandExecutionApprovalDecisionKindDecline identifies a rejected command.
	CommandExecutionApprovalDecisionKindDecline CommandExecutionApprovalDecisionKind = "decline"
	// CommandExecutionApprovalDecisionKindCancel identifies cancellation of the command.
	CommandExecutionApprovalDecisionKindCancel CommandExecutionApprovalDecisionKind = "cancel"
	// CommandExecutionApprovalDecisionKindAcceptWithExecpolicyAmendment identifies approval with a command-policy amendment.
	CommandExecutionApprovalDecisionKindAcceptWithExecpolicyAmendment CommandExecutionApprovalDecisionKind = "acceptWithExecpolicyAmendment"
	// CommandExecutionApprovalDecisionKindApplyNetworkPolicyAmendment identifies a network-policy amendment.
	CommandExecutionApprovalDecisionKindApplyNetworkPolicyAmendment CommandExecutionApprovalDecisionKind = "applyNetworkPolicyAmendment"
)

// CommandExecutionApprovalDecision preserves simple, structured, and future
// command-approval decisions. Checked constructors accept only known variants;
// JSON decoding retains well-formed future string or single-key object variants.
// Use execpolicy_amendment or network_policy_amendment in structured decisions.
// Earlier camelCase spellings are also accepted and retain their original JSON.
type CommandExecutionApprovalDecision struct {
	raw   json.RawMessage
	kind  CommandExecutionApprovalDecisionKind
	known bool
}

// NewCommandExecutionApprovalDecision validates and wraps a command approval decision.
func NewCommandExecutionApprovalDecision(value any) (CommandExecutionApprovalDecision, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return CommandExecutionApprovalDecision{}, err
	}
	var decision CommandExecutionApprovalDecision
	if err := decision.decode(data, true); err != nil {
		return CommandExecutionApprovalDecision{}, err
	}
	return decision, nil
}

// MustCommandExecutionApprovalDecision is like NewCommandExecutionApprovalDecision
// but panics when value is not a known decision. It is intended for constants
// and static policy configuration.
func MustCommandExecutionApprovalDecision(value any) CommandExecutionApprovalDecision {
	decision, err := NewCommandExecutionApprovalDecision(value)
	if err != nil {
		panic(err)
	}
	return decision
}

// UnmarshalJSON decodes a decision while preserving well-formed future variants.
func (d *CommandExecutionApprovalDecision) UnmarshalJSON(data []byte) error {
	return d.decode(data, false)
}

func (d *CommandExecutionApprovalDecision) decode(data []byte, requireKnown bool) error {
	var simple string
	if json.Unmarshal(data, &simple) == nil {
		kind := CommandExecutionApprovalDecisionKind(simple)
		known := isSimpleCommandExecutionApprovalDecisionKind(kind)
		if isStructuredCommandExecutionApprovalDecisionKind(kind) {
			return fmt.Errorf("command approval decision %q must use an object representation", simple)
		}
		if requireKnown && !known {
			return fmt.Errorf("unknown command approval decision %q", simple)
		}
		d.raw, d.kind, d.known = append(json.RawMessage(nil), data...), kind, known
		return nil
	}
	var structured map[string]json.RawMessage
	if err := json.Unmarshal(data, &structured); err != nil || len(structured) != 1 {
		return errors.New("command approval decision must be a string or single-key object")
	}
	for rawKind, body := range structured {
		kind := CommandExecutionApprovalDecisionKind(rawKind)
		known := isStructuredCommandExecutionApprovalDecisionKind(kind)
		if isSimpleCommandExecutionApprovalDecisionKind(kind) {
			return fmt.Errorf("command approval decision %q must use a string representation", kind)
		}
		if requireKnown && !known {
			return fmt.Errorf("unknown command approval decision %q", kind)
		}
		if known {
			required, legacy := "execpolicy_amendment", "execpolicyAmendment"
			if kind == CommandExecutionApprovalDecisionKindApplyNetworkPolicyAmendment {
				required, legacy = "network_policy_amendment", "networkPolicyAmendment"
			}
			if err := requireDecisionObjectField(body, required, legacy); err != nil {
				return fmt.Errorf("command approval decision %q: %w", kind, err)
			}
		}
		d.raw, d.kind, d.known = append(json.RawMessage(nil), data...), kind, known
	}
	return nil
}

func isKnownCommandExecutionApprovalDecisionKind(kind CommandExecutionApprovalDecisionKind) bool {
	return isSimpleCommandExecutionApprovalDecisionKind(kind) || isStructuredCommandExecutionApprovalDecisionKind(kind)
}

func isSimpleCommandExecutionApprovalDecisionKind(kind CommandExecutionApprovalDecisionKind) bool {
	switch kind {
	case CommandExecutionApprovalDecisionKindAccept, CommandExecutionApprovalDecisionKindAcceptForSession,
		CommandExecutionApprovalDecisionKindDecline, CommandExecutionApprovalDecisionKindCancel:
		return true
	default:
		return false
	}
}

func isStructuredCommandExecutionApprovalDecisionKind(kind CommandExecutionApprovalDecisionKind) bool {
	switch kind {
	case CommandExecutionApprovalDecisionKindAcceptWithExecpolicyAmendment,
		CommandExecutionApprovalDecisionKindApplyNetworkPolicyAmendment:
		return true
	default:
		return false
	}
}

func requireDecisionObjectField(body json.RawMessage, field string, aliases ...string) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(body, &object); err != nil {
		return errors.New("variant payload must be an object")
	}
	value := object[field]
	for _, alias := range aliases {
		if value != nil {
			break
		}
		value = object[alias]
	}
	if value == nil || string(value) == "null" {
		return fmt.Errorf("required field %q is missing", field)
	}
	return nil
}

func requireDecisionStringField(body json.RawMessage, field string) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(body, &object); err != nil {
		return errors.New("variant payload must be an object")
	}
	value, ok := object[field]
	if !ok {
		return fmt.Errorf("required field %q is missing", field)
	}
	var text string
	if err := json.Unmarshal(value, &text); err != nil || text == "" {
		return fmt.Errorf("required field %q must be a non-empty string", field)
	}
	return nil
}

// Kind returns the decoded wire variant.
func (d CommandExecutionApprovalDecision) Kind() CommandExecutionApprovalDecisionKind {
	return d.kind
}

// IsKnown reports whether Kind is defined by the pinned protocol.
func (d CommandExecutionApprovalDecision) IsKnown() bool { return d.known }

// MarshalJSON returns the original decision JSON, or null for a zero value.
func (d CommandExecutionApprovalDecision) MarshalJSON() ([]byte, error) {
	if len(d.raw) == 0 {
		return []byte("null"), nil
	}
	return append([]byte(nil), d.raw...), nil
}

// RawJSON returns a copy of the complete command approval decision.
func (d CommandExecutionApprovalDecision) RawJSON() json.RawMessage {
	return append(json.RawMessage(nil), d.raw...)
}

// FileChangeApprovalDecision is a fixed file-change approval choice.
type FileChangeApprovalDecision string

const (
	// FileChangeApprovalDecisionAccept approves the requested file changes.
	FileChangeApprovalDecisionAccept FileChangeApprovalDecision = "accept"
	// FileChangeApprovalDecisionAcceptForSession approves file changes for the session.
	FileChangeApprovalDecisionAcceptForSession FileChangeApprovalDecision = "acceptForSession"
	// FileChangeApprovalDecisionDecline rejects the requested file changes.
	FileChangeApprovalDecisionDecline FileChangeApprovalDecision = "decline"
	// FileChangeApprovalDecisionCancel cancels the file-change request.
	FileChangeApprovalDecisionCancel FileChangeApprovalDecision = "cancel"
)

// MCPServerElicitationRequestParams preserves the complete mixed elicitation
// request payload. Its variants do not share a stable discriminator.
type MCPServerElicitationRequestParams = json.RawMessage

// ThreadExtra preserves implementation-specific thread metadata.
type ThreadExtra map[string]json.RawMessage

// GitInfo describes the source-control state captured for a thread.
type GitInfo struct {
	SHA       *string `json:"sha,omitempty"`
	Branch    *string `json:"branch,omitempty"`
	OriginURL *string `json:"originUrl,omitempty"`
}

// TurnStatus describes the current state of a turn.
type TurnStatus string

const (
	// TurnStatusCompleted indicates a completed turn.
	TurnStatusCompleted TurnStatus = "completed"
	// TurnStatusInterrupted indicates an interrupted turn.
	TurnStatusInterrupted TurnStatus = "interrupted"
	// TurnStatusFailed indicates a failed turn.
	TurnStatusFailed TurnStatus = "failed"
	// TurnStatusInProgress indicates a turn that is still running.
	TurnStatusInProgress TurnStatus = "inProgress"
)

// TurnItemsView describes how much of a turn's item history is present.
type TurnItemsView string

const (
	// TurnItemsViewNotLoaded indicates that turn items have not been loaded.
	TurnItemsViewNotLoaded TurnItemsView = "notLoaded"
	// TurnItemsViewSummary identifies a summary view of turn items.
	TurnItemsViewSummary TurnItemsView = "summary"
	// TurnItemsViewFull identifies the complete turn item history.
	TurnItemsViewFull TurnItemsView = "full"
)

// Turn is the complete turn summary returned inside thread payloads.
type Turn struct {
	ID          string        `json:"id"`
	Items       []ThreadItem  `json:"items"`
	ItemsView   TurnItemsView `json:"itemsView,omitempty"`
	Status      TurnStatus    `json:"status"`
	Error       *TurnError    `json:"error,omitempty"`
	StartedAt   *int64        `json:"startedAt,omitempty"`
	CompletedAt *int64        `json:"completedAt,omitempty"`
	DurationMs  *int64        `json:"durationMs,omitempty"`
	// RootTurnID identifies the first turn in this chain of work; older history may omit it.
	RootTurnID *string `json:"rootTurnId,omitempty"`
	// ClientTurnID is the caller's opaque identifier, when available.
	ClientTurnID *string `json:"clientTurnId,omitempty"`
}

// Thread represents the complete thread summary returned by the app-server.
// Originator records the client that created it; nil means unavailable.
type Thread struct {
	ID             string       `json:"id"`
	Extra          *ThreadExtra `json:"extra,omitempty"`
	SessionID      string       `json:"sessionId"`
	ForkedFromID   *string      `json:"forkedFromId,omitempty"`
	ParentThreadID *string      `json:"parentThreadId,omitempty"`
	Preview        string       `json:"preview"`
	Ephemeral      bool         `json:"ephemeral"`
	// IsPinned is retained for source compatibility with Codex versions before
	// 0.147. Codex 0.147 replaces pinned-thread organization with sections.
	//
	// Deprecated: use Section and section-aware thread listing.
	IsPinned         bool              `json:"isPinned,omitempty"`
	HistoryMode      ThreadHistoryMode `json:"historyMode,omitempty"`
	ModelProvider    string            `json:"modelProvider"`
	Model            *string           `json:"model,omitempty"`
	ProjectID        *string           `json:"projectId"`
	ReasoningEffort  *ReasoningEffort  `json:"reasoningEffort,omitempty"`
	CreatedAt        int64             `json:"createdAt"`
	UpdatedAt        int64             `json:"updatedAt"`
	RecencyAt        *int64            `json:"recencyAt,omitempty"`
	Status           ThreadStatus      `json:"status"`
	Path             *string           `json:"path,omitempty"`
	Cwd              string            `json:"cwd"`
	CLIVersion       string            `json:"cliVersion"`
	Originator       *string           `json:"originator"`
	Source           json.RawMessage   `json:"source"`
	ThreadSource     *ThreadSource     `json:"threadSource,omitempty"`
	AgentNickname    *string           `json:"agentNickname,omitempty"`
	AgentRole        *string           `json:"agentRole,omitempty"`
	GitInfo          *GitInfo          `json:"gitInfo,omitempty"`
	Name             *string           `json:"name,omitempty"`
	Section          *ThreadSection    `json:"section,omitempty"`
	SectionEnteredAt *int64            `json:"sectionEnteredAt,omitempty"`
	Turns            []Turn            `json:"turns"`
}

// ThreadStartResponse is the response payload for thread/start.
type ThreadStartResponse struct {
	DisabledPluginIDs       []string         `json:"disabledPluginIds,omitzero"`
	ThreadID                string           `json:"threadId,omitempty"`
	Thread                  *Thread          `json:"thread"`
	Model                   string           `json:"model"`
	ModelProvider           string           `json:"modelProvider"`
	ServiceTier             *string          `json:"serviceTier,omitempty"`
	Cwd                     string           `json:"cwd"`
	RuntimeWorkspaceRoots   []string         `json:"runtimeWorkspaceRoots,omitempty"`
	InstructionSources      []string         `json:"instructionSources,omitempty"`
	ApprovalPolicy          json.RawMessage  `json:"approvalPolicy"`
	ApprovalsReviewer       json.RawMessage  `json:"approvalsReviewer"`
	Sandbox                 SandboxPolicy    `json:"sandbox"`
	ActivePermissionProfile json.RawMessage  `json:"activePermissionProfile,omitempty"`
	ReasoningEffort         *ReasoningEffort `json:"reasoningEffort,omitempty"`
	MultiAgentMode          json.RawMessage  `json:"multiAgentMode,omitempty"`
}

// ThreadResponse is the former shared lifecycle response shape.
//
// Deprecated: use the method-specific ThreadStartResponse,
// ThreadResumeResponse, or ThreadForkResponse.
type ThreadResponse = ThreadStartResponse

// ThreadResumeResponse is the response payload for thread/resume.
type ThreadResumeResponse struct {
	CollaborationMode       *CollaborationMode `json:"collaborationMode,omitempty"`
	DisabledPluginIDs       []string           `json:"disabledPluginIds,omitzero"`
	ItemsBackwardsCursor    *string            `json:"itemsBackwardsCursor,omitempty"`
	TurnsBackwardsCursor    *string            `json:"turnsBackwardsCursor,omitempty"`
	ThreadID                string             `json:"threadId,omitempty"`
	Thread                  *Thread            `json:"thread"`
	Model                   string             `json:"model"`
	ModelProvider           string             `json:"modelProvider"`
	ServiceTier             *string            `json:"serviceTier,omitempty"`
	Cwd                     string             `json:"cwd"`
	RuntimeWorkspaceRoots   []string           `json:"runtimeWorkspaceRoots,omitempty"`
	InstructionSources      []string           `json:"instructionSources,omitempty"`
	ApprovalPolicy          json.RawMessage    `json:"approvalPolicy"`
	ApprovalsReviewer       json.RawMessage    `json:"approvalsReviewer"`
	Sandbox                 SandboxPolicy      `json:"sandbox"`
	ActivePermissionProfile json.RawMessage    `json:"activePermissionProfile,omitempty"`
	ReasoningEffort         *ReasoningEffort   `json:"reasoningEffort,omitempty"`
	MultiAgentMode          json.RawMessage    `json:"multiAgentMode,omitempty"`
	InitialTurnsPage        *TurnsPage         `json:"initialTurnsPage,omitempty"`
	// ItemsRevision identifies the persisted items at resume. A nil value prevents cache reuse.
	ItemsRevision *string `json:"itemsRevision,omitempty"`
}

// ThreadForkResponse is the response payload for thread/fork.
type ThreadForkResponse struct {
	DisabledPluginIDs       []string         `json:"disabledPluginIds,omitzero"`
	ThreadID                string           `json:"threadId,omitempty"`
	Thread                  *Thread          `json:"thread"`
	Model                   string           `json:"model"`
	ModelProvider           string           `json:"modelProvider"`
	ServiceTier             *string          `json:"serviceTier,omitempty"`
	Cwd                     string           `json:"cwd"`
	RuntimeWorkspaceRoots   []string         `json:"runtimeWorkspaceRoots,omitempty"`
	InstructionSources      []string         `json:"instructionSources,omitempty"`
	ApprovalPolicy          json.RawMessage  `json:"approvalPolicy"`
	ApprovalsReviewer       json.RawMessage  `json:"approvalsReviewer"`
	Sandbox                 SandboxPolicy    `json:"sandbox"`
	ActivePermissionProfile json.RawMessage  `json:"activePermissionProfile,omitempty"`
	ReasoningEffort         *ReasoningEffort `json:"reasoningEffort,omitempty"`
	MultiAgentMode          json.RawMessage  `json:"multiAgentMode,omitempty"`
}

// TurnsPage is a typed page of turns returned while resuming a thread.
type TurnsPage struct {
	Data            []Turn  `json:"data"`
	NextCursor      *string `json:"nextCursor,omitempty"`
	BackwardsCursor *string `json:"backwardsCursor,omitempty"`
}

// ThreadListResponse is a page of persisted threads.
type ThreadListResponse struct {
	Data            []Thread `json:"data"`
	NextCursor      *string  `json:"nextCursor,omitempty"`
	BackwardsCursor *string  `json:"backwardsCursor,omitempty"`
}

// ThreadReadResponse is the response payload for thread/read.
type ThreadReadResponse struct {
	Thread Thread `json:"thread"`
}

// ThreadUnarchiveResponse is the response payload for thread/unarchive.
type ThreadUnarchiveResponse struct {
	Thread Thread `json:"thread"`
}

// TurnStartResponse is the response payload for turn/start.
type TurnStartResponse struct {
	Turn Turn `json:"turn"`
}

// ThreadListParams configures thread/list using typed sort values.
type ThreadListParams struct {
	Archived *bool   `json:"archived,omitempty"`
	Cursor   *string `json:"cursor,omitempty"`
	Cwd      any     `json:"cwd,omitempty"`
	// CurrentAccountOnly limits results to threads visible to the signed-in account.
	CurrentAccountOnly *bool `json:"currentAccountOnly,omitempty"`
	// ExcludedThreadIDs excludes up to 100 IDs before applying the page limit.
	// Send the same exclusions on each page; nil, null, and empty mean no exclusions.
	ExcludedThreadIDs *[]string `json:"excludedThreadIds,omitempty"`
	// IncludedThreadIDs restricts results before pagination. An empty list matches nothing.
	IncludedThreadIDs *[]string `json:"includedThreadIds,omitempty"`
	// IsPinned is retained for source compatibility with Codex versions before
	// 0.147. Codex 0.147 ignores this filter and uses SectionID instead.
	//
	// Deprecated: use SectionID.
	IsPinned       *bool                           `json:"-"`
	Limit          *int                            `json:"limit,omitempty"`
	ModelProviders *ThreadListParamsModelProviders `json:"modelProviders,omitempty"`
	Originators    *ThreadListParamsOriginators    `json:"originators,omitempty"`
	SearchTerm     *string                         `json:"searchTerm,omitempty"`
	// SectionID distinguishes omitted (all sections), pointer-to-nil
	// (unsectioned), and pointer-to-string (one section).
	SectionID      **string                     `json:"sectionId,omitempty"`
	SortDirection  SortDirection                `json:"sortDirection,omitempty"`
	SortKey        ThreadSortKey                `json:"sortKey,omitempty"`
	SourceKinds    *ThreadListParamsSourceKinds `json:"sourceKinds,omitempty"`
	UseStateDbOnly *bool                        `json:"useStateDbOnly,omitempty"`
}

// ThreadSection is an independently persisted thread section.
type ThreadSection struct {
	Appearance *ThreadSectionAppearance `json:"appearance,omitempty"`
	ID         string                   `json:"id"`
	Name       string                   `json:"name"`
}

// ThreadSectionUpdateParams updates a section's name and optional appearance.
type ThreadSectionUpdateParams struct {
	// Appearance distinguishes omitted (preserve), pointer-to-nil (clear), and
	// pointer-to-appearance (replace) when marshaling an update.
	Appearance **ThreadSectionAppearance `json:"appearance,omitempty"`
	Name       string                    `json:"name"`
	SectionID  string                    `json:"sectionId"`
}

// SanitizedThreadSectionUpdateParamsJSON preserves the generated spelling.
type SanitizedThreadSectionUpdateParamsJSON = ThreadSectionUpdateParams

// ThreadSectionCreateResponse contains the newly created section.
type ThreadSectionCreateResponse struct {
	Section ThreadSection `json:"section"`
}

// ThreadSectionUpdateResponse contains the updated section.
type ThreadSectionUpdateResponse struct {
	Section ThreadSection `json:"section"`
}

// ThreadSectionListResponse contains one page of sections.
type ThreadSectionListResponse struct {
	Data       []ThreadSection                                  `json:"data"`
	NextCursor SanitizedThreadSectionListResponseJSONNextCursor `json:"nextCursor,omitempty"`
}

// SanitizedThreadSectionCreateResponseJSON preserves the generated spelling.
type SanitizedThreadSectionCreateResponseJSON = ThreadSectionCreateResponse

// SanitizedThreadSectionUpdateResponseJSON preserves the generated spelling.
type SanitizedThreadSectionUpdateResponseJSON = ThreadSectionUpdateResponse

// SanitizedThreadSectionListResponseJSON preserves the generated spelling.
type SanitizedThreadSectionListResponseJSON = ThreadSectionListResponse

// SanitizedThreadSectionListResponseJSONNextCursor is an optional section cursor.
type SanitizedThreadSectionListResponseJSONNextCursor *string

// ThreadTurnsListResponse contains a page of turns and directional cursors.
type ThreadTurnsListResponse struct {
	Data            []Turn  `json:"data"`
	NextCursor      *string `json:"nextCursor,omitempty"`
	BackwardsCursor *string `json:"backwardsCursor,omitempty"`
	// ItemsRevision is an opaque revision of persisted items, when available.
	ItemsRevision *string `json:"itemsRevision,omitempty"`
}

// ThreadItemEntry associates a history item with its turn.
type ThreadItemEntry struct {
	StartedAtMs   *int64     `json:"startedAtMs,omitempty"`
	CompletedAtMs *int64     `json:"completedAtMs,omitempty"`
	Item          ThreadItem `json:"item"`
	TurnID        string     `json:"turnId"`
}

// ThreadAttachment is an independently persisted attachment associated with a thread.
type ThreadAttachment struct {
	AttachmentType string          `json:"attachmentType"`
	CreatedAt      int             `json:"createdAt"`
	ID             string          `json:"id"`
	IdentityKey    string          `json:"identityKey"`
	Payload        json.RawMessage `json:"payload"`
}

// ThreadAttachmentAddParams creates or locates an attachment on its owning thread.
type ThreadAttachmentAddParams struct {
	AttachmentType string          `json:"attachmentType"`
	IdentityKey    string          `json:"identityKey"`
	Payload        json.RawMessage `json:"payload"`
	ThreadID       string          `json:"threadId"`
}

// SanitizedThreadAttachmentAddParamsJSON preserves the generated spelling.
type SanitizedThreadAttachmentAddParamsJSON = ThreadAttachmentAddParams

// ThreadItemsListCursor preserves a string continuation cursor or an item anchor.
type ThreadItemsListCursor struct {
	raw json.RawMessage
}

// NewThreadItemsListCursor validates and wraps a string or item anchor.
func NewThreadItemsListCursor(value any) (ThreadItemsListCursor, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return ThreadItemsListCursor{}, err
	}
	var result ThreadItemsListCursor
	err = json.Unmarshal(data, &result)
	return result, err
}

// UnmarshalJSON decodes a continuation string or validates an item anchor.
func (value *ThreadItemsListCursor) UnmarshalJSON(data []byte) error {
	var cursor *string
	if json.Unmarshal(data, &cursor) == nil && cursor != nil {
		value.raw = append(json.RawMessage(nil), data...)
		return nil
	}
	var anchor ThreadItemsListAnchor
	if err := json.Unmarshal(data, &anchor); err != nil {
		return err
	}
	if anchor.Kind() == "" {
		return errors.New("item cursor must be a string or item anchor")
	}
	value.raw = append(json.RawMessage(nil), data...)
	return nil
}

// MarshalJSON returns the preserved cursor representation.
func (value ThreadItemsListCursor) MarshalJSON() ([]byte, error) {
	if len(value.raw) == 0 {
		return []byte("null"), nil
	}
	return append([]byte(nil), value.raw...), nil
}

// ThreadItemsListParams configures history pagination, preserving string cursors.
type ThreadItemsListParams struct {
	Cursor ThreadItemsListParamsCursor `json:"cursor,omitempty"`
	// CursorAnchor selects an exclusive item position instead of Cursor.
	// It requires a nonempty TurnID and cannot be combined with Cursor.
	CursorAnchor  *ThreadItemsListAnchor      `json:"-"`
	DeferOutput   *ThreadItemOutputDeferral   `json:"deferOutput,omitempty"`
	Limit         ThreadItemsListParamsLimit  `json:"limit,omitempty"`
	SortDirection *SortDirection              `json:"sortDirection,omitempty"`
	ThreadID      string                      `json:"threadId"`
	TurnID        ThreadItemsListParamsTurnID `json:"turnId,omitempty"`
}

// ThreadItemOutputDeferral preserves output selection as JSON. The stable
// schema leaves its object properties unspecified.
type ThreadItemOutputDeferral = json.RawMessage

// ThreadSearchPartialNotification carries provisional matches for a search request.
type ThreadSearchPartialNotification struct {
	Data      []ThreadSearchResult `json:"data"`
	RequestID json.RawMessage      `json:"requestId"`
}

// UnmarshalJSON reads a partial search batch with a string or signed 64-bit request ID.
func (notification *ThreadSearchPartialNotification) UnmarshalJSON(data []byte) error {
	type wire ThreadSearchPartialNotification
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if !validRequestID(decoded.RequestID) {
		return errors.New("partial thread search requires a string or signed 64-bit integer requestId")
	}
	if decoded.Data == nil {
		return errors.New("partial thread search requires a data array")
	}
	*notification = ThreadSearchPartialNotification(decoded)
	return nil
}

// ThreadSampleTextDeltaNotification carries provisional text for a sample request.
type ThreadSampleTextDeltaNotification struct {
	Delta     string          `json:"delta"`
	RequestID json.RawMessage `json:"requestId"`
}

// UnmarshalJSON reads provisional text and preserves the original string or int64 request ID.
func (notification *ThreadSampleTextDeltaNotification) UnmarshalJSON(data []byte) error {
	var wire struct {
		Delta     *string         `json:"delta"`
		RequestID json.RawMessage `json:"requestId"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	if wire.Delta == nil || !validRequestID(wire.RequestID) {
		return errors.New("sample text delta requires delta text and a string or signed 64-bit integer requestId")
	}
	*notification = ThreadSampleTextDeltaNotification{Delta: *wire.Delta, RequestID: wire.RequestID}
	return nil
}

func validRequestID(raw json.RawMessage) bool {
	var text *string
	if json.Unmarshal(raw, &text) == nil && text != nil {
		return true
	}
	var number *int64
	return json.Unmarshal(raw, &number) == nil && number != nil
}

// ThreadSearchResult describes a thread and the matching text excerpt.
type ThreadSearchResult struct {
	Snippet string `json:"snippet"`
	Thread  Thread `json:"thread"`
}

// ThreadItemsListParamsCursor retains the former string cursor type.
type ThreadItemsListParamsCursor *string

// SanitizedThreadItemsListParamsJSON preserves the generated spelling.
type SanitizedThreadItemsListParamsJSON = ThreadItemsListParams

// SanitizedThreadItemsListParamsJSONLimit preserves the former limit spelling.
type SanitizedThreadItemsListParamsJSONLimit = ThreadItemsListParamsLimit

// SanitizedThreadItemsListParamsJSONTurnID preserves the former turn-ID spelling.
type SanitizedThreadItemsListParamsJSONTurnID = ThreadItemsListParamsTurnID

// SanitizedThreadItemsListParamsJSONCursor retains the former string cursor type.
type SanitizedThreadItemsListParamsJSONCursor = ThreadItemsListParamsCursor

type threadItemsListWire struct {
	Cursor        json.RawMessage             `json:"cursor,omitempty"`
	DeferOutput   *ThreadItemOutputDeferral   `json:"deferOutput,omitempty"`
	Limit         ThreadItemsListParamsLimit  `json:"limit,omitempty"`
	SortDirection *SortDirection              `json:"sortDirection,omitempty"`
	ThreadID      string                      `json:"threadId"`
	TurnID        ThreadItemsListParamsTurnID `json:"turnId,omitempty"`
}

// MarshalJSON writes one cursor representation and validates anchor preconditions.
func (value ThreadItemsListParams) MarshalJSON() ([]byte, error) {
	wire := threadItemsListWire{DeferOutput: value.DeferOutput, Limit: value.Limit, SortDirection: value.SortDirection, ThreadID: value.ThreadID, TurnID: value.TurnID}
	if value.CursorAnchor != nil {
		if value.Cursor != nil || value.TurnID == nil || *value.TurnID == "" || value.CursorAnchor.Kind() == "" {
			return nil, errors.New("item anchor requires a nonempty turnId and no string cursor")
		}
		data, err := json.Marshal(value.CursorAnchor)
		if err != nil {
			return nil, err
		}
		wire.Cursor = data
	} else if value.Cursor != nil {
		data, err := json.Marshal(value.Cursor)
		if err != nil {
			return nil, err
		}
		wire.Cursor = data
	}
	return json.Marshal(wire)
}

// UnmarshalJSON decodes either cursor representation without losing its shape.
func (value *ThreadItemsListParams) UnmarshalJSON(data []byte) error {
	var wire threadItemsListWire
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	result := ThreadItemsListParams{DeferOutput: wire.DeferOutput, Limit: wire.Limit, SortDirection: wire.SortDirection, ThreadID: wire.ThreadID, TurnID: wire.TurnID}
	if len(wire.Cursor) > 0 && string(wire.Cursor) != "null" {
		var cursor ThreadItemsListCursor
		if err := json.Unmarshal(wire.Cursor, &cursor); err != nil {
			return err
		}
		var text string
		if json.Unmarshal(wire.Cursor, &text) == nil {
			result.Cursor = &text
		} else {
			var anchor ThreadItemsListAnchor
			if err := json.Unmarshal(wire.Cursor, &anchor); err != nil {
				return err
			}
			result.CursorAnchor = &anchor
		}
	}
	if _, err := result.MarshalJSON(); err != nil {
		return err
	}
	*value = result
	return nil
}

// ToolExposureSurface identifies a model-facing tool surface.
type ToolExposureSurface string

const (
	// ToolExposureSurfaceCodeMode exposes a tool to Code Mode scripts.
	ToolExposureSurfaceCodeMode ToolExposureSurface = "code_mode"
	// ToolExposureSurfaceDeferred exposes a tool through tool search.
	ToolExposureSurfaceDeferred ToolExposureSurface = "deferred"
	// ToolExposureSurfaceDirect exposes a tool in the initial model tool list.
	ToolExposureSurfaceDirect ToolExposureSurface = "direct"
)

// ThreadItemsListResponse contains a page of items and directional cursors.
type ThreadItemsListResponse struct {
	Data            []ThreadItemEntry `json:"data"`
	NextCursor      *string           `json:"nextCursor,omitempty"`
	BackwardsCursor *string           `json:"backwardsCursor,omitempty"`
}

// Nullable_GetAccountTokenUsageParams represents omitted account usage filters.
type Nullable_GetAccountTokenUsageParams = *GetAccountTokenUsageParams

// Nullable_GetAccountRateLimitsParams represents omitted account usage capabilities.
type Nullable_GetAccountRateLimitsParams = *GetAccountRateLimitsParams

// Nullable_GatewayOAuthLoginParams represents optional gateway login parameters.
type Nullable_GatewayOAuthLoginParams = *GatewayOAuthLoginParams

// Nullable_GatewayOAuthReadParams represents optional gateway status filters.
type Nullable_GatewayOAuthReadParams = *GatewayOAuthReadParams

// GatewayOAuthLoginResponse retains the response map and provides DevicePrompt
// for callers that request device authorization.
type GatewayOAuthLoginResponse = SanitizedGatewayOAuthLoginResponseJSON

// SanitizedGatewayOAuthLoginResponseJSON retains the former generated login response map.
//
// Deprecated: use GatewayOAuthLoginResponse.
type SanitizedGatewayOAuthLoginResponseJSON map[string]any

// DevicePrompt decodes the optional device authorization prompt.
func (response SanitizedGatewayOAuthLoginResponseJSON) DevicePrompt() (*GatewayOAuthPrompt, error) {
	raw, err := json.Marshal(response["prompt"])
	if err != nil {
		return nil, err
	}
	var prompt *GatewayOAuthPrompt
	if err := json.Unmarshal(raw, &prompt); err != nil {
		return nil, err
	}
	return prompt, nil
}

// ModelAccessPrograms contains the access options reported for an individual model.
type ModelAccessPrograms struct {
	Cyber                []CyberAccessProgram  `json:"cyber"`
	DaybreakAvailability *DaybreakAvailability `json:"daybreakAvailability,omitempty"`
}

// ModelProviderListParams is the empty argument object for modelProvider/list.
type ModelProviderListParams struct{}

// SanitizedModelProviderListParamsJSON is the standalone schema spelling.
type SanitizedModelProviderListParamsJSON = ModelProviderListParams

// MCPResourceReadParamsMeta holds arbitrary MCP metadata without changing JSON numbers.
type MCPResourceReadParamsMeta map[string]json.RawMessage

// SanitizedMCPResourceReadParamsJSONMeta is the standalone schema spelling.
type SanitizedMCPResourceReadParamsJSONMeta = MCPResourceReadParamsMeta

// UnmarshalJSON decodes dynamic tool arguments with json.Number for numeric
// values, including numbers nested in objects and arrays.
func (params *DynamicToolCallParams) UnmarshalJSON(data []byte) error {
	type wireParams DynamicToolCallParams
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode((*wireParams)(params))
}

// DynamicToolCallResponse returns content items, structured JSON, or an error
// message from a dynamic tool callback. Use one result field per reply.
type DynamicToolCallResponse struct {
	ContentItems      []DynamicToolCallOutputContentItem `json:"contentItems,omitempty"`
	StructuredContent json.RawMessage                    `json:"structuredContent,omitempty"`
	ErrorMessage      *string                            `json:"errorMessage,omitempty"`
	Success           bool                               `json:"success"`
}

// DynamicToolCallResult is the result schema used by current Codex releases.
type DynamicToolCallResult = DynamicToolCallResponse

// SanitizedDynamicToolCallResponseJSON retains the former generated name.
//
// Deprecated: use DynamicToolCallResponse.
type SanitizedDynamicToolCallResponseJSON = DynamicToolCallResponse

// AttestationGenerateParams preserves the original server-request parameter alias.
type AttestationGenerateParams = SanitizedAttestationGenerateParamsJSON

// ChatgptAuthTokensRefreshParams preserves the original server-request parameter alias.
type ChatgptAuthTokensRefreshParams = SanitizedChatgptAuthTokensRefreshParamsJSON

// ThreadRevertResponse contains the updated thread and history cursors.
type ThreadRevertResponse struct {
	Thread               Thread  `json:"thread"`
	ItemsBackwardsCursor *string `json:"itemsBackwardsCursor,omitempty"`
	TurnsBackwardsCursor *string `json:"turnsBackwardsCursor,omitempty"`
}

// ThreadMetadataUpdateParams updates supported thread metadata.
type ThreadMetadataUpdateParams struct {
	GitInfo *ThreadMetadataGitInfoUpdateParams `json:"gitInfo,omitempty"`
	// IsPinned is retained for source compatibility with Codex versions before
	// 0.147. It is not sent to Codex 0.147, which uses thread sections.
	//
	// Deprecated: use thread/section/move.
	IsPinned ThreadMetadataUpdateParamsIsPinned `json:"-"`
	ThreadID string                             `json:"threadId"`
}

// SanitizedThreadMetadataUpdateParamsJSON preserves the former sanitized
// generated spelling while keeping the removed pin field off the 0.147 wire.
type SanitizedThreadMetadataUpdateParamsJSON struct {
	GitInfo *ThreadMetadataGitInfoUpdateParams `json:"gitInfo,omitempty"`
	// IsPinned is retained for source compatibility with Codex versions before
	// 0.147. It is not sent to Codex 0.147, which uses thread sections.
	//
	// Deprecated: use thread/section/move.
	IsPinned SanitizedThreadMetadataUpdateParamsJSONIsPinned `json:"-"`
	ThreadID string                                          `json:"threadId"`
}

// ThreadStartParams is maintained manually because the raw schema currently
// exceeds the generator's capabilities.
type ThreadStartParams struct {
	Model                 *string            `json:"model,omitempty"`
	ModelProvider         *string            `json:"modelProvider,omitempty"`
	ServiceTier           *string            `json:"serviceTier,omitempty"`
	Cwd                   *string            `json:"cwd,omitempty"`
	ApprovalPolicy        json.RawMessage    `json:"approvalPolicy,omitempty"`
	ApprovalsReviewer     *ApprovalsReviewer `json:"approvalsReviewer,omitempty"`
	Sandbox               json.RawMessage    `json:"sandbox,omitempty"`
	Config                *map[string]any    `json:"config,omitempty"`
	ServiceName           *string            `json:"serviceName,omitempty"`
	BaseInstructions      *string            `json:"baseInstructions,omitempty"`
	DeveloperInstructions *string            `json:"developerInstructions,omitempty"`
	Ephemeral             *bool              `json:"ephemeral,omitempty"`
	Personality           *Personality       `json:"personality,omitempty"`
	SessionStartSource    *ThreadStartSource `json:"sessionStartSource,omitempty"`
	ThreadSource          *ThreadSource      `json:"threadSource,omitempty"`
}

// ThreadResumeParams is maintained manually because the raw schema currently
// exceeds the generator's capabilities.
type ThreadResumeParams struct {
	ThreadID              string             `json:"threadId"`
	ExcludeTurns          *bool              `json:"excludeTurns,omitempty"`
	Model                 *string            `json:"model,omitempty"`
	ModelProvider         *string            `json:"modelProvider,omitempty"`
	ServiceTier           *string            `json:"serviceTier,omitempty"`
	Cwd                   *string            `json:"cwd,omitempty"`
	ApprovalPolicy        json.RawMessage    `json:"approvalPolicy,omitempty"`
	ApprovalsReviewer     *ApprovalsReviewer `json:"approvalsReviewer,omitempty"`
	Sandbox               json.RawMessage    `json:"sandbox,omitempty"`
	Config                *map[string]any    `json:"config,omitempty"`
	BaseInstructions      *string            `json:"baseInstructions,omitempty"`
	DeveloperInstructions *string            `json:"developerInstructions,omitempty"`
	Personality           *Personality       `json:"personality,omitempty"`
}

// ThreadForkParams is maintained manually because the raw schema currently
// exceeds the generator's capabilities.
type ThreadForkParams struct {
	ThreadID              string             `json:"threadId"`
	ExcludeTurns          *bool              `json:"excludeTurns,omitempty"`
	Ephemeral             *bool              `json:"ephemeral,omitempty"`
	Model                 *string            `json:"model,omitempty"`
	ModelProvider         *string            `json:"modelProvider,omitempty"`
	ServiceTier           *string            `json:"serviceTier,omitempty"`
	LastTurnID            *string            `json:"lastTurnId,omitempty"`
	Cwd                   *string            `json:"cwd,omitempty"`
	ApprovalPolicy        json.RawMessage    `json:"approvalPolicy,omitempty"`
	ApprovalsReviewer     *ApprovalsReviewer `json:"approvalsReviewer,omitempty"`
	Sandbox               json.RawMessage    `json:"sandbox,omitempty"`
	Config                *map[string]any    `json:"config,omitempty"`
	BaseInstructions      *string            `json:"baseInstructions,omitempty"`
	DeveloperInstructions *string            `json:"developerInstructions,omitempty"`
	ThreadSource          *ThreadSource      `json:"threadSource,omitempty"`
}

// TurnStartParamsInputElem is maintained manually because turn input entries are
// represented by the high-level codex.Input type before marshaling.
type TurnStartParamsInputElem interface{}

// TurnStartParams is maintained manually because the raw schema currently
// exceeds the generator's capabilities.
type TurnStartParams struct {
	// DisabledPluginIDs preserves the saved list when nil and clears it when pointing to an empty slice.
	DisabledPluginIDs   *[]string                  `json:"disabledPluginIds,omitempty"`
	ThreadID            string                     `json:"threadId"`
	Input               []TurnStartParamsInputElem `json:"input"`
	ClientUserMessageID *string                    `json:"clientUserMessageId,omitempty"`
	Cwd                 *string                    `json:"cwd,omitempty"`
	ApprovalPolicy      json.RawMessage            `json:"approvalPolicy,omitempty"`
	ApprovalsReviewer   *ApprovalsReviewer         `json:"approvalsReviewer,omitempty"`
	SandboxPolicy       json.RawMessage            `json:"sandboxPolicy,omitempty"`
	Model               *string                    `json:"model,omitempty"`
	ServiceTier         *string                    `json:"serviceTier,omitempty"`
	ServiceTierForTurn  *string                    `json:"serviceTierForTurn,omitempty"`
	ToolOutput          *TurnToolOutput            `json:"toolOutput,omitempty"`
	TurnTrigger         *string                    `json:"turnTrigger,omitempty"`
	Effort              json.RawMessage            `json:"effort,omitempty"`
	Summary             json.RawMessage            `json:"summary,omitempty"`
	OutputSchema        json.RawMessage            `json:"outputSchema,omitempty"`
	Personality         *Personality               `json:"personality,omitempty"`
	// ParentTurnID and RootTurnID attribute delegated work; leave them unset for direct user work.
	ParentTurnID *string `json:"parentTurnId,omitempty"`
	RootTurnID   *string `json:"rootTurnId,omitempty"`
}

// TurnSteerParamsInputElem is retained for source compatibility.
type TurnSteerParamsInputElem = UserInput

// TurnNotification describes turn/started and turn/completed notifications.
type TurnNotification struct {
	ThreadID string `json:"threadId,omitempty"`
	Turn     *Turn  `json:"turn,omitempty"`
}

// TurnNotificationTurn is the former name of Turn.
//
// Deprecated: use Turn.
type TurnNotificationTurn = Turn

// TurnNotificationError is the former name of TurnError.
//
// Deprecated: use TurnError.
type TurnNotificationError = TurnError

// TurnStartedNotification is the payload for turn/started.
type TurnStartedNotification = TurnNotification

// TurnCompletedNotification is the payload for turn/completed.
type TurnCompletedNotification = TurnNotification

// ItemCompletedNotification is the payload for item/completed.
type ItemCompletedNotification struct {
	ThreadID      string     `json:"threadId"`
	TurnID        string     `json:"turnId"`
	Item          ThreadItem `json:"item"`
	CompletedAtMs int64      `json:"completedAtMs"`
	// ContentTokenCount counts native assistant-message content tokens when available.
	ContentTokenCount *uint64 `json:"contentTokenCount,omitempty"`
}

// CodexErrorInfo preserves known and future server error strings or objects as raw JSON.
// Use json.Unmarshal to inspect a variant without losing large integers during a round trip.
type CodexErrorInfo = json.RawMessage

// ErrorNotification is the payload for error notifications.
type ErrorNotification struct {
	ThreadID  string    `json:"threadId"`
	TurnID    string    `json:"turnId"`
	WillRetry bool      `json:"willRetry"`
	Error     TurnError `json:"error"`
}

// ThreadGoal describes persisted long-running goal metadata for a thread.
type ThreadGoal struct {
	ThreadID        string           `json:"threadId"`
	Objective       string           `json:"objective"`
	Status          ThreadGoalStatus `json:"status"`
	TokenBudget     *int64           `json:"tokenBudget"`
	TokensUsed      int64            `json:"tokensUsed"`
	TimeUsedSeconds int64            `json:"timeUsedSeconds"`
	CreatedAt       int64            `json:"createdAt"`
	UpdatedAt       int64            `json:"updatedAt"`
}

// ThreadGoalUpdatedNotification is the payload for thread/goal/updated.
type ThreadGoalUpdatedNotification struct {
	ThreadID string     `json:"threadId"`
	TurnID   *string    `json:"turnId"`
	Goal     ThreadGoal `json:"goal"`
}

// ThreadGoalGetResponse is maintained manually because the raw schema currently
// exceeds the generator's capabilities.
type ThreadGoalGetResponse struct {
	Goal *ThreadGoal `json:"goal"`
}

// ThreadGoalSetResponse is maintained manually because the raw schema currently
// exceeds the generator's capabilities.
type ThreadGoalSetResponse struct {
	Goal ThreadGoal `json:"goal"`
}

// ApplyPatchApprovalParams is maintained manually to keep FileChanges source
// compatible with older untyped callers.
type ApplyPatchApprovalParams struct {
	CallID         string         `json:"callId"`
	ConversationID string         `json:"conversationId"`
	FileChanges    map[string]any `json:"fileChanges"`
	GrantRoot      *string        `json:"grantRoot,omitempty"`
	Reason         *string        `json:"reason,omitempty"`
}

// ApplyPatchApprovalResponse uses the sanitized schema variant because the raw
// schema currently exceeds the generator's capabilities.
type ApplyPatchApprovalResponse = SanitizedApplyPatchApprovalResponse

// ExecCommandApprovalParams uses the sanitized schema variant because the raw
// schema currently exceeds the generator's capabilities.
type ExecCommandApprovalParams = SanitizedExecCommandApprovalParams

// ExecCommandApprovalResponse uses the sanitized schema variant because the raw
// schema currently exceeds the generator's capabilities.
type ExecCommandApprovalResponse = SanitizedExecCommandApprovalResponse

// FileChangeRequestApprovalParams uses the sanitized schema variant because the
// raw schema currently exceeds the generator's capabilities.
type FileChangeRequestApprovalParams = SanitizedFileChangeRequestApprovalParams

// FileChangeRequestApprovalResponse uses the sanitized schema variant because
// the raw schema currently exceeds the generator's capabilities.
type FileChangeRequestApprovalResponse = SanitizedFileChangeRequestApprovalResponse

// ToolRequestUserInputParams uses the sanitized schema variant because the raw
// schema currently exceeds the generator's capabilities.
type ToolRequestUserInputParams = SanitizedToolRequestUserInputParams

// ToolRequestUserInputResponse uses the sanitized schema variant because the raw
// schema currently exceeds the generator's capabilities.
type ToolRequestUserInputResponse = SanitizedToolRequestUserInputResponse

// CommandExecutionRequestApprovalParams is maintained manually because the raw
// schema uses nested unions that the generator does not currently emit.
type CommandExecutionRequestApprovalParams struct {
	// Kind identifies the action under review. Missing JSON values default to command.
	Kind          CommandExecutionApprovalKind `json:"kind,omitempty"`
	ThreadID      string                       `json:"threadId"`
	TurnID        string                       `json:"turnId"`
	ItemID        string                       `json:"itemId"`
	StartedAtMs   int64                        `json:"startedAtMs"`
	EnvironmentID *string                      `json:"environmentId"`

	// ApprovalID distinguishes callbacks for the same item, including a retry outside the sandbox.
	ApprovalID *string `json:"approvalId,omitempty"`
	Reason     *string `json:"reason,omitempty"`

	NetworkApprovalContext          interface{}                        `json:"networkApprovalContext,omitempty"`
	Command                         *string                            `json:"command,omitempty"`
	Cwd                             *string                            `json:"cwd,omitempty"`
	CommandActions                  []interface{}                      `json:"commandActions,omitempty"`
	AdditionalPermissions           interface{}                        `json:"additionalPermissions,omitempty"`
	ProposedExecpolicyAmendment     []string                           `json:"proposedExecpolicyAmendment,omitempty"`
	ProposedNetworkPolicyAmendments []NetworkPolicyAmendment           `json:"proposedNetworkPolicyAmendments,omitempty"`
	AvailableDecisions              []CommandExecutionApprovalDecision `json:"availableDecisions,omitempty"`
}

// UnmarshalJSON applies the upstream command default when kind is omitted.
func (params *CommandExecutionRequestApprovalParams) UnmarshalJSON(data []byte) error {
	type wireParams CommandExecutionRequestApprovalParams
	value := wireParams{Kind: CommandExecutionApprovalKindCommand}
	decoded := struct {
		*wireParams
		Kind json.RawMessage `json:"kind"`
	}{wireParams: &value}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if len(decoded.Kind) > 0 {
		if string(decoded.Kind) == "null" {
			return errors.New("command approval kind must be a string")
		}
		if err := json.Unmarshal(decoded.Kind, &value.Kind); err != nil {
			return err
		}
		if value.Kind == "" {
			return errors.New("command approval kind must not be empty")
		}
	}
	*params = CommandExecutionRequestApprovalParams(value)
	return nil
}

// CommandExecutionRequestApprovalResponse is maintained manually because the raw
// schema uses nested unions that the generator does not currently emit.
type CommandExecutionRequestApprovalResponse struct {
	Decision CommandExecutionApprovalDecision `json:"decision"`
}

// PermissionsRequestApprovalParams is maintained manually because the raw
// schema uses nested unions that the generator does not currently emit.
type PermissionsRequestApprovalParams struct {
	ThreadID      string          `json:"threadId"`
	TurnID        string          `json:"turnId"`
	ItemID        string          `json:"itemId"`
	EnvironmentID *string         `json:"environmentId"`
	StartedAtMs   int64           `json:"startedAtMs"`
	Cwd           AbsolutePathBuf `json:"cwd"`

	Reason      *string     `json:"reason"`
	Permissions interface{} `json:"permissions"`
}

// PermissionsRequestApprovalResponse is maintained manually because the raw
// schema uses nested unions that the generator does not currently emit.
type PermissionsRequestApprovalResponse struct {
	Permissions      interface{} `json:"permissions"`
	Scope            interface{} `json:"scope,omitempty"`
	StrictAutoReview *bool       `json:"strictAutoReview,omitempty"`
}
