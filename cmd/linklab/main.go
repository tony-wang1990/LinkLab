package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tony-wang1990/LinkLab/internal/api"
	"github.com/tony-wang1990/LinkLab/internal/auth"
	"github.com/tony-wang1990/LinkLab/internal/config"
	"github.com/tony-wang1990/LinkLab/internal/store"
	"github.com/tony-wang1990/LinkLab/internal/telemetry"
)

var (
	version = api.AppVersion
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "-version" || os.Args[1] == "--version" || os.Args[1] == "version") {
		fmt.Printf("linklab %s\n", version)
		return
	}

	sub := "serve"
	args := os.Args[1:]
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		sub = args[0]
		args = args[1:]
	}

	fs := flag.NewFlagSet(sub, flag.ExitOnError)
	cfgPath := fs.String("config", "", "Path to linklab.yaml configuration file")
	listen := fs.String("listen", "", "HTTP listen address (default 127.0.0.1:8420)")
	dataDir := fs.String("data-dir", "", "Directory for SQLite database and runtime state")
	demoMode := fs.Bool("demo", false, "Run in explicit simulated Demo Mode (never enabled by default)")
	allowPublic := fs.Bool("allow-public-bind", false, "Explicitly permit binding to non-private/wildcard addresses")
	yamabikoSock := fs.String("yamabiko-socket", "", "Yamabiko control socket (e.g. unix:/etc/tsubasa/yamabiko.sock)")
	tlsCert := fs.String("tls-cert", "", "Path to TLS certificate PEM")
	tlsKey := fs.String("tls-key", "", "Path to TLS private key PEM")
	adminUser := fs.String("admin-user", "admin", "Admin username for init command")
	adminPass := fs.String("admin-pass", "", "Admin password for init command (prefer interactive or env LINKLAB_ADMIN_PASSWORD)")
	_ = fs.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("linklab: %v", err)
	}
	if *listen != "" {
		cfg.Listen = *listen
	}
	if *dataDir != "" {
		cfg.DataDir = *dataDir
	}
	if *demoMode {
		cfg.Demo = true
	}
	if *allowPublic {
		cfg.AllowPublicBind = true
	}
	if *yamabikoSock != "" {
		cfg.YamabikoSocket = *yamabikoSock
	}
	if *tlsCert != "" {
		cfg.TLSCert = *tlsCert
	}
	if *tlsKey != "" {
		cfg.TLSKey = *tlsKey
	}

	st, err := store.Open(cfg.DBPath())
	if err != nil {
		log.Fatalf("linklab: open store: %v", err)
	}
	defer st.Close()
	authMgr := auth.NewManager(st, cfg.TLSEnabled())

	switch sub {
	case "init":
		pw := *adminPass
		if pw == "" {
			pw = os.Getenv("LINKLAB_ADMIN_PASSWORD")
		}
		if len(pw) < 8 {
			log.Fatalf("linklab init: supply --admin-pass or LINKLAB_ADMIN_PASSWORD (min 8 chars)")
		}
		u, err := authMgr.CreateUser(*adminUser, pw, "admin")
		if err != nil {
			log.Fatalf("linklab init: %v", err)
		}
		fmt.Printf("Created administrator user %q (id=%d)\n", u.Username, u.ID)
		return

	case "serve":
		if err := cfg.ValidateBind(); err != nil {
			log.Fatalf("linklab security check: %v", err)
		}
		hub := telemetry.NewSSEHub()
		tel := telemetry.NewService(cfg, st, hub)

		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if !cfg.Demo {
			tel.StartLoops(ctx)
		}

		srvAPI := api.NewServer(cfg, st, authMgr, tel, hub)
		httpSrv := &http.Server{
			Addr:              cfg.Listen,
			Handler:           srvAPI.Handler(),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      0, // SSE stream safe
			IdleTimeout:       60 * time.Second,
			MaxHeaderBytes:    64 << 10,
		}

		modeLabel := "production (real host telemetry)"
		if cfg.Demo {
			modeLabel = "DEMO MODE (simulated RFC 5737/3849 data)"
		}
		log.Printf("LinkLab %s starting in %s on %s", version, modeLabel, cfg.Listen)

		go func() {
			<-ctx.Done()
			shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = httpSrv.Shutdown(shutCtx)
		}()

		if cfg.TLSEnabled() {
			err = httpSrv.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
		} else {
			err = httpSrv.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("linklab serve: %v", err)
		}

	default:
		log.Fatalf("unknown subcommand %q (use: serve | init | version)", sub)
	}
}
