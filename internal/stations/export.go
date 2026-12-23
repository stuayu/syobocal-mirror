package stations

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type epgChannel struct {
	Type        int    `json:"type"`
	ChannelType string `json:"channelType"`
	NetworkID   int32  `json:"networkId"`
	ServiceID   int32  `json:"serviceId"`
	Name        string `json:"name"`
	RemoteKey   *int32 `json:"remoteControlKeyId"`
	Region      *struct {
		ID    *string `json:"id"`
		Name  *string `json:"name"`
		Order *int32  `json:"order"`
	} `json:"region"`
	Affiliation *struct {
		Name *string `json:"name"`
	} `json:"affiliation"`
}

// Export は稼働中の EPGStation から放送波の局情報を dir/stations.json に書き出す (読み取りのみ)。
// 後ろのホストは、前のホストに無い局を補う。ロゴは取り出さない。
func Export(ctx context.Context, dir string, bases []string) (int, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	seen := map[key]bool{}
	var list []source
	for _, base := range bases {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/api/channels", nil)
		if err != nil {
			return 0, err
		}
		res, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		var channels []epgChannel
		err = json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(&channels)
		res.Body.Close()
		if res.StatusCode != http.StatusOK || err != nil {
			return 0, fmt.Errorf("取得できません: %s (HTTP %d)", base, res.StatusCode)
		}
		for _, s := range pick(channels) {
			if id := (key{s.NetworkID, s.ServiceID}); !seen[id] {
				seen[id] = true
				list = append(list, s)
			}
		}
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	return len(list), os.WriteFile(filepath.Join(dir, "stations.json"), data, 0o644)
}

// pick は映像サービスだけを選ぶ (ワンセグやデータ放送は除く)。地上波は 1 事業者につき主チャンネルだけ。
func pick(channels []epgChannel) []source {
	channels = slices.DeleteFunc(channels, func(c epgChannel) bool {
		return (c.Type != 1 && c.Type != 173) || !slices.Contains([]string{"GR", "BS", "CS", "BS4K"}, c.ChannelType)
	})
	slices.SortStableFunc(channels, func(a, b epgChannel) int { return int(a.ServiceID - b.ServiceID) })
	seen := map[key]bool{}
	var list []source
	for _, c := range channels {
		id := key{c.NetworkID, c.ServiceID}
		if c.ChannelType == "GR" {
			id.service = -1
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		s := source{NetworkID: c.NetworkID, ServiceID: c.ServiceID, Kind: c.ChannelType, Name: c.Name, RemoteKey: c.RemoteKey}
		if c.Region != nil {
			s.RegionID, s.RegionName, s.RegionOrder = c.Region.ID, c.Region.Name, c.Region.Order
		}
		if c.Affiliation != nil {
			s.Affiliation = c.Affiliation.Name
		}
		list = append(list, s)
	}
	return list
}
