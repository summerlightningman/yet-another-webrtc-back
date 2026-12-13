package hub

type UserID = string

type UserMessage struct {
	Type   MessageType `json:"type"`
	Text   string      `json:"text"`
	To     UserID      `json:"to"`
	CallID string      `json:"call_id"`
}
