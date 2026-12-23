package domain

type Lifecycle interface {
	Ready() error
	Health() error
	Shutdown() error
}
