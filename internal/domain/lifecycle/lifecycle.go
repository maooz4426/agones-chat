package lifecycle

type Lifecycle interface {
	Ready() error
	Health() error
	Shutdown() error
}
