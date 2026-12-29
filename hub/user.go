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
	SendCall    chan SignallingMessage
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

		if isClientCallMessage(message.Type) {
			if !clientCallMessageValid(message) {
				log.Println("drop signalling message: empty to or callId", message)
				continue
			}

			signallingMessage := SignallingMessage{
				Type:   message.Type,
				From:   u.Id,
				To:     message.To,
				CallID: message.CallID,
			}
			u.hub.Signalling <- signallingMessage
			continue
		}

		if message.Type != Text {
			log.Println("drop non-text client message", message)
			continue
		}

		broadcastMessage := BroadcastMessage{
			Type: Text,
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
	for {
		select {
		case message, ok := <-u.Send:
			if !ok {
				return
			}
			if u.conn == nil {
				return
			}
			_ = u.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := u.conn.WriteJSON(message); err != nil {
				log.Println("write error in user.WritePump.Send:", err)
				return
			}
		case message, ok := <-u.SendCall:
			if !ok {
				return
			}
			if u.conn == nil {
				return
			}
			_ = u.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := u.conn.WriteJSON(message); err != nil {
				log.Println("write error in user.WritePump.SendCall:", err)
				return
			}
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
		SendCall:    make(chan SignallingMessage, sendBufferSize),
	}

	go user.ReadPump()
	go user.WritePump()

	return user
}
