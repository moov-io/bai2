// Copyright 2022 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package util

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetSize(t *testing.T) {
	tests := []struct {
		name string
		line string
		opts []bool
		want int64
	}{
		{name: "empty", line: "", want: 0},
		{name: "no terminator returns full length", line: "abc", want: 3},
		{name: "slash terminator includes slash", line: "a/b", want: 2},
		{name: "newline terminator includes newline", line: "ab\nc", want: 3},
		{name: "slash wins over earlier newline", line: "ab\nc/", want: 5},
		{name: "slash wins over later newline", line: "a/b\nc", want: 2},
		{name: "slash allowed falls back to newline", line: "a/b\nc", opts: []bool{true}, want: 4},
		{name: "slash allowed without newline returns full length", line: "a/b", opts: []bool{true}, want: 3},
		{name: "slash disallowed explicitly", line: "a/b", opts: []bool{false}, want: 2},
		{name: "read remainder returns full length", line: "a/b\nc", opts: []bool{true, true}, want: 5},
		{name: "read remainder ignores slash flag", line: "a/b\nc", opts: []bool{false, true}, want: 5},
		{name: "read remainder disabled", line: "a/b", opts: []bool{false, false}, want: 2},
		{name: "multibyte counts bytes", line: "é/", want: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, GetSize(tt.line, tt.opts...))
		})
	}
}

func TestReadFieldOptions(t *testing.T) {
	tests := []struct {
		name      string
		data      string
		start     int
		opts      []bool
		wantValue string
		wantRead  int
		wantErr   string
	}{
		{name: "comma terminator", data: "a,b", wantValue: "a", wantRead: 2},
		{name: "value is trimmed", data: "  a ,b", wantValue: "a", wantRead: 5},
		{name: "start offset", data: "a,b,c", start: 2, wantValue: "b", wantRead: 2},
		{name: "slash before comma", data: "a/,b", wantValue: "a", wantRead: 2},
		{name: "comma before slash", data: "a,b/", wantValue: "a", wantRead: 2},
		{name: "slash only", data: "abc/", wantValue: "abc", wantRead: 4},
		{name: "slash allowed with comma after", data: "a/b,c", opts: []bool{true}, wantValue: "a/b", wantRead: 4},
		{name: "slash allowed with trailing slash only", data: "a/b", opts: []bool{true}, wantValue: "a/b", wantRead: 4},
		{name: "slash allowed stops at newline", data: "a/b\nc", opts: []bool{true}, wantValue: "a/b", wantRead: 4},
		{name: "newline before comma", data: "a\nb,c", wantValue: "a", wantRead: 2},
		{name: "newline before comma with later slash", data: "foo\nbar,baz/", wantValue: "foo", wantRead: 4},
		{name: "newline before slash before comma", data: "foo\nbar/baz,", wantValue: "foo", wantRead: 4},
		{name: "newline before comma with later slash when slash is allowed", data: "foo\nbar,baz/", opts: []bool{true}, wantValue: "foo", wantRead: 4},
		{name: "allowed slash before newline before comma", data: "foo/bar\nbaz,qux/", opts: []bool{true}, wantValue: "foo/bar", wantRead: 8},
		{name: "slash before newline before comma", data: "foo/bar\nbaz,", wantValue: "foo", wantRead: 4},
		{name: "newline with no comma and no slash", data: "ab\ncd", wantValue: "ab", wantRead: 3},
		{name: "no terminator reads all", data: "abc", wantValue: "abc", wantRead: 4},
		{name: "remainder reads to newline untrimmed", data: "  a,b \nc", opts: []bool{false, true}, wantValue: "  a,b ", wantRead: 7},
		{name: "remainder without newline reads all", data: "a,b/c", opts: []bool{true, true}, wantValue: "a,b/c", wantRead: 6},
		{name: "empty input", data: "", wantErr: "doesn't enough input string"},
		{name: "start at end", data: "a,", start: 2, wantErr: "doesn't enough input string"},
		{name: "start beyond end", data: "a,", start: 9, wantErr: "doesn't enough input string"},
		{name: "remainder on empty tail", data: "a\n", start: 2, opts: []bool{false, true}, wantErr: "doesn't enough input string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, read, err := ReadField(tt.data, tt.start, tt.opts...)
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				require.Equal(t, 0, read)
				require.Equal(t, "", value)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantValue, value)
			require.Equal(t, tt.wantRead, read)
		})
	}
}

func TestReadFieldAsIntCases(t *testing.T) {
	tests := []struct {
		name      string
		data      string
		start     int
		wantValue int64
		wantRead  int
		wantErr   string
	}{
		{name: "positive", data: "123,", wantValue: 123, wantRead: 4},
		{name: "negative", data: "-5,", wantValue: -5, wantRead: 3},
		{name: "explicit plus", data: "+5/", wantValue: 5, wantRead: 3},
		{name: "zero", data: "0,", wantValue: 0, wantRead: 2},
		{name: "whitespace trimmed", data: " 12 ,", wantValue: 12, wantRead: 5},
		{name: "empty field is zero", data: ",", wantValue: 0, wantRead: 1},
		{name: "blank field is zero", data: "  /", wantValue: 0, wantRead: 3},
		{name: "start offset", data: "a,42,", start: 2, wantValue: 42, wantRead: 3},
		{name: "no terminator", data: "77", wantValue: 77, wantRead: 3},
		{name: "newline terminator", data: "9\nx", wantValue: 9, wantRead: 2},
		{name: "max int64", data: "9223372036854775807,", wantValue: 9223372036854775807, wantRead: 20},
		{name: "min int64", data: "-9223372036854775808,", wantValue: -9223372036854775808, wantRead: 21},
		{name: "overflow", data: "9223372036854775808,", wantErr: "doesn't have valid value"},
		{name: "not a number", data: "abc,", wantErr: "doesn't have valid value"},
		{name: "decimal", data: "1.5,", wantErr: "doesn't have valid value"},
		{name: "empty input", data: "", wantErr: "doesn't enough input string"},
		{name: "start beyond end", data: "1,", start: 5, wantErr: "doesn't enough input string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value, read, err := ReadFieldAsInt(tt.data, tt.start)
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				require.Equal(t, 0, read)
				require.Equal(t, int64(0), value)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantValue, value)
			require.Equal(t, tt.wantRead, read)
		})
	}
}
