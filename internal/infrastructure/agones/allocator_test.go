package agones

import (
	"errors"
	"testing"

	agonesv1 "agones.dev/agones/pkg/apis/agones/v1"
	allocationv1 "agones.dev/agones/pkg/apis/allocation/v1"
	"agones.dev/agones/pkg/client/clientset/versioned/fake"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	"github.com/maooz4426/agones-chat/internal/domain"
)

const (
	testNamespace = "default"
	testFleet     = "chat-server"
)

var errForbidden = errors.New("forbidden")

func TestAllocatorAllocate(t *testing.T) {
	tests := []struct {
		name       string
		publicHost string
		status     allocationv1.GameServerAllocationStatus
		createErr  error
		wantAddr   string
		wantErr    bool
	}{
		{
			name: "正常: 割り当てた GameServer のアドレスとポートを返す",
			status: allocationv1.GameServerAllocationStatus{
				State:   allocationv1.GameServerAllocationAllocated,
				Address: "192.168.49.2",
				Ports:   []agonesv1.GameServerStatusPort{{Name: "ws", Port: 7042}},
			},
			wantAddr: "192.168.49.2:7042",
		},
		{
			name:       "正常: public-host があれば、ホストをそれに置き換える",
			publicHost: "127.0.0.1",
			status: allocationv1.GameServerAllocationStatus{
				State:   allocationv1.GameServerAllocationAllocated,
				Address: "192.168.49.2",
				Ports:   []agonesv1.GameServerStatusPort{{Name: "ws", Port: 7042}},
			},
			wantAddr: "127.0.0.1:7042",
		},
		{
			name:    "異常: Ready な GameServer がないとエラーを返す",
			status:  allocationv1.GameServerAllocationStatus{State: allocationv1.GameServerAllocationUnAllocated},
			wantErr: true,
		},
		{
			name:    "異常: GameServer にポートがないとエラーを返す",
			status:  allocationv1.GameServerAllocationStatus{State: allocationv1.GameServerAllocationAllocated, Address: "192.168.49.2"},
			wantErr: true,
		},
		{
			name:      "異常: API がエラーを返すとエラーを返す",
			createErr: errForbidden,
			wantErr:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := fake.NewSimpleClientset()
			var got *allocationv1.GameServerAllocation
			client.PrependReactor("create", "gameserverallocations", func(action k8stesting.Action) (bool, runtime.Object, error) {
				if tt.createErr != nil {
					return true, nil, tt.createErr
				}
				got = action.(k8stesting.CreateAction).GetObject().(*allocationv1.GameServerAllocation)
				res := got.DeepCopy()
				res.Status = tt.status
				return true, res, nil
			})
			a := NewAllocator(client, testNamespace, testFleet, tt.publicHost)

			addr, err := a.Allocate(t.Context(), "abcd1234")

			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if addr != tt.wantAddr {
				t.Errorf("addr = %q, want %q", addr, tt.wantAddr)
			}
			if got == nil {
				return
			}
			if fleet := got.Spec.Selectors[0].MatchLabels[agonesv1.FleetNameLabel]; fleet != testFleet {
				t.Errorf("selector fleet = %q, want %q", fleet, testFleet)
			}
			if id := got.Spec.MetaPatch.Labels[RoomIDLabel]; id != "abcd1234" {
				t.Errorf("room id label = %q, want %q", id, "abcd1234")
			}
		})
	}
}

func TestAllocatorLookup(t *testing.T) {
	gameServer := func(name, roomID string, state agonesv1.GameServerState) *agonesv1.GameServer {
		return &agonesv1.GameServer{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: testNamespace,
				Labels:    map[string]string{agonesv1.FleetNameLabel: testFleet, RoomIDLabel: roomID},
			},
			Status: agonesv1.GameServerStatus{
				State:   state,
				Address: "192.168.49.2",
				Ports:   []agonesv1.GameServerStatusPort{{Name: "ws", Port: 7042}},
			},
		}
	}
	objects := []runtime.Object{
		gameServer("gs-open", "abcd1234", agonesv1.GameServerStateAllocated),
		gameServer("gs-closing", "dead0000", agonesv1.GameServerStateShutdown),
	}

	tests := []struct {
		name       string
		id         domain.RoomID
		publicHost string
		listErr    error
		wantAddr   string
		wantErr    error
	}{
		{name: "正常: ラベルが一致する Allocated の GameServer のアドレスを返す", id: "abcd1234", wantAddr: "192.168.49.2:7042"},
		{name: "正常: public-host があれば、ホストをそれに置き換える", id: "abcd1234", publicHost: "127.0.0.1", wantAddr: "127.0.0.1:7042"},
		{name: "異常: ラベルが一致する GameServer がないと ErrRoomNotFound を返す", id: "ffff9999", wantErr: domain.ErrRoomNotFound},
		{name: "異常: Shutdown 中の GameServer は返さない", id: "dead0000", wantErr: domain.ErrRoomNotFound},
		{name: "異常: ラベルの値にできない ID は ErrRoomNotFound を返す", id: "a b", wantErr: domain.ErrRoomNotFound},
		{name: "異常: API がエラーを返すとそのエラーを返す", id: "abcd1234", listErr: errForbidden, wantErr: errForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := fake.NewSimpleClientset(objects...)
			if tt.listErr != nil {
				client.PrependReactor("list", "gameservers", func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, nil, tt.listErr
				})
			}
			a := NewAllocator(client, testNamespace, testFleet, tt.publicHost)

			addr, err := a.Lookup(t.Context(), tt.id)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if addr != tt.wantAddr {
				t.Errorf("addr = %q, want %q", addr, tt.wantAddr)
			}
		})
	}
}
