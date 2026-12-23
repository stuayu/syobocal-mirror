package stations

import (
	"cmp"
	"slices"

	"github.com/stuayu/syobocal-mirror/internal/db"
)

func sortStations(list []db.ListStationsRow) {
	order := func(v *int32) int32 {
		if v == nil {
			return 1 << 30
		}
		return *v
	}
	slices.SortStableFunc(list, func(a, b db.ListStationsRow) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(order(a.RegionOrder), order(b.RegionOrder)),
			cmp.Compare(a.NetworkID, b.NetworkID), cmp.Compare(a.ServiceID, b.ServiceID))
	})
}
