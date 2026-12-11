// Package tletext parses and validates TLE text (2- or 3-line format).
// Both services use it: the API validates TLEs before sending them to the
// orbit service, and tests read the demo snapshot with it.
package tletext

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// TLE is one parsed element set. Name may be empty for 2-line input.
type TLE struct {
	Name  string
	Line1 string
	Line2 string
}

// NoradID returns the catalogue number from line 1 (columns 3-7).
func (t TLE) NoradID() (int, error) {
	return strconv.Atoi(strings.TrimSpace(t.Line1[2:7]))
}

// Parse reads one or more TLEs. Each may have a name line before it.
// Blank lines are ignored. Every TLE is validated.
func Parse(text string) ([]TLE, error) {
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if l = strings.TrimRight(l, " \t"); strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	var out []TLE
	for i := 0; i < len(lines); {
		var t TLE
		if !strings.HasPrefix(lines[i], "1 ") { // a name line
			t.Name = strings.TrimSpace(lines[i])
			i++
		}
		if i+1 >= len(lines) {
			return nil, fmt.Errorf("incomplete TLE near line %d: expected line 1 and line 2", i+1)
		}
		t.Line1, t.Line2 = lines[i], lines[i+1]
		i += 2
		if err := Validate(t); err != nil {
			return nil, err
		}
		if t.Name == "" {
			id, _ := t.NoradID()
			t.Name = fmt.Sprintf("NORAD %d", id)
		}
		out = append(out, t)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no TLE found")
	}
	return out, nil
}

// Validate checks the line numbers, lengths (69 characters), matching
// catalogue numbers and checksums.
func Validate(t TLE) error {
	for n, l := range []string{t.Line1, t.Line2} {
		want := byte('1' + n)
		if len(l) != 69 {
			return fmt.Errorf("line %d must be 69 characters, got %d", n+1, len(l))
		}
		if l[0] != want || l[1] != ' ' {
			return fmt.Errorf("line %d must start with %q", n+1, string(want)+" ")
		}
		if got, wantSum := Checksum(l), int(l[68]-'0'); got != wantSum {
			return fmt.Errorf("line %d checksum is %d, expected %d", n+1, got, wantSum)
		}
	}
	if t.Line1[2:7] != t.Line2[2:7] {
		return fmt.Errorf("catalogue numbers differ between line 1 (%s) and line 2 (%s)", t.Line1[2:7], t.Line2[2:7])
	}
	return nil
}

// Checksum: add every digit in the first 68 characters, count each minus
// sign as 1, and take the last digit of the sum.
func Checksum(line string) int {
	sum := 0
	for _, c := range line[:68] {
		switch {
		case c >= '0' && c <= '9':
			sum += int(c - '0')
		case c == '-':
			sum++
		}
	}
	return sum % 10
}

// Epoch returns the moment the TLE describes, from line 1 columns 19-32:
// a 2-digit year (57-99 = 19xx, 00-56 = 20xx) and a day of the year with
// a fraction (day 1.5 = 1 January, 12:00 UTC).
func (t TLE) Epoch() (time.Time, error) {
	yy, err := strconv.Atoi(strings.TrimSpace(t.Line1[18:20]))
	if err != nil {
		return time.Time{}, fmt.Errorf("epoch year: %w", err)
	}
	day, err := strconv.ParseFloat(strings.TrimSpace(t.Line1[20:32]), 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("epoch day: %w", err)
	}
	year := 2000 + yy
	if yy >= 57 {
		year = 1900 + yy
	}
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	return start.Add(time.Duration((day - 1) * 24 * float64(time.Hour))).Round(time.Millisecond), nil
}
