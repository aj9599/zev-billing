package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aj9599/zev-billing/backend/remoteproto"
)

func TestPortalCallPush(t *testing.T) {
	db := newTestDB(t)
	secret := remoteproto.NewSecret()
	var got remoteproto.DevicePushSub
	portal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if _, err := remoteproto.VerifyDeviceToken(tok, func(string) (string, bool) { return secret, true }); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case remoteproto.PushKeyPath:
			json.NewEncoder(w).Encode(remoteproto.PushKey{PublicKey: "BKEY"})
		case remoteproto.PushSubscribePath:
			json.NewDecoder(r.Body).Decode(&got)
			if got.Endpoint == "bad" {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error":"push_endpoint"}`))
				return
			}
			w.Write([]byte(`{"ok":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer portal.Close()
	ra := NewRemoteAccessService(db, "jwt", t.TempDir(), func() string { return "i" }, func() string { return "v" }, nil)
	ctx := context.Background()
	if err := ra.PortalCall(ctx, remoteproto.PushKeyPath, nil, nil); err != ErrNotPaired {
		t.Fatalf("unpaired: %v", err)
	}
	ra.mu.Lock()
	ra.cfg = remoteConfig{PortalURL: portal.URL, DeviceID: "dev_1", DeviceSecret: secret}
	ra.mu.Unlock()
	var key remoteproto.PushKey
	if err := ra.PortalCall(ctx, remoteproto.PushKeyPath, nil, &key); err != nil || key.PublicKey != "BKEY" {
		t.Fatalf("key: %v %+v", err, key)
	}
	sub := remoteproto.DevicePushSub{Endpoint: "https://web.push.apple.com/x", User: "admin", Prefs: remoteproto.PushPrefs{Meters: true, DeviceAfterMin: 30}}
	if err := ra.PortalCall(ctx, remoteproto.PushSubscribePath, sub, nil); err != nil || got.User != "admin" || got.Prefs.DeviceAfterMin != 30 {
		t.Fatalf("subscribe: %v %+v", err, got)
	}
	sub.Endpoint = "bad"
	if err := ra.PortalCall(ctx, remoteproto.PushSubscribePath, sub, nil); err == nil || !strings.Contains(err.Error(), "unknown push service") {
		t.Fatalf("bad endpoint error: %v", err)
	}
}
