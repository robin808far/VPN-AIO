package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v2/config"
	"github.com/mhsanaei/3x-ui/v2/database"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/service"

	"github.com/gin-gonic/gin"
)

// NodeController serves both halves of the multi-panel feature: the master-side
// Nodes page and its JSON API (session + super admin), and the node-side
// /nodeapi endpoints a remote master calls with a bearer API token.
type NodeController struct {
	BaseController
	nodeService     service.NodeService
	apiTokenService service.ApiTokenService
	settingService  service.SettingService
}

type nodeForm struct {
	Id       int    `json:"id" form:"id"`
	Name     string `json:"name" form:"name"`
	Scheme   string `json:"scheme" form:"scheme"`
	Address  string `json:"address" form:"address"`
	Port     int    `json:"port" form:"port"`
	BasePath string `json:"basePath" form:"basePath"`
	Token    string `json:"token" form:"token"`
	SyncMode string `json:"syncMode" form:"syncMode"`
	Enabled  bool   `json:"enabled" form:"enabled"`
}

func (f nodeForm) model() *model.Node {
	return &model.Node{
		Id: f.Id, Name: f.Name, Scheme: f.Scheme, Address: f.Address,
		Port: f.Port, BasePath: f.BasePath, Token: f.Token,
		SyncMode: f.SyncMode, Enabled: f.Enabled,
	}
}

// NewNodeController registers the routes on the top-level base-path group.
func NewNodeController(g *gin.RouterGroup) *NodeController {
	a := &NodeController{}
	a.initRouter(g)
	return a
}

func (a *NodeController) initRouter(g *gin.RouterGroup) {
	// Master side: the Nodes page and its management API.
	panel := g.Group("/panel")
	panel.Use(a.checkLogin)
	panel.GET("/nodes", requireSuperAdmin(), a.page)
	nodes := panel.Group("/nodes")
	nodes.Use(requireSuperAdmin())
	{
		nodes.GET("/list", a.list)
		nodes.POST("/add", a.add)
		nodes.POST("/update", a.update)
		nodes.POST("/del/:id", a.del)
		nodes.GET("/probe/:id", a.probe)
		nodes.GET("/inbounds/:id", a.remoteInbounds)
		nodes.GET("/inbounds/:id/full", a.remoteInboundsFull)
		// Lets the inbound-authoring modal offer "Set Cert from Panel" against a
		// node-hosted inbound's actual target instead of always the master's.
		nodes.GET("/defaultcert/:id", a.remoteDefaultCert)
		// API tokens are managed here too: creating them is what the remote
		// panel's super admin does in the reference (Settings → API Token).
		nodes.GET("/tokens", a.listTokens)
		nodes.POST("/tokens", a.createToken)
		nodes.POST("/tokens/del/:id", a.revokeToken)
	}

	// Node side: what a remote master calls on this panel. Bearer token, no session.
	nodeapi := g.Group("/nodeapi")
	{
		nodeapi.GET("/status", a.requireScope(service.ScopeNodeSync), a.nodeStatus)
		nodeapi.GET("/inbounds", a.requireScope(service.ScopeNodeSync), a.nodeInbounds)
		nodeapi.GET("/inbounds/full", a.requireScope(service.ScopeNodeSync), a.nodeInboundsFull)
		nodeapi.GET("/traffic", a.requireScope(service.ScopeNodeSync), a.nodeTraffic)
		// Same sensitivity class as inbounds/full (filesystem cert/key PATHS, not
		// the certs themselves) -- the inbound-authoring modal needs THIS node's
		// cert defaults when the user is creating/editing a node-hosted inbound.
		nodeapi.GET("/defaultcert", a.requireScope(service.ScopeNodeSync), a.nodeDefaultCert)

		// Writes need node-admin, a strictly higher scope than node-sync: a
		// leaked read-only sync token must never provision an inbound/client
		// or restart this node's core.
		nodeapi.POST("/inbounds", a.requireScope(service.ScopeNodeAdmin), a.nodeAddInbound)
		nodeapi.POST("/inbounds/:id", a.requireScope(service.ScopeNodeAdmin), a.nodeUpdateInbound)
		nodeapi.POST("/inbounds/:id/del", a.requireScope(service.ScopeNodeAdmin), a.nodeDelInbound)
		nodeapi.POST("/inbounds/:id/clients", a.requireScope(service.ScopeNodeAdmin), a.nodeAddInboundClient)
		nodeapi.POST("/inbounds/:id/clients/:clientId", a.requireScope(service.ScopeNodeAdmin), a.nodeUpdateInboundClient)
		nodeapi.POST("/inbounds/:id/clients/:clientId/del", a.requireScope(service.ScopeNodeAdmin), a.nodeDelInboundClient)
		nodeapi.POST("/clients/identity", a.requireScope(service.ScopeNodeAdmin), a.nodeSyncClientIdentity)
		nodeapi.POST("/restart", a.requireScope(service.ScopeNodeAdmin), a.nodeRestartXray)
	}
}

// page renders the Nodes management page.
func (a *NodeController) page(c *gin.Context) {
	html(c, "nodes.html", "pages.nodes.title", nil)
}

// nodeListItem is the Nodes page's list response: the stored node fields plus
// values computed fresh on every call rather than persisted, because they are
// only ever correct as of "right now" (the latest published release moves out
// from under a stored value, so caching it on the row would go stale exactly
// like a cached report would).
type nodeListItem struct {
	*model.Node
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
}

// list returns all registered nodes, each annotated with whether a newer
// panel release exists than the version it last reported. CheckPanelUpdate
// already rate-limits/caches the GitHub lookup (5 minutes, including
// failures), so calling it here on every list load adds no real extra cost.
func (a *NodeController) list(c *gin.Context) {
	nodes, err := a.nodeService.List()
	if err != nil {
		jsonObj(c, nodes, err)
		return
	}
	var serverService service.ServerService
	latest := ""
	if info, updErr := serverService.CheckPanelUpdate(); updErr == nil && info != nil {
		latest = info.Latest
	}
	items := make([]nodeListItem, 0, len(nodes))
	for _, n := range nodes {
		item := nodeListItem{Node: n}
		if latest != "" {
			item.LatestVersion = latest
			item.UpdateAvailable = service.IsNewerVersion(latest, n.Version)
		}
		items = append(items, item)
	}
	jsonObj(c, items, nil)
}

// add registers a new remote panel.
func (a *NodeController) add(c *gin.Context) {
	form := &nodeForm{}
	if err := c.ShouldBind(form); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid node payload")
		return
	}
	if strings.TrimSpace(form.Token) == "" {
		pureJsonMsg(c, http.StatusBadRequest, false, service.ErrNodeTokenRequired.Error())
		return
	}
	node := form.model()
	node.Id = 0
	created, err := a.nodeService.Add(node)
	if errors.Is(err, service.ErrNodeTokenRequired) {
		pureJsonMsg(c, http.StatusBadRequest, false, err.Error())
		return
	}
	if err == nil && form.Enabled && created.Enabled && created.Status == "online" {
		if syncErr := syncExistingClientIdentitiesToNode(created); syncErr != nil {
			jsonMsgObj(c, "Node added", created, errors.New("node was added, but client identity synchronization failed: "+syncErr.Error()))
			return
		}
	}
	jsonMsgObj(c, "Node added", created, err)
}

// update edits an existing remote panel.
func (a *NodeController) update(c *gin.Context) {
	form := &nodeForm{}
	if err := c.ShouldBind(form); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid node payload")
		return
	}
	updated, err := a.nodeService.Update(form.Id, form.model())
	jsonMsgObj(c, "Node updated", updated, err)
}

// del removes a node registration.
func (a *NodeController) del(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	err := a.nodeService.Del(id)
	jsonMsg(c, "Node deleted", err)
}

// probe re-checks one node immediately.
func (a *NodeController) probe(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	node, err := a.nodeService.Get(id)
	if err != nil {
		jsonMsgObj(c, "Probe failed", nil, err)
		return
	}
	status := a.nodeService.Probe(node)
	jsonMsgObj(c, "Probed", gin.H{"node": node, "status": status}, nil)
}

// remoteInbounds lists the inbounds of a remote panel.
func (a *NodeController) remoteInbounds(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	node, err := a.nodeService.Get(id)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	inbounds, err := a.nodeService.RemoteInbounds(node)
	jsonObj(c, inbounds, err)
}

// remoteInboundsFull lists a remote panel's inbounds with every field needed
// to adopt (mirror) one onto the master -- used by NodeService.Add/adoptExisting,
// not by any page directly.
func (a *NodeController) remoteInboundsFull(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	node, err := a.nodeService.Get(id)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	inbounds, err := a.nodeService.RemoteInboundsFull(node)
	jsonObj(c, inbounds, err)
}

// remoteDefaultCert reports a remote node's own default cert/key paths and
// managed SSL certificate list, so the inbound modal's "Set Cert from Panel"
// can target that node instead of always the master.
func (a *NodeController) remoteDefaultCert(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	node, err := a.nodeService.Get(id)
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	result, err := a.nodeService.RemoteDefaultCert(node)
	jsonObj(c, result, err)
}

// listTokens returns the API tokens without ever exposing the plaintext.
func (a *NodeController) listTokens(c *gin.Context) {
	tokens, err := a.apiTokenService.List()
	jsonObj(c, tokens, err)
}

// createToken mints a token and returns the plaintext exactly once.
func (a *NodeController) createToken(c *gin.Context) {
	form := struct {
		Name   string `json:"name" form:"name"`
		Scopes string `json:"scopes" form:"scopes"`
	}{}
	if err := c.ShouldBind(&form); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid token payload")
		return
	}
	if strings.TrimSpace(form.Name) == "" {
		pureJsonMsg(c, http.StatusBadRequest, false, "token name is required")
		return
	}
	plaintext, token, err := a.apiTokenService.Create(form.Name, form.Scopes)
	if errors.Is(err, service.ErrInvalidTokenScope) {
		pureJsonMsg(c, http.StatusBadRequest, false, err.Error())
		return
	}
	jsonMsgObj(c, plaintext, token, err)
}

// revokeToken deletes an API token.
func (a *NodeController) revokeToken(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	err := a.apiTokenService.Revoke(id)
	jsonMsg(c, "Token revoked", err)
}

// requireScope enforces bearer-token auth with the given scope on /nodeapi.
func (a *NodeController) requireScope(scope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}
		token, err := a.apiTokenService.Verify(strings.TrimPrefix(header, "Bearer "))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}
		if !a.apiTokenService.HasScope(token, scope) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "insufficient scope"})
			return
		}
		c.Next()
	}
}

// nodeStatus answers the remote master's probe: version, Xray state and counts.
func (a *NodeController) nodeStatus(c *gin.Context) {
	status := service.NodeStatus{Version: config.GetVersion()}
	status.XrayRunning = (&service.XrayService{}).IsXrayRunning()
	database.GetDB().Table("inbounds").Count(&status.Inbounds)
	database.GetDB().Table("accounts").Count(&status.Clients)
	var total struct{ Traffic int64 }
	database.GetDB().Table("inbounds").Select("COALESCE(SUM(up + down),0) AS traffic").Scan(&total)
	status.Traffic = total.Traffic
	c.JSON(http.StatusOK, status)
}

// nodeInbounds lists this panel's inbounds as a summary for the remote master.
func (a *NodeController) nodeInbounds(c *gin.Context) {
	inbounds := make([]map[string]any, 0)
	database.GetDB().Table("inbounds").
		Select("id, remark, protocol, port, enable, up, down, total, expiry_time AS expiryTime").
		Find(&inbounds)
	c.JSON(http.StatusOK, inbounds)
}

// nodeInboundsFull lists this panel's inbounds with every field a master
// needs to mirror (adopt) one into its own inbounds table -- the summary
// nodeInbounds returns (id/remark/protocol/port/enable/traffic) is not
// enough to recreate a working row: listen/core/settings/streamSettings/tag/
// sniffing are what actually define the inbound. A separate endpoint rather
// than widening nodeInbounds, so nothing that already depends on that
// summary shape can be affected by this addition.
func (a *NodeController) nodeInboundsFull(c *gin.Context) {
	inbounds := make([]*model.Inbound, 0)
	if err := database.GetDB().Find(&inbounds).Error; err != nil {
		jsonObj(c, nil, err)
		return
	}
	c.JSON(http.StatusOK, inbounds)
}

// nodeDefaultCert reports THIS panel's own default cert/key filesystem paths
// and managed SSL certificate list -- the same three values GetDefaultSettings
// serves a logged-in session, so a master authoring a node-hosted inbound can
// offer "Set Cert from Panel" against the target node's own paths instead of
// the master's.
func (a *NodeController) nodeDefaultCert(c *gin.Context) {
	certFile, err := a.settingService.GetCertFile()
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	keyFile, err := a.settingService.GetKeyFile()
	if err != nil {
		jsonObj(c, nil, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"defaultCert":     certFile,
		"defaultKey":      keyFile,
		"sslCertificates": service.SslCertificateChoices(),
	})
}

// nodeTraffic reports per-inbound traffic counters.
func (a *NodeController) nodeTraffic(c *gin.Context) {
	traffic := make([]map[string]any, 0)
	database.GetDB().Table("inbounds").
		Select("id, remark, protocol, up, down, total, expiry_time AS expiryTime").
		Find(&traffic)
	c.JSON(http.StatusOK, traffic)
}

// pathInt parses an :id route parameter; on failure it has already replied 400.
func pathInt(c *gin.Context, name string) (int, bool) {
	value, err := strconv.Atoi(c.Param(name))
	if err != nil || value <= 0 {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid id")
		return 0, false
	}
	return value, true
}

// --- Node-side WRITE endpoints: what a remote master's web/runtime.Remote
// calls on THIS panel to provision/edit/remove an inbound or client, or
// restart the core. Each handler decodes the same *model.Inbound JSON shape
// the master's own InboundController accepts, then calls the exact same
// service methods web/runtime.Local calls for a LOCAL inbound -- a
// node-hosted inbound and a local one are provisioned through identical
// service-layer logic; only which process runs it differs.

// nodeAddInbound provisions a new inbound on this node.
func (a *NodeController) nodeAddInbound(c *gin.Context) {
	inbound := &model.Inbound{}
	if err := c.ShouldBindJSON(inbound); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid inbound payload")
		return
	}
	inboundService := service.InboundService{}
	created, needRestart, err := inboundService.AddInbound(inbound)
	if err != nil {
		jsonMsgObj(c, "Add inbound failed", nil, err)
		return
	}
	if needRestart {
		(&service.XrayService{}).RestartXray(false)
	}
	jsonMsgObj(c, "Inbound added", created, nil)
}

// nodeUpdateInbound edits an existing inbound on this node. :id in the path
// must match the payload's Id -- the path segment is the authoritative
// target, not a value the caller can override by sending a different Id in
// the body.
func (a *NodeController) nodeUpdateInbound(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	inbound := &model.Inbound{}
	if err := c.ShouldBindJSON(inbound); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid inbound payload")
		return
	}
	inbound.Id = id
	inboundService := service.InboundService{}
	stored, err := inboundService.GetInbound(id)
	if err != nil {
		jsonMsgObj(c, "Update inbound failed", nil, err)
		return
	}
	inbound.Settings, err = service.MergeNodeInboundUpdate(stored, inbound)
	if err != nil {
		jsonMsgObj(c, "Update inbound failed", nil, err)
		return
	}
	updated, needRestart, err := inboundService.UpdateInbound(inbound)
	if err != nil {
		jsonMsgObj(c, "Update inbound failed", nil, err)
		return
	}
	if needRestart {
		(&service.XrayService{}).RestartXray(false)
	}
	jsonMsgObj(c, "Inbound updated", updated, nil)
}

// nodeDelInbound removes an inbound from this node.
func (a *NodeController) nodeDelInbound(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	inboundService := service.InboundService{}
	needRestart, err := inboundService.DelInbound(id)
	if err != nil {
		jsonMsg(c, "Delete inbound failed", err)
		return
	}
	if needRestart {
		(&service.XrayService{}).RestartXray(false)
	}
	jsonMsg(c, "Inbound deleted", nil)
}

// nodeAddInboundClient adds one client to an inbound on this node. The
// payload is the same *model.Inbound carrier shape AddInboundClient already
// expects (an inbound whose Settings.clients holds exactly the new client);
// :id in the path pins which inbound receives it.
func (a *NodeController) nodeAddInboundClient(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	data := &model.Inbound{}
	if err := c.ShouldBindJSON(data); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid client payload")
		return
	}
	data.Id = id
	inboundService := service.InboundService{}
	needRestart, err := inboundService.UpsertNodeClients(data)
	if err != nil {
		jsonMsg(c, "Add client failed", err)
		return
	}
	if needRestart {
		(&service.XrayService{}).RestartXray(false)
	}
	// Retain the response shape for existing callers. The master must mirror
	// only the client(s) it posted, never this node's independent users.
	updated, _ := inboundService.GetInbound(id)
	jsonMsgObj(c, "Client added", updated, nil)
}

// nodeUpdateInboundClient edits one existing client on an inbound hosted by
// this node.
func (a *NodeController) nodeUpdateInboundClient(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	clientId := c.Param("clientId")
	data := &model.Inbound{}
	if err := c.ShouldBindJSON(data); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid client payload")
		return
	}
	data.Id = id
	inboundService := service.InboundService{}
	needRestart, err := inboundService.UpdateInboundClient(data, clientId)
	if err != nil {
		jsonMsg(c, "Update client failed", err)
		return
	}
	if needRestart {
		(&service.XrayService{}).RestartXray(false)
	}
	// Same re-sync as nodeAddInboundClient: the master's mirror needs the
	// resulting Settings, not just an ack.
	updated, _ := inboundService.GetInbound(id)
	jsonMsgObj(c, "Client updated", updated, nil)
}

// nodeDelInboundClient removes one client from an inbound hosted by this
// node.
func (a *NodeController) nodeDelInboundClient(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	clientId := c.Param("clientId")
	inboundService := service.InboundService{}
	needRestart, err := inboundService.DelInboundClient(id, clientId)
	if err != nil {
		jsonMsg(c, "Delete client failed", err)
		return
	}
	if needRestart {
		(&service.XrayService{}).RestartXray(false)
	}
	// Same re-sync as nodeAddInboundClient: the master's mirror needs the
	// resulting Settings (the client now absent), not just an ack.
	updated, _ := inboundService.GetInbound(id)
	jsonMsgObj(c, "Client deleted", updated, nil)
}

// nodeRestartXray restarts this node's own Xray core on explicit master request
// -- distinct from the needRestart bool the other handlers already act on
// themselves; this is for a master-initiated restart with no preceding edit
// (RestartXray in the Runtime interface).
func (a *NodeController) nodeRestartXray(c *gin.Context) {
	form := struct {
		Force bool `json:"force"`
	}{}
	_ = c.ShouldBindJSON(&form) // a missing/empty body just means force=false
	err := (&service.XrayService{}).RestartXray(form.Force)
	jsonMsg(c, "Xray restarted", err)
}
