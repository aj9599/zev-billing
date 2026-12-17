package services

import (
	"context"
	"encoding/json"

	"github.com/aj9599/zev-billing/backend/remoteproto"
)

// Push notifications: the browser subscribes in this app (usually installed
// on the home screen from <slug>.mein-zev.ch) with the portal's public key.
// The Pi passes the subscription to mein-zev.ch, which sends the messages, so
// it can also report this Pi when it stops calling in.

// PortalCall posts in to a device endpoint of the portal and decodes the
// answer into out. ErrNotPaired when this Pi is not paired.
func (s *RemoteAccessService) PortalCall(ctx context.Context, path string, in, out interface{}) error {
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	if !cfg.paired() {
		return ErrNotPaired
	}
	tok, err := remoteproto.SignDeviceToken(cfg.DeviceSecret, cfg.DeviceID)
	if err != nil {
		return err
	}
	if in == nil {
		in = struct{}{}
	}
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return portalPost(ctx, cfg.PortalURL+path, tok, body, out)
}
