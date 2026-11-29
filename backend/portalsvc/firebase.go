package portalsvc

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Identity is a verified Firebase user.
type Identity struct {
	UID           string
	Email         string
	EmailVerified bool
	Name          string
	Provider      string
}

// TokenVerifier checks the ID token the portal page sends with each request.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (*Identity, error)
}

// FirebaseVerifier verifies Firebase Auth ID tokens without the Admin SDK:
// RS256 signed by Google, keys from the public securetoken endpoint.
type FirebaseVerifier struct {
	ProjectID string
	CertsURL  string
	Client    *http.Client

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	expires time.Time
}

const firebaseCertsURL = "https://www.googleapis.com/robot/v1/metadata/x509/securetoken@system.gserviceaccount.com"

func NewFirebaseVerifier(projectID string) *FirebaseVerifier {
	return &FirebaseVerifier{ProjectID: projectID, CertsURL: firebaseCertsURL, Client: &http.Client{Timeout: 10 * time.Second}}
}

func (v *FirebaseVerifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if k, ok := v.keys[kid]; ok && time.Now().Before(v.expires) {
		return k, nil
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, v.CertsURL, nil)
	res, err := v.Client.Do(req)
	if err != nil {
		if k, ok := v.keys[kid]; ok { // keep working on a brief Google hiccup
			return k, nil
		}
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("certs: HTTP %d", res.StatusCode)
	}
	var certs map[string]string
	if err := json.NewDecoder(res.Body).Decode(&certs); err != nil {
		return nil, err
	}
	keys := map[string]*rsa.PublicKey{}
	for id, p := range certs {
		block, _ := pem.Decode([]byte(p))
		if block == nil {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		if pk, ok := cert.PublicKey.(*rsa.PublicKey); ok {
			keys[id] = pk
		}
	}
	v.keys = keys
	v.expires = time.Now().Add(maxAge(res.Header.Get("Cache-Control"), time.Hour))
	k, ok := keys[kid]
	if !ok {
		return nil, errors.New("unknown key id")
	}
	return k, nil
}

func maxAge(cc string, def time.Duration) time.Duration {
	for _, part := range strings.Split(cc, ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "max-age=") {
			if n, err := strconv.Atoi(strings.TrimPrefix(part, "max-age=")); err == nil && n > 0 {
				return time.Duration(n) * time.Second
			}
		}
	}
	return def
}

// Verify checks signature, issuer, audience, expiry and subject.
func (v *FirebaseVerifier) Verify(ctx context.Context, token string) (*Identity, error) {
	issuer := "https://securetoken.google.com/" + v.ProjectID
	parsed, err := jwt.Parse(token, func(t *jwt.Token) (interface{}, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("no key id")
		}
		return v.key(ctx, kid)
	}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(issuer), jwt.WithAudience(v.ProjectID),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithLeeway(30*time.Second))
	if err != nil {
		return nil, err
	}
	c, _ := parsed.Claims.(jwt.MapClaims)
	id := &Identity{}
	id.UID, _ = c["sub"].(string)
	if id.UID == "" || len(id.UID) > 128 {
		return nil, errors.New("bad subject")
	}
	if at, ok := c["auth_time"].(float64); !ok || time.Unix(int64(at), 0).After(time.Now().Add(30*time.Second)) {
		return nil, errors.New("bad auth_time")
	}
	id.Email, _ = c["email"].(string)
	id.EmailVerified, _ = c["email_verified"].(bool)
	id.Name, _ = c["name"].(string)
	if fb, ok := c["firebase"].(map[string]interface{}); ok {
		id.Provider, _ = fb["sign_in_provider"].(string)
	}
	return id, nil
}

// DevVerifier accepts "dev:<email>[:<name>]" tokens. Only for local testing,
// never with a public https address (the server refuses that combination).
type DevVerifier struct{}

func (DevVerifier) Verify(_ context.Context, token string) (*Identity, error) {
	rest, ok := strings.CutPrefix(token, "dev:")
	if !ok || rest == "" {
		return nil, errors.New("not a dev token")
	}
	email, name, _ := strings.Cut(rest, ":")
	return &Identity{UID: "dev-" + strings.ToLower(email), Email: email, EmailVerified: true, Name: name, Provider: "dev"}, nil
}
