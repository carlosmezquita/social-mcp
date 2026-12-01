package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func (p *platform) linkedin(ctx context.Context, t Target, a Account, m Media, token string) (Result, error) {
	payload := fields{
		"author": a.RemoteID, "commentary": bodyText(t), "visibility": "PUBLIC", "lifecycleState": "PUBLISHED",
		"distribution":              fields{"feedDistribution": "MAIN_FEED", "targetEntities": []any{}, "thirdPartyDistributionChannels": []any{}},
		"isReshareDisabledByAuthor": false,
	}
	if m.ID != "" {
		key, err := p.uploadLinkedIn(ctx, a, m, token)
		if err != nil {
			return Result{}, err
		}
		payload["content"] = fields{"media": fields{"id": key}}
	} else if t.LinkTitle != "" {
		payload["commentary"] = t.Text
		payload["content"] = fields{"article": fields{"source": t.URL, "title": t.LinkTitle, "description": t.LinkDescription}}
	}
	h, err := p.json(ctx, http.MethodPost, "/rest/posts", token, payload, nil, true)
	return confirmed(h.Get("X-RestLi-Id"), err)
}

type linkedUpload struct {
	Value struct {
		Image string `json:"image"`
		Video string `json:"video"`
		Token string `json:"uploadToken"`
		URL   string `json:"uploadUrl"`
		Parts []struct {
			URL   string `json:"uploadUrl"`
			First int64  `json:"firstByte"`
			Last  int64  `json:"lastByte"`
		} `json:"uploadInstructions"`
	}
}

func (p *platform) linkedPut(ctx context.Context, address, token string, r io.Reader, size int64) (http.Header, error) {
	u, err := url.Parse(address)
	if err != nil || !validURL(address) {
		return nil, fail("permanent", "provider supplied an invalid upload URL")
	}
	host := strings.ToLower(u.Hostname())
	if host != "www.linkedin.com" && host != "api.linkedin.com" && host != "media.licdn.com" {
		return nil, fail("permanent", "provider upload hostname is unsupported")
	}
	var headers http.Header
	if token != "" {
		headers = bearer(token)
	}
	return exchange(ctx, p.http, http.MethodPut, address, headers, "application/octet-stream", r, size, nil, false)
}
func (p *platform) uploadLinkedIn(ctx context.Context, a Account, m Media, token string) (string, error) {
	f, err := os.Open(m.Path)
	if err != nil {
		return "", fail("permanent", "cannot open stored media")
	}
	defer f.Close()
	endpoint := "/rest/images"
	input := fields{"owner": a.RemoteID}
	if m.MIME == "video/mp4" {
		endpoint = "/rest/videos"
		input["fileSizeBytes"], input["uploadCaptions"], input["uploadThumbnail"] = m.Size, false, false
	}
	var response linkedUpload
	if _, err = p.json(ctx, http.MethodPost, endpoint+"?action=initializeUpload", token, fields{"initializeUploadRequest": input}, &response, false); err != nil {
		return "", err
	}
	info := response.Value
	key := info.Image
	if m.MIME == "video/mp4" {
		key = info.Video
		if !strings.HasPrefix(key, "urn:li:video:") || len(info.Parts) == 0 {
			return "", unknown(false)
		}
		tags := make([]string, 0, len(info.Parts))
		var offset int64
		for _, part := range info.Parts {
			if part.First != offset || part.Last < part.First || part.Last >= m.Size {
				return "", unknown(false)
			}
			count := part.Last - part.First + 1
			h, err := p.linkedPut(ctx, part.URL, "", io.NewSectionReader(f, part.First, count), count)
			if err != nil {
				return "", err
			}
			tag := strings.Trim(h.Get("ETag"), "\"")
			if tag == "" {
				return "", unknown(false)
			}
			tags = append(tags, tag)
			offset += count
		}
		if offset != m.Size {
			return "", unknown(false)
		}
		if _, err = p.json(ctx, http.MethodPost, endpoint+"?action=finalizeUpload", token, fields{"finalizeUploadRequest": fields{"video": key, "uploadToken": info.Token, "uploadedPartIds": tags}}, nil, false); err != nil {
			return "", err
		}
	} else {
		if !strings.HasPrefix(key, "urn:li:image:") {
			return "", unknown(false)
		}
		if _, err = p.linkedPut(ctx, info.URL, token, f, m.Size); err != nil {
			return "", err
		}
		// LinkedIn's write-only member permission cannot read a versioned image.
		if strings.HasPrefix(a.RemoteID, "urn:li:person:") {
			return key, nil
		}
	}
	for {
		var response struct{ Status string }
		path := fmt.Sprintf("%s/%s", endpoint, url.QueryEscape(key))
		if _, err = p.json(ctx, http.MethodGet, path, token, nil, &response, false); err != nil {
			return "", err
		}
		switch response.Status {
		case "AVAILABLE":
			return key, nil
		case "WAITING_UPLOAD", "PROCESSING":
		default:
			return "", fail("permanent", "LinkedIn rejected media during processing")
		}
		if err = pause(ctx, 5*time.Second); err != nil {
			return "", err
		}
	}
}

func (p *platform) validateLinkedIn(t Target, m Media) error {
	size := int64(MaxMedia)
	if strings.HasPrefix(m.MIME, "image/") {
		size = 8 << 20
	}
	return validateLimits(bodyText(t), m, 3000, size)
}
