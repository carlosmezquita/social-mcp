package app

import (
	"context"
	"regexp"
	"slices"
)

// A platformSpec describes the account identity, available formats and dispatch
// function used by configuration, discovery and the durable worker.
type platformSpec struct {
	identity      *regexp.Regexp
	identityError string
	formats       []string
	optionalVideo bool
	base          func(Config) string
	validate      func(*platform, Target, Media) error
	publish       func(*platform, context.Context, Delivery, Account, Media, Media) (Result, error)
}

func (s platformSpec) contentTypes(a Account) []string {
	formats := slices.Clone(s.formats)
	if s.optionalVideo && a.Video {
		formats = append(formats, "video")
	}
	return formats
}

type oauthPublish func(*platform, context.Context, Target, Account, Media, string) (Result, error)

func withAccessToken(send oauthPublish) func(*platform, context.Context, Delivery, Account, Media, Media) (Result, error) {
	return func(p *platform, ctx context.Context, d Delivery, a Account, media, _ Media) (Result, error) {
		token, err := p.app.access(ctx, a)
		if err != nil {
			return Result{}, err
		}
		return send(p, ctx, d.Target, a, media, token.Access)
	}
}

var platforms = map[string]platformSpec{
	"whatsapp": {
		validate:      (*platform).validateWhatsApp,
		identity:      identifier,
		identityError: "invalid WAHA session name",
		formats:       []string{"text", "link", "image", "poll"},
		optionalVideo: true,
		base:          func(c Config) string { return c.WAHA },
		publish:       (*platform).whatsapp,
	},
	"linkedin": {
		validate:      (*platform).validateLinkedIn,
		identity:      regexp.MustCompile(`^urn:li:(person:[a-zA-Z0-9_-]+|organization:[0-9]+)$`),
		identityError: "invalid LinkedIn author URN",
		formats:       []string{"text", "link", "image"},
		optionalVideo: true,
		base:          func(Config) string { return "https://api.linkedin.com" },
		publish:       withAccessToken((*platform).linkedin),
	},
	"instagram": {
		validate:      (*platform).validateInstagram,
		identity:      digitID,
		identityError: "invalid numeric provider account ID",
		formats:       []string{"image", "reel", "story"},
		base: func(c Config) string {
			if c.UnifiedInstagramConfig != "" {
				return "https://graph.facebook.com/" + c.Providers["instagram"].Version
			}
			return "https://graph.instagram.com/" + c.Providers["instagram"].Version
		},
		publish: withAccessToken((*platform).instagram),
	},
	"x": {
		validate:      (*platform).validateX,
		identity:      digitID,
		identityError: "invalid numeric provider account ID",
		formats:       []string{"text", "link", "image"},
		optionalVideo: true,
		base:          func(Config) string { return "https://api.x.com" },
		publish:       withAccessToken((*platform).x),
	},
}
