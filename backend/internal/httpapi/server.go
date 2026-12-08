// Package httpapi is the REST + SSE layer (CONTRACT sections 4 and 5).
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/config"
	"ramadanchallenge/internal/payments"
	"ramadanchallenge/internal/ports"
)

// Deps are everything the HTTP layer needs. All are interfaces from ports.
type Deps struct {
	Cfg       *config.Config
	Log       *slog.Logger
	Store     ports.Store
	Orders    ports.OrderService
	Campaigns ports.CampaignService
	Payouts   ports.PayoutService
	GST       ports.GSTMeter
	Hub       ports.Hub
	Gateway   ports.PaymentGateway
	Auth      *auth.Authenticator
	Now       func() time.Time

	// Heartbeat overrides the SSE ping interval (tests). Zero = 15s.
	Heartbeat time.Duration
	// WriteRatePerMin / WriteBurst tune the per-IP limiter on POST /orders, /cash-orders, webhooks.
	WriteRatePerMin int
	WriteBurst      int
}

// Server holds the router.
type Server struct {
	Deps
	webhook *payments.Webhook
	limiter *limiter
	mahals  mahalCache
}

// New builds the full handler chain.
func New(d Deps) http.Handler {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.WriteRatePerMin <= 0 {
		d.WriteRatePerMin = 60
	}
	if d.WriteBurst <= 0 {
		d.WriteBurst = 20
	}
	s := &Server{Deps: d,
		webhook: &payments.Webhook{Gateway: d.Gateway, Orders: d.Orders, Log: d.Log},
		limiter: newLimiter(float64(d.WriteRatePerMin)/60.0, float64(d.WriteBurst), d.Now)}
	mux := http.NewServeMux()
	s.routes(mux)
	var h http.Handler = mux
	h = s.cors(h)
	h = s.logging(h)
	h = s.requestID(h)
	h = s.recoverer(h)
	return h
}

// Run serves until ctx is cancelled, then shuts down gracefully (SSE streams are cancelled first).
func Run(ctx context.Context, addr string, h http.Handler, log *slog.Logger) error {
	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	srv := &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		MaxHeaderBytes:    32 << 10,
		IdleTimeout:       120 * time.Second,
		// No WriteTimeout: SSE streams are long-lived. Handlers clear deadlines themselves.
		BaseContext: func(net.Listener) context.Context { return baseCtx },
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("http listening", "addr", addr)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	cancelBase() // ends SSE handlers
	sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		_ = srv.Close()
		return err
	}
	if err := <-errc; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
