package tletext

import (
	"strings"
	"testing"
	"time"
)

const iss = `ISS (ZARYA)
1 25544U 98067A   26344.55044189  .00007326  00000+0  13703-3 0  9999
2 25544  51.6300 147.2492 0007198 114.5231 245.6509 15.49820634599093`

func TestParse(t *testing.T) {
	l1 := strings.Split(iss, "\n")[1]
	l2 := strings.Split(iss, "\n")[2]
	tests := []struct {
		name     string
		in       string
		wantErr  string
		wantName string
	}{
		{name: "three-line", in: iss, wantName: "ISS (ZARYA)"},
		{name: "two-line gets a NORAD name", in: l1 + "\n" + l2, wantName: "NORAD 25544"},
		{name: "windows line endings and blank lines", in: "\r\n" + strings.ReplaceAll(iss, "\n", "\r\n") + "\r\n\r\n", wantName: "ISS (ZARYA)"},
		{name: "bad checksum", in: l1[:68] + "0\n" + l2, wantErr: "checksum"},
		{name: "short line", in: l1[:60] + "\n" + l2, wantErr: "69 characters"},
		{name: "lines swapped", in: l2 + "\n" + l1, wantErr: "incomplete"},
		{name: "only one line", in: l1, wantErr: "incomplete"},
		{name: "empty", in: "  \n", wantErr: "no TLE"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.in)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want it to mention %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Name != tc.wantName {
				t.Fatalf("got %+v, want one TLE named %q", got, tc.wantName)
			}
		})
	}
}

func TestChecksum_MinusCountsAsOne(t *testing.T) {
	line := strings.Repeat(" ", 68) + "0"
	line = "-" + line[1:]
	if got := Checksum(line); got != 1 {
		t.Errorf("checksum = %d, want 1", got)
	}
}

func TestEpoch(t *testing.T) {
	got, err := mustParse(t, iss).Epoch()
	if err != nil {
		t.Fatal(err)
	}
	// Day 344.55044189 of 2026 = 10 December, 13:12:38.2 UTC.
	want := time.Date(2026, 12, 10, 13, 12, 38, 179_000_000, time.UTC)
	if d := got.Sub(want).Abs(); d > time.Millisecond {
		t.Errorf("Epoch = %s, want %s", got, want)
	}
}

func mustParse(t *testing.T, s string) TLE {
	t.Helper()
	tl, err := Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return tl[0]
}
