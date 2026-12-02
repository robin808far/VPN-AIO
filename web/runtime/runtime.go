// Package runtime abstracts WHERE an inbound-management operation actually
// executes: on this panel (Local) or on a remote registered Node (Remote).
// Every method mirrors an existing web/service.InboundService /
// web/service.XrayService method 1:1 -- same signature, same return values
// -- so a call site only has to add "which runtime" (via RuntimeFor), never
// a second code path or a new abstraction for what the operation DOES.
//
// Import direction is one-way: runtime -> service (and -> database/model).
// service must NEVER import runtime. If a future change seems to need
// service to call back into runtime, that is a sign the operation belongs
// in runtime's Local implementation instead, not a reason to break this
// rule -- a two-way import here is a compile error (cycle), not a design
// choice to negotiate later.
package runtime

import (
	"github.com/mhsanaei/3x-ui/v2/database/model"
)

// Runtime is the one-way execution surface for every inbound-management
// write today's codebase performs locally. AddInboundClient takes the same
// *model.Inbound carrier shape (not a Client) the existing service method
// uses -- callers at the controller layer are unaffected by the split
// between Local and Remote.
type Runtime interface {
	// AddInbound provisions a new inbound and returns the saved row (with its
	// assigned Id/Tag), whether a restart is needed, and any error.
	AddInbound(inbound *model.Inbound) (*model.Inbound, bool, error)

	// UpdateInbound applies an edit to an existing inbound.
	UpdateInbound(inbound *model.Inbound) (*model.Inbound, bool, error)

	// DelInbound removes an inbound by id.
	DelInbound(id int) (bool, error)

	// AddInboundClient adds one client to an existing inbound. The returned
	// *model.Inbound is the row's state AFTER the add (full client list), used
	// by a node-hosted caller to re-sync its local mirror's Settings -- Local
	// always returns nil here (the caller never needs it: Local already IS
	// the row's only copy, so there is nothing to re-sync).
	AddInboundClient(data *model.Inbound) (*model.Inbound, bool, error)

	// UpdateInboundClient edits one existing client, identified by clientId.
	// Same nil-for-Local/populated-for-Remote contract as AddInboundClient.
	UpdateInboundClient(data *model.Inbound, clientId string) (*model.Inbound, bool, error)

	// DelInboundClient removes one client from an inbound. Same
	// nil-for-Local/populated-for-Remote contract as AddInboundClient.
	DelInboundClient(inboundId int, clientId string) (*model.Inbound, bool, error)

	// RestartXray restarts (or reloads, per isForce) the core serving this
	// runtime's inbounds -- Xray locally, or the remote node's core via its
	// own /nodeapi call for Remote.
	RestartXray(isForce bool) error
}

// RuntimeFor picks the execution target for an inbound: Local when nodeID is
// nil (today's only behavior, unchanged), Remote(node) when it names a
// registered Node. The lookup can fail (unknown/disabled node, or a Node
// row that fails to load) so this returns an error rather than panicking or
// silently falling back to Local -- falling back would silently provision
// on the wrong host, which is worse than failing the request.
func RuntimeFor(nodeID *int) (Runtime, error) {
	if nodeID == nil {
		return NewLocal(), nil
	}
	return NewRemote(*nodeID)
}
