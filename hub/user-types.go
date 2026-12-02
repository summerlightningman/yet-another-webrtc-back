package hub

type UserID = string

type UserMessage struct {
	Type MessageType `json:"type"`
	Text string      `json:"text"`
}
