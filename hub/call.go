package hub

import "log"

func isClientCallMessage(messageType MessageType) bool {
	switch messageType {
	case CallInvite, CallAccept, CallDecline, CallLeave:
		return true
	default:
		return false
	}
}

func clientCallMessageValid(message UserMessage) bool {
	if message.CallID == "" {
		return false
	}
	if message.Type != CallLeave && message.To == "" {
		return false
	}
	return true
}

func (h *Hub) trySendCall(user *User, message SignallingMessage) {
	if user == nil {
		return
	}
	select {
	case user.SendCall <- message:
	default:
		// Медленный клиент не должен блокировать весь hub.
		if user.conn != nil {
			_ = user.conn.Close()
		}
	}
}

func (h *Hub) userByID(userID UserID) *User {
	room, ok := h.roomByUser[userID]
	if !ok {
		return nil
	}
	return room.Users[userID]
}

func (h *Hub) sendCallIfOnline(userID UserID, message SignallingMessage) {
	user := h.userByID(userID)
	if user == nil {
		log.Printf("Call send skipped: user %s is offline type=%d callId=%s\n", userID, message.Type, message.CallID)
		return
	}
	h.trySendCall(user, message)
}

func (h *Hub) usersShareRoom(a, b UserID) bool {
	roomA, okA := h.roomByUser[a]
	roomB, okB := h.roomByUser[b]
	return okA && okB && roomA.Id == roomB.Id
}

func (c *Call) otherParty(userID UserID) (UserID, bool) {
	switch userID {
	case c.Caller:
		return c.Callee, true
	case c.Callee:
		return c.Caller, true
	default:
		return "", false
	}
}

func (h *Hub) rememberCall(call *Call) {
	h.callsByID[call.ID] = call
	h.callByUser[call.Caller] = call.ID
	h.callByUser[call.Callee] = call.ID
}

func (h *Hub) forgetCall(call *Call) {
	if call == nil {
		return
	}
	delete(h.callsByID, call.ID)
	delete(h.callByUser, call.Caller)
	delete(h.callByUser, call.Callee)
}

func (h *Hub) notifyCallEnd(to UserID, from UserID, callID string, reason string) {
	if to == "" || callID == "" {
		return
	}
	h.sendCallIfOnline(to, SignallingMessage{
		Type:   CallEnd,
		From:   from,
		To:     to,
		CallID: callID,
		Reason: reason,
	})
}

func (h *Hub) rejectCallMessage(message SignallingMessage, reason string) {
	log.Printf("Call signalling rejected: type=%d from=%s to=%s callId=%s reason=%s\n", message.Type, message.From, message.To, message.CallID, reason)
	h.notifyCallEnd(message.From, message.From, message.CallID, reason)
}

func (h *Hub) endCall(call *Call, from UserID, reason string) {
	if call == nil {
		return
	}
	endMessage := SignallingMessage{
		Type:   CallEnd,
		From:   from,
		CallID: call.ID,
		Reason: reason,
	}

	callerMessage := endMessage
	callerMessage.To = call.Caller
	h.sendCallIfOnline(call.Caller, callerMessage)

	calleeMessage := endMessage
	calleeMessage.To = call.Callee
	h.sendCallIfOnline(call.Callee, calleeMessage)

	h.forgetCall(call)
}

func (h *Hub) endCallForUser(userID UserID, reason string) {
	callID, ok := h.callByUser[userID]
	if !ok {
		return
	}
	call := h.callsByID[callID]
	if call == nil {
		delete(h.callByUser, userID)
		return
	}
	h.endCall(call, userID, reason)
}

func (h *Hub) handleSignalling(message SignallingMessage) {
	switch message.Type {
	case CallInvite:
		h.handleCallInvite(message)
	case CallAccept:
		h.handleCallAccept(message)
	case CallDecline:
		h.handleCallDecline(message)
	case CallLeave:
		h.handleCallLeave(message)
	default:
		log.Printf("Signalling dropped: unsupported type=%d from=%s callId=%s\n", message.Type, message.From, message.CallID)
	}
}

func (h *Hub) handleCallInvite(message SignallingMessage) {
	if message.To == "" || message.CallID == "" || message.From == "" {
		h.rejectCallMessage(message, CallEndReasonFailed)
		return
	}
	if message.To == message.From {
		h.rejectCallMessage(message, CallEndReasonFailed)
		return
	}
	if _, exists := h.callsByID[message.CallID]; exists {
		h.rejectCallMessage(message, CallEndReasonFailed)
		return
	}
	if _, busy := h.callByUser[message.From]; busy {
		h.rejectCallMessage(message, CallEndReasonBusy)
		return
	}
	if _, busy := h.callByUser[message.To]; busy {
		h.rejectCallMessage(message, CallEndReasonBusy)
		return
	}
	if !h.usersShareRoom(message.From, message.To) {
		h.rejectCallMessage(message, CallEndReasonUnavailable)
		return
	}
	if h.userByID(message.From) == nil || h.userByID(message.To) == nil {
		h.rejectCallMessage(message, CallEndReasonUnavailable)
		return
	}

	h.rememberCall(&Call{
		ID:     message.CallID,
		Caller: message.From,
		Callee: message.To,
		Phase:  CallPhaseRinging,
	})
	h.sendCallIfOnline(message.To, message)
}

func (h *Hub) ringingCallForCallee(message SignallingMessage) *Call {
	if message.CallID == "" {
		h.rejectCallMessage(message, CallEndReasonFailed)
		return nil
	}
	call, ok := h.callsByID[message.CallID]
	if !ok {
		h.rejectCallMessage(message, CallEndReasonFailed)
		return nil
	}
	if call.Phase != CallPhaseRinging {
		h.rejectCallMessage(message, CallEndReasonFailed)
		return nil
	}
	if message.From != call.Callee {
		// Нельзя слать CallEnd caller'у: локальный сброс разъедется с ещё живым ringing на сервере.
		log.Printf("Call signalling dropped: sender is not callee type=%d from=%s callId=%s\n", message.Type, message.From, message.CallID)
		return nil
	}
	if message.To != "" && message.To != call.Caller {
		h.rejectCallMessage(message, CallEndReasonFailed)
		return nil
	}
	return call
}

func (h *Hub) handleCallAccept(message SignallingMessage) {
	call := h.ringingCallForCallee(message)
	if call == nil {
		return
	}
	call.Phase = CallPhaseActive
	relay := message
	relay.To = call.Caller
	h.sendCallIfOnline(call.Caller, relay)

	confirm := relay
	confirm.To = call.Callee
	h.sendCallIfOnline(call.Callee, confirm)
}

func (h *Hub) handleCallDecline(message SignallingMessage) {
	call := h.ringingCallForCallee(message)
	if call == nil {
		return
	}
	relay := message
	relay.To = call.Caller
	h.sendCallIfOnline(call.Caller, relay)
	h.endCall(call, message.From, CallEndReasonDecline)
}

func (h *Hub) handleCallLeave(message SignallingMessage) {
	if message.CallID == "" || message.From == "" {
		h.rejectCallMessage(message, CallEndReasonFailed)
		return
	}
	callID, ok := h.callByUser[message.From]
	if !ok || callID != message.CallID {
		h.rejectCallMessage(message, CallEndReasonFailed)
		return
	}
	call := h.callsByID[callID]
	if call == nil {
		delete(h.callByUser, message.From)
		h.rejectCallMessage(message, CallEndReasonFailed)
		return
	}
	if _, inCall := call.otherParty(message.From); !inCall {
		h.rejectCallMessage(message, CallEndReasonFailed)
		return
	}
	h.endCall(call, message.From, CallEndReasonLeave)
}
