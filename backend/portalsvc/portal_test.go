package portalsvc

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Überbauung Bachmatt": "ueberbauung-bachmatt",
		"MFH Lindenweg 12":    "mfh-lindenweg-12",
		"  --Café Rösti!! ":   "cafe-roesti",
		"":                    "",
	}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
	if validSlug("www") || validSlug("-a") || !validSlug("bachmatt") {
		t.Error("validSlug")
	}
}

func TestFirebaseVerifier(t *testing.T) {
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		json.NewEncoder(w).Encode(map[string]string{"k1": certPEM})
	}))
	defer srv.Close()

	v := NewFirebaseVerifier("zev-proj")
	v.CertsURL = srv.URL
	now := time.Now()
	sign := func(mod func(jwt.MapClaims), kid string) string {
		c := jwt.MapClaims{
			"iss": "https://securetoken.google.com/zev-proj", "aud": "zev-proj", "sub": "uid-1",
			"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "auth_time": now.Unix(),
			"email": "a@b.ch", "email_verified": true, "firebase": map[string]interface{}{"sign_in_provider": "google.com"},
		}
		if mod != nil {
			mod(c)
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, c)
		tok.Header["kid"] = kid
		s, _ := tok.SignedString(key)
		return s
	}

	id, err := v.Verify(context.Background(), sign(nil, "k1"))
	if err != nil || id.UID != "uid-1" || !id.EmailVerified || id.Provider != "google.com" {
		t.Fatalf("valid token: %v %+v", err, id)
	}
	bad := map[string]string{
		"wrong audience": sign(func(c jwt.MapClaims) { c["aud"] = "other" }, "k1"),
		"wrong issuer":   sign(func(c jwt.MapClaims) { c["iss"] = "https://evil" }, "k1"),
		"expired":        sign(func(c jwt.MapClaims) { c["exp"] = now.Add(-time.Hour).Unix() }, "k1"),
		"no subject":     sign(func(c jwt.MapClaims) { c["sub"] = "" }, "k1"),
		"unknown key":    sign(nil, "k2"),
	}
	for name, tok := range bad {
		if _, err := v.Verify(context.Background(), tok); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// HS256 token "signed" with the public key must never pass.
	hs := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"iss": "https://securetoken.google.com/zev-proj", "aud": "zev-proj", "sub": "x", "exp": now.Add(time.Hour).Unix()})
	hs.Header["kid"] = "k1"
	hsTok, _ := hs.SignedString([]byte(certPEM))
	if _, err := v.Verify(context.Background(), hsTok); err == nil {
		t.Error("HS256 accepted")
	}
}

func TestAccessRights(t *testing.T) {
	s, err := OpenStore(t.TempDir() + "/p.db")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	inst, _ := s.ResolveAccount("u-inst", "arno@x.ch", "Arno", true)
	// Invitation by e-mail, linked on first sign-in.
	inv, _ := s.InviteAccount("Marco@X.ch", "Marco", RoleOwner, inst.ID)
	if !inv.Pending {
		t.Fatal("invite should be pending")
	}
	marco, _ := s.ResolveAccount("u-marco", "marco@x.ch", "", false)
	if marco.ID != inv.ID || marco.Pending {
		t.Fatalf("invitation not linked: %+v", marco)
	}
	eve, _ := s.ResolveAccount("u-eve", "eve@x.ch", "", false)

	d := &Device{ID: "dev_1", Name: "A", Slug: "a", Secret: "s"}
	d.OwnerID.Int64, d.OwnerID.Valid = marco.ID, true
	if err := s.InsertDevice(d); err != nil {
		t.Fatal(err)
	}
	d, _ = s.DeviceByID("dev_1")
	if !s.CanOpen(inst, d) || !s.CanOpen(marco, d) || s.CanOpen(eve, d) {
		t.Fatal("CanOpen")
	}
	uids, _ := s.AllowedUIDs(d)
	if len(uids) != 2 {
		t.Fatalf("allowed before grant: %v", uids)
	}
	s.SetAccess(eve.ID, []string{"dev_1"})
	if !s.CanOpen(eve, d) || CanManage(eve, d) {
		t.Fatal("granted access")
	}
	s.SetAccess(eve.ID, nil)
	if s.CanOpen(eve, d) {
		t.Fatal("revoked access")
	}
	list, _ := s.DevicesFor(eve)
	if len(list) != 0 {
		t.Fatal("eve sees devices")
	}
}
