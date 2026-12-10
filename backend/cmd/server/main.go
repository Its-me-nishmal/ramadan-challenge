// Command server runs the Ramadan Challenge API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"ramadanchallenge/internal/auth"
	"ramadanchallenge/internal/config"
	"ramadanchallenge/internal/devseed"
	"ramadanchallenge/internal/domain"
	"ramadanchallenge/internal/httpapi"
	"ramadanchallenge/internal/payments"
	"ramadanchallenge/internal/ports"
	"ramadanchallenge/internal/realtime"
	"ramadanchallenge/internal/service"
	mstore "ramadanchallenge/internal/store/mongo"
	"ramadanchallenge/internal/store/storetest"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, closeStore, err := openStore(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer closeStore()

	hub := realtime.NewHub(realtime.Options{})
	go hub.RunGC(time.Minute, ctx.Done())

	devMem := !cfg.Production() && cfg.MongoURI == ""
	if cfg.DevSimulator() {
		// The simulator signs webhooks with the gateway key: give dev a throwaway pair so no real PayU secrets are needed.
		if cfg.PGAPIKey == "" {
			cfg.PGAPIKey = "devkey"
		}
		if cfg.PGSalt == "" {
			cfg.PGSalt = "devsalt"
		}
		if cfg.PGReturnURL == "" {
			cfg.PGReturnURL = "/v1/payu/return" // relative: resolves against whichever origin served the pay page
		}
		log.Warn("PAYMENT_TEST_MODE on: POST /v1/dev/pay/{txnid} simulator is exposed (dev only)")
	}
	gw := payments.NewPayU(payments.Config{
		Key: cfg.PGAPIKey, Salt: cfg.PGSalt, ActionURL: cfg.PGAPIURL, InfoURL: cfg.PGInfoAPIURL,
		ReturnURL: cfg.PGReturnURL, FallbackEmail: cfg.PGFallbackEmail, TestMode: cfg.PaymentTest,
	})

	secret := []byte(cfg.TrackSecret)
	if len(secret) == 0 {
		log.Warn("TRACK_SECRET unset: using a random per-process key; buyer tracking links break on restart")
	}
	svc := service.New(st, hub, gw, service.SystemClock{}, service.Config{
		FeeBPS: cfg.FeeBPS, GatewayBPS: cfg.GatewayBPS, StateCode: cfg.StateCode,
		TrackSecret: secret, PublicBaseURL: cfg.PublicBaseURL,
	})
	if devMem {
		if err := devseed.Seed(ctx, st, time.Now()); err != nil {
			return fmt.Errorf("dev seed: %w", err)
		}
		log.Warn("dev seed loaded (in-memory)", "campaign", devseed.CampaignSlug, "mahal", devseed.MahalID,
			"volunteer_refs", "shihab,fathima,rashid",
			"dev_headers", "X-Dev-Role: volunteer|mahal_admin|super, X-Dev-Volunteer: vol-shihab, X-Dev-Mahal: demo-mahal")
	}
	if err := svc.Campaigns.RebuildCaches(ctx); err != nil {
		return fmt.Errorf("rebuild caches: %w", err)
	}
	go svc.Campaigns.RunRollover(ctx) // republish "today" boards at 00:00 IST

	var verifier auth.TokenVerifier
	if cfg.FirebaseProject != "" {
		v, err := auth.NewFirebaseVerifier(cfg.FirebaseProject, nil)
		if err != nil {
			return err
		}
		verifier = v
	} else {
		log.Warn("FIREBASE_PROJECT_ID unset: only the dev bypass can authenticate")
	}
	if cfg.AuthDevBypass && !cfg.Production() {
		log.Warn("AUTH_DEV_BYPASS is ON: X-Dev-* headers grant any role")
	}
	phones, ok := st.Mahals.(auth.AdminPhoneResolver)
	if !ok {
		return errors.New("mahal directory lacks ResolveAdminByPhone (ports.AdminByPhone)")
	}
	authn := auth.NewAuthenticator(verifier, cfg.SuperAdminUIDs, phones, st.Volunteers, cfg.Production(), cfg.AuthDevBypass).
		WithSuperPhones(cfg.SuperAdminPhones).WithLogger(log)

	rec := &payments.Reconciler{Payments: st.Payments, Gateway: gw, Orders: svc.Orders, Log: log}
	go rec.Run(ctx)

	handler := httpapi.New(httpapi.Deps{
		Cfg: cfg, Log: log, Store: *st, Orders: svc.Orders, Campaigns: svc.Campaigns, Payouts: svc.Payouts,
		GST: svc.GST, Hub: hub, Gateway: gw, Auth: authn,
	})
	return httpapi.Run(ctx, ":"+cfg.Port, handler, log)
}

// openStore connects Mongo (own DB read/write, MahalFlow read-only). In dev with no MONGO_URI it
// falls back to the in-memory store so the web app can be exercised without a database.
func openStore(ctx context.Context, cfg *config.Config, log *slog.Logger) (*ports.Store, func(), error) {
	if cfg.MongoURI == "" {
		if cfg.Production() {
			return nil, nil, errors.New("MONGO_URI required")
		}
		log.Warn("MONGO_URI unset: using IN-MEMORY store (dev only, data is lost on exit)")
		st := storetest.New()
		return st, func() {}, nil
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	client, err := mongo.Connect(options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		return nil, nil, fmt.Errorf("mongo connect: %w", err)
	}
	closers := []func(){func() {
		dc, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		_ = client.Disconnect(dc)
	}}
	closeAll := func() {
		for _, c := range closers {
			c()
		}
	}
	if err := client.Ping(cctx, nil); err != nil {
		closeAll()
		return nil, nil, fmt.Errorf("mongo ping: %w", err)
	}
	db := client.Database(cfg.DBName)
	if err := mstore.EnsureIndexes(cctx, db); err != nil {
		closeAll()
		return nil, nil, fmt.Errorf("ensure indexes: %w", err)
	}

	var dir ports.MahalDirectory
	switch {
	case cfg.MahalFlowURI != "" && cfg.MahalFlowDBName != "":
		mc, err := mongo.Connect(options.Client().ApplyURI(cfg.MahalFlowURI))
		if err != nil {
			closeAll()
			return nil, nil, fmt.Errorf("mahalflow connect: %w", err)
		}
		closers = append(closers, func() {
			dc, c := context.WithTimeout(context.Background(), 5*time.Second)
			defer c()
			_ = mc.Disconnect(dc)
		})
		dir = mstore.NewMahalDirectory(mc.Database(cfg.MahalFlowDBName))
	case !cfg.Production():
		log.Warn("MAHALFLOW_* unset: using a permissive dev mahal directory")
		dir = devDirectory{}
	default:
		closeAll()
		return nil, nil, errors.New("MAHALFLOW_MONGO_URI and MAHALFLOW_DB_NAME required")
	}
	return mstore.NewStore(client, db, dir), closeAll, nil
}

// devDirectory accepts any mahal id (dev only; never used in production).
type devDirectory struct{}

func (devDirectory) Mahal(ctx context.Context, id string) (*domain.MahalRef, error) {
	if strings.TrimSpace(id) == "" {
		return nil, ports.ErrNotFound
	}
	return &domain.MahalRef{ID: id, Name: id}, nil
}

func (devDirectory) ResolveAdminByPhone(ctx context.Context, phone string) (*domain.AdminRef, error) {
	return nil, ports.ErrNotFound
}

func (devDirectory) ResolveAdmin(ctx context.Context, uid string) (*domain.AdminRef, error) {
	return nil, ports.ErrNotFound
}
