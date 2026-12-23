package syobocal

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/jst"
)

// Params は db.php が読む引数。これ以外はキャッシュの鍵にも含めない。
var Params = []string{"Command", "TID", "ChID", "PID", "Count", "StTime", "Range", "LastUpdate", "Fields", "JOIN", "Title", "ChGID"}

const maxList = 200

var (
	digits     = regexp.MustCompile(`^\d{1,9}$`)
	periodText = regexp.MustCompile(`^([\d_]*)-([\d_]*)$`)
	compact    = regexp.MustCompile(`^\d{8}_\d{6}$`)
)

type badRequest string

func (e badRequest) Error() string { return string(e) }

// request は引数の読み取り。最初の誤りを覚える。
type request struct {
	values url.Values
	err    error
}

func (r *request) fail(message string) {
	if r.err == nil {
		r.err = badRequest(message)
	}
}

// last は同じ名前が重なったときに後の値を採る。
func (r *request) last(name string) string {
	v := r.values[name]
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

func (r *request) value(name string) (string, bool) {
	s := r.last(name)
	if s == "" {
		return "", false
	}
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > 2000 || strings.ContainsRune(s, 0) {
		r.fail("invalid " + name)
		return "", false
	}
	return s, true
}

func (r *request) ids(name string, limit int) []int32 {
	text, ok := r.value(name)
	if !ok {
		return nil
	}
	parts := strings.Split(strings.TrimRight(text, ","), ",")
	if len(parts) < 1 || len(parts) > limit {
		r.fail("invalid " + name)
		return nil
	}
	list := make([]int32, 0, len(parts))
	for _, p := range parts {
		if !digits.MatchString(p) {
			r.fail("invalid " + name)
			return nil
		}
		n, _ := strconv.Atoi(p)
		list = append(list, int32(n))
	}
	return list
}

func (r *request) time(text string) *time.Time {
	if text == "" {
		return nil
	}
	if !compact.MatchString(text) {
		r.fail("invalid date")
		return nil
	}
	t, err := time.ParseInLocation("20060102_150405", text, jst.Zone)
	if err != nil {
		r.fail("invalid date")
		return nil
	}
	u := t.UTC()
	return &u
}

// period は "A-" / "-B" / "A-B" を読む。
func (r *request) period(name string) (from, to *time.Time) {
	text, ok := r.value(name)
	if !ok {
		return nil, nil
	}
	m := periodText.FindStringSubmatch(text)
	if m == nil {
		r.fail("invalid " + name)
		return nil, nil
	}
	from, to = r.time(m[1]), r.time(m[2])
	if from == nil && to == nil {
		r.fail("invalid " + name)
	}
	return from, to
}

func (r *request) fields(table Table) []string {
	text, ok := r.value("Fields")
	var names []string
	if ok {
		names = strings.Split(strings.TrimRight(text, ","), ",")
	} else if table.Command == Titles.Command && r.last("TID") == "*" {
		names = []string{"TID"}
	} else {
		return table.Fields
	}
	if len(names) > 30 {
		r.fail("unknown Fields")
		return nil
	}
	for _, n := range names {
		if !slices.Contains(table.Fields, n) && !(table.Command == Programs.Command && n == "STSubTitle") {
			r.fail("unknown Fields")
			return nil
		}
	}
	if table.Command == Programs.Command {
		names = append(names, "PID")
	}
	var selected []string
	for _, f := range table.Fields {
		if slices.Contains(names, f) {
			selected = append(selected, f)
		}
	}
	return selected
}

// Like は LIKE の特殊文字を打ち消した部分一致の形にする。
func Like(text string) string {
	return "%" + EscapeLike(text) + "%"
}

// EscapeLike は LIKE の特殊文字を打ち消す。
func EscapeLike(text string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text)
}

type row struct {
	id    int64
	value func(string) string
}

// Compat は db.php 互換の応答 (結果コードと XML) を作る。
func Compat(ctx context.Context, q *db.Queries, values url.Values) (int, string, error) {
	r := &request{values: values}
	command, _ := r.value("Command")
	table, ok := Tables[command]
	if !ok {
		return 400, document(Titles, 400, "unknown Command", ""), nil
	}
	fields := r.fields(table)
	rows, join, err := lookup(ctx, q, r, table)
	if r.err != nil {
		return 400, document(table, 400, r.err.Error(), ""), nil
	}
	if err != nil {
		var bad badRequest
		if errors.As(err, &bad) {
			return 400, document(table, 400, bad.Error(), ""), nil
		}
		return 0, "", err
	}
	if len(rows) == 0 {
		return 404, document(table, 404, "条件に一致するデータは存在しません", ""), nil
	}
	var body strings.Builder
	for _, record := range rows {
		body.WriteString("<" + table.Item + ` id="` + strconv.FormatInt(record.id, 10) + `">`)
		for _, f := range fields {
			element(&body, f, record.value(f))
		}
		if join != nil {
			element(&body, "STSubTitle", join(record.id))
		}
		body.WriteString("</" + table.Item + ">")
	}
	return 200, document(table, 200, "", body.String()), nil
}

func lookup(ctx context.Context, q *db.Queries, r *request, table Table) ([]row, func(int64) string, error) {
	var rows []row
	switch table.Command {
	case Titles.Command:
		var p db.CompatTitlesParams
		all := r.last("TID") == "*"
		if !all {
			p.Tids = r.ids("TID", 100)
		}
		p.UpdatedFrom, p.UpdatedTo = r.period("LastUpdate")
		title, hasTitle := r.value("Title")
		// 本家より緩いが、EPGStation の辞書同期が TID=* と Fields を併用するため全列を許す。
		if !all && p.Tids == nil && p.UpdatedFrom == nil && p.UpdatedTo == nil && !hasTitle {
			r.fail("TID, LastUpdate or Title is required")
		}
		if hasTitle {
			if utf8.RuneCountInString(title) > 200 {
				r.fail("Title is too long")
			}
			pattern, limit := Like(title), int32(100)
			p.Pattern, p.RowLimit = &pattern, &limit
		}
		if r.err != nil {
			return nil, nil, nil
		}
		list, err := q.CompatTitles(ctx, p)
		for _, t := range list {
			rows = append(rows, row{int64(t.Tid), titleValue(t)})
		}
		return rows, nil, err
	case Programs.Command:
		var p db.CompatProgramsParams
		p.Tids, p.ChIds, p.Pids, p.Counts = r.ids("TID", maxList), r.ids("ChID", maxList), r.ids("PID", maxList), r.ids("Count", maxList)
		p.StartFrom, p.StartTo = r.period("StTime")
		p.UpdatedFrom, p.UpdatedTo = r.period("LastUpdate")
		if _, ok := r.value("Range"); ok {
			p.RangeFrom, p.RangeTo = r.period("Range")
			if p.RangeFrom == nil || p.RangeTo == nil {
				r.fail("Range needs both ends")
			}
		}
		join, hasJoin := r.value("JOIN")
		if hasJoin && join != "SubTitles" {
			r.fail("unknown JOIN")
		}
		if r.err != nil {
			return nil, nil, nil
		}
		list, err := q.CompatPrograms(ctx, p)
		if err != nil {
			return nil, nil, err
		}
		for _, program := range list {
			rows = append(rows, row{program.Pid, programValue(program)})
		}
		if !hasJoin || len(list) == 0 {
			return rows, nil, nil
		}
		tids := make([]int32, 0, len(list))
		byPid := map[int64]db.Program{}
		for _, program := range list {
			tids = append(tids, program.Tid)
			byPid[program.Pid] = program
		}
		titles, err := q.TitlesByIDs(ctx, tids)
		episodes := map[int32][]Episode{}
		for _, t := range titles {
			episodes[t.Tid] = Episodes(t.SubTitles)
		}
		return rows, func(pid int64) string {
			s, _ := Subtitle(episodes[byPid[pid].Tid], byPid[pid].EpCount)
			return s
		}, err
	case Channels.Command:
		var p db.CompatChannelsParams
		p.Ids = r.ids("ChID", 1000)
		p.UpdatedFrom, p.UpdatedTo = r.period("LastUpdate")
		if r.err != nil {
			return nil, nil, nil
		}
		list, err := q.CompatChannels(ctx, p)
		for _, c := range list {
			rows = append(rows, row{int64(c.ChID), channelValue(c)})
		}
		return rows, nil, err
	default:
		var p db.CompatGroupsParams
		p.Ids = r.ids("ChGID", maxList)
		p.UpdatedFrom, p.UpdatedTo = r.period("LastUpdate")
		if r.err != nil {
			return nil, nil, nil
		}
		list, err := q.CompatGroups(ctx, p)
		for _, g := range list {
			rows = append(rows, row{int64(g.ChGid), groupValue(g)})
		}
		return rows, nil, err
	}
}

func num(n *int32) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(int(*n))
}

func itoa(n int32) string { return strconv.Itoa(int(n)) }

func titleValue(t db.Title) func(string) string {
	return func(name string) string {
		switch name {
		case "TID":
			return itoa(t.Tid)
		case "LastUpdate":
			return jst.Format(t.LastUpdate)
		case "Title":
			return t.Title
		case "ShortTitle":
			return t.ShortTitle
		case "TitleYomi":
			return t.TitleYomi
		case "TitleEN":
			return t.TitleEn
		case "Comment":
			return t.Comment
		case "Cat":
			return num(t.Cat)
		case "TitleFlag":
			return num(t.TitleFlag)
		case "FirstYear":
			return num(t.FirstYear)
		case "FirstMonth":
			return num(t.FirstMonth)
		case "FirstEndYear":
			return num(t.FirstEndYear)
		case "FirstEndMonth":
			return num(t.FirstEndMonth)
		case "FirstCh":
			return t.FirstCh
		case "Keywords":
			return t.Keywords
		case "UserPoint":
			return num(t.UserPoint)
		case "UserPointRank":
			return num(t.UserPointRank)
		case "SubTitles":
			return t.SubTitles
		}
		return ""
	}
}

func programValue(p db.Program) func(string) string {
	return func(name string) string {
		switch name {
		case "LastUpdate":
			return jst.Format(p.LastUpdate)
		case "PID":
			return strconv.FormatInt(p.Pid, 10)
		case "TID":
			return itoa(p.Tid)
		case "StTime":
			return jst.Format(&p.StTime)
		case "StOffset":
			return num(p.StOffset)
		case "EdTime":
			return jst.Format(&p.EdTime)
		case "Count":
			return num(p.EpCount)
		case "SubTitle":
			return p.SubTitle
		case "ProgComment":
			return p.ProgComment
		case "Flag":
			return num(p.Flag)
		case "Deleted":
			return num(p.Deleted)
		case "Warn":
			return num(p.Warn)
		case "ChID":
			return itoa(p.ChID)
		case "Revision":
			return num(p.Revision)
		}
		return ""
	}
}

func channelValue(c db.Channel) func(string) string {
	return func(name string) string {
		switch name {
		case "LastUpdate":
			return jst.Format(c.LastUpdate)
		case "ChID":
			return itoa(c.ChID)
		case "ChName":
			return c.Name
		case "ChiEPGName":
			return c.IepgName
		case "ChURL":
			return c.Url
		case "ChEPGURL":
			return c.EpgUrl
		case "ChComment":
			return c.Comment
		case "ChGID":
			return num(c.ChGid)
		case "ChNumber":
			return num(c.ChNumber)
		}
		return ""
	}
}

func groupValue(g db.ChannelGroup) func(string) string {
	return func(name string) string {
		switch name {
		case "LastUpdate":
			return jst.Format(g.LastUpdate)
		case "ChGID":
			return itoa(g.ChGid)
		case "ChGroupName":
			return g.Name
		case "ChGroupComment":
			return g.Comment
		case "ChGroupOrder":
			return num(g.SortOrder)
		}
		return ""
	}
}

func element(b *strings.Builder, name, text string) {
	b.WriteString("<" + name + ">")
	for _, c := range text {
		switch {
		case c == '&':
			b.WriteString("&amp;")
		case c == '<':
			b.WriteString("&lt;")
		case c == '>':
			b.WriteString("&gt;")
		case c == '\r':
			b.WriteString("&#13;")
		case c == '\t' || c == '\n' || (c >= 0x20 && c <= 0xD7FF) || (c >= 0xE000 && c <= 0xFFFD) || c >= 0x10000:
			b.WriteRune(c)
		}
	}
	b.WriteString("</" + name + ">")
}

func document(table Table, code int, message, items string) string {
	var result strings.Builder
	result.WriteString("<Result><Code>" + strconv.Itoa(code) + "</Code>")
	element(&result, "Message", message)
	result.WriteString("</Result>")
	list := "<" + table.List + ">" + items + "</" + table.List + ">"
	content := result.String() + list
	if table.Command == Programs.Command {
		content = list + result.String()
	}
	return `<?xml version="1.0" encoding="UTF-8"?><` + table.Root + ">" + content + "</" + table.Root + ">"
}
