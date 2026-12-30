package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVerifierAndSessionStore(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"issuer":   srv.URL,
				"jwks_uri": srv.URL + "/jwks",
			})
		case "/jwks":
			eBytes := big.NewInt(int64(priv.E)).Bytes()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"keys": []map[string]string{{
					"kty": "RSA",
					"kid": "test-1",
					"alg": "RS256",
					"n":   base64.RawURLEncoding.EncodeToString(priv.N.Bytes()),
					"e":   base64.RawURLEncoding.EncodeToString(eBytes),
				}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	sign := func(claims map[string]any) string {
		hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "test-1", "typ": "JWT"})
		pay, _ := json.Marshal(claims)
		input := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(pay)
		d := sha256.Sum256([]byte(input))
		sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, d[:])
		if err != nil {
			t.Fatal(err)
		}
		return input + "." + base64.RawURLEncoding.EncodeToString(sig)
	}

	v, err := NewVerifier(srv.URL, "thinkpixelag", "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	jwt := sign(map[string]any{
		"iss":       srv.URL,
		"sub":       "01a2c0e9-0636-7c97-b970-57051083923e",
		"aud":       "thinkpixelag",
		"tenant_id": "01a2c0e9-062f-7106-bb5b-f39f3edb7740",
		"roles":     []string{"agent-invoker"},
		"exp":       now.Add(time.Hour).Unix(),
	})

	p, err := v.Verify(context.Background(), jwt)
	if err != nil {
		t.Fatalf("Verify valid token failed: %v", err)
	}
	if p.Subject != "01a2c0e9-0636-7c97-b970-57051083923e" || p.TenantID != "01a2c0e9-062f-7106-bb5b-f39f3edb7740" {
		t.Fatalf("unexpected principal: %+v", p)
	}

	// Expired token must fail.
	expired := sign(map[string]any{
		"iss": srv.URL, "sub": "user-1", "aud": "thinkpixelag", "exp": now.Add(-time.Minute).Unix(),
	})
	if _, err := v.Verify(context.Background(), expired); err == nil {
		t.Fatal("expected expired JWT to fail")
	}

	// SessionStore create -> get -> delete.
	store := NewSessionStore()
	handle, err := store.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := store.Get(handle)
	if !ok || got.Subject != p.Subject {
		t.Fatalf("expected stored session, got ok=%v %+v", ok, got)
	}
	store.Delete(handle)
	if _, ok := store.Get(handle); ok {
		t.Fatal("expected deleted session to be absent")
	}
}
