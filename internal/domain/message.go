package domain

type MessageType string

const (
	MessageTypeJoin   MessageType = "join"
	MessageTypeMsg    MessageType = "msg"
	MessageTypeSystem MessageType = "system"
)

type Message struct {
	Type MessageType
	Name string
	Text string
}
