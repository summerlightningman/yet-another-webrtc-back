package hub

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

func (r *Room) OnMessage(message RoomMessage) {
	r.Messages = append(r.Messages, message)
}
