package hub

type MessageType = int

const (
	Introduction MessageType = iota
	JoinRoom
	LeaveRoom
	Text
	RoomState

	CallInvite  // A -> B
	CallAccept  // B -> A
	CallDecline // B -> A
	CallLeave   // Any
	CallEnd     // Server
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

type SignallingMessage struct {
	Type   MessageType `json:"type"`
	From   UserID      `json:"from"`
	To     UserID      `json:"to"`
	CallID string      `json:"callId"`
	Reason string      `json:"reason,omitempty"`
}

type CallPhase string

const (
	CallPhaseRinging CallPhase = "ringing"
	CallPhaseActive  CallPhase = "active"
)

const (
	CallEndReasonLeave       = "leave"
	CallEndReasonDecline     = "decline"
	CallEndReasonPeerLeft    = "peer_left"
	CallEndReasonBusy        = "busy"
	CallEndReasonUnavailable = "unavailable"
	CallEndReasonFailed      = "failed"
)

type Call struct {
	ID     string
	Caller UserID
	Callee UserID
	Phase  CallPhase
}

type Hub struct {
	rooms         map[RoomID]*Room
	roomByUser    map[UserID]*Room
	callsByID     map[string]*Call
	callByUser    map[UserID]string
	JoinRoom      chan UserPayload
	LeaveRoom     chan UserID
	Broadcast     chan BroadcastMessage
	Signalling    chan SignallingMessage
	roommateCache RoommateCache
}

func NewHub() *Hub {
	return &Hub{
		rooms:         make(map[RoomID]*Room, 100),
		roomByUser:    make(map[UserID]*Room, 100),
		callsByID:     make(map[string]*Call, 100),
		callByUser:    make(map[UserID]string, 100),
		JoinRoom:      make(chan UserPayload, 100),
		LeaveRoom:     make(chan UserID, 100),
		Broadcast:     make(chan BroadcastMessage, 100),
		Signalling:    make(chan SignallingMessage, 100),
		roommateCache: NewRoommateCache(1000),
	}
}
