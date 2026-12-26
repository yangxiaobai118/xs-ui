package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/yangxiaobai118/xs-ui/v3/internal/util/wirecodec"
)

var ErrReplicaRetireUnsupported = errors.New("receiver does not support conditional replica retirement")

// ReplicaRetireConflict reports a typed non-destructive retention conflict.
type ReplicaRetireConflict string

const (
	ReplicaConflictOriginalUnknown  ReplicaRetireConflict = "original_identity_unavailable"
	ReplicaConflictMasterRequired   ReplicaRetireConflict = "master_guid_required"
	ReplicaConflictNotOwned         ReplicaRetireConflict = "replica_not_owned"
	ReplicaConflictOwnerMismatch    ReplicaRetireConflict = "replica_owner_mismatch"
	ReplicaConflictIdentityMismatch ReplicaRetireConflict = "replica_identity_mismatch"
	ReplicaConflictHasMemberships   ReplicaRetireConflict = "replica_has_memberships"
)

func (c ReplicaRetireConflict) Error() string {
	return "receiver retained client: " + string(c)
}

func knownReplicaRetireConflict(raw string) (ReplicaRetireConflict, bool) {
	switch c := ReplicaRetireConflict(raw); c {
	case ReplicaConflictOriginalUnknown, ReplicaConflictMasterRequired, ReplicaConflictNotOwned,
		ReplicaConflictOwnerMismatch, ReplicaConflictIdentityMismatch, ReplicaConflictHasMemberships:
		return c, true
	default:
		return "", false
	}
}

type RetireReplicaRequest struct {
	Email      string `json:"email"`
	Identity   string `json:"identity"`
	MasterGuid string `json:"masterGuid"`
}

func (r *Remote) SupportsConditionalReplicaRetire(ctx context.Context) (bool, error) {
	return r.nodeSupports(ctx, wirecodec.CapConditionalReplicaRetire)
}

// RetireManagedReplica asks a capable peer to remove an unattached replica
// matching the frozen original identity and master ownership.
func (r *Remote) RetireManagedReplica(ctx context.Context, req RetireReplicaRequest) (bool, error) {
	if req.Email == "" {
		return false, nil
	}
	env, err := r.do(ctx, http.MethodPost, "panel/api/clients/retireReplica", req)
	if err != nil {
		var httpErr *remoteHTTPError
		if errors.As(err, &httpErr) && (httpErr.code == http.StatusNotFound || httpErr.code == http.StatusMethodNotAllowed) {
			return false, ErrReplicaRetireUnsupported
		}
		if env != nil {
			if pending, conflict, ok := decodeRetireResult(env.Obj); ok && conflict != "" {
				if c, known := knownReplicaRetireConflict(conflict); known {
					return false, c
				}
				return false, fmt.Errorf("replica retirement conflict: %s", conflict)
			} else if ok && pending {
				return true, nil
			}
		}
		return false, err
	}
	pending, conflict, ok := decodeRetireResult(env.Obj)
	if !ok {
		return false, errors.New("invalid replica retirement response")
	}
	if conflict != "" {
		if c, known := knownReplicaRetireConflict(conflict); known {
			return false, c
		}
		return false, fmt.Errorf("replica retirement conflict: %s", conflict)
	}
	return pending, nil
}

func decodeRetireResult(raw json.RawMessage) (bool, string, bool) {
	var result struct {
		NodePending bool   `json:"nodePending"`
		Conflict    string `json:"retireConflict"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &result) != nil {
		return false, "", false
	}
	return result.NodePending, result.Conflict, true
}
