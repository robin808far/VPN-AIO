package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v2/config"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/service"
)

// Remote runs every Runtime operation on a registered Node over its
// /nodeapi, using the WRITE endpoints added alongside this file
// (web/controller/node.go: POST /nodeapi/inbounds, .../clients, /restart).
// It authenticates with the node's decrypted API token at node-admin scope
// -- these are all writes, never node-sync, matching the scope split those
// routes enforce server-side.
type Remote struct {
	node *model.Node
}

// NewRemote loads the Node row (via NodeService.Get, so Token comes back
// decrypted) and returns a Runtime bound to it. Reports ErrNodeNotFound (or
// a disabled-node error) rather than silently falling back to Local --
// provisioning on the wrong host on a lookup failure is worse than failing
// the request outright.
func NewRemote(nodeID int) (*Remote, error) {
	nodeService := service.NodeService{}
	node, err := nodeService.Get(nodeID)
	if err != nil {
		return nil, err
	}
	if !node.Enabled {
		return nil, fmt.Errorf("node %s is disabled", node.Name)
	}
	return &Remote{node: node}, nil
}

// nodeapiURL builds the absolute /nodeapi URL for one path, matching
// NodeService.url's own scheme/host/basePath handling exactly (duplicated
// rather than exported from service, to keep runtime's only dependency on
// service at the Local/NodeService.Get boundary -- see runtime.go's import
// direction rule).
func (r *Remote) nodeapiURL(path string) string {
	scheme := r.node.Scheme
	if scheme == "" {
		scheme = "http"
	}
	host := strings.Trim(strings.TrimSpace(r.node.Address), "[]")
	if r.node.Port > 0 {
		host = host + ":" + strconv.Itoa(r.node.Port)
	}
	base := strings.TrimSuffix(r.node.BasePath, "/")
	return (&url.URL{Scheme: scheme, Host: host, Path: base + "/nodeapi/" + strings.TrimPrefix(path, "/")}).String()
}

// do performs an authenticated POST with a JSON body and decodes the
// response's "obj" field (the shape jsonMsgObj/jsonObj on the node side
// produce) into out. out may be nil when the caller only needs success/error
// (jsonMsg responses carry no obj).
func (r *Remote) do(method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encoding request to node %s: %w", r.node.Name, err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, r.nodeapiURL(path), reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+r.node.Token)
	req.Header.Set("User-Agent", "VPN-AIO-Master/"+config.GetVersion())
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("calling node %s: %w", r.node.Name, err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	var envelope struct {
		Success bool            `json:"success"`
		Msg     string          `json:"msg"`
		Obj     json.RawMessage `json:"obj"`
	}
	if err := json.Unmarshal(respBody, &envelope); err != nil {
		return fmt.Errorf("node %s returned an unparseable response (status %d): %w", r.node.Name, resp.StatusCode, err)
	}
	if resp.StatusCode != http.StatusOK || !envelope.Success {
		return fmt.Errorf("node %s: %s", r.node.Name, envelope.Msg)
	}
	if out != nil && len(envelope.Obj) > 0 {
		if err := json.Unmarshal(envelope.Obj, out); err != nil {
			return fmt.Errorf("decoding node %s response: %w", r.node.Name, err)
		}
	}
	return nil
}

// withoutNodeIdentity returns a shallow copy of inbound with NodeID and
// RemoteId cleared before it is sent to the Node itself. Both fields are
// meaningful only on the MASTER's row (which Node this inbound runs on, and
// which id it has there) -- the Node has no "Node N" in its own registry to
// match NodeID against, and RemoteId is the Node's own id for a row that,
// on the Node's side, does not exist yet (Add) or must keep whatever id it
// already has (Update), never a value copied in from the master. Sending
// either verbatim previously left the Node's own stored row with a stray
// NodeID pointing nowhere, which made the Node's OWN delInbound/updateInbound
// (if ever driven directly from that Node's own panel, not through the
// master) look up a Node that does not exist in ITS OWN nodes table and fail
// with "node not found" -- confirmed by reproducing it directly against a
// Node's own API. A shallow copy, not a mutation of the caller's pointer:
// the controller still needs the original's NodeID/Id for its own
// mirror-row bookkeeping right after this call returns.
func withoutNodeIdentity(inbound *model.Inbound) *model.Inbound {
	sanitized := *inbound
	sanitized.NodeID = nil
	sanitized.RemoteId = nil
	return &sanitized
}

// AddInbound sends inbound to the node and returns what it actually saved.
// The second return (needRestart) is always false here: the node's own
// handler already restarted its Xray when the create needed one, so there
// is nothing left for the master to act on -- a second "needs restart"
// signal pointed at Local would restart the MASTER's Xray instead, which
// has nothing to do with this inbound.
func (r *Remote) AddInbound(inbound *model.Inbound) (*model.Inbound, bool, error) {
	created := &model.Inbound{}
	if err := r.do(http.MethodPost, "/inbounds", withoutNodeIdentity(inbound), created); err != nil {
		return nil, false, err
	}
	return created, false, nil
}

func (r *Remote) UpdateInbound(inbound *model.Inbound) (*model.Inbound, bool, error) {
	updated := &model.Inbound{}
	if err := r.do(http.MethodPost, fmt.Sprintf("/inbounds/%d", inbound.Id), withoutNodeIdentity(inbound), updated); err != nil {
		return nil, false, err
	}
	return updated, false, nil
}

func (r *Remote) DelInbound(id int) (bool, error) {
	if err := r.do(http.MethodPost, fmt.Sprintf("/inbounds/%d/del", id), nil, nil); err != nil {
		return false, err
	}
	return false, nil
}

// AddInboundClient upserts master-managed clients on the exact node inbound.
// The full response is an acknowledgement; callers must persist their posted
// clients only, never import the node's independent users from that response.
func (r *Remote) AddInboundClient(data *model.Inbound) (*model.Inbound, bool, error) {
	updated := &model.Inbound{}
	if err := r.do(http.MethodPost, fmt.Sprintf("/inbounds/%d/clients", data.Id), withoutNodeIdentity(data), updated); err != nil {
		return nil, false, err
	}
	return updated, false, nil
}

// SyncClientIdentity changes existing same-email users on the node itself;
// neither their settings nor their memberships are imported into the master.
func (r *Remote) SyncClientIdentity(email, uuid, subID string) error {
	return r.do(http.MethodPost, "/clients/identity", map[string]string{
		"email": email, "uuid": uuid, "subId": subID,
	}, nil)
}

func (r *Remote) UpdateInboundClient(data *model.Inbound, clientId string) (*model.Inbound, bool, error) {
	path := fmt.Sprintf("/inbounds/%d/clients/%s", data.Id, url.PathEscape(clientId))
	updated := &model.Inbound{}
	if err := r.do(http.MethodPost, path, data, updated); err != nil {
		return nil, false, err
	}
	return updated, false, nil
}

func (r *Remote) DelInboundClient(inboundId int, clientId string) (*model.Inbound, bool, error) {
	path := fmt.Sprintf("/inbounds/%d/clients/%s/del", inboundId, url.PathEscape(clientId))
	updated := &model.Inbound{}
	if err := r.do(http.MethodPost, path, nil, updated); err != nil {
		return nil, false, err
	}
	return updated, false, nil
}

// RestartXray asks the node to restart (or reload) its OWN core. Unlike the
// other methods, this is the one case where the master explicitly wants an
// action with no preceding edit, so it is sent even though the other
// handlers already self-restart after a change.
func (r *Remote) RestartXray(isForce bool) error {
	body := struct {
		Force bool `json:"force"`
	}{Force: isForce}
	return r.do(http.MethodPost, "/restart", body, nil)
}
