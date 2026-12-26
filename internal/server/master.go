package server

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/jst"
	"github.com/stuayu/syobocal-mirror/internal/stations"
)

// 放送波の局情報を持たない区分 (ネット配信・ラジオ) は、本家の局グループ名の先頭で絞る。
type category struct {
	id, name string
	prefixes []string
}

var categories = []category{{"net", "ネット", []string{"インターネット", "AbemaTV"}}, {"radio", "ラジオ", []string{"ラジオ"}}}

func (s *server) categoryChannels(ctx context.Context, c category) ([]int32, error) {
	groups, err := s.q.AllGroups(ctx)
	if err != nil {
		return nil, err
	}
	match := map[int32]bool{}
	for _, g := range groups {
		if slices.ContainsFunc(c.prefixes, func(p string) bool { return strings.HasPrefix(g.Name, p) }) {
			match[g.ChGid] = true
		}
	}
	channels, err := s.q.AllChannels(ctx)
	ids := []int32{}
	for _, ch := range channels {
		if ch.ChGid != nil && match[*ch.ChGid] {
			ids = append(ids, ch.ChID)
		}
	}
	return ids, err
}

func (s *server) logoPath(digest *string) *string {
	if digest == nil || !s.cfg.ShowLogos {
		return nil
	}
	path := "/logos/" + *digest + ".png"
	return &path
}

func (s *server) channels(ctx context.Context) (any, error) {
	groups, err := s.q.AllGroups(ctx)
	if err != nil {
		return nil, err
	}
	channels, err := s.q.AllChannels(ctx)
	g := make([]object, len(groups))
	for i, v := range groups {
		g[i] = object{"ch_gid": v.ChGid, "name": v.Name}
	}
	c := make([]object, len(channels))
	for i, v := range channels {
		c[i] = object{"ch_id": v.ChID, "ch_gid": v.ChGid, "number": v.ChNumber, "name": v.Name, "iepg_name": v.IepgName, "url": v.Url,
			"network_id": v.NetworkID, "service_id": v.ServiceID, "area": v.RegionID, "affiliation": v.Affiliation, "source": v.Source}
	}
	return object{"groups": g, "channels": c}, err
}

func (s *server) stationList(ctx context.Context) (any, error) {
	rows, err := s.q.ListStations(ctx)
	if err != nil {
		return nil, err
	}
	// 直近 4 週間の放送数。放送予定が登録されていない局を、利用側が見分けるために付ける。
	// 保存している時刻は JST の壁時計なので、比較する側もそろえる。
	now := time.Now().In(jst.Zone)
	low := time.Date(now.Year(), now.Month(), now.Day()-28, 0, 0, 0, 0, time.UTC)
	counted, err := s.q.BroadcastCounts(ctx, db.BroadcastCountsParams{Low: low, High: low.AddDate(0, 0, 29)})
	if err != nil {
		return nil, err
	}
	broadcasts := map[int32]int64{}
	for _, c := range counted {
		broadcasts[c.ChID] = c.Count
	}
	list := make([]object, len(rows))
	for i, v := range rows {
		list[i] = object{"network_id": v.NetworkID, "service_id": v.ServiceID, "kind": v.Kind, "name": v.Name, "remote_key": v.RemoteKey,
			"area": v.RegionID, "area_name": v.RegionName, "affiliation": v.Affiliation, "ch_id": v.ChID, "logo": s.logoPath(v.LogoDigest), "recent_broadcasts": int64(0)}
		if v.ChID != nil {
			list[i]["recent_broadcasts"] = broadcasts[*v.ChID]
		}
	}
	return object{"stations": list}, err
}

// areas は [[id, 表示名], ...]。地上波の地域 (地域の順) の後に BS と CS。
func areas(list []db.ListStationsRow) [][2]string {
	type region struct {
		order    int32
		id, name string
	}
	var regions []region
	for _, st := range list {
		if st.Kind != "GR" || st.RegionID == nil {
			continue
		}
		r := region{order: 1 << 30, id: *st.RegionID}
		if st.RegionOrder != nil {
			r.order = *st.RegionOrder
		}
		if st.RegionName != nil {
			r.name = *st.RegionName
		}
		if !slices.Contains(regions, r) {
			regions = append(regions, r)
		}
	}
	slices.SortStableFunc(regions, func(a, b region) int { return cmp.Compare(a.order, b.order) })
	out := [][2]string{}
	for _, r := range regions {
		out = append(out, [2]string{r.id, r.name})
	}
	for _, id := range []string{"bs", "cs"} {
		if slices.ContainsFunc(list, func(st db.ListStationsRow) bool { return inArea(st, id) }) {
			out = append(out, [2]string{id, strings.ToUpper(id)})
		}
	}
	return out
}

// master は端末側の描画に要る、局と区分の一覧をまとめて返す。
func (s *server) master(ctx context.Context) (any, error) {
	list, err := s.q.ListStations(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := s.q.AllGroups(ctx)
	if err != nil {
		return nil, err
	}
	channels, err := s.q.AllChannels(ctx)
	if err != nil {
		return nil, err
	}
	logos := map[int32]*string{}
	extra, err := s.q.ChannelLogos(ctx)
	if err != nil {
		return nil, err
	}
	entries := make([]object, len(list))
	for i, st := range list {
		if st.ChID != nil {
			if _, ok := logos[*st.ChID]; !ok {
				logos[*st.ChID] = s.logoPath(st.LogoDigest)
			}
		}
		entries[i] = object{"id": st.ID, "ch_id": st.ChID, "affiliation": st.Affiliation, "name": stations.DisplayName(st.Kind, st.Name),
			"number": stations.Number(st.Kind, st.RemoteKey, st.ServiceID), "logo": s.logoPath(st.LogoDigest), "area": stations.Area(st.Kind, st.RegionID)}
	}
	// 放送波にロゴの無い局 (配信・ラジオなど) は、別に取り込んだロゴを使う。
	for _, l := range extra {
		if logos[l.ChID] == nil {
			logos[l.ChID] = s.logoPath(&l.LogoDigest)
		}
	}
	order := map[int32]int32{}
	for _, g := range groups {
		if g.SortOrder != nil {
			order[g.ChGid] = *g.SortOrder
		}
	}
	rank := func(c db.Channel) (int32, int32) {
		group, number := int32(1_000_000), int32(100_000)
		if c.ChGid != nil {
			if v, ok := order[*c.ChGid]; ok {
				group = v
			}
		}
		if c.ChNumber != nil {
			number = *c.ChNumber
		}
		return group, number
	}
	slices.SortStableFunc(channels, func(a, b db.Channel) int {
		ag, an := rank(a)
		bg, bn := rank(b)
		return cmp.Or(cmp.Compare(ag, bg), cmp.Compare(an, bn), cmp.Compare(a.ChID, b.ChID))
	})
	out := make([]object, len(channels))
	for i, c := range channels {
		out[i] = object{"id": c.ChID, "name": c.Name, "ch_gid": c.ChGid, "number": c.ChNumber, "logo": logos[c.ChID]}
	}
	available := []object{}
	for _, c := range categories {
		ids, err := s.categoryChannels(ctx, c)
		if err != nil {
			return nil, err
		}
		if len(ids) > 0 {
			available = append(available, object{"id": c.id, "name": c.name, "ch_ids": ids})
		}
	}
	return object{"updated_at": s.updatedAt(ctx), "areas": areas(list), "categories": available, "channels": out, "stations": entries}, nil
}
