package hub

import (
	"fmt"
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
	log.Printf("New User=%s DisplayName=%s\n", newUser.Id, newUser.DisplayName)
	room.Join(newUser)
	h.roomByUser[newUser.Id] = room

	h.Broadcast <- BroadcastMessage{
		Type: RoomState,
		User: h.roommateFromUser(newUser),
	}

	log.Printf("Send to broadcast introduction to %s\n", newUser.DisplayName)
}

func (h *Hub) getRoommates(room *Room) []Roommate {
	roommates := make([]Roommate, 0, len(room.Users))
	for _, user := range room.Users {
		roommates = append(roommates, h.roommateFromUser(user))
	}
	return roommates
}

func (h *Hub) handleLeaveRoom(userID UserID) {
	room, ok := h.roomByUser[userID]
	if !ok {
		return
	}
	user, exists := room.Users[userID]
	room.Leave(userID)
	delete(h.roomByUser, userID)
	if exists {
		close(user.Send)
	}
	if len(room.Users) == 0 {
		delete(h.rooms, room.Id)
	} else {
		message := BroadcastMessage{
			Type: RoomState,
			Room: room,
			Text: fmt.Sprintf("Пользователь %s покинул комнату", user.DisplayName),
		}
		h.Broadcast <- message
	}
}

func (h *Hub) handleRoomUpdate(userID UserID) {}

func (h *Hub) Run() {
	for {
		select {
		case payload := <-h.joinRoom:
			h.handleJoinRoom(payload)

		case message := <-h.Broadcast:
			room, ok := h.roomByUser[message.User.Id]
			if !ok {
				h.handleLeaveRoom(message.User.Id)
				continue
			}
			switch message.Type {
			case RoomState:
				roommates := h.getRoommates(room)
				for _, user := range room.Users {
					message := BroadcastMessage{
						Type:      RoomState,
						Roommates: roommates,
						Room:      room,
						User:      h.roommateFromUser(user),
						Text:      message.Text,
					}
					h.trySend(user, message)
				}
			}
		case userID := <-h.LeaveRoom:
			h.handleLeaveRoom(userID)
		}
	}
}
