package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type clientEntry struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

type agentTransport struct{ authorization string }

func (t agentTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	req := r.Clone(r.Context())
	req.Header.Set("Authorization", t.authorization)
	return http.DefaultTransport.RoundTrip(req)
}

// preview is a separate MCP client. It needs only the agent profile, never the server's env or database.
func preview(args []string) error {
	flags := flag.NewFlagSet("preview", flag.ContinueOnError)
	config := flags.String("config", "/etc/social-mcp/client.json", "MCP client profile")
	targetPath := flags.String("target", "", "preview target JSON file (defaults to the guided setup example)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage: social-mcp preview [--config FILE] [--target FILE]")
	}
	data, err := os.ReadFile(*config)
	if err != nil {
		return err
	}
	var profile struct {
		Servers map[string]clientEntry `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &profile); err != nil {
		return err
	}
	entry := profile.Servers["social-mcp"]
	u, err := url.Parse(entry.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())) || entry.Headers["Authorization"] == "" {
		return errors.New("client profile requires an HTTPS or loopback HTTP endpoint and an Authorization header")
	}
	target := json.RawMessage(`{"platform":"linkedin","account_id":"sample-linkedin","text":"My first Social MCP preview"}`)
	if *targetPath != "" {
		target, err = os.ReadFile(*targetPath)
		if err != nil {
			return err
		}
	}
	if !json.Valid(target) {
		return errors.New("invalid target JSON")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "social-mcp-preview", Version: "0.1.2"}, nil)
	h := &http.Client{Transport: agentTransport{entry.Headers["Authorization"]}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: entry.URL, HTTPClient: h}, nil)
	if err != nil {
		return fmt.Errorf("connect to MCP: %w", err)
	}
	defer session.Close()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "preview_post", Arguments: target})
	if err != nil {
		return err
	}
	if result.IsError {
		for _, part := range result.Content {
			if message, ok := part.(*mcp.TextContent); ok {
				return fmt.Errorf("preview_post: %s", message.Text)
			}
		}
		return errors.New("preview_post rejected the target")
	}
	return json.NewEncoder(os.Stdout).Encode(result.StructuredContent)
}
