package server

import (
	"fmt"
	"testing"
	"time"
)

func TestCacheLimitsEmptyResponses(t *testing.T) {
	c := newCache(100 * overhead)
	for i := range 1000 {
		c.put(fmt.Sprint(i), entry{response{200, nil}, time.Now().Add(time.Hour)})
	}
	if len(c.entries) > 100 || c.size > c.max {
		t.Error(len(c.entries), c.size)
	}
}
