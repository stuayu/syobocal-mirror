// Package daemon は同期を常駐で実行する。
package daemon

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/annict"
	"github.com/stuayu/syobocal-mirror/internal/config"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/epg"
	"github.com/stuayu/syobocal-mirror/internal/logos"
	"github.com/stuayu/syobocal-mirror/internal/stations"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

const (
	incrementalEvery = 30 * time.Minute
	dailyEvery       = 24 * time.Hour
)

// Loader は放送局の取り込みの設定。
func Loader(cfg config.Config, pool *pgxpool.Pool) *stations.Loader {
	return &stations.Loader{Pool: pool, Dir: cfg.StationsDir, PublicDir: cfg.PublicDir, ChannelMap: cfg.ChannelMap}
}

// exclusively は、同じ DB を使うプロセスが複数あっても本家へのアクセスを 1 本にする。
func exclusively(ctx context.Context, pool *pgxpool.Pool, run func() error) (bool, error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtext('syobocal_sync'))").Scan(&locked); err != nil || !locked {
		return false, err
	}
	defer conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock(hashtext('syobocal_sync'))")
	return true, run()
}

func step(ctx context.Context, sync *syobocal.Sync) error {
	done, err := syobocal.State(ctx, sync.Q, "full_done")
	if err != nil {
		return err
	}
	if done == "" {
		return sync.Full(ctx)
	}
	daily, err := syobocal.State(ctx, sync.Q, "daily_done")
	if err != nil {
		return err
	}
	at, _ := strconv.ParseInt(daily, 10, 64)
	if time.Since(time.Unix(at, 0)) >= dailyEvery {
		return sync.Daily(ctx)
	}
	return sync.Incremental(ctx)
}

// Annict は対応表と放送予定を、時期が来ていれば取り込む。
func Annict(ctx context.Context, cfg config.Config, pool *pgxpool.Pool) error {
	q := db.New(pool)
	if due, err := annict.LinksDue(ctx, q); err != nil {
		return err
	} else if due && cfg.ARMURL != "" {
		body, err := annict.FetchARM(ctx, cfg.ARMURL)
		if err != nil {
			return err
		}
		if _, err := annict.ImportARM(ctx, pool, body, annict.Minimum); err != nil {
			return err
		}
	}
	if due, err := annict.SlotsDue(ctx, q); err != nil || !due || cfg.AnnictToken == "" {
		return err
	}
	_, err := annict.Run(ctx, pool, &annict.Client{Token: cfg.AnnictToken, Interval: cfg.AnnictInterval}, time.Now())
	return err
}

// EPG は番組表の放送予定を、時期が来ていれば取り込む。
func EPG(ctx context.Context, cfg config.Config, pool *pgxpool.Pool) error {
	if len(cfg.EPGStations) == 0 {
		return nil
	}
	if due, err := epg.Due(ctx, db.New(pool), time.Now()); err != nil || !due {
		return err
	}
	n, err := epg.Run(ctx, pool, cfg.EPGStations, time.Now())
	slog.Info("epg", "slots", n)
	return err
}

// Logos は放送局の追加のロゴを、時期が来ていれば取り込む。
func Logos(ctx context.Context, cfg config.Config, pool *pgxpool.Pool) error {
	if due, err := logos.Due(ctx, db.New(pool), time.Now()); err != nil || !due || !cfg.ShowLogos {
		return err
	}
	_, err := logos.Run(ctx, pool, cfg.ChannelLogos, time.Now(), nil)
	return err
}

// Run は中断されるまで同期を繰り返す。
func Run(ctx context.Context, cfg config.Config, pool *pgxpool.Pool) error {
	client, err := syobocal.NewClient(cfg.UserAgent, cfg.SyncInterval)
	if err != nil {
		return err
	}
	q := db.New(pool)
	sync := &syobocal.Sync{Client: client, Q: q, Now: time.Now, AfterChannels: func(ctx context.Context) error {
		_, err := stations.Supplement(ctx, pool)
		return err
	}}
	for {
		full := false
		_, err := exclusively(ctx, pool, func() error {
			if err := step(ctx, sync); err != nil {
				return err
			}
			if _, err := Loader(cfg, pool).Load(ctx); err != nil {
				return err
			}
			// Annict の失敗で本家の同期は止めない。
			if err := Annict(ctx, cfg, pool); err != nil {
				slog.Error("annict failed", "error", err)
			}
			if err := EPG(ctx, cfg, pool); err != nil {
				slog.Error("epg failed", "error", err)
			}
			if err := Logos(ctx, cfg, pool); err != nil {
				slog.Error("logos failed", "error", err)
			}
			done, err := syobocal.State(ctx, q, "full_done")
			full = done != ""
			return err
		})
		wait := time.Minute
		if full {
			wait = incrementalEvery + time.Duration(rand.IntN(361)-180)*time.Second
		}
		if err != nil {
			slog.Error("sync failed", "error", err)
			wait = 10*time.Minute + time.Duration(rand.IntN(120))*time.Second
		}
		if err := syobocal.SleepContext(ctx, wait); err != nil {
			return nil
		}
	}
}
