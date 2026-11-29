package services

import "testing"

func TestOpenSessionWhileConnected(t *testing.T) {
	open := map[int]string{721: "abc-123", 553: "4.2"}
	if id, ok := openSessionWhileConnected(5, open); !ok || id != "abc-123" {
		t.Fatalf("car connected, paused: want open session abc-123, got %q %v", id, ok)
	}
	if _, ok := openSessionWhileConnected(1, open); ok {
		t.Fatal("disconnected car must not count as open session")
	}
	if _, ok := openSessionWhileConnected(2, open); ok {
		t.Fatal("waiting for authorization still shows the previous session energy, not open")
	}
	if _, ok := openSessionWhileConnected(5, map[int]string{553: "4.2"}); ok {
		t.Fatal("no session id: not open")
	}
	if _, ok := openSessionWhileConnected(5, map[int]string{721: "00000000-0000-0000-0000-000000000000", 553: "1"}); ok {
		t.Fatal("empty guid: not open")
	}
}
