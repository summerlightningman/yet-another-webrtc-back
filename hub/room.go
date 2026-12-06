package hub

import "time"

type RoomID = string

type Room struct {
	Id       RoomID
	Users    map[UserID]*User
	Messages []RoomMessage
}

func NewRoom(id RoomID) *Room {
	return &Room{
		Id:    id,
		Users: make(map[UserID]*User),
	}
}

func (r *Room) Join(user *User) {
	r.Users[user.Id] = user
}

func (r *Room) Leave(userId UserID) {
	delete(r.Users, userId)
}

func (r *Room) OnMessage(message BroadcastMessage) RoomMessage {
	roomMessage := RoomMessage{
		ID:       GenerateID(10, 15),
		Text:     message.Text,
		From:     message.User.Id,
		Datetime: time.Now().Format("2006-01-02 15:04:05"),
	}
	r.Messages = append(r.Messages, roomMessage)
	return roomMessage
}
