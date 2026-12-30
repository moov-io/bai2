// Copyright 2022 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package util

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteBuffer(t *testing.T) {
	tests := []struct {
		name      string
		initial   string
		input     string
		maxLen    int64
		wantBuf   string
		wantTotal string
	}{
		{name: "no limit appends input as is", initial: "03,", input: "a,b", maxLen: 0, wantBuf: "03,a,b"},
		{name: "negative limit behaves as no limit", initial: "03,", input: "a,b", maxLen: -1, wantBuf: "03,a,b"},
		{name: "no limit with empty input", initial: "03,", input: "", maxLen: 0, wantBuf: "03,"},
		{name: "fits within limit", initial: "", input: "a,b", maxLen: 80, wantBuf: "a,b"},
		{name: "empty input within limit writes nothing", initial: "16,", input: "", maxLen: 80, wantBuf: "16,"},
		{name: "exact fit is kept on same line", initial: "16,", input: "aaa,bbb", maxLen: 12, wantBuf: "16,aaa,bbb"},
		{
			name:      "overflow flushes line and continues on 88 record",
			initial:   "16,",
			input:     "aaa,bbb,ccc",
			maxLen:    12,
			wantBuf:   "88,ccc",
			wantTotal: "16,aaa,bbb/\n",
		},
		{
			name:      "overflow with nothing pending cuts at the buffered trailing comma",
			initial:   "16,a,",
			input:     "yyyyyyyy",
			maxLen:    12,
			wantBuf:   "88,yyyyyyyy",
			wantTotal: "16,a/\n",
		},
		{
			name:      "multiple overflows chain continuation records",
			initial:   "16,",
			input:     "aaaa,bbbb,cccc,dddd",
			maxLen:    12,
			wantBuf:   "88,dddd",
			wantTotal: "16,aaaa/\n88,bbbb/\n88,cccc/\n",
		},
		{name: "interior empty fields are preserved", initial: "16,", input: "a,,b", maxLen: 80, wantBuf: "16,a,,b"},
		{name: "leading empty field is preserved", initial: "16,", input: ",a", maxLen: 80, wantBuf: "16,,a"},
		{name: "only empty fields are preserved", initial: "16,", input: ",", maxLen: 80, wantBuf: "16,,"},
		{
			name:      "overflow after a leading empty field keeps the field",
			initial:   "16,",
			input:     ",aaaaaaaaaa",
			maxLen:    12,
			wantBuf:   "88,aaaaaaaaaa",
			wantTotal: "16,/\n",
		},
		{name: "trailing empty field is preserved", initial: "16,", input: "a,", maxLen: 80, wantBuf: "16,a,"},
		{
			name:    "empty buffer overflow starts a continuation record",
			initial: "",
			input:   "ABCDEFGHIJ",
			maxLen:  5,
			wantBuf: "88,ABCDEFGHIJ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			total := new(bytes.Buffer)
			buf := bytes.NewBufferString(tt.initial)

			WriteBuffer(total, buf, tt.input, tt.maxLen)

			require.Equal(t, tt.wantBuf, buf.String())
			require.Equal(t, tt.wantTotal, total.String())
		})
	}
}
