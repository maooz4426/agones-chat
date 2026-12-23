package agones

import (
	"fmt"
	"sync"

	agonesv1 "agones.dev/agones/pkg/apis/agones/v1"
	"agones.dev/agones/pkg/sdk"
	sdkgo "agones.dev/agones/sdks/go"

	"github.com/maooz4426/agones-chat/internal/domain"
)

// Lifecycle は Agones の SDK で GameServer の状態を伝える。SDK は同じ Pod の sidecar と通信する。
type Lifecycle struct {
	sdk       *sdkgo.SDK
	once      sync.Once
	allocated chan struct{}
}

var _ domain.Lifecycle = (*Lifecycle)(nil)

func NewLifecycle() (*Lifecycle, error) {
	s, err := sdkgo.NewSDK()
	if err != nil {
		return nil, fmt.Errorf("connect to agones sdk: %w", err)
	}
	l := &Lifecycle{sdk: s, allocated: make(chan struct{})}
	err = s.WatchGameServer(func(gs *sdk.GameServer) {
		if gs.GetStatus().GetState() == string(agonesv1.GameServerStateAllocated) {
			l.once.Do(func() { close(l.allocated) })
		}
	})
	if err != nil {
		return nil, fmt.Errorf("watch game server: %w", err)
	}
	return l, nil
}

func (l *Lifecycle) Ready() error {
	return l.sdk.Ready()
}

func (l *Lifecycle) Health() error {
	return l.sdk.Health()
}

func (l *Lifecycle) Shutdown() error {
	return l.sdk.Shutdown()
}

func (l *Lifecycle) Allocated() <-chan struct{} {
	return l.allocated
}
