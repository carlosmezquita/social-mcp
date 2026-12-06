package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWhatsAppPollDispatch(t *testing.T) {
	for _, scheduled := range []bool{false, true} {
		a, p := setup(t)
		ctx := t.Context()
		poll := &WhatsAppPoll{Question: "Pick a day", Options: []string{"Tuesday", "Thursday"}, MultipleAnswers: scheduled}
		dest := target(groupRecipient)
		dest.Text = ""
		dest.Poll = poll
		request := Request{Key: "poll-test", Targets: []Target{dest}}
		due := time.Now().Add(time.Hour)
		if scheduled {
			request.At = due.Format(time.RFC3339)
		}
		count := 0
		gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "GET" && r.URL.Path == "/api/sessions/default" {
				fmt.Fprint(w, `{"status":"WORKING"}`)
				return
			}
			if r.Method != "POST" || r.URL.Path != "/api/sendPoll" {
				t.Errorf("unexpected path %s", r.URL.Path)
			}
			count++
			var actual map[string]any
			err := json.NewDecoder(r.Body).Decode(&actual)
			want := map[string]any{"session": "default", "chatId": groupRecipient, "poll": map[string]any{"name": poll.Question, "options": []any{"Tuesday", "Thursday"}, "multipleAnswers": scheduled}}
			if err != nil || !reflect.DeepEqual(actual, want) {
				t.Errorf("gateway payload %v, %v", actual, err)
			}
			fmt.Fprint(w, `{"id":"test-poll"}`)
		}))
		defer gw.Close()
		if _, _, err := a.validate(ctx, p, dest); err != nil {
			t.Fatal(err)
		}
		ds, e := a.submit(ctx, p, request, scheduled)
		if e != nil {
			t.Fatal(e)
		}
		again, e := a.submit(ctx, p, request, scheduled)
		if e != nil || again[0].ID != ds[0].ID {
			t.Fatal("not deduplicated", e)
		}
		if scheduled {
			if _, err := a.S.claim(ctx, time.Now(), time.Minute); !errors.Is(err, ErrMissing) {
				t.Fatal("early delivery", err)
			}
			if err := a.S.DB.Close(); err != nil {
				t.Fatal(err)
			}
			db, err := Open(ctx, a.C.DB, a.C.Media)
			if err != nil {
				t.Fatal(err)
			}
			defer db.DB.Close()
			a = New(a.C, db, a.Log)
		}
		a.Adapters["whatsapp"].(*platform).base = gw.URL
		job, e := a.S.claim(ctx, due.Add(time.Second), time.Minute)
		if e != nil || !reflect.DeepEqual(job.Target.Poll, poll) {
			t.Fatal("poll did not persist", e)
		}
		a.execute(ctx, job)
		done := assertState(t, a, p, job.ID, "published")
		if done.ExternalID != "test-poll" || count != 1 {
			t.Fatal("poll was not sent once")
		}
	}
}
func TestPollValidation(t *testing.T) {
	a, p := setup(t)
	base := target(groupRecipient)
	base.Text = ""
	base.Poll = &WhatsAppPoll{Question: "Pick", Options: []string{"A", "B"}}
	for _, change := range []func(*Target){
		func(t *Target) { t.Text = "caption" },
		func(t *Target) { t.Mentions = []string{"all"} },
		func(t *Target) { t.MediaID = "photo" },
		func(t *Target) { t.URL = "https://example.com" },
		func(t *Target) { t.Platform = "instagram"; t.Account = "ig"; t.Recipient = "" },
		func(t *Target) { t.Poll.Options = []string{"A", " a "} },
		func(t *Target) { t.Poll.Options = []string{"A"} },
		func(t *Target) { t.Poll.Options = make([]string, 13) },
		func(t *Target) { t.Poll.Question = " " },
		func(t *Target) { t.Poll.Options = []string{"A", strings.Repeat("X", 101)} },
		func(t *Target) { t.Poll.Question = strings.Repeat("X", 256) },
		func(t *Target) { t.Recipient = "123456@g.us" },
	} {
		dest := base
		c := *base.Poll
		dest.Poll = &c
		change(&dest)
		if _, _, err := a.validate(t.Context(), p, dest); err == nil {
			t.Error("invalid poll accepted")
		}
	}
}
