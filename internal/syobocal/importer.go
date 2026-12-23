package syobocal

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/jst"
)

func integer(item Item, name string) *int32 {
	n, err := strconv.ParseInt(item[name], 10, 32)
	if err != nil {
		return nil
	}
	v := int32(n)
	return &v
}

func text(item Item, name string) string { return strings.ReplaceAll(item[name], "\x00", "") }

// unique は主キーが同じ項目を後のものにまとめる。主キーの無い項目は捨てる。
func unique(items []Item, key string) []Item {
	at := map[int32]int{}
	var list []Item
	for _, item := range items {
		id := integer(item, key)
		if id == nil {
			continue
		}
		if i, ok := at[*id]; ok {
			list[i] = item
			continue
		}
		at[*id] = len(list)
		list = append(list, item)
	}
	return list
}

type batch interface {
	Exec(func(int, error))
}

func run(b batch) (first error) {
	b.Exec(func(_ int, err error) {
		if err != nil && first == nil {
			first = err
		}
	})
	return first
}

// SaveTitles は作品を上書きする。
func SaveTitles(ctx context.Context, q *db.Queries, items []Item) error {
	var rows []db.UpsertTitleParams
	for _, i := range unique(items, "TID") {
		rows = append(rows, db.UpsertTitleParams{
			Tid: *integer(i, "TID"), Title: text(i, "Title"), ShortTitle: text(i, "ShortTitle"), TitleYomi: text(i, "TitleYomi"),
			TitleEn: text(i, "TitleEN"), Comment: text(i, "Comment"), Cat: integer(i, "Cat"), TitleFlag: integer(i, "TitleFlag"),
			FirstYear: integer(i, "FirstYear"), FirstMonth: integer(i, "FirstMonth"), FirstEndYear: integer(i, "FirstEndYear"),
			FirstEndMonth: integer(i, "FirstEndMonth"), FirstCh: text(i, "FirstCh"), Keywords: text(i, "Keywords"),
			UserPoint: integer(i, "UserPoint"), UserPointRank: integer(i, "UserPointRank"), SubTitles: text(i, "SubTitles"),
			LastUpdate: jst.Parse(i["LastUpdate"]),
		})
	}
	if len(rows) == 0 {
		return nil
	}
	return run(q.UpsertTitle(ctx, rows))
}

// SavePrograms は放送予定を上書きし、保存した PID を返す。必須項目が欠けた行は捨てる。
func SavePrograms(ctx context.Context, q *db.Queries, items []Item) ([]int64, error) {
	var rows []db.UpsertProgramParams
	var pids []int64
	for _, i := range unique(items, "PID") {
		tid, ch, start, end := integer(i, "TID"), integer(i, "ChID"), jst.Parse(i["StTime"]), jst.Parse(i["EdTime"])
		if tid == nil || ch == nil || start == nil || end == nil {
			continue
		}
		pid := int64(*integer(i, "PID"))
		pids = append(pids, pid)
		rows = append(rows, db.UpsertProgramParams{
			Pid: pid, Tid: *tid, ChID: *ch, StTime: *start, EdTime: *end, StOffset: integer(i, "StOffset"), EpCount: integer(i, "Count"),
			SubTitle: text(i, "SubTitle"), ProgComment: text(i, "ProgComment"), Flag: integer(i, "Flag"), Deleted: integer(i, "Deleted"),
			Warn: integer(i, "Warn"), Revision: integer(i, "Revision"), LastUpdate: jst.Parse(i["LastUpdate"]),
		})
	}
	for chunk := range slices.Chunk(rows, 1000) {
		if err := run(q.UpsertProgram(ctx, chunk)); err != nil {
			return nil, err
		}
	}
	return pids, nil
}

// SaveChannels は本家の列だけを上書きする (放送波で足した列は残る)。
func SaveChannels(ctx context.Context, q *db.Queries, items []Item) error {
	var rows []db.UpsertChannelParams
	for _, i := range unique(items, "ChID") {
		rows = append(rows, db.UpsertChannelParams{
			ChID: *integer(i, "ChID"), Name: text(i, "ChName"), IepgName: text(i, "ChiEPGName"), Url: text(i, "ChURL"),
			EpgUrl: text(i, "ChEPGURL"), Comment: text(i, "ChComment"), ChGid: integer(i, "ChGID"), ChNumber: integer(i, "ChNumber"),
			LastUpdate: jst.Parse(i["LastUpdate"]),
		})
	}
	if len(rows) == 0 {
		return nil
	}
	return run(q.UpsertChannel(ctx, rows))
}

// SaveGroups は局グループを上書きする。
func SaveGroups(ctx context.Context, q *db.Queries, items []Item) error {
	var rows []db.UpsertGroupParams
	for _, i := range unique(items, "ChGID") {
		rows = append(rows, db.UpsertGroupParams{
			ChGid: *integer(i, "ChGID"), Name: text(i, "ChGroupName"), Comment: text(i, "ChGroupComment"),
			SortOrder: integer(i, "ChGroupOrder"), LastUpdate: jst.Parse(i["LastUpdate"]),
		})
	}
	if len(rows) == 0 {
		return nil
	}
	return run(q.UpsertGroup(ctx, rows))
}
