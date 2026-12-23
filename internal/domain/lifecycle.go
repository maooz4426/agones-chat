package domain

type Lifecycle interface {
	Ready() error
	Health() error
	Shutdown() error
	// Allocated はルームが割り当てられたときに閉じるチャネルを返す。
	Allocated() <-chan struct{}
}
