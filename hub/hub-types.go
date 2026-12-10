package hub

type MessageType = int

const (
	Introduction MessageType = iota
	JoinRoom
	LeaveRoom
	Text
	RoomState

	CallInvite
	CallAccept
)

type RoomMessage struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	From     UserID `json:"from"`
	Datetime string `json:"datetime"`
}

type BroadcastMessage struct {
	Type      MessageType   `json:"type"`
	Roommates []Roommate    `json:"roommates,omitempty"`
	User      Roommate      `json:"user"`
	Messages  []RoomMessage `json:"messages,omitempty"`
	Text      string        `json:"text,omitempty"`
}

type Hub struct {
	rooms         map[RoomID]*Room
	roomByUser    map[UserID]*Room
	JoinRoom      chan UserPayload
	LeaveRoom     chan UserID
	Broadcast     chan BroadcastMessage
	roommateCache RoommateCache
}

func NewHub() *Hub {
	return &Hub{
		rooms:         make(map[RoomID]*Room, 100),
		roomByUser:    make(map[UserID]*Room, 100),
		JoinRoom:      make(chan UserPayload, 100),
		LeaveRoom:     make(chan UserID, 100),
		Broadcast:     make(chan BroadcastMessage, 100),
		roommateCache: NewRoommateCache(1000),
	}
}
