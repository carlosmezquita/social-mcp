package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"golang.org/x/net/html"
)

// Resolve once and dial that exact public IPv4 address. Redirects and CDN
// images pass through the same transport and URL checks as the event page.
func publicPreviewDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "443" {
		return nil, errors.New("invalid preview port")
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil {
		return nil, err
	}
	local, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		ip = ip.Unmap()
		if !publicPreviewIP(ip) {
			return nil, errors.New("non-public preview host")
		}
		for _, a := range local {
			p, e := netip.ParsePrefix(a.String())
			if e == nil && p.Addr().Unmap() == ip {
				return nil, errors.New("local preview host")
			}
		}
	}
	d := net.Dialer{Timeout: 4 * time.Second}
	for _, ip := range ips {
		conn, e := d.DialContext(ctx, "tcp4", net.JoinHostPort(ip.Unmap().String(), port))
		if e == nil {
			return conn, nil
		}
		err = e
	}
	if err == nil {
		err = errors.New("no usable preview address")
	}
	return nil, err
}
func publicPreviewIP(ip netip.Addr) bool {
	if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4"} {
		if netip.MustParsePrefix(p).Contains(ip) {
			return false
		}
	}
	return true
}

var previewHTTP = &http.Client{Transport: &http.Transport{DialContext: publicPreviewDial, MaxResponseHeaderBytes: 64 << 10, DisableKeepAlives: true}, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || !validURL(req.URL.String()) {
		return errors.New("invalid preview redirect")
	}
	return nil
}}

func previewResponse(ctx context.Context, raw string) (*http.Response, error) {
	if !validURL(raw) {
		return nil, errors.New("invalid preview URL")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; SocialMCP/1.0; link preview)")
	res, err := previewHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("preview HTTP status %d", res.StatusCode)
	}
	return res, nil
}
func graphTags(r io.Reader) map[string]string {
	tags := map[string]string{}
	z := html.NewTokenizer(io.LimitReader(r, 2<<20))
	for {
		t := z.Next()
		if t == html.ErrorToken {
			return tags
		}
		if t != html.StartTagToken && t != html.SelfClosingTagToken {
			continue
		}
		tok := z.Token()
		if tok.Data == "body" {
			return tags
		}
		if tok.Data != "meta" {
			continue
		}
		var property, name, content string
		for _, a := range tok.Attr {
			switch a.Key {
			case "property":
				property = a.Val
			case "name":
				name = a.Val
			case "content":
				content = strings.TrimSpace(a.Val)
			}
		}
		if property == "" {
			property = name
		}
		property = strings.ToLower(property)
		switch property {
		case "og:title", "og:description", "og:image", "og:image:url", "og:image:secure_url":
			if tags[property] == "" {
				tags[property] = content
			}
		}
	}
}
func graphCover(data []byte) (fields, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 16000000 {
		return nil, errors.New("unsupported cover")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	longest := max(cfg.Width, cfg.Height)
	scale := min(longest, 1000)
	dst := image.NewRGBA(image.Rect(0, 0, max(1, cfg.Width*scale/longest), max(1, cfg.Height*scale/longest)))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	if err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 84}); err != nil {
		return nil, err
	}
	return fields{"mimetype": "image/jpeg", "filename": "cover.jpg", "data": base64.StdEncoding.EncodeToString(out.Bytes())}, nil
}
func openGraphCard(parent context.Context, link string) (fields, error) {
	ctx, cancel := context.WithTimeout(parent, 18*time.Second)
	defer cancel()
	page, err := previewResponse(ctx, link)
	if err != nil {
		return nil, err
	}
	tags := graphTags(page.Body)
	page.Body.Close()
	if tags["og:title"] == "" {
		return nil, errors.New("missing Open Graph title")
	}
	lastErr := errors.New("no usable Open Graph cover")
	for _, key := range []string{"og:image:secure_url", "og:image", "og:image:url"} {
		raw := tags[key]
		if raw == "" {
			continue
		}
		ref, e := url.Parse(raw)
		if e != nil {
			continue
		}
		res, e := previewResponse(ctx, page.Request.URL.ResolveReference(ref).String())
		if e != nil {
			lastErr = e
			continue
		}
		data, e := io.ReadAll(io.LimitReader(res.Body, (8<<20)+1))
		res.Body.Close()
		if e != nil || len(data) > 8<<20 {
			continue
		}
		cover, e := graphCover(data)
		if e != nil {
			lastErr = e
		}
		if e == nil {
			return fields{"url": link, "title": tags["og:title"], "description": tags["og:description"], "image": cover}, nil
		}
	}
	return nil, lastErr
}
