package portalsvc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Tunnels creates and removes the per-device Cloudflare tunnels.
type Tunnels interface {
	Enabled() bool
	// Create makes a tunnel for hostname pointing at service and returns its
	// id, the DNS record id and the connector token for cloudflared.
	Create(ctx context.Context, name, hostname, service string) (tunnelID, dnsID, token string, err error)
	Delete(ctx context.Context, tunnelID, dnsID string) error
}

// Cloudflare talks to the Cloudflare API with a scoped API token.
// Needed permissions: Account › Cloudflare Tunnel › Edit and Zone › DNS › Edit
// (for the mein-zev.ch zone).
type Cloudflare struct {
	APIToken  string
	AccountID string
	ZoneID    string
	BaseURL   string
	Client    *http.Client
}

func NewCloudflare(token, account, zone string) *Cloudflare {
	return &Cloudflare{APIToken: token, AccountID: account, ZoneID: zone, BaseURL: "https://api.cloudflare.com/client/v4", Client: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Cloudflare) Enabled() bool {
	return c != nil && c.APIToken != "" && c.AccountID != "" && c.ZoneID != ""
}

type cfEnvelope struct {
	Success bool            `json:"success"`
	Errors  []cfError       `json:"errors"`
	Result  json.RawMessage `json:"result"`
}

type cfError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (c *Cloudflare) call(ctx context.Context, method, path string, in, out interface{}) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	var env cfEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return fmt.Errorf("cloudflare %s %s: HTTP %d", method, path, res.StatusCode)
	}
	if !env.Success {
		var msgs []string
		for _, e := range env.Errors {
			msgs = append(msgs, fmt.Sprintf("%d %s", e.Code, e.Message))
		}
		return fmt.Errorf("cloudflare %s %s: %s", method, path, strings.Join(msgs, "; "))
	}
	if out != nil {
		return json.Unmarshal(env.Result, out)
	}
	return nil
}

func (c *Cloudflare) Create(ctx context.Context, name, hostname, service string) (string, string, string, error) {
	if !c.Enabled() {
		return "", "", "", errors.New("cloudflare not configured")
	}
	var tun struct {
		ID string `json:"id"`
	}
	if err := c.call(ctx, http.MethodPost, "/accounts/"+c.AccountID+"/cfd_tunnel",
		map[string]interface{}{"name": name, "config_src": "cloudflare"}, &tun); err != nil {
		return "", "", "", err
	}
	cleanup := func() {
		_ = c.call(context.Background(), http.MethodDelete, "/accounts/"+c.AccountID+"/cfd_tunnel/"+tun.ID, nil, nil)
	}

	cfg := map[string]interface{}{"config": map[string]interface{}{
		"ingress": []map[string]interface{}{
			{"hostname": hostname, "service": service},
			{"service": "http_status:404"},
		},
	}}
	if err := c.call(ctx, http.MethodPut, "/accounts/"+c.AccountID+"/cfd_tunnel/"+tun.ID+"/configurations", cfg, nil); err != nil {
		cleanup()
		return "", "", "", err
	}
	var dns struct {
		ID string `json:"id"`
	}
	if err := c.call(ctx, http.MethodPost, "/zones/"+c.ZoneID+"/dns_records", map[string]interface{}{
		"type": "CNAME", "name": hostname, "content": tun.ID + ".cfargotunnel.com", "proxied": true,
		"comment": "ZEV Billing device tunnel (mein-zev.ch portal)",
	}, &dns); err != nil {
		cleanup()
		return "", "", "", err
	}
	var token string
	if err := c.call(ctx, http.MethodGet, "/accounts/"+c.AccountID+"/cfd_tunnel/"+tun.ID+"/token", nil, &token); err != nil {
		_ = c.call(context.Background(), http.MethodDelete, "/zones/"+c.ZoneID+"/dns_records/"+dns.ID, nil, nil)
		cleanup()
		return "", "", "", err
	}
	return tun.ID, dns.ID, token, nil
}

func (c *Cloudflare) Delete(ctx context.Context, tunnelID, dnsID string) error {
	if !c.Enabled() {
		return nil
	}
	var errs []string
	if dnsID != "" {
		if err := c.call(ctx, http.MethodDelete, "/zones/"+c.ZoneID+"/dns_records/"+dnsID, nil, nil); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if tunnelID != "" {
		// Drop live connections first, otherwise the tunnel cannot be deleted.
		_ = c.call(ctx, http.MethodDelete, "/accounts/"+c.AccountID+"/cfd_tunnel/"+tunnelID+"/connections", nil, nil)
		if err := c.call(ctx, http.MethodDelete, "/accounts/"+c.AccountID+"/cfd_tunnel/"+tunnelID, nil, nil); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}
