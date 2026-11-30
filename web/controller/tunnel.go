package controller

import (
	"errors"
	"net/http"

	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/service"

	"github.com/gin-gonic/gin"
)

// TunnelController exposes the engine-independent tunnel contract. Runtime
// apply/reconcile endpoints are deliberately not present yet; storing a path
// cannot mutate host networking by accident.
type TunnelController struct {
	service service.TunnelService
}

func NewTunnelController(g *gin.RouterGroup) *TunnelController {
	a := &TunnelController{}
	a.initRouter(g)
	return a
}

func (a *TunnelController) initRouter(g *gin.RouterGroup) {
	g.Use(requirePerm(model.PermTunnel))
	g.GET("/list", a.list)
	g.POST("/groups/add", a.addGroup)
	g.POST("/groups/update", a.updateGroup)
	g.POST("/groups/del/:id", a.deleteGroup)
	g.POST("/paths/add", a.addPath)
	g.POST("/paths/update", a.updatePath)
	g.POST("/paths/del/:id", a.deletePath)
	g.POST("/mappings/add", a.addMapping)
	g.POST("/mappings/update", a.updateMapping)
	g.POST("/mappings/del/:id", a.deleteMapping)
}

func (a *TunnelController) list(c *gin.Context) {
	groups, err := a.service.ListGroups()
	jsonObj(c, groups, err)
}

type tunnelGroupForm struct {
	Id          int    `json:"id" form:"id"`
	Name        string `json:"name" form:"name"`
	Role        string `json:"role" form:"role"`
	PeerName    string `json:"peerName" form:"peerName"`
	PeerAddress string `json:"peerAddress" form:"peerAddress"`
	PeerPort    int    `json:"peerPort" form:"peerPort"`
	Enabled     bool   `json:"enabled" form:"enabled"`
}

func (f tunnelGroupForm) input() service.TunnelGroupInput {
	return service.TunnelGroupInput{Name: f.Name, Role: f.Role, PeerName: f.PeerName, PeerAddress: f.PeerAddress, PeerPort: f.PeerPort, Enabled: f.Enabled}
}

func (a *TunnelController) addGroup(c *gin.Context) {
	form := tunnelGroupForm{Enabled: true}
	if err := c.ShouldBind(&form); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid tunnel group payload")
		return
	}
	group, err := a.service.CreateGroup(form.input())
	jsonMsgObj(c, "Tunnel group added", group, err)
}

func (a *TunnelController) updateGroup(c *gin.Context) {
	form := tunnelGroupForm{}
	if err := c.ShouldBind(&form); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid tunnel group payload")
		return
	}
	group, err := a.service.UpdateGroup(form.Id, form.input())
	jsonMsgObj(c, "Tunnel group updated", group, err)
}

func (a *TunnelController) deleteGroup(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	err := a.service.DeleteGroup(id)
	if errors.Is(err, service.ErrTunnelGroupNotFound) {
		pureJsonMsg(c, http.StatusNotFound, false, err.Error())
		return
	}
	jsonMsg(c, "Tunnel group deleted", err)
}

type tunnelPathForm struct {
	Id          int    `json:"id" form:"id"`
	GroupId     int    `json:"groupId" form:"groupId"`
	Name        string `json:"name" form:"name"`
	Kind        string `json:"kind" form:"kind"`
	Protocol    string `json:"protocol" form:"protocol"`
	Direction   string `json:"direction" form:"direction"`
	Carrier     string `json:"carrier" form:"carrier"`
	Revision    int64  `json:"revision" form:"revision"`
	Enabled     bool   `json:"enabled" form:"enabled"`
	Primary     bool   `json:"primary" form:"primary"`
	BackupOrder int    `json:"backupOrder" form:"backupOrder"`
}

func (f tunnelPathForm) input() service.TunnelPathInput {
	return service.TunnelPathInput{GroupId: f.GroupId, Name: f.Name, Kind: f.Kind, Protocol: f.Protocol, Direction: f.Direction, Carrier: f.Carrier, Revision: f.Revision, Enabled: f.Enabled, Primary: f.Primary, BackupOrder: f.BackupOrder}
}

func (a *TunnelController) addPath(c *gin.Context) {
	form := tunnelPathForm{Enabled: true}
	if err := c.ShouldBind(&form); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid tunnel path payload")
		return
	}
	path, err := a.service.CreatePath(form.input())
	jsonMsgObj(c, "Tunnel path added", path, err)
}

func (a *TunnelController) updatePath(c *gin.Context) {
	form := tunnelPathForm{}
	if err := c.ShouldBind(&form); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid tunnel path payload")
		return
	}
	path, err := a.service.UpdatePath(form.Id, form.input())
	jsonMsgObj(c, "Tunnel path updated", path, err)
}

func (a *TunnelController) deletePath(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	err := a.service.DeletePath(id)
	if errors.Is(err, service.ErrTunnelPathNotFound) {
		pureJsonMsg(c, http.StatusNotFound, false, err.Error())
		return
	}
	jsonMsg(c, "Tunnel path deleted", err)
}

type tunnelMappingForm struct {
	Id            int    `json:"id" form:"id"`
	PathId        int    `json:"pathId" form:"pathId"`
	Protocol      string `json:"protocol" form:"protocol"`
	ListenAddress string `json:"listenAddress" form:"listenAddress"`
	ListenPort    int    `json:"listenPort" form:"listenPort"`
	TargetAddress string `json:"targetAddress" form:"targetAddress"`
	TargetPort    int    `json:"targetPort" form:"targetPort"`
	PreserveIP    bool   `json:"preserveIP" form:"preserveIP"`
	Enabled       bool   `json:"enabled" form:"enabled"`
}

func (f tunnelMappingForm) input() service.TunnelPortMappingInput {
	return service.TunnelPortMappingInput{PathId: f.PathId, Protocol: f.Protocol, ListenAddress: f.ListenAddress, ListenPort: f.ListenPort, TargetAddress: f.TargetAddress, TargetPort: f.TargetPort, PreserveIP: f.PreserveIP, Enabled: f.Enabled}
}

func (a *TunnelController) addMapping(c *gin.Context) {
	form := tunnelMappingForm{Enabled: true}
	if err := c.ShouldBind(&form); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid tunnel mapping payload")
		return
	}
	mapping, err := a.service.CreateMapping(form.input())
	jsonMsgObj(c, "Tunnel mapping added", mapping, err)
}

func (a *TunnelController) updateMapping(c *gin.Context) {
	form := tunnelMappingForm{}
	if err := c.ShouldBind(&form); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid tunnel mapping payload")
		return
	}
	mapping, err := a.service.UpdateMapping(form.Id, form.input())
	jsonMsgObj(c, "Tunnel mapping updated", mapping, err)
}

func (a *TunnelController) deleteMapping(c *gin.Context) {
	id, ok := pathInt(c, "id")
	if !ok {
		return
	}
	err := a.service.DeleteMapping(id)
	if errors.Is(err, service.ErrTunnelMappingNotFound) {
		pureJsonMsg(c, http.StatusNotFound, false, err.Error())
		return
	}
	jsonMsg(c, "Tunnel mapping deleted", err)
}
