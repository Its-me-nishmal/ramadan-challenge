package httpapi

import (
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/domain"
)

// cleanText trims, drops control characters (keeps newlines when multi) and enforces a rune limit.
func cleanText(in string, max int, multi bool) (string, bool) {
	in = strings.ReplaceAll(strings.TrimSpace(in), "\r\n", "\n")
	var b strings.Builder
	for _, r := range in {
		if r == '\n' && multi {
			b.WriteRune(r)
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	return out, utf8.RuneCountInString(out) <= max
}

func (s *Server) adminPageGet(w http.ResponseWriter, r *http.Request) {
	c, ok := s.adminCampaignCheck(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, c.Page)
}

// adminPagePut replaces the whole page customisation of one campaign (mahal admin of that mahal, or super).
func (s *Server) adminPagePut(w http.ResponseWriter, r *http.Request) {
	c, ok := s.adminCampaignCheck(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	var req domain.PageSettings
	if err := decodeJSON(w, r, &req); err != nil {
		s.fail(w, r, err)
		return
	}
	var p domain.PageSettings
	var okA, okB, okC, okD bool
	p.AboutML, okA = cleanText(req.AboutML, domain.PageAboutMax, true)
	p.AboutEN, okB = cleanText(req.AboutEN, domain.PageAboutMax, true)
	p.NoticeML, okC = cleanText(req.NoticeML, domain.PageNoticeMax, false)
	p.NoticeEN, okD = cleanText(req.NoticeEN, domain.PageNoticeMax, false)
	if !okA || !okB {
		s.fail(w, r, invalid("about text too long (max 400 characters)"))
		return
	}
	if !okC || !okD {
		s.fail(w, r, invalid("notice too long (max 140 characters)"))
		return
	}
	if req.Accent != "" && !domain.PageAccents[req.Accent] {
		s.fail(w, r, invalid("unknown accent"))
		return
	}
	p.Accent = req.Accent
	before := c.Page
	c.Page = p
	c.UpdatedAt = s.Now().UTC()
	if err := s.Store.Campaigns.Update(r.Context(), c); err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r.Context(), auth.ActorFrom(r.Context()), "campaign.page.update", "campaign:"+c.ID, before, p)
	writeJSON(w, 200, c.Page)
}
