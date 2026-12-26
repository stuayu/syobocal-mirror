// Package config は環境変数を読む。
package config

import (
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config は設定。
type Config struct {
	DatabaseURL                                 string
	Addr                                        string
	RateLimit                                   int
	TrustCF, ShowLogos, AutoMigrate             bool
	DBWebPassword, DBSyncPassword, SiteURL      string
	DefaultArea, UserAgent, AnnictToken, ARMURL string
	SyncInterval, AnnictInterval                time.Duration
	EPGStations                                 []string
	ChannelLogos                                string
	StationsDir, PublicDir, ChannelMap          string
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func seconds(name string, fallback float64) time.Duration {
	v, err := strconv.ParseFloat(os.Getenv(name), 64)
	if err != nil {
		v = fallback
	}
	return time.Duration(v * float64(time.Second))
}

// Load は環境変数から設定を作る。
func Load() Config {
	dsn := url.URL{
		Scheme: "postgres", Host: env("DB_HOST", "127.0.0.1") + ":" + env("DB_PORT", "5432"), Path: env("DB_NAME", "goyomi"),
		User: url.UserPassword(env("DB_USER", "goyomi"), os.Getenv("DB_PASSWORD")), RawQuery: "sslmode=" + env("DB_SSLMODE", "disable"),
	}
	limit, err := strconv.Atoi(env("RATE_LIMIT_PER_MINUTE", "600"))
	if err != nil {
		limit = 600
	}
	// ARM_URL は未設定なら既定の取得元、空にすると取り込まない。
	arm, set := os.LookupEnv("ARM_URL")
	if !set {
		arm = "https://raw.githubusercontent.com/kawaiioverflow/arm/master/arm.json"
	}
	return Config{
		SiteURL:     strings.TrimRight(os.Getenv("SITE_URL"), "/"),
		AutoMigrate: env("AUTO_MIGRATE", "1") != "0", DBWebPassword: os.Getenv("DB_WEB_PASSWORD"), DBSyncPassword: os.Getenv("DB_SYNC_PASSWORD"),
		DatabaseURL: env("DATABASE_URL", dsn.String()), Addr: env("ADDR", ":"+env("PORT", "3000")), RateLimit: limit,
		TrustCF: os.Getenv("TRUST_CF_CONNECTING_IP") == "1", ShowLogos: env("SHOW_LOGOS", "1") != "0",
		DefaultArea: os.Getenv("DEFAULT_AREA"), UserAgent: os.Getenv("SYNC_USER_AGENT"), AnnictToken: os.Getenv("ANNICT_TOKEN"), ARMURL: arm,
		SyncInterval: seconds("SYNC_INTERVAL_SECONDS", 5), AnnictInterval: seconds("ANNICT_INTERVAL_SECONDS", 3),
		StationsDir: env("STATIONS_DIR", "data/stations"), PublicDir: env("PUBLIC_DIR", "third_party/konomitv"),
		ChannelMap:   env("CHANNEL_MAP", "config/channel_map.json"),
		ChannelLogos: env("CHANNEL_LOGOS", "config/channel_logos.json"),
		// 番組表を読み取る EPGStation (空白かカンマ区切り)。空なら取り込まない。
		EPGStations: strings.FieldsFunc(os.Getenv("EPGSTATION_URLS"), func(r rune) bool { return r == ',' || r == ' ' }),
	}
}
