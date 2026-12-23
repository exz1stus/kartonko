package groups

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestForward(t *testing.T) {
	for _, test := range []struct {
		name     string
		statuses []int // The last one repeats.
		requests int
		reply    string
	}{
		{"accepted", []int{200}, 1, "hi"},
		{"backend restarts", []int{503, 502, 503, 503, 502, 503, 503, 200}, 8, "hi"},
		{"refused", []int{401}, 1, ""},
		{"broken update", []int{500}, maxErrors, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if string(body) != `{"update_id":1}` || len(r.Header.Get("X-Bot-Secret")) != 64 {
					t.Errorf("unexpected request %s", body)
				}
				w.WriteHeader(test.statuses[min(requests, len(test.statuses)-1)])
				requests++
				_, _ = w.Write([]byte(`{"reply":"hi"}`))
			}))
			defer server.Close()
			forwarder := NewForwarder(server.URL, "token")
			forwarder.wait = time.Millisecond
			reply, err := forwarder.Forward(json.RawMessage(`{"update_id":1}`))
			if reply != test.reply || (err == nil) != (test.reply != "") || requests != test.requests {
				t.Errorf("got %q, %v after %d requests", reply, err, requests)
			}
		})
	}
}
