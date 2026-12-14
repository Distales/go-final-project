package schedule

import (
	"testing"
	"time"
)

func TestNextDate(t *testing.T) {
	now := time.Date(2024, 1, 26, 23, 59, 0, 0, time.UTC)
	for _, tc := range []struct{ start, rule, want string }{
		{"20240229", "y", "20250301"},
		{"20240113", "d 7", "20240127"},
		{"20240116", "m 16,5", "20240205"},
		{"20240201", "m -1,18", "20240218"},
		{"20240409", "m 31", "20240531"},
		{"20230311", "m 07,19 05,6", "20240507"},
		{"20240126", "w 7", "20240128"},
		{"20240126", "m 31 2", ""},
		{"20240126", "d 0", ""},
		{"20240126", "d 401", ""},
		{"20240126", "m -3", ""},
		{"20240126", "w 8", ""},
		{"20240126", "y extra", ""},
		{"20240132", "y", ""},
	} {
		t.Run(tc.start+"/"+tc.rule, func(t *testing.T) {
			got, err := NextDate(now, tc.start, tc.rule)
			if tc.want == "" {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
