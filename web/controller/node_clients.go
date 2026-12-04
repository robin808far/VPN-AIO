package controller

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mhsanaei/3x-ui/v2/database"
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/runtime"
	"github.com/mhsanaei/3x-ui/v2/web/service"
)

func (a *NodeController) nodeSyncClientIdentity(c *gin.Context) {
	var data struct {
		Email string `json:"email"`
		UUID  string `json:"uuid"`
		SubID string `json:"subId"`
	}
	if err := c.ShouldBindJSON(&data); err != nil {
		pureJsonMsg(c, http.StatusBadRequest, false, "Invalid identity payload")
		return
	}
	needRestart, err := (&service.InboundService{}).SyncNodeClientIdentity(data.Email, data.UUID, data.SubID)
	if err == nil && needRestart {
		err = (&service.XrayService{}).RestartXray(false)
	}
	jsonMsg(c, "Client identity synchronized", err)
}

func syncExistingClientIdentitiesToNode(node *model.Node) error {
	var accounts []model.Account
	if err := database.GetDB().Find(&accounts).Error; err != nil {
		return err
	}
	rt, err := runtime.NewRemote(node.Id)
	if err != nil {
		return err
	}
	for _, account := range accounts {
		if err := rt.SyncClientIdentity(account.Email, account.UUID, account.SubID); err != nil {
			return err
		}
	}
	return nil
}
