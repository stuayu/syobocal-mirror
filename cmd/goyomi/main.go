// goyomi は番組暦のサーバと取り込みのコマンド。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/stuayu/syobocal-mirror/internal/annict"
	"github.com/stuayu/syobocal-mirror/internal/config"
	"github.com/stuayu/syobocal-mirror/internal/daemon"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/epg"
	"github.com/stuayu/syobocal-mirror/internal/logos"
	"github.com/stuayu/syobocal-mirror/internal/server"
	"github.com/stuayu/syobocal-mirror/internal/stations"
	"github.com/stuayu/syobocal-mirror/web"
)

const usage = "usage: goyomi serve|sync|migrate|stations|annict [arm.json]|annict-slots|epg|logos|health|export-stations http://epgstation:8888 ..."

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	cfg := config.Load()
	if args[0] == "health" {
		return health(cfg)
	}
	if args[0] == "export-stations" {
		if len(args) < 2 {
			return errors.New(usage)
		}
		n, err := stations.Export(ctx, cfg.StationsDir, args[1:])
		fmt.Println("stations:", n)
		return err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	switch args[0] {
	case "serve":
		// 権限を絞って動かすときは自分で変えず、migrate が終わるのを待つ。
		prepare := db.Ready
		if cfg.AutoMigrate {
			prepare = db.Migrate
		}
		if err := waitFor(ctx, func() error { return prepare(ctx, pool) }); err != nil {
			return err
		}
		handler, err := server.New(cfg, pool, web.Dist())
		if err != nil {
			return err
		}
		srv := &http.Server{Addr: cfg.Addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second,
			WriteTimeout: time.Minute, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
		go func() {
			<-ctx.Done()
			shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			srv.Shutdown(shutdown)
		}()
		slog.Info("listening", "addr", cfg.Addr)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case "migrate":
		if err := waitFor(ctx, func() error { return db.Migrate(ctx, pool) }); err != nil {
			return err
		}
		if cfg.DBWebPassword == "" && cfg.DBSyncPassword == "" {
			return nil
		}
		return db.EnsureRoles(ctx, pool, []db.Role{
			{Name: "goyomi_web", Password: cfg.DBWebPassword}, {Name: "goyomi_sync", Password: cfg.DBSyncPassword, Writer: true}})
	case "sync":
		if err := waitFor(ctx, func() error { return db.Ready(ctx, pool) }); err != nil {
			return err
		}
		return daemon.Run(ctx, cfg, pool)
	case "stations":
		n, err := daemon.Loader(cfg, pool).Load(ctx)
		fmt.Println("stations:", n)
		return err
	case "epg":
		if len(cfg.EPGStations) == 0 {
			return errors.New("EPGSTATION_URLS がありません")
		}
		n, err := epg.Run(ctx, pool, cfg.EPGStations, time.Now())
		fmt.Println("epg slots:", n)
		return err
	case "logos":
		n, err := logos.Run(ctx, pool, cfg.ChannelLogos, time.Now(), nil)
		fmt.Println("channel logos:", n)
		return err
	case "annict":
		var body []byte
		if len(args) > 1 {
			body, err = os.ReadFile(args[1])
		} else {
			body, err = annict.FetchARM(ctx, cfg.ARMURL)
		}
		if err != nil {
			return err
		}
		n, err := annict.ImportARM(ctx, pool, body, annict.Minimum)
		fmt.Println("annict links:", n)
		return err
	case "annict-slots":
		if cfg.AnnictToken == "" {
			return errors.New("ANNICT_TOKEN がありません")
		}
		n, err := annict.Run(ctx, pool, &annict.Client{Token: cfg.AnnictToken, Interval: cfg.AnnictInterval}, time.Now())
		fmt.Println("annict slots:", n)
		return err
	}
	return errors.New(usage)
}

// waitFor は DB が使えるようになるまで繰り返す。
func waitFor(ctx context.Context, try func() error) error {
	var err error
	for range 30 {
		if err = try(); err == nil {
			return nil
		}
		slog.Info("waiting for database")
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return err
}

// health はコンテナの確認用 (イメージに curl を入れない)。
func health(cfg config.Config) error {
	_, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return err
	}
	res, err := (&http.Client{Timeout: 5 * time.Second}).Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/up")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return nil
}
