package app

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type xMediaResponse struct {
	Data struct {
		ID         string `json:"id"`
		Processing *struct {
			State string `json:"state"`
			Wait  int    `json:"check_after_secs"`
		} `json:"processing_info"`
	} `json:"data"`
}

func (p *platform) x(ctx context.Context, t Target, _ Account, m Media, token string) (Result, error) {
	payload := fields{"text": bodyText(t)}
	if m.ID != "" {
		mediaID, err := p.uploadX(ctx, m, token)
		if err != nil {
			return Result{}, err
		}
		payload["media"] = fields{"media_ids": []string{mediaID}}
		if payload["text"] == "" {
			delete(payload, "text")
		}
	}
	var reply struct{ Data struct{ ID string } }
	_, err := p.json(ctx, http.MethodPost, "/2/tweets", token, payload, &reply, true)
	if !digitID.MatchString(reply.Data.ID) && err == nil {
		err = unknown(true)
	}
	result, err := confirmed(reply.Data.ID, err)
	if err == nil {
		result.URL = "https://x.com/i/web/status/" + result.ID
	}
	return result, err
}
func (p *platform) uploadX(ctx context.Context, m Media, token string) (string, error) {
	f, err := os.Open(m.Path)
	if err != nil {
		return "", fail("permanent", "cannot open stored media")
	}
	defer f.Close()
	category := "tweet_image"
	if m.MIME == "video/mp4" {
		category = "tweet_video"
	}
	const root = "/2/media/upload"
	var response xMediaResponse
	_, err = p.json(ctx, http.MethodPost, root+"/initialize", token, fields{"media_type": m.MIME, "total_bytes": m.Size, "media_category": category}, &response, false)
	if err != nil {
		return "", err
	}
	key := response.Data.ID
	if !digitID.MatchString(key) {
		return "", unknown(false)
	}
	for offset, index := int64(0), 0; offset < m.Size; index++ {
		count := min(int64(4<<20), m.Size-offset)
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		if err = writer.WriteField("segment_index", strconv.Itoa(index)); err != nil {
			return "", err
		}
		part, err := writer.CreateFormFile("media", "segment")
		if err != nil {
			return "", err
		}
		if _, err = io.CopyN(part, f, count); err != nil {
			return "", fail("permanent", "stored media truncated")
		}
		if err = writer.Close(); err != nil {
			return "", err
		}
		if _, err = exchange(ctx, p.http, http.MethodPost, p.base+root+"/"+key+"/append", p.headers(token), writer.FormDataContentType(), &body, int64(body.Len()), nil, false); err != nil {
			return "", err
		}
		offset += count
	}
	response = xMediaResponse{}
	if _, err = p.json(ctx, http.MethodPost, root+"/"+key+"/finalize", token, nil, &response, false); err != nil {
		return "", err
	}
	for response.Data.Processing != nil {
		status := response.Data.Processing
		switch status.State {
		case "succeeded":
			return key, nil
		case "pending", "in_progress":
		default:
			return "", fail("permanent", "X rejected media during processing")
		}
		if err = pause(ctx, time.Duration(max(1, min(status.Wait, 30)))*time.Second); err != nil {
			return "", err
		}
		response = xMediaResponse{}
		if _, err = p.json(ctx, http.MethodGet, root+"?command=STATUS&media_id="+key, token, nil, &response, false); err != nil {
			return "", err
		}
		if response.Data.Processing == nil {
			return "", unknown(false)
		}
	}
	return key, nil
}

func xLength(text string) int {
	weight := func(s string) int {
		n := 0
		for _, r := range s {
			if r <= 0x10ff || (r >= 0x2000 && r <= 0x200d) || (r >= 0x2010 && r <= 0x201f) || (r >= 0x2032 && r <= 0x2037) {
				n++
			} else {
				n += 2
			}
		}
		return n
	}
	offset, total := 0, 0
	for _, m := range urlInText.FindAllStringIndex(text, -1) {
		link := strings.TrimRight(text[m[0]:m[1]], ".,!?;:)]}")
		total += weight(text[offset:m[0]]) + 23
		offset = m[0] + len(link)
	}
	return total + weight(text[offset:])
}

func (p *platform) validateX(t Target, m Media) error {
	text := bodyText(t)
	if xLength(text) > 280 {
		return invalid("X text exceeds 280 weighted characters")
	}
	size := int64(MaxMedia)
	if strings.HasPrefix(m.MIME, "image/") {
		size = 5 << 20
	}
	return validateLimits(text, m, 0, size)
}
