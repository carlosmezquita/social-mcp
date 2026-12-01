package app

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (p *platform) instagram(ctx context.Context, t Target, a Account, m Media, token string) (Result, error) {
	form := url.Values{"caption": {bodyText(t)}}
	if m.MIME == "video/mp4" {
		form.Set("media_type", "REELS")
		form.Set("video_url", p.app.mediaURL(m.ID))
	} else {
		form.Set("image_url", p.app.mediaURL(m.ID))
	}
	if t.InstagramFormat == "story" {
		form.Set("media_type", "STORIES")
		form.Del("caption")
	}
	var creation struct{ ID string }
	_, err := exchange(ctx, p.http, http.MethodPost, p.base+"/"+a.RemoteID+"/media", p.headers(token), "application/x-www-form-urlencoded", strings.NewReader(form.Encode()), -1, &creation, false)
	if err != nil {
		return Result{}, err
	}
	if !digitID.MatchString(creation.ID) {
		return Result{}, unknown(false)
	}
	for {
		var state struct {
			Code string `json:"status_code"`
		}
		if _, err = p.json(ctx, http.MethodGet, "/"+creation.ID+"?fields=status_code", token, nil, &state, false); err != nil {
			return Result{}, err
		}
		if state.Code == "FINISHED" {
			break
		}
		if state.Code != "IN_PROGRESS" {
			return Result{}, fail("permanent", "Instagram media container failed or expired")
		}
		if err = pause(ctx, 5*time.Second); err != nil {
			return Result{}, err
		}
	}
	form = url.Values{"creation_id": {creation.ID}}
	var post struct{ ID string }
	_, err = exchange(ctx, p.http, http.MethodPost, p.base+"/"+a.RemoteID+"/media_publish", p.headers(token), "application/x-www-form-urlencoded", strings.NewReader(form.Encode()), -1, &post, true)
	if f, ok := err.(*Failure); ok && f.Kind == "ambiguous" {
		// A published status proves the container was committed even if the media ID was lost.
		var state struct {
			Code string `json:"status_code"`
		}
		if _, check := p.json(ctx, http.MethodGet, "/"+creation.ID+"?fields=status_code", token, nil, &state, false); check == nil && state.Code == "PUBLISHED" {
			return Result{}, fail("ambiguous", "Instagram confirmed the container was published; verify post ID before any resend")
		}
	}
	if !digitID.MatchString(post.ID) && err == nil {
		err = unknown(true)
	}
	return confirmed(post.ID, err)
}

func (p *platform) validateInstagram(t Target, m Media) error {
	switch t.InstagramFormat {
	case "":
	case "story":
		if t.Text != "" || t.URL != "" {
			return invalid("Stories require media only; captions and link stickers are unsupported")
		}
	case "feed":
		if m.MIME != "image/jpeg" {
			return invalid("Instagram feed posts require JPEG")
		}
	case "reel":
		if m.MIME != "video/mp4" {
			return invalid("Instagram Reels require MP4")
		}
	default:
		return invalid("unknown Instagram format")
	}
	if m.MIME == "image/jpeg" {
		return validateLimits(bodyText(t), m, 2200, 8<<20)
	}
	if m.MIME != "video/mp4" {
		return invalid("Instagram requires one JPEG or MP4")
	}
	return validateLimits(bodyText(t), m, 2200, MaxMedia)
}
