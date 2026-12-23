package sanitize

import (
	"encoding/json"
	"html"
	"net/url"
	"path"
	"regexp"
	"strings"

	"njhuanwu-web/internal/db"
)

var (
	reDangerousPair   = regexp.MustCompile(`(?is)<(script|iframe|object|embed|applet|meta|link|base)[^>]*>.*?</(script|iframe|object|embed|applet|meta|link|base)>`)
	reDangerousSingle = regexp.MustCompile(`(?is)<(script|iframe|object|embed|applet|meta|link|base)[^>]*/?>`)
	reEventHandler    = regexp.MustCompile(`(?is)\s+on[a-z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	reJSURL           = regexp.MustCompile(`(?is)(href|src)\s*=\s*["']\s*javascript:[^"']*["']`)
	reStripTags       = regexp.MustCompile(`<[^>]+>`)
	reMultiSpace      = regexp.MustCompile(`\s+`)
	reAttachLink      = regexp.MustCompile(`(?is)<a[^>]+href=["']([^"']+\.(?:pdf|doc|docx|xls|xlsx|ppt|pptx|zip))["'][^>]*>(.*?)</a>`)
)

func CleanHTML(raw string) string {
	s := reDangerousPair.ReplaceAllString(raw, "")
	s = reDangerousSingle.ReplaceAllString(s, "")
	s = reEventHandler.ReplaceAllString(s, "")
	s = reJSURL.ReplaceAllString(s, `$1="#"`)
	return strings.TrimSpace(s)
}

func ExtractAttachmentsJSON(cleanHTML string) string {
	matches := reAttachLink.FindAllStringSubmatch(cleanHTML, -1)
	seen := make(map[string]bool)
	var list []db.Attachment
	for _, m := range matches {
		href := strings.TrimSpace(m[1])
		if href == "" || seen[href] {
			continue
		}
		seen[href] = true
		label := strings.TrimSpace(reStripTags.ReplaceAllString(m[2], ""))
		label = html.UnescapeString(label)
		if label == "" {
			if u, err := url.PathUnescape(path.Base(href)); err == nil {
				label = u
			} else {
				label = path.Base(href)
			}
		}
		ext := strings.ToUpper(strings.TrimPrefix(path.Ext(href), "."))
		list = append(list, db.Attachment{Name: label, URL: href, Ext: ext})
	}
	if len(list) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(list)
	return string(b)
}

func MakeSummary(rawHTML, fallback string, maxRunes int) string {
	plain := reStripTags.ReplaceAllString(rawHTML, " ")
	plain = html.UnescapeString(plain)
	plain = strings.TrimSpace(reMultiSpace.ReplaceAllString(plain, " "))
	if plain == "" {
		return fallback
	}
	runes := []rune(plain)
	if len(runes) > maxRunes {
		return strings.TrimSpace(string(runes[:maxRunes])) + "..."
	}
	return plain
}

func SafeSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return strings.Trim(b.String(), "-_")
}

func AttachmentSummary(company, title, attachments string) string {
	var items []db.Attachment
	if json.Unmarshal([]byte(attachments), &items) != nil || len(items) == 0 {
		return ""
	}
	var names []string
	seen := map[string]bool{}
	for _, item := range items {
		name := strings.TrimSpace(strings.TrimSuffix(item.Name, path.Ext(item.Name)))
		if name != "" && !seen[name] {
			names = append(names, name)
			seen[name] = true
		}
	}
	if len(names) == 0 {
		return ""
	}
	summary := company + "发布《" + title + "》，附件包括" + strings.Join(names, "、") + "。"
	r := []rune(summary)
	if len(r) > 180 {
		return string(r[:179]) + "…"
	}
	return summary
}
