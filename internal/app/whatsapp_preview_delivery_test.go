package app

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestWhatsAppPreviewDelivery(t *testing.T) {
	writes := 0
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "GET" {
			w.Write([]byte(`{"status":"WORKING"}`))
			return
		}
		writes++
		if r.URL.Path != "/api/send/link-custom-preview" {
			t.Errorf("unexpected send route %s", r.URL.Path)
		}
		var payload struct {
			Preview struct {
				Title string
				Image struct{ Data string }
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Preview.Title == "" || payload.Preview.Image.Data == "" {
			t.Error("missing preview")
		}
		w.Write([]byte(`{"id":"accepted"}`))
	}))
	defer bridge.Close()
	p := platform{kind: "whatsapp", base: bridge.URL, http: bridge.Client(), app: &Service{C: Config{WAHAKey: "test", PublicPreviews: true}, Log: slog.Default()}}
	account := Account{ID: "wa", Session: "default"}
	send := func(link string) error {
		_, err := p.whatsapp(t.Context(), Delivery{Target: Target{Text: link, Recipient: "12345678@c.us"}}, account, Media{}, Media{})
		return err
	}
	if err := send("https://127.0.0.1/"); err == nil || writes != 0 {
		t.Fatal("failed preview reached provider")
	}
	if link := os.Getenv("SOCIAL_TEST_WHATSAPP_PREVIEW"); link != "" {
		if err := send(link); err != nil || writes != 1 {
			t.Fatalf("writes=%d err=%v", writes, err)
		}
	}
}
