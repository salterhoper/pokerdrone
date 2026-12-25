// Package push delivers notifications to registered devices via Firebase Cloud
// Messaging (HTTP v1). It authenticates with a Google service-account JSON using
// a signed-JWT -> access-token exchange, with the token cached until expiry.
//
// If no credentials are configured the notifier is a safe no-op: the server runs
// fine without push, and the Android app still receives events over SSE.
package push

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"pokerdrone/events"
)

// serviceAccount is the subset of a Google service-account JSON we use.
type serviceAccount struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

// TokenLister supplies the current set of device registration tokens.
type TokenLister interface {
	ListDeviceTokens(ctx context.Context) ([]string, error)
	DeleteDeviceToken(ctx context.Context, token string) error
}

// FCM sends messages through Firebase Cloud Messaging.
type FCM struct {
	sa    serviceAccount
	key   *rsa.PrivateKey
	httpc *http.Client

	mu       sync.Mutex
	token    string
	tokenExp time.Time
}

// New builds an FCM client from a service-account JSON file. An empty path
// returns (nil, nil): push is simply disabled.
func New(credentialsPath string) (*FCM, error) {
	if strings.TrimSpace(credentialsPath) == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(credentialsPath)
	if err != nil {
		return nil, fmt.Errorf("read fcm credentials: %w", err)
	}
	var sa serviceAccount
	if err := json.Unmarshal(raw, &sa); err != nil {
		return nil, fmt.Errorf("parse fcm credentials: %w", err)
	}
	if sa.ProjectID == "" || sa.ClientEmail == "" || sa.PrivateKey == "" {
		return nil, fmt.Errorf("fcm credentials missing project_id/client_email/private_key")
	}
	if sa.TokenURI == "" {
		sa.TokenURI = "https://oauth2.googleapis.com/token"
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(sa.PrivateKey))
	if err != nil {
		return nil, fmt.Errorf("parse fcm private key: %w", err)
	}
	return &FCM{sa: sa, key: key, httpc: &http.Client{Timeout: 20 * time.Second}}, nil
}

// accessToken returns a cached OAuth2 access token, refreshing when near expiry.
func (f *FCM) accessToken(ctx context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.token != "" && time.Until(f.tokenExp) > time.Minute {
		return f.token, nil
	}

	now := time.Now()
	claims := jwt.MapClaims{
		"iss":   f.sa.ClientEmail,
		"scope": "https://www.googleapis.com/auth/firebase.messaging",
		"aud":   f.sa.TokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(f.key)
	if err != nil {
		return "", err
	}

	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", signed)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, f.sa.TokenURI, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := f.httpc.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 400 {
		return "", fmt.Errorf("fcm token http %d: %s", res.StatusCode, string(body))
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return "", err
	}
	f.token = tok.AccessToken
	f.tokenExp = now.Add(time.Duration(tok.ExpiresIn) * time.Second)
	return f.token, nil
}

// errUnregistered is returned for tokens FCM reports as gone, so callers prune them.
type sendResult struct {
	unregistered bool
}

// send delivers one notification to one device token.
func (f *FCM) send(ctx context.Context, deviceToken, title, body string, data map[string]string) (sendResult, error) {
	at, err := f.accessToken(ctx)
	if err != nil {
		return sendResult{}, err
	}
	msg := map[string]any{
		"message": map[string]any{
			"token":        deviceToken,
			"notification": map[string]any{"title": title, "body": body},
			"data":         data,
			"android":      map[string]any{"priority": "high"},
		},
	}
	b, _ := json.Marshal(msg)
	endpoint := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", f.sa.ProjectID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+at)
	req.Header.Set("Content-Type", "application/json")
	res, err := f.httpc.Do(req)
	if err != nil {
		return sendResult{}, err
	}
	defer res.Body.Close()
	resp, _ := io.ReadAll(res.Body)
	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone {
		return sendResult{unregistered: true}, nil
	}
	if res.StatusCode >= 400 {
		if strings.Contains(string(resp), "UNREGISTERED") {
			return sendResult{unregistered: true}, nil
		}
		return sendResult{}, fmt.Errorf("fcm send http %d: %s", res.StatusCode, string(resp))
	}
	return sendResult{}, nil
}

// Broadcast sends to every registered token, pruning stale ones.
func (f *FCM) Broadcast(ctx context.Context, store TokenLister, title, body string, data map[string]string) {
	tokens, err := store.ListDeviceTokens(ctx)
	if err != nil {
		log.Printf("push: list tokens: %v", err)
		return
	}
	for _, t := range tokens {
		res, err := f.send(ctx, t, title, body, data)
		if err != nil {
			log.Printf("push: send: %v", err)
			continue
		}
		if res.unregistered {
			_ = store.DeleteDeviceToken(ctx, t)
		}
	}
}

// Attach taps the event bus and pushes a notification when a finding is recorded
// or an action needs approval. Safe to call with a nil receiver (push disabled).
func (f *FCM) Attach(bus *events.Bus, store TokenLister) {
	if f == nil {
		return
	}
	bus.Tap(func(e events.Event) {
		var title, body string
		switch e.Type {
		case "finding":
			title = "PokerDrone — new finding"
			body = e.Message
		case "approval":
			// Only the initial "approval required" request, not resolution echoes.
			if !strings.Contains(strings.ToLower(e.Message), "required") {
				return
			}
			title = "PokerDrone — approval needed"
			body = e.Message
		default:
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		data := map[string]string{"task_id": e.TaskID, "type": e.Type}
		f.Broadcast(ctx, store, title, body, data)
	})
}
