package service

import (
	"context"
	"fmt"
	"time"

	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/ports"
)

// GST thresholds in paise (rupees * 100).
const (
	GSTWarnPaise   domain.Paise = 3_000_000 * 100
	GSTDangerPaise domain.Paise = 3_700_000 * 100
	GSTLimitPaise  domain.Paise = 4_000_000 * 100
)

// IST is the fixed Indian Standard Time zone used for the financial year.
var IST = time.FixedZone("IST", 5*3600+1800)

// GSTSvc implements ports.GSTMeter.
type GSTSvc struct{ c *core }

var _ ports.GSTMeter = (*GSTSvc)(nil)

// FinancialYear returns the Apr-Mar IST FY containing t: label ("2026-27"), start, end (exclusive).
func FinancialYear(t time.Time) (string, time.Time, time.Time) {
	t = t.In(IST)
	y := t.Year()
	if t.Month() < time.April {
		y--
	}
	from := time.Date(y, time.April, 1, 0, 0, 0, 0, IST)
	to := time.Date(y+1, time.April, 1, 0, 0, 0, 0, IST)
	return fmt.Sprintf("%d-%02d", y, (y+1)%100), from, to
}

func GSTLevel(total domain.Paise) string {
	switch {
	case total >= GSTDangerPaise:
		return "danger"
	case total >= GSTWarnPaise:
		return "warn"
	}
	return "ok"
}

func (s *GSTSvc) Status(ctx context.Context) (*ports.GSTStatus, error) {
	fy, from, to := FinancialYear(s.c.now())
	total, err := s.c.st.Ledger.SalesTotalBetween(ctx, from, to)
	if err != nil {
		return nil, err
	}
	pct := float64(total) * 100 / float64(GSTLimitPaise)
	pct = float64(int64(pct*100+0.5)) / 100
	return &ports.GSTStatus{FY: fy, TotalPaise: total, ThresholdPaise: GSTLimitPaise, Pct: pct, Level: GSTLevel(total)}, nil
}
