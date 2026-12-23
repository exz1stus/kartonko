package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Telegram keeps showing the previous results until a query is answered.
func TestInlineQueryIsAlwaysAnswered(t *testing.T) {
	tests := map[string]struct {
		status  int
		body    string
		results string
	}{
		"images":       {http.StatusOK, `[{"id":7,"filename":"selo"}]`, `"id":"7"`},
		"no images":    {http.StatusOK, `[]`, `[]`},
		"search error": {http.StatusInternalServerError, ``, `[]`},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var text string
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				text = r.URL.Query().Get("text")
				w.WriteHeader(test.status)
				w.Write([]byte(test.body))
			}))
			defer api.Close()
			previous := API_LOCAL
			API_LOCAL = api.URL
			defer func() { API_LOCAL = previous }()

			var answer url.Values
			telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/getMe") {
					w.Write([]byte(`{"ok":true,"result":{"id":1}}`))
					return
				}
				r.ParseForm()
				answer = r.PostForm
				w.Write([]byte(`{"ok":true,"result":true}`))
			}))
			defer telegram.Close()
			bot, err := tgbotapi.NewBotAPIWithAPIEndpoint("token", telegram.URL+"/bot%s/%s")
			if err != nil {
				t.Fatal(err)
			}

			handleInlineQuery(bot, tgbotapi.Update{InlineQuery: &tgbotapi.InlineQuery{ID: "q", Query: "хата в селі"}})

			if text != "хата в селі" {
				t.Errorf("searched for %q", text)
			}
			if answer.Get("inline_query_id") != "q" || !strings.Contains(answer.Get("results"), test.results) {
				t.Errorf("answer = %v", answer)
			}
			if answer.Get("cache_time") != "5" {
				t.Errorf("cache_time = %q", answer.Get("cache_time"))
			}
		})
	}
}
