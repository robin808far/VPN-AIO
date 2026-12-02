package runtime

import (
	"github.com/mhsanaei/3x-ui/v2/database/model"
	"github.com/mhsanaei/3x-ui/v2/web/service"
)

// Local runs every Runtime operation against THIS panel's own InboundService
// / XrayService -- the exact same call a controller made directly before
// this package existed. It holds no state of its own; a fresh Local costs
// nothing to construct and callers never need to share or cache one.
type Local struct {
	inboundService service.InboundService
	xrayService    service.XrayService
}

// NewLocal returns a Runtime that executes on this panel.
func NewLocal() *Local {
	return &Local{}
}

func (l *Local) AddInbound(inbound *model.Inbound) (*model.Inbound, bool, error) {
	return l.inboundService.AddInbound(inbound)
}

func (l *Local) UpdateInbound(inbound *model.Inbound) (*model.Inbound, bool, error) {
	return l.inboundService.UpdateInbound(inbound)
}

func (l *Local) DelInbound(id int) (bool, error) {
	return l.inboundService.DelInbound(id)
}

// AddInboundClient returns nil for the updated-row value by contract (see
// Runtime.AddInboundClient): the caller only needs it to re-sync a REMOTE
// mirror, and Local has no mirror to re-sync -- its one DB row already IS
// the row the write just changed.
func (l *Local) AddInboundClient(data *model.Inbound) (*model.Inbound, bool, error) {
	needRestart, err := l.inboundService.AddInboundClient(data)
	return nil, needRestart, err
}

func (l *Local) UpdateInboundClient(data *model.Inbound, clientId string) (*model.Inbound, bool, error) {
	needRestart, err := l.inboundService.UpdateInboundClient(data, clientId)
	return nil, needRestart, err
}

func (l *Local) DelInboundClient(inboundId int, clientId string) (*model.Inbound, bool, error) {
	needRestart, err := l.inboundService.DelInboundClient(inboundId, clientId)
	return nil, needRestart, err
}

func (l *Local) RestartXray(isForce bool) error {
	return l.xrayService.RestartXray(isForce)
}
