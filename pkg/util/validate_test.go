// Copyright 2022 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package util

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateDate(t *testing.T) {
	require.True(t, ValidateDate("040621"))
	require.True(t, ValidateDate("060317"))
	require.False(t, ValidateDate("04062"))
	require.False(t, ValidateDate("xx040621"))
	require.False(t, ValidateDate("040621x"))
	require.False(t, ValidateDate("041321"))
	require.False(t, ValidateDate("040431"))
	require.False(t, ValidateDate("020230"))
	require.False(t, ValidateDate("010229"))
	require.True(t, ValidateDate("000229"))
	require.True(t, ValidateDate("010131"))
	require.False(t, ValidateDate(""))
}

func TestValidateTime(t *testing.T) {
	// Spec section 3: 0000 beginning of day, 2400 end of day, 9999 also end of day.
	require.True(t, ValidateTime("0000"))
	require.True(t, ValidateTime("0200"))
	require.True(t, ValidateTime("0829"))
	require.True(t, ValidateTime("2359"))
	require.True(t, ValidateTime("2400"))
	require.True(t, ValidateTime("9999"))

	require.False(t, ValidateTime(""))
	require.False(t, ValidateTime("829"))
	require.False(t, ValidateTime("082"))
	require.False(t, ValidateTime("25:00"))
	require.False(t, ValidateTime("2500"))
	require.False(t, ValidateTime("2360"))
	require.False(t, ValidateTime("2401"))
	require.False(t, ValidateTime("9998"))
}

func TestValidateFundsType(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"0", true}, {"1", true}, {"2", true}, {"Z", true}, {"V", true}, {"S", true}, {"D", true},
		{"", false}, {"3", false}, {"z", false}, {"v", false}, {"s", false}, {"d", false},
		{"ZZ", false}, {"01", false}, {" 0", false}, {"0 ", false},
	}
	for _, tt := range tests {
		t.Run("input="+tt.input, func(t *testing.T) {
			require.Equal(t, tt.want, ValidateFundsType(tt.input))
		})
	}
}

func TestValidateAmount(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"0", true}, {"5", true}, {"123", true}, {"-123", true}, {"+123", true},
		{"-0", true}, {"00012", true}, {"9223372036854775808999", true},
		{"", false}, {"-", false}, {"+", false}, {"--1", false}, {"+-1", false},
		{"1.5", false}, {"1,5", false}, {"abc", false}, {"12a", false}, {"1 2", false},
		{" 1", false}, {"1 ", false}, {"1\n", false}, {"１２", false},
	}
	for _, tt := range tests {
		t.Run("input="+tt.input, func(t *testing.T) {
			require.Equal(t, tt.want, ValidateAmount(tt.input))
		})
	}
}

func TestValidateCurrencyCode(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"USD", true}, {"usd", true}, {"Usd", true}, {"EUR", true},
		{"", false}, {"US", false}, {"USDD", false}, {"U1D", false}, {"US ", false},
		{"123", false}, {"US\n", false}, {"ÜSD", false},
	}
	for _, tt := range tests {
		t.Run("input="+tt.input, func(t *testing.T) {
			require.Equal(t, tt.want, ValidateCurrencyCode(tt.input))
		})
	}
}

func TestValidateTypeCode(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"010", true}, {"000", true}, {"999", true}, {"475", true},
		{"", false}, {"01", false}, {"0100", false}, {"abc", false}, {"-10", false},
		{"+10", false}, {"01 ", false}, {"01\n", false}, {"０１０", false},
	}
	for _, tt := range tests {
		t.Run("input="+tt.input, func(t *testing.T) {
			require.Equal(t, tt.want, ValidateTypeCode(tt.input))
		})
	}
}

func TestValidateTimeRejectsMalformedInput(t *testing.T) {
	for _, input := range []string{"ab12", "12ab", "12:3", "0060", "2460", "1 00", "-100", "+100", "+000", "12+5", "1+30", "12-5", "10 0", "99999", "0000 "} {
		t.Run("input="+input, func(t *testing.T) {
			require.False(t, ValidateTime(input))
		})
	}
}
