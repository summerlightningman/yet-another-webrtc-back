package hub

import (
	"log"

	"github.com/gorilla/websocket"
)

type UserPayload struct {
	DisplayName string
	RoomId      RoomID
	Conn        *websocket.Conn
}

func (h *Hub) roommateFromUser(user *User) Roommate {
	return h.roommateCache.RoommateFromUser(user)
}

func (h *Hub) trySend(user *User, message BroadcastMessage) {
	select {
	case user.Send <- message:
	default:
		// Медленный клиент не должен блокировать весь hub.
		_ = user.conn.Close()
	}
}

func (h *Hub) handleJoinRoom(payload UserPayload) {
	log.Printf("Join room RoomID=%s, DisplayName=%s, RoomID=%s\n", payload.RoomId, payload.DisplayName, payload.RoomId)
	room, ok := h.rooms[payload.RoomId]
	if !ok {
		room = NewRoom(payload.RoomId)
		h.rooms[payload.RoomId] = room
		log.Printf("New room with ID=%s\n", room.Id)
	}
	id := GenerateID(8, 8)
	newUser := NewUser(id, payload.DisplayName, h, payload.Conn)
	h.roomByUser[newUser.Id] = room
	log.Printf("New User=%s DisplayName=%s\n", newUser.Id, newUser.DisplayName)
	room.Join(newUser)

	h.trySend(newUser, BroadcastMessage{
		Type:      Introduction,
		Roommates: h.getRoommates(room),
		User:      h.roommateFromUser(newUser),
		Messages:  room.Messages,
	})

	log.Printf("Send to broadcast introduction to %s\n", newUser.DisplayName)
	h.broadcastRoomState(BroadcastMessage{
		Type: JoinRoom,
		User: h.roommateFromUser(newUser),
	}, room)
}

func (h *Hub) broadcastRoomState(message BroadcastMessage, room *Room) {
	if message.Type == RoomState {
		message.Messages = room.Messages
	}
	if message.Type == JoinRoom || message.Type == RoomState {
		message.Roommates = h.getRoommates(room)
	}
	h.Broadcast <- message
}

func (h *Hub) getRoommates(room *Room) []Roommate {
	roommates := make([]Roommate, 0, len(room.Users))
	for _, user := range room.Users {
		roommates = append(roommates, h.roommateFromUser(user))
	}
	return roommates
}

func (h *Hub) handleLeaveRoom(userID UserID) {
	log.Println("Leave room:", userID)
	room, ok := h.roomByUser[userID]

	if !ok {
		log.Printf("Leave room: %s not found\n", userID)
		return
	}
	user, exists := room.Users[userID]
	room.Leave(userID)
	delete(h.roomByUser, userID)
	if exists {
		log.Printf("Leave room: %s chan closed\n", userID)
		close(user.Send)
	}
	if len(room.Users) == 0 {
		log.Printf("Leave room: %s room %s removed\n", userID, room.Id)
		delete(h.rooms, room.Id)
	} else {
		log.Printf("Leave room: %s send broadcast message\n", userID)
		for _, roomUser := range room.Users {
			h.trySend(roomUser, BroadcastMessage{
				Type: LeaveRoom,
				User: h.roommateFromUser(user),
			})
		}
	}
}

func (h *Hub) Run() {
	for {
		select {
		case payload := <-h.JoinRoom:
			h.handleJoinRoom(payload)

		case message := <-h.Broadcast:
			room, ok := h.roomByUser[message.User.Id]
			if !ok {
				continue
			}
			log.Printf("Broadcast Message to RoomID=%s\n", room.Id)
			if message.Type == Text {
				message.Messages = []RoomMessage{room.OnMessage(message)} // TODO: Пересмотреть
			}

			roommates := room.Users
			for _, roommate := range roommates {
				h.trySend(roommate, message)
			}
		case message := <-h.Signalling:
			if message.To == "" || message.CallID == "" || message.To == message.From {
				log.Printf("Signalling dropped: invalid to/callId from=%s to=%s callId=%s\n", message.From, message.To, message.CallID)
				continue
			}

			senderRoom, senderOk := h.roomByUser[message.From]
			if !senderOk {
				continue
			}

			toRoom, toOk := h.roomByUser[message.To]
			if !toOk {
				log.Printf("Signalling: recipient %s not found (from=%s)\n", message.To, message.From)
				continue
			}
			if senderRoom.Id != toRoom.Id {
				log.Printf("Signalling: room mismatch %s %s\n", senderRoom.Id, toRoom.Id)
				continue
			}

			to, ok := toRoom.Users[message.To]
			if !ok {
				log.Printf("Signalling: user %s not in room %s\n", message.To, toRoom.Id)
				continue
			}
			to.SendCall <- message

		case userID := <-h.LeaveRoom:
			h.handleLeaveRoom(userID)
		}
	}
}
