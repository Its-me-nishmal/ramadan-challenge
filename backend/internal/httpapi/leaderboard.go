package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

const (
	lbDefaultLimit = 20
	lbMaxLimit     = 50
)

// publicLeaderboard serves the full "toppers" list of one campaign: kind=vol|buy, period=all|today,
// q=<name substring>, page=1.., limit<=50. Ranks are global (computed before filtering/paging).
func (s *Server) publicLeaderboard(w http.ResponseWriter, r *http.Request) {
	fb, ok := s.Campaigns.(ports.FullBoarder)
	if !ok {
		writeError(w, r, http.StatusNotImplemented, "not_implemented", "leaderboard unavailable")
		return
	}
	camp, err := s.Store.Campaigns.BySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if camp.Status == domain.CampaignDraft {
		s.fail(w, r, ports.ErrNotFound)
		return
	}
	q := r.URL.Query()
	kind := q.Get("kind")
	if kind == "" {
		kind = "vol"
	}
	if kind != "vol" && kind != "buy" {
		s.fail(w, r, invalid("kind must be vol or buy"))
		return
	}
	period := q.Get("period")
	if period != "" && period != "all" && period != "today" {
		s.fail(w, r, invalid("period must be all or today"))
		return
	}
	limit := lbDefaultLimit
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 {
		limit = min(v, lbMaxLimit)
	}
	page := 1
	if v, err := strconv.Atoi(q.Get("page")); err == nil && v > 0 {
		page = v
	}
	rows, err := fb.FullBoard(r.Context(), camp.ID, kind, period == "today")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if term := strings.ToLower(strings.TrimSpace(q.Get("q"))); term != "" {
		if len(term) > 40 {
			term = term[:40]
		}
		filtered := make([]ports.LeaderRow, 0, len(rows))
		for _, row := range rows {
			if strings.Contains(strings.ToLower(row.Name), term) {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
	}
	total := len(rows)
	pages := (total + limit - 1) / limit
	start := min((page-1)*limit, total)
	end := min(start+limit, total)
	w.Header().Set("Cache-Control", "public, max-age=5")
	writeJSON(w, 200, map[string]any{"rows": rows[start:end], "total": total, "page": page, "pages": pages, "limit": limit})
}
