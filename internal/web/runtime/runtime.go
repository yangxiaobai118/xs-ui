package runtime

import (
	"context"
	"errors"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

// ClientApplyResult describes an acknowledged mutation. The direct peer retries its own downstream nodes.
type ClientApplyResult struct {
	DownstreamPending   bool
	DeletePendingReason DeletePendingReason
}

type DeletePendingReason string

const (
	DeleteDesiredRecordPresent DeletePendingReason = "desired_record_present"
	DeleteChildPending         DeletePendingReason = "child_delete_pending"
	DeleteLegacyMembership     DeletePendingReason = "legacy_membership"
	DeleteRuntimeRemnant       DeletePendingReason = "runtime_remnant"
	DeleteInventoryUnavailable DeletePendingReason = "verification_unavailable"
)

func (reason DeletePendingReason) Error() string {
	switch reason {
	case DeleteDesiredRecordPresent:
		return "receiver still has a desired client record"
	case DeleteChildPending:
		return "receiver is waiting for a child node delete"
	case DeleteLegacyMembership:
		return "receiver retains legacy inbound membership; verify the original identity before repair"
	case DeleteRuntimeRemnant:
		return "receiver still sees runtime credentials and is waiting for reconciliation"
	case DeleteInventoryUnavailable:
		return "receiver could not verify the runtime inventory"
	default:
		return "client delete not yet confirmed by the receiver"
	}
}

var (
	// ErrNodeDeleteOriginalUnknown identifies a present record that cannot be bound without original evidence.
	ErrNodeDeleteOriginalUnknown = errors.New("original client identity unavailable; verify the original record before any manual cleanup")
	// ErrNodeDeleteBindingMismatch identifies a receiver record that differs from the original.
	ErrNodeDeleteBindingMismatch = errors.New("receiver identity differs from the queued deletion; verify desired state before repair")
)

type Runtime interface {
	Name() string

	AddInbound(ctx context.Context, ib *model.Inbound) error
	DelInbound(ctx context.Context, ib *model.Inbound) error
	UpdateInbound(ctx context.Context, oldIb, newIb *model.Inbound) error

	AddUser(ctx context.Context, ib *model.Inbound, userMap map[string]any) error
	RemoveUser(ctx context.Context, ib *model.Inbound, email string) error

	// Per-client operations that route through the node's clients API on
	// Remote (instead of pushing the whole inbound) so the node applies
	// per-user xray API calls without a DelInbound+AddInbound cycle.
	UpdateUser(ctx context.Context, ib *model.Inbound, email string, payload model.Client) error
	DeleteUser(ctx context.Context, ib *model.Inbound, email string) error
	AddClient(ctx context.Context, ib *model.Inbound, client model.Client) error

	// DeleteClient removes the client identified by email entirely from the
	// runtime's own store: on Remote it hits the node's full-delete endpoint
	// (record, attachments, traffic), unlike DeleteUser which only detaches
	// from one inbound and leaves the node's client record behind. Local has
	// no client store of its own, so it is a no-op there.
	DeleteClient(ctx context.Context, email string) error

	RestartXray(ctx context.Context) error

	ResetClientTraffic(ctx context.Context, ib *model.Inbound, email string) error
	ResetInboundTraffic(ctx context.Context, ib *model.Inbound) error
	ResetAllTraffics(ctx context.Context) error
}
