package room

type MessageType string

const (
	TypeJoin   MessageType = "join"
	TypeMsg    MessageType = "msg"
	TypeSystem MessageType = "system"
)

type Message struct {
	Type MessageType
	Name string
	Text string
}
