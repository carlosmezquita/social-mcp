package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestMentionValidation(t *testing.T) {
	for _, c := range []struct {
		platform, rcpt, text string
		ids                  []string
		ok                   bool
	}{
		{"whatsapp", groupRecipient, "Hi @123!", []string{"123@c.us"}, true},
		{"whatsapp", groupRecipient, "Hi @123 and @456", []string{"123@lid", "456@c.us"}, true},
		{"whatsapp", groupRecipient, "Hi @all", []string{"all"}, true},
		{"whatsapp", groupRecipient, "literal @all", nil, true},
		{"whatsapp", testRecipient, "hi @123", []string{"123@c.us"}, false},
		{"instagram", "", "hi @123", []string{"123@c.us"}, false},
		{"whatsapp", groupRecipient, "@12345 / foo@123 / https://example.com/@123", []string{"123@c.us"}, true},
		{"whatsapp", groupRecipient, "hi @123", []string{"all", "123@lid"}, false},
		{"whatsapp", groupRecipient, "hi @123", []string{"123@lid", "123@c.us"}, false},
		{"whatsapp", groupRecipient, "hi @123", []string{"123@g.us"}, false},
	} {
		if e := validateMentionIDs(Target{Platform: c.platform, Recipient: c.rcpt, Text: c.text, Mentions: c.ids}); (e == nil) != c.ok {
			t.Errorf("%+v: %v", c, e)
		}
	}
}
func TestWhatsAppGroupMentionRoutes(t *testing.T) {
	a, p := setup(t)
	wa := a.Adapters["whatsapp"].(*platform)
	var posted []string
	var bodies []map[string]any
	lookups := 0
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/sessions/default":
			fmt.Fprint(w, `{"status":"WORKING"}`)
		case "/api/default/groups/" + groupRecipient + "/participants/v2":
			lookups++
			fmt.Fprint(w, `[{"id":"777@lid","pn":"44123@c.us"},{"id":"888@lid"}]`)
		default:
			if r.Method != "POST" {
				t.Error(r.URL.Path)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			posted = append(posted, r.URL.Path)
			bodies = append(bodies, body)
			fmt.Fprint(w, `{"id":"simulated"}`)
		}
	}))
	defer gw.Close()
	wa.base = gw.URL
	base := target(groupRecipient)
	base.Text = "Hi @44123 and @888!"
	base.Mentions = []string{"44123@c.us", "888@lid"}
	everyone := target(groupRecipient)
	everyone.Text = "Team update @all"
	everyone.Mentions = []string{"all"}
	plain := everyone
	plain.Mentions = nil
	link := base
	link.URL = "https://example.com/info"
	photo, err := a.S.upload(t.Context(), p, strings.NewReader("\xff\xd8\xffphoto"))
	if err != nil {
		t.Fatal(err)
	}
	video := photo
	video.MIME = "video/mp4"
	simple := base
	simple.Text = "Thanks for helping!"
	mixed := base
	mixed.Text = "Thanks @44123!"
	protected := base
	protected.Text = "foo@44123 https://example.com/@888 @441234"
	canonical := base
	canonical.Text = "Hi @777 and @888!"
	for _, c := range []struct {
		t               Target
		m               Media
		path, key, text string
		want            []any
	}{
		{simple, Media{}, "/api/sendText", "text", "@777 @888 Thanks for helping!", []any{"777@lid", "888@lid"}},
		{simple, photo, "/api/sendImage", "caption", "@777 @888 Thanks for helping!", []any{"777@lid", "888@lid"}},
		{mixed, Media{}, "/api/sendText", "text", "@888 Thanks @777!", []any{"777@lid", "888@lid"}},
		{protected, Media{}, "/api/sendText", "text", "@777 @888 foo@44123 https://example.com/@888 @441234", []any{"777@lid", "888@lid"}},
		{canonical, Media{}, "/api/sendText", "text", "Hi @777 and @888!", []any{"777@lid", "888@lid"}},
		{base, Media{}, "/api/sendText", "text", "Hi @777 and @888!", []any{"777@lid", "888@lid"}},
		{link, Media{}, "/api/sendText", "text", "Hi @777 and @888! https://example.com/info", []any{"777@lid", "888@lid"}},
		{base, photo, "/api/sendImage", "caption", "Hi @777 and @888!", []any{"777@lid", "888@lid"}},
		{base, video, "/api/sendVideo", "caption", "Hi @777 and @888!", []any{"777@lid", "888@lid"}},
		{everyone, Media{}, "/api/sendText", "text", everyone.Text, []any{"all"}},
		{plain, Media{}, "/api/sendText", "text", plain.Text, nil},
	} {
		_, err := wa.whatsapp(t.Context(), Delivery{Target: c.t}, a.C.Accounts["wa"], c.m, Media{})
		if err != nil {
			t.Fatal(err)
		}
		i := len(bodies) - 1
		b := bodies[i]
		if posted[i] != c.path || b[c.key] != c.text {
			t.Fatalf("%s %v", posted[i], b)
		}
		got, _ := b["mentions"].([]any)
		if !reflect.DeepEqual(got, c.want) {
			t.Fatalf("mentions %v, want %v", got, c.want)
		}
		if c.t.URL != "" && b["linkPreview"] != true {
			t.Fatal("lost link preview")
		}
	}
	missing := base
	missing.Text = "Hi @999"
	missing.Mentions = []string{"999@lid"}
	before := len(posted)
	if _, e := wa.whatsapp(t.Context(), Delivery{Target: missing}, a.C.Accounts["wa"], Media{}, Media{}); e == nil || len(posted) != before {
		t.Fatal("nonmember should not send")
	}
	long := simple
	long.Text = strings.Repeat("a", 4096)
	if _, e := wa.whatsapp(t.Context(), Delivery{Target: long}, a.C.Accounts["wa"], Media{}, Media{}); e == nil || len(posted) != before {
		t.Fatal("overlong tagged text must not send")
	}
	if lookups != 11 {
		t.Fatalf("%d membership checks", lookups)
	}
	base.Custom = &Preview{Title: "card"}
	if validateMentionIDs(base) == nil {
		t.Fatal("unsupported custom card accepted")
	}
	base.Custom = nil
	req := Request{Key: "group-mention-future", At: time.Now().Add(time.Hour).Format(time.RFC3339), Targets: []Target{simple}}
	ds, e := a.submit(t.Context(), p, req, true)
	if e != nil {
		t.Fatal(e)
	}
	read, e := a.S.get(t.Context(), p, ds[0].ID)
	if e != nil || !reflect.DeepEqual(read[0].Target.Mentions, base.Mentions) {
		t.Fatal("stored mentions mismatch", e)
	}
}
func TestMentionLinkPreviewScope(t *testing.T) {
	a, _ := setup(t)
	wa := a.Adapters["whatsapp"].(*platform)
	a.C.PublicPreviews = true
	msg := target(groupRecipient)
	msg.Text = "Hi @123"
	msg.Mentions = []string{"123@lid"}
	msg.URL = "https://unapproved.example/info"
	if mentionLinkPreviewAllowed(bodyText(msg), a.C.PreviewHosts) {
		t.Fatal("native preview must not bypass public fetch protections")
	}
	yes := true
	msg.Preview = &yes
	if wa.validateWhatsApp(msg, Media{}) == nil {
		t.Fatal("explicit unsupported preview accepted")
	}
	msg.Preview = nil
	if err := wa.validateWhatsApp(msg, Media{}); err != nil {
		t.Fatal(err)
	}
}
