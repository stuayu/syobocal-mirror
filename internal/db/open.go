package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Open は接続の束を作る。
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	// 「引数が NULL なら絞らない」条件があるので、毎回その値で計画を立てて索引を選ばせる。
	cfg.ConnConfig.RuntimeParams["plan_cache_mode"] = "force_custom_plan"
	return pgxpool.NewWithConfig(ctx, cfg)
}

// Migrate は未適用のマイグレーションを適用する。
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	goose.SetBaseFS(migrations)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	var conn *sql.DB = stdlib.OpenDBFromPool(pool)
	defer conn.Close()
	return goose.UpContext(ctx, conn, "migrations")
}

// Ready は、この版が必要とするマイグレーションが適用済みかを返す。権限を絞った接続でも使える。
func Ready(ctx context.Context, pool *pgxpool.Pool) error {
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	var latest int64
	for _, e := range entries {
		number, _, _ := strings.Cut(e.Name(), "_")
		v, err := strconv.ParseInt(number, 10, 64)
		if err != nil {
			return err
		}
		latest = max(latest, v)
	}
	var applied int64
	if err := pool.QueryRow(ctx, "SELECT coalesce(max(version_id), 0) FROM goose_db_version WHERE is_applied").Scan(&applied); err != nil {
		return err
	}
	if applied < latest {
		return fmt.Errorf("マイグレーションが未適用です (%d / %d)", applied, latest)
	}
	return nil
}
