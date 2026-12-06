package app

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var waPerson = regexp.MustCompile(`^[0-9]{1,20}@(c\.us|lid)$`)
var waTokens = regexp.MustCompile(`(?i)https?://\S+|@[0-9]+`)

func tokenWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '@' }

// Rewrite only standalone numeric tags. Leave URLs, email addresses and unrelated tags intact.
func rewriteTags(text string, replacements map[string]string) (string, map[string]bool) {
	found := map[string]bool{}
	var b strings.Builder
	last := 0
	for _, ix := range waTokens.FindAllStringIndex(text, -1) {
		s, e := ix[0], ix[1]
		tok := text[s:e]
		if tok[0] != '@' {
			continue
		}
		left, _ := utf8.DecodeLastRuneInString(text[:s])
		right, _ := utf8.DecodeRuneInString(text[e:])
		if tokenWord(left) || tokenWord(right) {
			continue
		}
		if v, ok := replacements[tok[1:]]; ok {
			found[tok[1:]] = true
			b.WriteString(text[last:s])
			b.WriteByte('@')
			b.WriteString(v)
			last = e
		}
	}
	b.WriteString(text[last:])
	return b.String(), found
}
func validateMentionIDs(t Target) error {
	if len(t.Mentions) == 0 {
		return nil
	}
	if t.Platform != "whatsapp" || !strings.HasSuffix(t.Recipient, "@g.us") {
		return invalid("mentions require a WhatsApp group recipient")
	}
	if t.Custom != nil {
		return invalid("custom_preview cannot carry mentions on this gateway; use an automatic link preview or link_preview=false")
	}
	if len(t.Mentions) == 1 && t.Mentions[0] == "all" {
		return nil
	}
	seen := map[string]string{}
	for _, id := range t.Mentions {
		if !waPerson.MatchString(id) {
			return invalid("use individual WhatsApp IDs ending in @c.us or @lid, or [\"all\"] by itself")
		}
		n, _, _ := strings.Cut(id, "@")
		if _, dup := seen[n]; dup {
			return invalid("duplicate or ambiguous mention")
		}
		seen[n] = n
	}
	return nil
}
func (p *platform) resolveMentions(ctx context.Context, ac Account, t Target) (string, []string, error) {
	text := bodyText(t)
	if err := validateMentionIDs(t); err != nil {
		return "", nil, err
	}
	if len(t.Mentions) == 0 || t.Mentions[0] == "all" {
		return text, t.Mentions, nil
	}
	var participants []struct {
		ID string `json:"id"`
		PN string `json:"pn"`
	}
	path := "/api/" + url.PathEscape(ac.Session) + "/groups/" + url.PathEscape(t.Recipient) + "/participants/v2"
	if _, err := p.json(ctx, http.MethodGet, path, "", nil, &participants, false); err != nil {
		return "", nil, err
	}
	aliases := map[string]string{}
	for _, v := range participants {
		if waPerson.MatchString(v.ID) {
			for _, alias := range []string{v.ID, v.PN} {
				if !waPerson.MatchString(alias) {
					continue
				}
				if old, ok := aliases[alias]; ok && old != v.ID {
					aliases[alias] = ""
				} else {
					aliases[alias] = v.ID
				}
			}
		}
	}
	names := map[string]string{}
	ids := make([]string, 0, len(t.Mentions))
	seen := map[string]bool{}
	for _, id := range t.Mentions {
		canonical := aliases[id]
		if canonical == "" {
			return "", nil, invalid("a mentioned ID could not be matched to a current member of this group")
		}
		n, _, _ := strings.Cut(id, "@")
		cn, _, _ := strings.Cut(canonical, "@")
		names[n] = cn
		if !seen[canonical] {
			ids = append(ids, canonical)
			seen[canonical] = true
		}
	}
	// Keep explicitly positioned tags. Prefix only people who do not already
	// have a visible tag, in the order supplied by the caller.
	for _, id := range ids {
		n, _, _ := strings.Cut(id, "@")
		if _, exists := names[n]; !exists {
			names[n] = n
		}
	}
	text, found := rewriteTags(text, names)
	positioned := map[string]bool{}
	for n := range found {
		positioned[names[n]] = true
	}
	var missing []string
	for _, id := range ids {
		n, _, _ := strings.Cut(id, "@")
		if !positioned[n] {
			missing = append(missing, "@"+n)
		}
	}
	if len(missing) > 0 {
		prefix := strings.Join(missing, " ")
		if text == "" {
			text = prefix
		} else {
			text = prefix + " " + text
		}
	}
	if utf8.RuneCountInString(text) > 4096 {
		return "", nil, invalid("platform text length limit exceeded after formatting mentions")
	}
	return text, ids, nil
}

// Native gateway fetching is only used for operator-approved hosts. The public
// Open Graph fetcher's DNS and redirect controls do not apply inside WAHA.
func mentionLinkPreviewAllowed(text string, hosts map[string]bool) bool {
	for _, raw := range urlInText.FindAllString(text, -1) {
		raw = strings.TrimRight(raw, ".,!?;:)]}")
		u, err := url.Parse(raw)
		if err != nil || !validURL(raw) || !hosts[strings.ToLower(u.Hostname())] {
			return false
		}
	}
	return true
}
