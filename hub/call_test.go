package hub

import (
	"testing"
	"time"
)

func testUser(id UserID, name string) *User {
	return &User{
		Id:          id,
		DisplayName: name,
		Send:        make(chan BroadcastMessage, sendBufferSize),
		SendCall:    make(chan SignallingMessage, sendBufferSize),
	}
}

func testHubWithRoom(users ...*User) (*Hub, *Room) {
	hub := NewHub()
	room := NewRoom("room-1")
	hub.rooms[room.Id] = room
	for _, user := range users {
		room.Join(user)
		hub.roomByUser[user.Id] = room
	}
	return hub, room
}

func recvCall(t *testing.T, user *User) SignallingMessage {
	t.Helper()
	select {
	case message := <-user.SendCall:
		return message
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for call message for %s", user.Id)
		return SignallingMessage{}
	}
}

func expectNoCall(t *testing.T, user *User) {
	t.Helper()
	select {
	case message := <-user.SendCall:
		t.Fatalf("user %s unexpectedly received %+v", user.Id, message)
	default:
	}
}

func TestCallInviteRelaysOnlyToCallee(t *testing.T) {
	caller := testUser("alice", "Alice")
	callee := testUser("bob", "Bob")
	other := testUser("carol", "Carol")
	hub, _ := testHubWithRoom(caller, callee, other)

	hub.handleCallInvite(SignallingMessage{
		Type:   CallInvite,
		From:   caller.Id,
		To:     callee.Id,
		CallID: "call-1",
	})

	got := recvCall(t, callee)
	if got.Type != CallInvite || got.From != caller.Id || got.To != callee.Id || got.CallID != "call-1" {
		t.Fatalf("unexpected invite: %+v", got)
	}
	expectNoCall(t, caller)
	expectNoCall(t, other)

	call := hub.callsByID["call-1"]
	if call == nil || call.Phase != CallPhaseRinging || call.Caller != caller.Id || call.Callee != callee.Id {
		t.Fatalf("call was not stored as ringing: %+v", call)
	}
}

func TestCallInviteDropsSelfBusyAndUnknown(t *testing.T) {
	caller := testUser("alice", "Alice")
	callee := testUser("bob", "Bob")
	hub, _ := testHubWithRoom(caller, callee)

	hub.handleCallInvite(SignallingMessage{Type: CallInvite, From: caller.Id, To: caller.Id, CallID: "self"})
	selfEnd := recvCall(t, caller)
	if selfEnd.Type != CallEnd || selfEnd.CallID != "self" || selfEnd.Reason != CallEndReasonFailed {
		t.Fatalf("self-call should notify caller: %+v", selfEnd)
	}
	expectNoCall(t, callee)
	if len(hub.callsByID) != 0 {
		t.Fatal("self-call should not create a call")
	}

	hub.handleCallInvite(SignallingMessage{Type: CallInvite, From: caller.Id, To: "missing", CallID: "missing-peer"})
	missingEnd := recvCall(t, caller)
	if missingEnd.Type != CallEnd || missingEnd.CallID != "missing-peer" || missingEnd.Reason != CallEndReasonUnavailable {
		t.Fatalf("missing peer invite should notify caller: %+v", missingEnd)
	}
	if len(hub.callsByID) != 0 {
		t.Fatal("invite to missing user should be dropped")
	}

	hub.handleCallInvite(SignallingMessage{Type: CallInvite, From: caller.Id, To: callee.Id, CallID: "call-1"})
	_ = recvCall(t, callee)

	hub.handleCallInvite(SignallingMessage{Type: CallInvite, From: caller.Id, To: callee.Id, CallID: "call-2"})
	busyEnd := recvCall(t, caller)
	if busyEnd.Type != CallEnd || busyEnd.CallID != "call-2" || busyEnd.Reason != CallEndReasonBusy {
		t.Fatalf("busy invite should notify caller: %+v", busyEnd)
	}
	expectNoCall(t, callee)
	if _, ok := hub.callsByID["call-2"]; ok {
		t.Fatal("busy users should not start a second call")
	}
}

func TestCallAcceptRequiresCalleeWhileRinging(t *testing.T) {
	caller := testUser("alice", "Alice")
	callee := testUser("bob", "Bob")
	hub, _ := testHubWithRoom(caller, callee)

	hub.handleCallInvite(SignallingMessage{Type: CallInvite, From: caller.Id, To: callee.Id, CallID: "call-1"})
	_ = recvCall(t, callee)

	hub.handleCallAccept(SignallingMessage{Type: CallAccept, From: caller.Id, To: callee.Id, CallID: "call-1"})
	expectNoCall(t, caller)
	expectNoCall(t, callee)
	if hub.callsByID["call-1"].Phase != CallPhaseRinging {
		t.Fatal("caller must not be able to accept")
	}

	hub.handleCallAccept(SignallingMessage{Type: CallAccept, From: callee.Id, To: caller.Id, CallID: "stale"})
	staleEnd := recvCall(t, callee)
	if staleEnd.Type != CallEnd || staleEnd.CallID != "stale" {
		t.Fatalf("stale accept should notify callee: %+v", staleEnd)
	}
	expectNoCall(t, caller)

	hub.handleCallAccept(SignallingMessage{Type: CallAccept, From: callee.Id, To: caller.Id, CallID: "call-1"})
	got := recvCall(t, caller)
	if got.Type != CallAccept || got.From != callee.Id || got.CallID != "call-1" {
		t.Fatalf("unexpected accept: %+v", got)
	}
	confirm := recvCall(t, callee)
	if confirm.Type != CallAccept || confirm.CallID != "call-1" || confirm.To != callee.Id {
		t.Fatalf("callee should receive accept confirmation: %+v", confirm)
	}
	if hub.callsByID["call-1"].Phase != CallPhaseActive {
		t.Fatal("call should be active after accept")
	}
}

func TestCallDeclineSendsDeclineThenCallEndToBoth(t *testing.T) {
	caller := testUser("alice", "Alice")
	callee := testUser("bob", "Bob")
	other := testUser("carol", "Carol")
	hub, _ := testHubWithRoom(caller, callee, other)

	hub.handleCallInvite(SignallingMessage{Type: CallInvite, From: caller.Id, To: callee.Id, CallID: "call-1"})
	_ = recvCall(t, callee)

	hub.handleCallDecline(SignallingMessage{Type: CallDecline, From: callee.Id, To: caller.Id, CallID: "call-1"})

	decline := recvCall(t, caller)
	if decline.Type != CallDecline || decline.From != callee.Id || decline.CallID != "call-1" {
		t.Fatalf("unexpected decline: %+v", decline)
	}
	callerEnd := recvCall(t, caller)
	calleeEnd := recvCall(t, callee)
	if callerEnd.Type != CallEnd || callerEnd.Reason != CallEndReasonDecline || callerEnd.CallID != "call-1" {
		t.Fatalf("unexpected caller CallEnd: %+v", callerEnd)
	}
	if calleeEnd.Type != CallEnd || calleeEnd.Reason != CallEndReasonDecline || calleeEnd.To != callee.Id {
		t.Fatalf("unexpected callee CallEnd: %+v", calleeEnd)
	}
	expectNoCall(t, other)
	if len(hub.callsByID) != 0 || len(hub.callByUser) != 0 {
		t.Fatal("declined call should be forgotten")
	}
}

func TestCallLeaveEndsRingingAndActiveCalls(t *testing.T) {
	caller := testUser("alice", "Alice")
	callee := testUser("bob", "Bob")
	other := testUser("carol", "Carol")
	hub, _ := testHubWithRoom(caller, callee, other)

	hub.handleCallInvite(SignallingMessage{Type: CallInvite, From: caller.Id, To: callee.Id, CallID: "call-1"})
	_ = recvCall(t, callee)

	hub.handleCallLeave(SignallingMessage{Type: CallLeave, From: other.Id, CallID: "call-1"})
	foreignEnd := recvCall(t, other)
	if foreignEnd.Type != CallEnd || foreignEnd.CallID != "call-1" {
		t.Fatalf("foreign leave should notify sender: %+v", foreignEnd)
	}
	expectNoCall(t, caller)
	expectNoCall(t, callee)

	hub.handleCallLeave(SignallingMessage{Type: CallLeave, From: caller.Id, CallID: "call-1"})
	callerEnd := recvCall(t, caller)
	calleeEnd := recvCall(t, callee)
	if callerEnd.Type != CallEnd || callerEnd.Reason != CallEndReasonLeave {
		t.Fatalf("unexpected caller CallEnd: %+v", callerEnd)
	}
	if calleeEnd.Type != CallEnd || calleeEnd.Reason != CallEndReasonLeave {
		t.Fatalf("unexpected callee CallEnd: %+v", calleeEnd)
	}
	expectNoCall(t, other)

	hub.handleCallInvite(SignallingMessage{Type: CallInvite, From: caller.Id, To: callee.Id, CallID: "call-2"})
	_ = recvCall(t, callee)
	hub.handleCallAccept(SignallingMessage{Type: CallAccept, From: callee.Id, To: caller.Id, CallID: "call-2"})
	_ = recvCall(t, caller)
	_ = recvCall(t, callee)

	hub.handleCallLeave(SignallingMessage{Type: CallLeave, From: callee.Id, CallID: "call-2"})
	_ = recvCall(t, caller)
	_ = recvCall(t, callee)
	if len(hub.callsByID) != 0 {
		t.Fatal("hangup should forget the active call")
	}
}

func TestLeaveRoomEndsCallForPeer(t *testing.T) {
	caller := testUser("alice", "Alice")
	callee := testUser("bob", "Bob")
	other := testUser("carol", "Carol")
	hub, room := testHubWithRoom(caller, callee, other)

	hub.handleCallInvite(SignallingMessage{Type: CallInvite, From: caller.Id, To: callee.Id, CallID: "call-1"})
	_ = recvCall(t, callee)
	hub.handleCallAccept(SignallingMessage{Type: CallAccept, From: callee.Id, To: caller.Id, CallID: "call-1"})
	_ = recvCall(t, caller)
	_ = recvCall(t, callee)

	hub.handleLeaveRoom(caller.Id)

	peerEnd := recvCall(t, callee)
	if peerEnd.Type != CallEnd || peerEnd.Reason != CallEndReasonPeerLeft || peerEnd.From != caller.Id {
		t.Fatalf("unexpected peer CallEnd: %+v", peerEnd)
	}
	leavingEnd := recvCall(t, caller)
	if leavingEnd.Type != CallEnd || leavingEnd.Reason != CallEndReasonPeerLeft {
		t.Fatalf("leaving user should still receive CallEnd while online: %+v", leavingEnd)
	}
	expectNoCall(t, other)

	select {
	case leave := <-callee.Send:
		if leave.Type != LeaveRoom || leave.User.Id != caller.Id {
			t.Fatalf("unexpected LeaveRoom for callee: %+v", leave)
		}
	default:
		t.Fatal("callee should receive LeaveRoom")
	}
	select {
	case leave := <-other.Send:
		if leave.Type != LeaveRoom || leave.User.Id != caller.Id {
			t.Fatalf("unexpected LeaveRoom for other: %+v", leave)
		}
	default:
		t.Fatal("remaining users should receive LeaveRoom")
	}
	if _, stillInRoom := room.Users[caller.Id]; stillInRoom {
		t.Fatal("leaving user should be removed from the room")
	}
	if len(hub.callsByID) != 0 {
		t.Fatal("call should be forgotten after peer leave")
	}

	if _, ok := <-caller.Send; ok {
		t.Fatal("leaving user Send channel should be closed")
	}
	if _, ok := <-caller.SendCall; ok {
		t.Fatal("leaving user SendCall channel should be closed")
	}
}

func TestClientCallMessageValidation(t *testing.T) {
	if !isClientCallMessage(CallLeave) || isClientCallMessage(CallEnd) || isClientCallMessage(Text) {
		t.Fatal("client call message classification is wrong")
	}
	if clientCallMessageValid(UserMessage{Type: CallLeave, CallID: "call-1"}) != true {
		t.Fatal("CallLeave should be valid without to")
	}
	if clientCallMessageValid(UserMessage{Type: CallInvite, CallID: "call-1"}) {
		t.Fatal("CallInvite without to should be invalid")
	}
	if clientCallMessageValid(UserMessage{Type: CallLeave}) {
		t.Fatal("CallLeave without callId should be invalid")
	}
}

func TestStaleCallLeaveNotifiesSender(t *testing.T) {
	caller := testUser("alice", "Alice")
	callee := testUser("bob", "Bob")
	hub, _ := testHubWithRoom(caller, callee)

	hub.handleCallLeave(SignallingMessage{Type: CallLeave, From: caller.Id, CallID: "missing"})
	got := recvCall(t, caller)
	if got.Type != CallEnd || got.CallID != "missing" || got.Reason != CallEndReasonFailed {
		t.Fatalf("stale leave should notify sender: %+v", got)
	}
	expectNoCall(t, callee)
}

func TestGlareInviteNotifiesBusyCaller(t *testing.T) {
	alice := testUser("alice", "Alice")
	bob := testUser("bob", "Bob")
	hub, _ := testHubWithRoom(alice, bob)

	hub.handleCallInvite(SignallingMessage{Type: CallInvite, From: alice.Id, To: bob.Id, CallID: "call-a"})
	_ = recvCall(t, bob)

	hub.handleCallInvite(SignallingMessage{Type: CallInvite, From: bob.Id, To: alice.Id, CallID: "call-b"})
	bobEnd := recvCall(t, bob)
	if bobEnd.Type != CallEnd || bobEnd.CallID != "call-b" || bobEnd.Reason != CallEndReasonBusy {
		t.Fatalf("glare invite should notify busy caller: %+v", bobEnd)
	}
	if hub.callsByID["call-a"] == nil {
		t.Fatal("original call should stay ringing")
	}
	expectNoCall(t, alice)
}
