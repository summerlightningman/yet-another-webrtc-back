package hub

type MessageType = int

const (
	JoinUser MessageType = iota
	LeaveUser
	Text
	RoomState
)

type RoomMessage struct {
	ID       string
	Text     string
	From     UserID
	Datetime string
}

type BroadcastMessage struct {
	Type      MessageType
	Roommates []Roommate
	User      Roommate
	Messages  []RoomMessage
	Text      string
	Room      *Room
}

type Hub struct {
	rooms         map[RoomID]*Room
	roomByUser    map[UserID]*Room
	joinRoom      chan UserPayload
	LeaveRoom     chan UserID
	Broadcast     chan BroadcastMessage
	roommateCache RoommateCache
}

func NewHub() *Hub {
	return &Hub{
		rooms:         make(map[RoomID]*Room, 100),
		roomByUser:    make(map[UserID]*Room, 100),
		joinRoom:      make(chan UserPayload, 100),
		LeaveRoom:     make(chan UserID, 100),
		Broadcast:     make(chan BroadcastMessage, 100),
		roommateCache: NewRoommateCache(1000),
	}
}
