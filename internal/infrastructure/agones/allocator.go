package agones

import (
	"context"
	"fmt"
	"net"
	"strconv"

	agonesv1 "agones.dev/agones/pkg/apis/agones/v1"
	allocationv1 "agones.dev/agones/pkg/apis/allocation/v1"
	"agones.dev/agones/pkg/client/clientset/versioned"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/maooz4426/agones-chat/internal/domain"
)

// RoomIDLabel は、割り当てた GameServer にルームの ID を付けるラベル。Lookup はこのラベルで探す。
const RoomIDLabel = "agones-chat/room-id"

// Allocator は k8s API で GameServerAllocation を作り、Fleet の Ready な GameServer をルームに割り当てる。
type Allocator struct {
	client     versioned.Interface
	namespace  string
	fleet      string
	publicHost string
}

var _ domain.Allocator = (*Allocator)(nil)

// NewAllocator の publicHost が空でなければ、GameServer のアドレスの代わりにクライアントへ返す。
// minikube ではノードの IP に Mac から届かないので、127.0.0.1 を渡す。
func NewAllocator(client versioned.Interface, namespace, fleet, publicHost string) *Allocator {
	return &Allocator{client: client, namespace: namespace, fleet: fleet, publicHost: publicHost}
}

func (a *Allocator) Allocate(ctx context.Context, id domain.RoomID) (string, error) {
	gsa := &allocationv1.GameServerAllocation{
		Spec: allocationv1.GameServerAllocationSpec{
			Selectors: []allocationv1.GameServerSelector{{
				LabelSelector: metav1.LabelSelector{MatchLabels: map[string]string{agonesv1.FleetNameLabel: a.fleet}},
			}},
			MetaPatch: allocationv1.MetaPatch{Labels: map[string]string{RoomIDLabel: string(id)}},
		},
	}
	res, err := a.client.AllocationV1().GameServerAllocations(a.namespace).Create(ctx, gsa, metav1.CreateOptions{})
	if err != nil {
		return "", fmt.Errorf("create game server allocation: %w", err)
	}
	if res.Status.State != allocationv1.GameServerAllocationAllocated {
		return "", fmt.Errorf("allocation state is %s", res.Status.State)
	}
	return a.addr(res.Status.Address, res.Status.Ports)
}

func (a *Allocator) Lookup(ctx context.Context, id domain.RoomID) (string, error) {
	// ラベルの値にできない ID は、どの GameServer にも付いていない。
	if errs := validation.IsValidLabelValue(string(id)); len(errs) > 0 {
		return "", domain.ErrRoomNotFound
	}
	list, err := a.client.AgonesV1().GameServers(a.namespace).List(ctx, metav1.ListOptions{
		LabelSelector: labels.SelectorFromSet(labels.Set{RoomIDLabel: string(id)}).String(),
	})
	if err != nil {
		return "", fmt.Errorf("list game servers: %w", err)
	}
	for _, gs := range list.Items {
		if gs.Status.State == agonesv1.GameServerStateAllocated {
			return a.addr(gs.Status.Address, gs.Status.Ports)
		}
	}
	return "", domain.ErrRoomNotFound
}

func (a *Allocator) addr(address string, ports []agonesv1.GameServerStatusPort) (string, error) {
	if len(ports) == 0 {
		return "", fmt.Errorf("game server has no port")
	}
	host := address
	if a.publicHost != "" {
		host = a.publicHost
	}
	return net.JoinHostPort(host, strconv.Itoa(int(ports[0].Port))), nil
}
