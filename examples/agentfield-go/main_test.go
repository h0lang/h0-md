package main

import (
	"io"
	"strings"
	"testing"
)

type readerOnly struct{ io.Reader }

func TestCaptureLimitsThroughIOCopy(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit int
	}{{"stdout", 1048576}, {"stderr", 65536}} {
		t.Run(tc.name, func(t *testing.T) {
			b := &boundedBuffer{limit: tc.limit}
			if _, bypass := any(b).(io.ReaderFrom); bypass {
				t.Fatal("unchecked ReaderFrom is exposed")
			}
			n, err := io.Copy(b, readerOnly{strings.NewReader(strings.Repeat("x", tc.limit+1))})
			if err == nil || n > int64(tc.limit) || b.Len() > tc.limit {
				t.Fatalf("capture limit bypassed: copied=%d retained=%d err=%v", n, b.Len(), err)
			}
		})
	}
}
