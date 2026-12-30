package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const CookieName = "tp_console_session"

type Principal struct {
	Subject   string    `json:"subject"`
	TenantID  string    `json:"tenant_id"`
	Roles     []string  `json:"roles"`
	ExpiresAt time.Time `json:"expires_at"`
	RawToken  string    `json:"-"`
}

type Verifier struct {
	issuer   string
	audience string
	client   *http.Client

	mu        sync.RWMutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

func NewVerifier(issuer, audience, caFile string) (*Verifier, error) {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
	}
	if caFile != "" {
		pemBytes, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read oidc ca file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, errors.New("invalid oidc ca pem")
		}
		tr.TLSClientConfig.RootCAs = pool
	}
	return &Verifier{
		issuer:   strings.TrimSuffix(issuer, "/"),
		audience: audience,
		client:   &http.Client{Transport: tr, Timeout: 10 * time.Second},
		keys:     make(map[string]*rsa.PublicKey),
	}, nil
}

func (v *Verifier) refreshJWKS(ctx context.Context) error {
	discReq, err := http.NewRequestWithContext(ctx, http.MethodGet, v.issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		return err
	}
	discResp, err := v.client.Do(discReq)
	if err != nil {
		return err
	}
	defer discResp.Body.Close()
	if discResp.StatusCode != http.StatusOK {
		return fmt.Errorf("oidc discovery status %d", discResp.StatusCode)
	}
	var disc struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	if err := json.NewDecoder(io.LimitReader(discResp.Body, 1<<20)).Decode(&disc); err != nil {
		return err
	}
	if disc.JWKSURI == "" {
		return errors.New("oidc discovery missing jwks_uri")
	}
	jwksReq, err := http.NewRequestWithContext(ctx, http.MethodGet, disc.JWKSURI, nil)
	if err != nil {
		return err
	}
	jwksResp, err := v.client.Do(jwksReq)
	if err != nil {
		return err
	}
	defer jwksResp.Body.Close()
	if jwksResp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks status %d", jwksResp.StatusCode)
	}
	var jwks struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(jwksResp.Body, 1<<20)).Decode(&jwks); err != nil {
		return err
	}
	parsed := make(map[string]*rsa.PublicKey)
	for _, k := range jwks.Keys {
		if k.Kty != "RSA" || k.N == "" || k.E == "" {
			continue
		}
		nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			continue
		}
		eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			continue
		}
		e := 0
		for _, b := range eBytes {
			e = (e << 8) | int(b)
		}
		if e <= 0 {
			continue
		}
		pub := &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: e}
		parsed[k.Kid] = pub
	}
	if len(parsed) == 0 {
		return errors.New("no valid RSA keys in JWKS")
	}
	v.mu.Lock()
	v.keys = parsed
	v.fetchedAt = time.Now()
	v.mu.Unlock()
	return nil
}

func (v *Verifier) getKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.RLock()
	key := v.keys[kid]
	stale := time.Since(v.fetchedAt) > 5*time.Minute
	if key == nil && kid == "" && len(v.keys) == 1 {
		for _, only := range v.keys {
			key = only
		}
	}
	v.mu.RUnlock()
	if key != nil && !stale {
		return key, nil
	}
	if err := v.refreshJWKS(ctx); err != nil {
		if key != nil {
			return key, nil
		}
		return nil, err
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if k := v.keys[kid]; k != nil {
		return k, nil
	}
	if kid == "" && len(v.keys) == 1 {
		for _, only := range v.keys {
			return only, nil
		}
	}
	return nil, errors.New("signing key not found")
}

func (v *Verifier) Verify(ctx context.Context, rawToken string) (Principal, error) {
	token := strings.TrimSpace(rawToken)
	token = strings.TrimPrefix(token, "Bearer ")
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Principal{}, errors.New("malformed JWT")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Principal{}, errors.New("invalid JWT header")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil || hdr.Alg != "RS256" {
		return Principal{}, errors.New("unsupported JWT algorithm")
	}
	pub, err := v.getKey(ctx, hdr.Kid)
	if err != nil {
		return Principal{}, err
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Principal{}, errors.New("invalid JWT signature encoding")
	}
	signedInput := parts[0] + "." + parts[1]
	digest := sha256.Sum256([]byte(signedInput))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sigBytes); err != nil {
		return Principal{}, errors.New("JWT signature verification failed")
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Principal{}, errors.New("invalid JWT payload")
	}
	var claims map[string]any
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return Principal{}, errors.New("malformed JWT claims")
	}
	iss, _ := claims["iss"].(string)
	if strings.TrimSuffix(iss, "/") != v.issuer {
		return Principal{}, errors.New("JWT issuer mismatch")
	}
	sub, _ := claims["sub"].(string)
	if sub == "" {
		return Principal{}, errors.New("JWT missing subject")
	}
	if !audienceMatches(claims["aud"], v.audience) {
		return Principal{}, errors.New("JWT audience mismatch")
	}
	now := time.Now().UTC()
	expFloat, ok := claims["exp"].(float64)
	if !ok {
		return Principal{}, errors.New("JWT missing exp")
	}
	exp := time.Unix(int64(expFloat), 0).UTC()
	if !now.Before(exp) {
		return Principal{}, errors.New("JWT expired")
	}
	if nbfFloat, ok := claims["nbf"].(float64); ok {
		nbf := time.Unix(int64(nbfFloat), 0).UTC()
		if now.Add(30 * time.Second).Before(nbf) {
			return Principal{}, errors.New("JWT not yet valid")
		}
	}
	tenantID, _ := claims["tenant_id"].(string)
	roles := extractRoles(claims)
	return Principal{
		Subject:   sub,
		TenantID:  tenantID,
		Roles:     roles,
		ExpiresAt: exp,
		RawToken:  token,
	}, nil
}

func audienceMatches(aud any, expected string) bool {
	if expected == "" {
		return true
	}
	switch v := aud.(type) {
	case string:
		return v == expected
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == expected {
				return true
			}
		}
	}
	return false
}

func extractRoles(claims map[string]any) []string {
	var out []string
	for _, key := range []string{"roles", "groups"} {
		if list, ok := claims[key].([]any); ok {
			for _, item := range list {
				if s, ok := item.(string); ok && s != "" {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

type SessionStore struct {
	mu       sync.RWMutex
	sessions map[string]Principal
}

func NewSessionStore() *SessionStore {
	return &SessionStore{sessions: make(map[string]Principal)}
}

func (s *SessionStore) Create(p Principal) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	handle := base64.RawURLEncoding.EncodeToString(raw)
	now := time.Now().UTC()
	maxExp := now.Add(8 * time.Hour)
	if p.ExpiresAt.After(maxExp) {
		p.ExpiresAt = maxExp
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, existing := range s.sessions {
		if !now.Before(existing.ExpiresAt) {
			delete(s.sessions, k)
		}
	}
	if len(s.sessions) >= 1000 {
		return "", errors.New("session store capacity exceeded")
	}
	s.sessions[handle] = p
	return handle, nil
}

func (s *SessionStore) Get(handle string) (Principal, bool) {
	if handle == "" {
		return Principal{}, false
	}
	s.mu.RLock()
	p, ok := s.sessions[handle]
	s.mu.RUnlock()
	if !ok || !time.Now().UTC().Before(p.ExpiresAt) {
		if ok {
			s.Delete(handle)
		}
		return Principal{}, false
	}
	return p, true
}

func (s *SessionStore) Delete(handle string) {
	if handle == "" {
		return
	}
	s.mu.Lock()
	delete(s.sessions, handle)
	s.mu.Unlock()
}
