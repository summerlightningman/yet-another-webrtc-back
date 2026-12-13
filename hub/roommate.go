package hub

import "errors"

type Roommate struct {
	Id          UserID `json:"id"`
	DisplayName string `json:"name"`
}

type RoommateInCache struct {
	value Roommate
	next  *RoommateInCache
	prev  *RoommateInCache
}

type RoommateCache struct {
	head *RoommateInCache
	lru  map[UserID]*RoommateInCache
	max  int
	tail *RoommateInCache
}

func (c *RoommateCache) put(userId UserID, value Roommate) {
	item, ok := c.lru[userId]
	if !ok {
		item = &RoommateInCache{value: value}
		if len(c.lru) == c.max {
			delete(c.lru, c.tail.prev.value.Id)
			c.detach(c.tail.prev)
		}
		c.lru[userId] = item
	} else {
		c.lru[userId].value = value
	}
	c.promote(item)
}

func (c *RoommateCache) get(userId UserID) (Roommate, error) {
	item, ok := c.lru[userId]
	if !ok {
		return Roommate{}, errors.New("not found")
	}

	c.promote(item)
	return item.value, nil
}

func (c *RoommateCache) promote(item *RoommateInCache) {
	if item.prev != nil {
		c.detach(item)
	}
	item.next = c.head.next
	item.prev = c.head
	item.next.prev = item
	item.prev.next = item
}

func (c *RoommateCache) detach(item *RoommateInCache) {
	prev := item.prev
	next := item.next
	prev.next = next
	next.prev = prev
}

func (c *RoommateCache) RoommateFromUser(user *User) Roommate {
	roommate, err := c.get(user.Id)
	if err != nil {
		newRoommate := Roommate{
			Id:          user.Id,
			DisplayName: user.DisplayName,
		}
		c.put(user.Id, newRoommate)
		return newRoommate
	}
	c.put(user.Id, roommate)

	return roommate
}

func NewRoommateCache(size int) RoommateCache {
	cache := RoommateCache{
		lru:  make(map[UserID]*RoommateInCache),
		max:  size,
		head: &RoommateInCache{},
		tail: &RoommateInCache{},
	}
	cache.head.next = cache.tail
	cache.tail.prev = cache.head
	return cache
}
