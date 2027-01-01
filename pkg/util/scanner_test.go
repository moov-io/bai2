// Copyright 2022 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package util

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

func scanLines(s *Scanner, n int) []string {
	lines := make([]string, 0, n)
	for i := 0; i < n; i++ {
		lines = append(lines, s.ScanLine())
	}
	return lines
}

func TestScannerScanLine(t *testing.T) {
	tests := []struct {
		name  string
		input string
		limit int64
		want  []string
	}{
		{name: "empty input", input: "", want: []string{"", ""}},
		{name: "only whitespace and newlines", input: " \n\t\r\n  \n", want: []string{""}},
		{name: "slash terminated records", input: "01,a,b/\n02,x/\n", want: []string{"01,a,b/", "02,x/", ""}},
		{name: "slash terminated records without newline", input: "01,a/02,b/", want: []string{"01,a/", "02,b/", ""}},
		{name: "newline terminated records get a slash", input: "01,a\n02,b\n", want: []string{"01,a/", "02,b", ""}},
		{name: "trailing spaces before newline are trimmed", input: "01,a  \t\n02,b/", want: []string{"01,a/", "02,b/"}},
		{name: "blank lines are skipped", input: "\n\n  \n01,a/", want: []string{"01,a/"}},
		{name: "crlf line endings", input: "01,a\r\n02,b/\r\n", want: []string{"01,a/", "02,b/"}},
		{name: "cr only line endings", input: "01,a\r02,b/\r", want: []string{"01,a/", "02,b/"}},
		{name: "line continues until next record code", input: "03,a,\nfoo,bar\n49,1/", want: []string{"03,a,foo,bar/", "49,1/"}},
		{name: "continuation record without slash", input: "16,a,b\n88,c/\n", want: []string{"16,a,b/", "88,c/"}},
		{name: "transaction detail slash does not end record before newline", input: "16,a/b\n02,x/", want: []string{"16,a/b/", "02,x/"}},
		{name: "transaction detail continues over lines", input: "16,a,\nfoo/\n", want: []string{"16,a,foo/", ""}},
		{name: "continuation record keeps slash in text", input: "88,a/b/\n", want: []string{"88,a/b/", ""}},
		{name: "code followed by non comma is not a new record", input: "01,a\n02x\n02,b/", want: []string{"01,a02x/", "02,b/"}},
		{name: "all record codes are recognised", input: "01,a\n02,b\n03,c\n16,d\n88,e\n49,f\n98,g\n99,h\n", want: []string{"01,a/", "02,b/", "03,c/", "16,d/", "88,e/", "49,f/", "98,g/", "99,h"}},
		{name: "multibyte characters are preserved", input: "16,café,€/\n", want: []string{"16,café,€/"}},
		{name: "utf8 bom is skipped", input: "\xEF\xBB\xBF01,a/", want: []string{"01,a/"}},
		{name: "input shorter than a bom is untouched", input: "a/", want: []string{"a/"}},
		{name: "fixed length records without newlines", input: "01,a/     02,b/     99,c/     ", limit: 10, want: []string{"01,a/", "02,b/", "99,c/", ""}},
		{name: "fixed length records stop padding at newline", input: "01,a/\n02,b/", limit: 10, want: []string{"01,a/", "02,b/"}},
		{name: "fixed length records without slash", input: "01,ab02,cd", limit: 5, want: []string{"01,ab/", "02,cd", ""}},
		{name: "fixed length transaction record ends at limit", input: "16,a/     88,b/     ", limit: 10, want: []string{"16,a/", "88,b/"}},
		{name: "fixed length transaction record with slash at limit", input: "16,abcd/16,efgh/", limit: 8, want: []string{"16,abcd/", "16,efgh/"}},
		{name: "blanks before a fixed length record are not counted", input: "       16,ab/cdef16,gh", limit: 10, want: []string{"16,ab/cdef/", "16,gh"}},
		{name: "slash in text past the limit", input: "16,abcdefgh 12/31 x\n49,1/", limit: 10, want: []string{"16,abcdefgh 12/31 x/", "49,1/"}},
		{name: "slash and blank in text past the limit", input: "88,abcdefgh A / B\n49,1/", limit: 10, want: []string{"88,abcdefgh A / B/", "49,1/"}},
		{name: "record code in text past the limit", input: "16,abcdefgh 1,188,250\n49,1/", limit: 10, want: []string{"16,abcdefgh 1,188,250/", "49,1/"}},
		{name: "record code at the end of a field past the limit", input: "03,1,,010,500049,,/\n49,1/", limit: 10, want: []string{"03,1,,010,500049,,/", "49,1/"}},
		{name: "text on the next line starts a new physical record", input: "16,abcd\nefgh/ijk\n49,1/", limit: 10, want: []string{"16,abcdefgh/ijk/", "49,1/"}},
		{name: "text over two fixed length records", input: "16,abcdefg h/ij     49,1/     ", limit: 10, want: []string{"16,abcdefg h/ij/", "49,1/"}},
		{name: "slash terminated record over two fixed length records", input: "03,1,,010,5,,/      49,1/     ", limit: 10, want: []string{"03,1,,010,5,,/", "49,1/"}},
		{name: "non positive limit disables fixed length", input: "01,a/  02,b/", limit: -1, want: []string{"01,a/", "02,b/"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewScanner(strings.NewReader(tt.input))
			s.SetPhysicalRecordLength(tt.limit)

			require.Equal(t, tt.want, scanLines(&s, len(tt.want)))
			require.NoError(t, s.Err())
		})
	}
}

func TestScannerLineIndexAndCurrentLine(t *testing.T) {
	s := NewScanner(strings.NewReader("01,a/\n02,b/\n"))

	require.Equal(t, 0, s.GetLineIndex())
	require.Equal(t, "", s.GetLine())
	require.Equal(t, "", s.ScanLine(true))
	require.Equal(t, 0, s.GetLineIndex())

	require.Equal(t, "01,a/", s.ScanLine())
	require.Equal(t, 1, s.GetLineIndex())
	require.Equal(t, "01,a/", s.GetLine())
	require.Equal(t, "01,a/", s.ScanLine(true))
	require.Equal(t, "01,a/", s.ScanLine(true, false))
	require.Equal(t, 1, s.GetLineIndex())

	require.Equal(t, "02,b/", s.ScanLine(false))
	require.Equal(t, 2, s.GetLineIndex())

	require.Equal(t, "", s.ScanLine())
	require.Equal(t, 3, s.GetLineIndex())
	require.Equal(t, "", s.GetLine())
}

func TestScannerErrors(t *testing.T) {
	boom := errors.New("boom")

	tests := []struct {
		name     string
		reader   io.Reader
		limit    int64
		wantLine string
	}{
		{name: "read error while reading a record", reader: io.MultiReader(strings.NewReader("01,ab"), iotest.ErrReader(boom)), wantLine: "01,ab"},
		{name: "read error on first read", reader: iotest.ErrReader(boom), wantLine: ""},
		{name: "peek error after newline", reader: io.MultiReader(strings.NewReader("01,a\n"), iotest.ErrReader(boom)), wantLine: "01,a"},
		{name: "read error while skipping padding", reader: io.MultiReader(strings.NewReader("01,a/"), iotest.ErrReader(boom)), limit: 10, wantLine: "01,a/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewScanner(tt.reader)
			s.SetPhysicalRecordLength(tt.limit)
			require.NoError(t, s.Err())

			require.Equal(t, tt.wantLine, s.ScanLine())
			require.ErrorIs(t, s.Err(), boom)
		})
	}
}

func TestScannerEOFIsNotAnError(t *testing.T) {
	s := NewScanner(strings.NewReader("01,a"))

	require.Equal(t, "01,a", s.ScanLine())
	require.NoError(t, s.Err())
}

func TestBlankLine(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"", true}, {" ", true}, {"\t\r\n ", true}, {" ", true},
		{"a", false}, {" a ", false}, {"/", false}, {"0", false},
	}
	for _, tt := range tests {
		t.Run("input="+tt.input, func(t *testing.T) {
			require.Equal(t, tt.want, blankLine(tt.input))
		})
	}
}

func TestScannerAtPhysicalLimit(t *testing.T) {
	tests := []struct {
		name  string
		limit int64
		count int
		want  bool
	}{
		{"disabled", 0, 100, false},
		{"negative", -5, 100, false},
		{"below", 10, 9, false},
		{"equal", 10, 10, true},
		{"above", 10, 11, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewScanner(strings.NewReader(""))
			s.SetPhysicalRecordLength(tt.limit)
			require.Equal(t, tt.want, s.atPhysicalLimit(tt.count))
		})
	}
}

func TestScannerSkipPhysicalPaddingDisabled(t *testing.T) {
	s := NewScanner(strings.NewReader("   x"))
	count := 3

	s.skipPhysicalPadding(&count)

	require.Equal(t, 3, count)
	require.Equal(t, "x", s.ScanLine())
}

func TestScannerLeadingBlanksAreNotBuffered(t *testing.T) {
	const limit = 80
	blanks := strings.Repeat(" ", 1_000_000)

	s := NewScanner(strings.NewReader(blanks + "02,a/"))
	s.SetPhysicalRecordLength(limit)
	require.Equal(t, "02,a/", s.ScanLine())
	require.Less(t, s.currentLine.Cap(), 10*limit)

	// only blanks
	s = NewScanner(strings.NewReader(blanks))
	s.SetPhysicalRecordLength(limit)
	require.Empty(t, s.ScanLine())
	require.NoError(t, s.Err())
	require.Less(t, s.currentLine.Cap(), 10*limit)
}
