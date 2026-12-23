// Package groups passes updates from group chats on to the backend, which shows
// their images on the discover page.
package groups

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const (
	maxWait = 30 * time.Second
	// maxErrors is how often an update may fail before it is skipped, so that a
	// broken one does not stop the bot.
	maxErrors = 5
)

type Forwarder struct {
	url    string
	secret string
	client http.Client
	wait   time.Duration // Before the first retry.
}

func NewForwarder(backend, token string) *Forwarder {
	// The backend computes the same in internal/discover/telegram/bot.go.
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("kartonko-updates"))
	return &Forwarder{
		url:    backend + "/discover/telegram/updates",
		secret: hex.EncodeToString(mac.Sum(nil)),
		client: http.Client{Timeout: 30 * time.Second},
		wait:   time.Second,
	}
}

// Forward returns what to reply to the group, if anything. It waits while the
// backend is down, because Telegram sends every update only once.
func (f *Forwarder) Forward(update json.RawMessage) (reply string, err error) {
	wait := f.wait
	for failures := 0; ; {
		status, reply, err := f.send(update)
		switch {
		case err == nil && status == http.StatusOK:
			return reply, nil
		case err == nil && status < 500:
			return "", fmt.Errorf("backend refused the update with status %d", status)
		case err == nil && status == http.StatusInternalServerError:
			if failures++; failures == maxErrors {
				return "", fmt.Errorf("backend failed %d times", failures)
			}
		}
		fmt.Printf("backend is not available (status %d, %v), trying again in %s\n", status, err, wait)
		time.Sleep(wait)
		wait = min(wait*2, maxWait)
	}
}

func (f *Forwarder) send(update json.RawMessage) (status int, reply string, err error) {
	req, err := http.NewRequest(http.MethodPost, f.url, bytes.NewReader(update))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Bot-Secret", f.secret)
	res, err := f.client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	var body struct {
		Reply string `json:"reply"`
	}
	if res.StatusCode == http.StatusOK {
		err = json.NewDecoder(res.Body).Decode(&body)
	}
	return res.StatusCode, body.Reply, err
}
