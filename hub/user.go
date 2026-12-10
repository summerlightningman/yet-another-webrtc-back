package hub

import (
	"log"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	sendBufferSize = 64
)

type User struct {
	Id          UserID `json:"id"`
	DisplayName string `json:"name"`
	hub         *Hub
	conn        *websocket.Conn
	Send        chan BroadcastMessage
}

func (u *User) ReadPump() {
	defer func() {
		u.hub.LeaveRoom <- u.Id
		_ = u.conn.Close()
	}()

	for {
		var message UserMessage
		err := u.conn.ReadJSON(&message)
		log.Println("Read Message:", message)
		if err != nil {
			log.Println("read error in user.ReadPump:", err)
			return
		}

		if message.Type != Text && message.Type != CallAccept && message.Type != CallInvite {
			return
		}
		broadcastMessage := BroadcastMessage{
			Type: message.Type,
			User: Roommate{
				Id:          u.Id,
				DisplayName: u.DisplayName,
			},
			Text: message.Text,
		}

		u.hub.Broadcast <- broadcastMessage
	}
}

func (u *User) WritePump() {
	for message := range u.Send {
		_ = u.conn.SetWriteDeadline(time.Now().Add(writeWait))

		if err := u.conn.WriteJSON(message); err != nil {
			log.Println("write error in user.WritePump:", err)
			return
		}
	}
}

func NewUser(id UserID, displayName string, hub *Hub, conn *websocket.Conn) *User {
	user := &User{
		Id:          id,
		DisplayName: displayName,
		hub:         hub,
		conn:        conn,
		Send:        make(chan BroadcastMessage, sendBufferSize),
	}

	conn.SetCloseHandler(func(code int, text string) error {
		hub.LeaveRoom <- id
		return nil
	})
	go user.ReadPump()
	go user.WritePump()

	return user
}
