package app

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Chat struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group bool   `json:"group"`
}

func (p *platform) working(ctx context.Context, a Account) error {
	if p.app.C.WAHAKey == "" {
		return fail("auth", "WAHA API key missing")
	}
	var status struct{ Status string }
	if _, err := p.json(ctx, http.MethodGet, "/api/sessions/"+url.PathEscape(a.Session), "", nil, &status, false); err != nil {
		return err
	}
	if status.Status != "WORKING" {
		return fail("transient", "WhatsApp session is disconnected")
	}
	return nil
}
func (a *Service) chats(ctx context.Context, principal Principal, account string, offset int) ([]Chat, error) {
	if offset < 0 || offset > 100000 {
		return nil, invalid("invalid chat offset")
	}
	ac, ok := a.C.Accounts[account]
	if _, allowed := principal.Accounts[account]; !ok || !allowed || ac.Platform != "whatsapp" {
		return nil, ErrForbidden
	}
	p := a.Adapters["whatsapp"].(*platform)
	if err := p.working(ctx, ac); err != nil {
		return nil, ErrUnavailable
	}
	var rows []Chat
	path := "/api/" + url.PathEscape(ac.Session) + "/chats/overview?limit=100&offset=" + strconv.Itoa(offset)
	if _, err := p.json(ctx, http.MethodGet, path, "", nil, &rows, false); err != nil {
		return nil, ErrUnavailable
	}
	out := []Chat{}
	for _, c := range rows {
		if !chatID.MatchString(c.ID) || !principal.allows(Target{Platform: "whatsapp", Account: account, Recipient: c.ID}) {
			continue
		}
		c.Group = strings.HasSuffix(c.ID, "@g.us")
		out = append(out, c)
	}
	return out, nil
}
func wahaFile(m Media) (fields, error) {
	b, err := os.ReadFile(m.Path)
	if err != nil {
		return nil, fail("permanent", "stored media cannot be read")
	}
	extension := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "video/mp4": ".mp4"}[m.MIME]
	return fields{"mimetype": m.MIME, "filename": m.ID + extension, "data": base64.StdEncoding.EncodeToString(b)}, nil
}
func (p *platform) whatsapp(ctx context.Context, d Delivery, a Account, m, preview Media) (Result, error) {
	if err := p.working(ctx, a); err != nil {
		return Result{}, err
	}
	t := d.Target
	text, mentions, err := p.resolveMentions(ctx, a, t)
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			return Result{}, fail("permanent", err.Error())
		}
		return Result{}, err
	}
	payload := fields{"session": a.Session, "chatId": t.Recipient, "text": text}
	if len(mentions) > 0 {
		payload["mentions"] = mentions
	}
	path := "/api/sendText"
	switch {
	case t.Poll != nil:
		path = "/api/sendPoll"
		delete(payload, "text")
		payload["poll"] = fields{"name": t.Poll.Question, "options": t.Poll.Options, "multipleAnswers": t.Poll.MultipleAnswers}
	case m.ID != "":
		file, err := wahaFile(m)
		if err != nil {
			return Result{}, err
		}
		path = "/api/sendImage"
		if m.MIME == "video/mp4" {
			path = "/api/sendVideo"
		}
		delete(payload, "text")
		payload["file"], payload["caption"] = file, text
	case t.Custom != nil:
		path = "/api/send/link-custom-preview"
		payload["linkPreviewHighQuality"] = true
		metadata := fields{"url": t.URL, "title": t.Custom.Title, "description": t.Custom.Description}
		if preview.ID != "" {
			file, err := wahaFile(preview)
			if err != nil {
				return Result{}, err
			}
			metadata["image"] = file
		}
		payload["preview"] = metadata
		p.app.Log.Info("requested WhatsApp custom preview", "delivery", d.ID)
	default:
		enabled := urlInText.MatchString(text) && (t.Preview == nil || *t.Preview)
		if len(mentions) > 0 && !mentionLinkPreviewAllowed(text, p.app.C.PreviewHosts) {
			enabled = false
		}
		payload["linkPreview"], payload["linkPreviewHighQuality"] = enabled, enabled
		// GOWS drops mentions on its custom-preview endpoint. Its native sendText path supports both.
		if enabled && len(mentions) == 0 {
			link := strings.TrimRight(urlInText.FindString(text), ".,!?;:)]}")
			if t.URL != "" {
				link = t.URL
			}
			card, err := openGraphCard(ctx, link)
			if err == nil {
				path = "/api/send/link-custom-preview"
				payload["preview"] = card
			} else if p.app.C.PublicPreviews {
				// No provider write has occurred, so the scheduler can safely retry.
				var urlErr *url.Error
				if errors.As(err, &urlErr) {
					err = urlErr.Err
				}
				p.app.Log.Warn("Open Graph preparation failed", "delivery", d.ID, "reason", err.Error())
				return Result{}, fail("transient", "WhatsApp preview preparation failed: "+err.Error())
			}
		}
	}
	var reply struct {
		ID string `json:"id"`
	}
	_, err = p.json(ctx, http.MethodPost, path, "", payload, &reply, true)
	return confirmed(reply.ID, err)
}

func (p *platform) ack(ctx context.Context, account Account, d Delivery) (fields, error) {
	if err := p.working(ctx, account); err != nil {
		return nil, ErrUnavailable
	}
	var reply struct {
		ID      string
		Ack     *int
		AckName string
	}
	path := "/api/" + url.PathEscape(account.Session) + "/chats/" + url.PathEscape(d.Target.Recipient) + "/messages/" + url.PathEscape(d.ExternalID)
	if _, err := p.json(ctx, http.MethodGet, path, "", nil, &reply, false); err != nil {
		return nil, ErrUnavailable
	}
	return fields{"message_id": d.ExternalID, "ack": reply.Ack, "ack_name": reply.AckName}, nil
}

func validatePoll(t Target) error {
	v := t.Poll
	if t.Platform != "whatsapp" || t.Text != "" || t.URL != "" || t.MediaID != "" || t.Preview != nil || t.Custom != nil || len(t.Mentions) > 0 || t.LinkTitle != "" || t.LinkDescription != "" || t.InstagramFormat != "" {
		return invalid("a WhatsApp poll must be a standalone target without text, media, links or mentions")
	}
	if strings.TrimSpace(v.Question) == "" || utf8.RuneCountInString(v.Question) > 255 {
		return invalid("poll question must be 1–255 characters")
	}
	if len(v.Options) < 2 || len(v.Options) > 12 {
		return invalid("polls require 2–12 choices")
	}
	seen := map[string]bool{}
	for _, o := range v.Options {
		key := strings.ToLower(strings.TrimSpace(o))
		if key == "" || utf8.RuneCountInString(o) > 100 || seen[key] {
			return invalid("poll choices must be distinct, nonblank, and at most 100 characters each")
		}
		seen[key] = true
	}
	return nil
}
func (p *platform) validateWhatsApp(t Target, m Media) error {
	if t.Poll != nil {
		return validatePoll(t)
	}
	text := bodyText(t)
	size := int64(MaxMedia)
	if strings.HasPrefix(m.MIME, "image/") {
		size = 5 << 20
	}
	if m.MIME == "video/mp4" {
		size = 16 << 20
	}
	if len(t.Mentions) > 0 && m.ID == "" && t.Preview != nil && *t.Preview && !mentionLinkPreviewAllowed(text, p.app.C.PreviewHosts) {
		return invalid("tagged messages can request native previews only for approved hosts; omit link_preview or set it to false to send the link without a card")
	}
	if t.Custom == nil && m.ID == "" && (t.Preview == nil || *t.Preview) {
		for _, raw := range urlInText.FindAllString(text, -1) {
			raw = strings.TrimRight(raw, ".,!?;:)]}")
			u, err := url.Parse(raw)
			if err != nil || !validURL(raw) || (!p.app.C.PublicPreviews && !p.app.C.PreviewHosts[strings.ToLower(u.Hostname())]) {
				return invalid("automatic WhatsApp previews require an approved HTTPS hostname; use custom metadata or disable previews for this link")
			}
		}
	}
	return validateLimits(text, m, 4096, size)
}
