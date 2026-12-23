package stations

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

// Loader は data/stations/ (export-stations の出力) を取り込み、本家の放送局へ対応づける。
// 表示する局名とロゴは公開されているものだけを使う (third_party/konomitv と本家の局名)。
// 放送波の局名は対応づけにだけ使い、公開されている名前が無い局は載せない。
type Loader struct {
	Pool                       *pgxpool.Pool
	Dir, PublicDir, ChannelMap string
}

var png = []byte("\x89PNG")

// NHK の地上波は全国共通のロゴを使う (KonomiTV と同じ扱い)。
var nhkLogos = map[string]string{"nhk総合": "NID32736-SID1024", "nhkeテレ": "NID32737-SID1032"}

// KonomiTV の局名一覧は、地上波の network ID をまとめて 15 にしている。
const jikkyoGround = 15

type source struct {
	NetworkID   int32   `json:"network_id"`
	ServiceID   int32   `json:"service_id"`
	Kind        string  `json:"kind"`
	Name        string  `json:"name"`
	RemoteKey   *int32  `json:"remote_key"`
	RegionID    *string `json:"region_id"`
	RegionName  *string `json:"region_name"`
	RegionOrder *int32  `json:"region_order"`
	Affiliation *string `json:"affiliation"`
}

type key struct{ network, service int32 }

func readJSON(path string, into any) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(data, into)
}

// Load は取り込んで局テーブルを補い、取り込んだ局の数を返す。
func (l *Loader) Load(ctx context.Context) (int, error) {
	count, err := l.importStations(ctx)
	if err != nil || count == 0 {
		return count, err
	}
	_, err = Supplement(ctx, l.Pool)
	return count, err
}

// ChannelNames は局名から ChID を引く。同じ名前の局が本家に複数あるときは、取り違えないよう対応づけない。
func ChannelNames(channels []db.Channel) map[string]int32 {
	found := map[string]map[int32]bool{}
	for _, c := range channels {
		if c.Source != "syobocal" {
			continue
		}
		for _, name := range []string{c.Name, c.IepgName} {
			if n := Normalize(name); n != "" {
				if found[n] == nil {
					found[n] = map[int32]bool{}
				}
				found[n][c.ChID] = true
			}
		}
	}
	names := map[string]int32{}
	for n, ids := range found {
		if len(ids) == 1 {
			for id := range ids {
				names[n] = id
			}
		}
	}
	return names
}

func (l *Loader) published() (map[key]string, error) {
	var list []struct {
		NetworkID int32           `json:"network_id"`
		ServiceID json.RawMessage `json:"service_id"`
		Name      string          `json:"channel_name"`
	}
	if _, err := readJSON(filepath.Join(l.PublicDir, "jikkyo_channels.json"), &list); err != nil {
		return nil, err
	}
	names := map[key]string{}
	for _, c := range list {
		sid, err := strconv.ParseInt(strings.Trim(string(c.ServiceID), `"`), 0, 32)
		if err != nil {
			return nil, fmt.Errorf("jikkyo_channels.json: %w", err)
		}
		names[key{c.NetworkID, int32(sid)}] = c.Name
	}
	return names, nil
}

func (l *Loader) logo(network, service int32, groundName string) []byte {
	file := fmt.Sprintf("NID%d-SID%d", network, service)
	for prefix, shared := range nhkLogos {
		if groundName != "" && strings.HasPrefix(Normalize(groundName), prefix) {
			file = shared
		}
	}
	path := filepath.Join(l.PublicDir, "logos", file+".png")
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() >= 100_000 {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(data, png) {
		return nil
	}
	return data
}

// MainService はサブチャンネルに専用のロゴが無いときに使う、メインチャンネルの service ID (KonomiTV と同じ決め方)。
// 地上波は network ID が事業者ごとなので一番若いもの。BS は全局が同じ network ID なので番号から決める。
func MainService(kind string, service, lowest int32) (int32, bool) {
	var main int32
	switch kind {
	case "GR":
		main = lowest
	case "BS":
		switch service {
		case 102:
			main = 101
		case 104:
			main = 103
		default:
			main = service/10*10 + 1
		}
	default:
		return 0, false
	}
	return main, main != service
}

func (l *Loader) importStations(ctx context.Context) (int, error) {
	var list []source
	if ok, err := readJSON(filepath.Join(l.Dir, "stations.json"), &list); !ok || err != nil {
		return 0, err
	}
	var mapping []struct {
		ChID      int32 `json:"ch_id"`
		NetworkID int32 `json:"network_id"`
		ServiceID int32 `json:"service_id"`
	}
	if _, err := readJSON(l.ChannelMap, &mapping); err != nil {
		return 0, err
	}
	known := map[key]int32{}
	for _, m := range mapping {
		known[key{m.NetworkID, m.ServiceID}] = m.ChID
	}
	q := db.New(l.Pool)
	channels, err := q.AllChannels(ctx)
	if err != nil {
		return 0, err
	}
	names := ChannelNames(channels)
	upstream := map[int32]string{}
	for _, c := range channels {
		if c.Source == "syobocal" {
			upstream[c.ChID] = c.Name
		}
	}
	published, err := l.published()
	if err != nil {
		return 0, err
	}
	lowest := map[int32]int32{}
	for _, s := range list {
		if v, ok := lowest[s.NetworkID]; !ok || s.ServiceID < v {
			lowest[s.NetworkID] = s.ServiceID
		}
	}

	var rows []db.InsertStationParams
	digest := sha256.New()
	for _, s := range list {
		id := key{s.NetworkID, s.ServiceID}
		var chID *int32
		if v, ok := known[id]; ok {
			chID = &v
		} else if v, ok := names[Normalize(s.Name)]; ok {
			chID = &v
		}
		ground := s.Kind == "GR"
		lookup := id
		if ground {
			lookup.network = jikkyoGround
		}
		name, ok := published[lookup]
		if !ok && chID != nil {
			name, ok = upstream[*chID]
		}
		if !ok {
			continue
		}
		groundName := ""
		if ground {
			groundName = name
		}
		logo := l.logo(s.NetworkID, s.ServiceID, groundName)
		if logo == nil {
			if main, ok := MainService(s.Kind, s.ServiceID, lowest[s.NetworkID]); ok {
				logo = l.logo(s.NetworkID, main, "")
			}
		}
		row := db.InsertStationParams{
			NetworkID: s.NetworkID, ServiceID: s.ServiceID, Kind: s.Kind, Name: name, RemoteKey: s.RemoteKey, RegionID: s.RegionID,
			RegionName: s.RegionName, RegionOrder: s.RegionOrder, Affiliation: s.Affiliation, ChID: chID, Logo: logo,
		}
		if logo != nil {
			sum := sha256.Sum256(logo)
			short := hex.EncodeToString(sum[:])[:20]
			row.LogoDigest = &short
		}
		meta := row
		meta.Logo = nil
		if err := json.NewEncoder(digest).Encode(meta); err != nil {
			return 0, err
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	sum := hex.EncodeToString(digest.Sum(nil))
	current, err := syobocal.State(ctx, q, "stations_digest")
	if err != nil || current == sum {
		return len(rows), err
	}
	tx, err := l.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	txq := q.WithTx(tx)
	if err := txq.DeleteStations(ctx); err != nil {
		return 0, err
	}
	for _, row := range rows {
		if err := txq.InsertStation(ctx, row); err != nil {
			return 0, err
		}
	}
	if err := errors.Join(syobocal.SetState(ctx, txq, "stations_digest", sum), syobocal.SetState(ctx, txq, "data_time", time.Now().Unix())); err != nil {
		return 0, err
	}
	return len(rows), tx.Commit(ctx)
}
