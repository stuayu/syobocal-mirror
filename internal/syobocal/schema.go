package syobocal

// Table は XML の要素名の定義。同期 (取り込み) と互換 API (出力) の両方が使う。順序は本家の応答順。
type Table struct {
	Command, Root, List, Item string
	Fields                    []string
}

var (
	Titles = Table{"TitleLookup", "TitleLookupResponse", "TitleItems", "TitleItem", []string{
		"TID", "LastUpdate", "Title", "ShortTitle", "TitleYomi", "TitleEN", "Comment", "Cat", "TitleFlag", "FirstYear",
		"FirstMonth", "FirstEndYear", "FirstEndMonth", "FirstCh", "Keywords", "UserPoint", "UserPointRank", "SubTitles"}}
	Programs = Table{"ProgLookup", "ProgLookupResponse", "ProgItems", "ProgItem", []string{
		"LastUpdate", "PID", "TID", "StTime", "StOffset", "EdTime", "Count", "SubTitle", "ProgComment", "Flag", "Deleted",
		"Warn", "ChID", "Revision"}}
	Channels = Table{"ChLookup", "ChLookupResponse", "ChItems", "ChItem", []string{
		"LastUpdate", "ChID", "ChName", "ChiEPGName", "ChURL", "ChEPGURL", "ChComment", "ChGID", "ChNumber"}}
	Groups = Table{"ChGroupLookup", "ChGroupLookupResponse", "ChGroupItems", "ChGroupItem", []string{
		"LastUpdate", "ChGID", "ChGroupName", "ChGroupComment", "ChGroupOrder"}}
)

// Tables は Command 名から定義を引く。
var Tables = map[string]Table{Titles.Command: Titles, Programs.Command: Programs, Channels.Command: Channels, Groups.Command: Groups}
