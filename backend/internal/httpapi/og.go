package httpapi

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
)

// ogImage renders a dependency-free 1200x630 volunteer preview. No font is bundled, so it is
// geometry only: emerald gradient, gold crescent, and a row of date-pack dots seeded by the ref
// so every volunteer's preview looks slightly different.
func (s *Server) ogImage(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSuffix(r.PathValue("file"), ".png")
	if ref == "" || len(ref) > 40 || r.PathValue("file") == ref {
		writeError(w, r, 404, "not_found", "not found")
		return
	}
	if _, err := s.Store.Volunteers.ByRef(r.Context(), ref); err != nil {
		s.fail(w, r, err)
		return
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, renderOG(ref)); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(buf.Bytes())
}

const ogW, ogH = 1200, 630

func renderOG(ref string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, ogW, ogH))
	top, bot := color.RGBA{6, 78, 59, 255}, color.RGBA{4, 47, 36, 255}
	for y := 0; y < ogH; y++ {
		t := float64(y) / ogH
		c := color.RGBA{lerp(top.R, bot.R, t), lerp(top.G, bot.G, t), lerp(top.B, bot.B, t), 255}
		for x := 0; x < ogW; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	gold := color.RGBA{212, 163, 74, 255}
	// crescent: gold disc minus an offset disc of the background colour
	disc(img, 300, 250, 130, gold)
	disc(img, 350, 225, 112, color.RGBA{5, 62, 47, 255})
	// seeded row of dots (date packs)
	hh := fnv.New32a()
	hh.Write([]byte(ref))
	seed := hh.Sum32()
	brown := color.RGBA{139, 90, 43, 255}
	for i := 0; i < 9; i++ {
		seed = seed*1664525 + 1013904223
		rad := 22 + int(seed>>24)%22
		c := brown
		if seed&1 == 1 {
			c = gold
		}
		disc(img, 150+i*115, 500, rad, c)
	}
	return img
}

func lerp(a, b uint8, t float64) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t) }

func disc(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			if (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r && x >= 0 && y >= 0 && x < ogW && y < ogH {
				img.SetRGBA(x, y, c)
			}
		}
	}
}
