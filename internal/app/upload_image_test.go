package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"image"
	"image/png"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestImageToolThroughPrivateMCP(t *testing.T) {
	a, p := setup(t)
	img := image.NewNRGBA(image.Rect(0, 0, 1100, 1100))
	rand.New(rand.NewSource(1)).Read(img.Pix)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())
	if len(encoded) <= 4<<20 || buf.Len() > maxToolImage {
		t.Fatal("fixture must exercise the expanded MCP request limit")
	}
	server := httptest.NewServer(a.HTTP())
	defer server.Close()
	h := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) { return http.DefaultTransport.RoundTrip(requestAs(r)) })}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: server.URL + "/mcp", HTTPClient: h}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "upload_image", Arguments: imageInput{Data: encoded}})
	if err != nil || res.IsError {
		t.Fatalf("upload failed: %v", err)
	}
	out, _ := json.Marshal(res.StructuredContent)
	var info uploadedImage
	if err = json.Unmarshal(out, &info); err != nil || info.Size != int64(buf.Len()) || info.ContentType != "image/png" {
		t.Fatal("incorrect upload result", err)
	}
	target := target(testRecipient)
	target.MediaID = info.MediaID
	res, err = session.CallTool(t.Context(), &mcp.CallToolParams{Name: "preview_post", Arguments: target})
	if err != nil || res.IsError {
		t.Fatal("preview failed", err)
	}
	if _, err = a.S.media(t.Context(), "another-principal", target.MediaID, false); err != ErrMissing {
		t.Fatal("image not isolated")
	}
	p.Publish = false
	if _, err = a.uploadImage(t.Context(), p, imageInput{Data: encoded}); err != ErrForbidden {
		t.Fatal("read-only principal allowed")
	}
}

func TestImageToolSources(t *testing.T) {
	a, p := setup(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	original := previewHTTP
	t.Cleanup(func() { previewHTTP = original })
	previewHTTP = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://example.com/cover.png" {
			t.Fatal("unexpected fetch")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(buf.Bytes())), Header: http.Header{}}, nil
	})}
	out, err := a.uploadImage(t.Context(), p, imageInput{ImageURL: "https://example.com/cover.png"})
	if err != nil || out.ContentType != "image/png" {
		t.Fatal("direct image failed", err)
	}
	for _, in := range []imageInput{{}, {Data: "abc!"}, {Data: "dGV4dA=="}, {Data: "a", ImageURL: "https://example.com/"}, {Data: strings.Repeat("A", base64.StdEncoding.EncodedLen(maxToolImage)+1)}, {ImageURL: "https://unapproved.example/cover.png"}} {
		if _, err := a.uploadImage(t.Context(), p, in); err == nil {
			t.Fatal("invalid source accepted")
		}
	}
}
