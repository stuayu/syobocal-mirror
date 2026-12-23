package stations

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

// BroadcastIDBase は本家に無い局に割り当てる ChID の下限。
const BroadcastIDBase = 1_000_000

var regionGroups = func() map[string]string {
	m := map[string]string{}
	for name, ids := range map[string][]string{
		"北海道": {"hokkaido"}, "東北": {"aomori", "iwate", "miyagi", "akita", "yamagata", "fukushima"}, "関東": {"kanto"},
		"甲信越": {"niigata", "nagano", "yamanashi"}, "北陸": {"toyama", "ishikawa", "fukui"}, "東海": {"chukyo", "shizuoka"},
		"近畿": {"kinki"}, "中国": {"tottori_shimane", "okayama_kagawa", "hiroshima", "yamaguchi", "tottori", "shimane", "okayama"},
		"四国": {"ehime", "tokushima", "kochi", "kagawa"}, "九州": {"fukuoka", "saga", "nagasaki", "kumamoto", "oita", "miyazaki", "kagoshima"},
		"沖縄": {"okinawa"},
	} {
		for _, id := range ids {
			m[id] = "テレビ " + name
		}
	}
	return m
}()

var kindGroups = map[string]string{"BS": "BSデジタル", "CS": "スカパー", "BS4K": "BSデジタル4K/8K"}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func same[T comparable](a, b *T) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// fill は本家に値がある項目を変えずに、放送波の情報で補う。
func fill(c db.Channel, s db.ListStationsRow, groups map[string]int32) db.Channel {
	c.NetworkID, c.ServiceID = &s.NetworkID, &s.ServiceID
	c.RegionID, c.Affiliation = s.RegionID, s.Affiliation
	if c.IepgName == "" {
		c.IepgName = s.Name
	}
	if (c.ChNumber == nil || *c.ChNumber == 0) && s.RemoteKey != nil && *s.RemoteKey > 0 {
		c.ChNumber = s.RemoteKey
	}
	if c.ChGid == nil || *c.ChGid == 0 {
		group, ok := regionGroups[deref(s.RegionID)]
		if !ok {
			group = kindGroups[s.Kind]
		}
		if id, ok := groups[group]; ok {
			c.ChGid = &id
		}
	}
	return c
}

func changed(a, b db.Channel) bool {
	return a.Name != b.Name || a.IepgName != b.IepgName || !same(a.ChNumber, b.ChNumber) || !same(a.ChGid, b.ChGid) ||
		!same(a.NetworkID, b.NetworkID) || !same(a.ServiceID, b.ServiceID) || !same(a.RegionID, b.RegionID) || !same(a.Affiliation, b.Affiliation)
}

// Supplement は局テーブルを放送波の情報で補う。何度実行しても同じ結果になる。
func Supplement(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	q := db.New(tx)
	groupList, err1 := q.AllGroups(ctx)
	channels, err2 := q.AllChannels(ctx)
	list, err3 := q.ListStations(ctx)
	if err := errors.Join(err1, err2, err3); err != nil {
		return false, err
	}
	groups := map[string]int32{}
	for _, g := range groupList {
		groups[g.Name] = g.ChGid
	}
	byID := map[int32]db.Channel{}
	type service struct{ network, service int32 }
	broadcast := map[service]db.Channel{}
	next := int32(BroadcastIDBase)
	for _, c := range channels {
		byID[c.ChID] = c
		if c.ChID >= next {
			next = c.ChID + 1
		}
		if c.Source == "broadcast" && c.NetworkID != nil && c.ServiceID != nil {
			broadcast[service{*c.NetworkID, *c.ServiceID}] = c
		}
	}
	touched := false
	save := func(before, after db.Channel, isNew bool) error {
		if !isNew && !changed(before, after) {
			return nil
		}
		touched = true
		byID[after.ChID] = after
		return q.SupplementChannel(ctx, db.SupplementChannelParams{
			ChID: after.ChID, Name: after.Name, IepgName: after.IepgName, ChNumber: after.ChNumber, ChGid: after.ChGid,
			Source: after.Source, NetworkID: after.NetworkID, ServiceID: after.ServiceID, RegionID: after.RegionID, Affiliation: after.Affiliation,
		})
	}
	// stations は kind, region_order の順。network_id, service_id の順に並べ直して、割り当てる ChID を安定させる。
	sortStations(list)
	done := map[int32]bool{}
	keep := []int32{}
	var unlisted []db.ListStationsRow
	for _, s := range list {
		if s.ChID == nil {
			unlisted = append(unlisted, s)
			continue
		}
		channel, ok := byID[*s.ChID]
		if !ok || done[*s.ChID] {
			continue
		}
		done[*s.ChID] = true
		if err := save(channel, fill(channel, s, groups), false); err != nil {
			return false, err
		}
	}
	for _, s := range unlisted {
		before, ok := broadcast[service{s.NetworkID, s.ServiceID}]
		if !ok {
			before = db.Channel{ChID: next, Source: "broadcast"}
			next++
		}
		after := before
		after.Name = DisplayName(s.Kind, s.Name)
		if err := save(before, fill(after, s, groups), !ok); err != nil {
			return false, err
		}
		keep = append(keep, before.ChID)
	}
	// 本家に登録された局や、放送波から消えた局の仮の行は消す。
	removed, err := q.DeleteBroadcastChannels(ctx, keep)
	if err != nil {
		return false, err
	}
	if touched || removed > 0 {
		if err := syobocal.SetState(ctx, q, "data_time", time.Now().Unix()); err != nil {
			return false, err
		}
	}
	return touched || removed > 0, tx.Commit(ctx)
}
