package usecase

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/maooz4426/agones-chat/internal/domain"
)

type fakeLifecycle struct {
	mu                      sync.Mutex
	ready, health, shutdown int
	allocated               chan struct{}
}

var _ domain.Lifecycle = (*fakeLifecycle)(nil)

func (f *fakeLifecycle) Ready() error    { f.mu.Lock(); defer f.mu.Unlock(); f.ready++; return nil }
func (f *fakeLifecycle) Health() error   { f.mu.Lock(); defer f.mu.Unlock(); f.health++; return nil }
func (f *fakeLifecycle) Shutdown() error { f.mu.Lock(); defer f.mu.Unlock(); f.shutdown++; return nil }

func (f *fakeLifecycle) Allocated() <-chan struct{} { return f.allocated }

func newAllocatedLifecycle() *fakeLifecycle {
	lc := &fakeLifecycle{allocated: make(chan struct{})}
	close(lc.allocated)
	return lc
}

func (f *fakeLifecycle) counts() (ready, health, shutdown int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ready, f.health, f.shutdown
}

type fakeMember struct{ name string }

var _ domain.Member = (*fakeMember)(nil)

func (f *fakeMember) Name() string           { return f.name }
func (f *fakeMember) Deliver(domain.Message) {}

func newStarted(t *testing.T, cfg ChatroomConfig) (*ChatroomService, *fakeLifecycle) {
	t.Helper()
	lc := newAllocatedLifecycle()
	return startWith(t, lc, cfg), lc
}

func startWith(t *testing.T, lc *fakeLifecycle, cfg ChatroomConfig) *ChatroomService {
	t.Helper()
	s := NewChatroomService(lc, cfg)
	if err := s.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}

func isDone(s *ChatroomService, wait time.Duration) bool {
	select {
	case <-s.Done():
		return true
	case <-time.After(wait):
		return false
	}
}

func TestChatroomServiceLifecycleCalls(t *testing.T) {
	tests := []struct {
		name           string
		healthInterval time.Duration
		wantReady      int
		wantMinHealth  int
	}{
		{name: "正常: Start で Ready を1回呼ぶ", healthInterval: time.Hour, wantReady: 1, wantMinHealth: 0},
		{name: "正常: Health を一定間隔で繰り返し呼ぶ", healthInterval: 5 * time.Millisecond, wantReady: 1, wantMinHealth: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, lc := newStarted(t, ChatroomConfig{IdleTimeout: time.Hour, HealthInterval: tt.healthInterval})

			deadline := time.Now().Add(time.Second)
			for {
				_, health, _ := lc.counts()
				if health >= tt.wantMinHealth {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("health = %d, want >= %d", health, tt.wantMinHealth)
				}
				time.Sleep(5 * time.Millisecond)
			}
			if ready, _, _ := lc.counts(); ready != tt.wantReady {
				t.Errorf("ready = %d, want %d", ready, tt.wantReady)
			}
		})
	}
}

func TestChatroomServiceShutdown(t *testing.T) {
	tests := []struct {
		name         string
		idleTimeout  time.Duration
		joins        int
		leaves       int
		wait         time.Duration
		wantDone     bool
		wantShutdown int
	}{
		{
			name:         "正常: 最後の1人が抜けると Shutdown する",
			idleTimeout:  time.Hour,
			joins:        2,
			leaves:       2,
			wait:         time.Second,
			wantDone:     true,
			wantShutdown: 1,
		},
		{
			name:         "正常: ほかの参加者が残っている間は Shutdown しない",
			idleTimeout:  time.Hour,
			joins:        2,
			leaves:       1,
			wait:         50 * time.Millisecond,
			wantDone:     false,
			wantShutdown: 0,
		},
		{
			name:         "正常: だれも入室しないまま idle-timeout が過ぎると Shutdown する",
			idleTimeout:  10 * time.Millisecond,
			wait:         time.Second,
			wantDone:     true,
			wantShutdown: 1,
		},
		{
			name:         "正常: 入室があると idle-timeout が過ぎても Shutdown しない",
			idleTimeout:  30 * time.Millisecond,
			joins:        1,
			wait:         60 * time.Millisecond,
			wantDone:     false,
			wantShutdown: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, lc := newStarted(t, ChatroomConfig{IdleTimeout: tt.idleTimeout, HealthInterval: time.Hour})
			members := make([]*fakeMember, tt.joins)
			for i := range members {
				members[i] = &fakeMember{name: "member"}
				if err := s.Join(members[i]); err != nil {
					t.Fatal(err)
				}
			}
			for _, m := range members[:tt.leaves] {
				s.Leave(m)
			}

			if done := isDone(s, tt.wait); done != tt.wantDone {
				t.Fatalf("done = %v, want %v", done, tt.wantDone)
			}
			if _, _, shutdown := lc.counts(); shutdown != tt.wantShutdown {
				t.Errorf("shutdown = %d, want %d", shutdown, tt.wantShutdown)
			}
		})
	}
}

func TestChatroomServiceIdleTimeoutAfterAllocation(t *testing.T) {
	tests := []struct {
		name         string
		allocate     bool
		joinFirst    bool
		wait         time.Duration
		wantDone     bool
		wantShutdown int
	}{
		{
			name:         "正常: 割り当てられるまでは idle-timeout が過ぎても Shutdown しない",
			allocate:     false,
			wait:         60 * time.Millisecond,
			wantDone:     false,
			wantShutdown: 0,
		},
		{
			name:         "正常: 割り当てられてから idle-timeout が過ぎると Shutdown する",
			allocate:     true,
			wait:         time.Second,
			wantDone:     true,
			wantShutdown: 1,
		},
		{
			name:         "正常: 割り当てより前に入室があると、割り当て後も Shutdown しない",
			allocate:     true,
			joinFirst:    true,
			wait:         60 * time.Millisecond,
			wantDone:     false,
			wantShutdown: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lc := &fakeLifecycle{allocated: make(chan struct{})}
			s := startWith(t, lc, ChatroomConfig{IdleTimeout: 10 * time.Millisecond, HealthInterval: time.Hour})
			if tt.joinFirst {
				if err := s.Join(&fakeMember{name: "taro"}); err != nil {
					t.Fatal(err)
				}
			}
			if tt.allocate {
				close(lc.allocated)
			}

			if done := isDone(s, tt.wait); done != tt.wantDone {
				t.Fatalf("done = %v, want %v", done, tt.wantDone)
			}
			if _, _, shutdown := lc.counts(); shutdown != tt.wantShutdown {
				t.Errorf("shutdown = %d, want %d", shutdown, tt.wantShutdown)
			}
		})
	}
}

func TestChatroomServiceJoin(t *testing.T) {
	tests := []struct {
		name          string
		shutdownFirst bool
		wantErr       error
	}{
		{name: "正常: Start の後は入室できる", shutdownFirst: false, wantErr: nil},
		{name: "異常: Shutdown の後は入室できない", shutdownFirst: true, wantErr: domain.ErrRoomClosed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			idle := time.Hour
			if tt.shutdownFirst {
				idle = time.Millisecond
			}
			s, _ := newStarted(t, ChatroomConfig{IdleTimeout: idle, HealthInterval: time.Hour})
			if tt.shutdownFirst && !isDone(s, time.Second) {
				t.Fatal("service did not shut down")
			}

			err := s.Join(&fakeMember{name: "taro"})

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
