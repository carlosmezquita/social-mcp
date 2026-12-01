package app

import (
	"bytes"
	"encoding/base64"
	"image/jpeg"
	"net/netip"
	"os"
	"strings"
	"testing"
)

func TestOpenGraphTags(t *testing.T) {
	tags := graphTags(strings.NewReader("<head><meta content='One &amp; Two' property='og:title'><meta name='og:image' content='/cover.jpg'><meta property='og:image' content='/second'></head>"))
	if tags["og:title"] != "One & Two" || tags["og:image"] != "/cover.jpg" {
		t.Fatal(tags)
	}
}
func TestPreviewAddresses(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "169.254.169.254", "100.100.100.100", "10.1.2.3", "::1", "224.0.0.1"} {
		if publicPreviewIP(netip.MustParseAddr(s)) {
			t.Fatal(s)
		}
	}
}
func TestLiveOpenGraph(t *testing.T) {
	links := os.Getenv("SOCIAL_TEST_OG_LINKS")
	if links == "" {
		t.Skip("live preview check")
	}
	for _, link := range strings.Fields(links) {
		card, err := openGraphCard(t.Context(), link)
		if err != nil {
			t.Errorf("%s: %v", link, err)
			continue
		}
		img := card["image"].(fields)
		b, err := base64.StdEncoding.DecodeString(img["data"].(string))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %v, JPEG %dx%d", link, card["title"], cfg.Width, cfg.Height)
	}
}
