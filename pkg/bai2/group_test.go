// Copyright 2022 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package bai2

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGroupWithSampleData1(t *testing.T) {

	raw := `
02,12345,0004,1,060317,,CAD,/
03,10200123456,CAD,040,+000000000000,,,045,+000000000000,,/
88,100,000000000208500,00003,V,060316,,400,000000000208500,00008,V,060316,/
16,409,000000000002500,V,060316,,,,RETURNED CHEQUE     /
49,+00000000000834000,14/
03,10200123456,CAD,040,+000000000000,,,045,+000000000000,,/
16,409,000000000000500,V,060317,,,,GALERIES RICHELIEU  /
88,100,000000000208500,00003,V,060316,,400,000000000208500,00008,V,060316,/
49,+00000000000446000,9/
98,+00000000001280000,2,25/
`

	group := Group{}
	scan := NewBai2Scanner(bytes.NewReader([]byte(raw)))

	err := group.Read(&scan, false)
	require.NoError(t, err)
	require.NoError(t, group.Validate())
	require.Equal(t, 10, scan.GetLineIndex())
}

func TestGroupWithSampleData2(t *testing.T) {

	raw := `
02,12345,0004,1,060317,,CAD,/
03,10200123456,CAD,040,+000000000000,,,045,+000000000000,,/
88,100,000000000208500,00003,V,060316,,400,000000000208500,00008,V,060316,/
16,409,000000000002500,V,060316,,,,RETURNED CHEQUE     /
49,+00000000000834000,14/
03,10200123456,CAD,040,+000000000000,,,045,+000000000000,,/
16,409,000000000000500,V,060317,,,,GALERIES RICHELIEU  /
88,100,000000000208500,00003,V,060316,,400,000000000208500,00008,V,060316,/
49,+00000000000446000,9/
98,+00000000001280000,2,25/
99,+00000000001280000,1,27/
`

	group := Group{}
	scan := NewBai2Scanner(bytes.NewReader([]byte(raw)))

	err := group.Read(&scan, false)
	require.NoError(t, err)
	require.NoError(t, group.Validate())
	require.Equal(t, 10, scan.GetLineIndex())
	require.Equal(t, "98,+00000000001280000,2,25/", scan.GetLine())
}

func TestSumGroupRecords(t *testing.T) {
	group := Group{}
	group.Accounts = []Account{
		{NumberRecords: 2},
		{NumberRecords: 3},
		{NumberRecords: 4},
	}
	require.Equal(t, int64(11), group.SumRecords())
}

func TestSumNumberOfAccounts(t *testing.T) {
	group := Group{}
	group.Accounts = []Account{
		{NumberRecords: 2},
		{NumberRecords: 3},
		{NumberRecords: 4},
	}
	require.Equal(t, int64(3), group.SumNumberOfAccounts())
}

func TestSumAccountControlTotals(t *testing.T) {
	group := Group{}
	group.Receiver = "121000358"
	group.Originator = "121000358"
	group.GroupStatus = 1
	group.AsOfDate = time.Now().Format("060102")
	group.AsOfTime = time.Now().Format("1504")
	group.AsOfDateModifier = 2
	group.Accounts = []Account{
		{AccountControlTotal: "100", AccountNumber: "9876543210"},
		{AccountControlTotal: "-100", AccountNumber: "9876543210"},
		{AccountControlTotal: "200", AccountNumber: "9876543210"},
		{AccountNumber: "9876543210"},
	}
	total, err := group.SumAccountControlTotals()
	require.NoError(t, err)
	require.Equal(t, "200", total)
}

func TestFileMissingGroupTrailerBetweenGroups(t *testing.T) {
	raw := "01,122099999,123456789,040621,0200,1,,,2/\n" +
		"02,031001234,122099999,1,040620,2359,,2/\n" +
		"03,1111111111,,010,500000,,/\n" +
		"16,165,100000,0,REF1,,FIRST GROUP ACCOUNT\n" +
		"49,600000,3/\n" +
		"02,031009999,122099999,1,040625,1200,,2/\n" +
		"03,2222222222,,010,700000,,/\n" +
		"16,165,200000,0,REF2,,SECOND GROUP ACCOUNT\n" +
		"49,900000,3/\n" +
		"98,1500000,2,8/\n" +
		"99,1500000,2,10/\n"

	scan := NewBai2Scanner(strings.NewReader(raw))
	f := NewBai2()
	require.NoError(t, f.Read(&scan))

	require.Len(t, f.Groups, 2)

	first := f.Groups[0]
	require.Equal(t, "031001234", first.Receiver)
	require.Equal(t, "040620", first.AsOfDate)
	require.Equal(t, "2359", first.AsOfTime)
	require.Empty(t, first.GroupControlTotal)
	require.Len(t, first.Accounts, 1)
	require.Equal(t, "1111111111", first.Accounts[0].AccountNumber)
	require.Len(t, first.Accounts[0].Details, 1)
	require.Equal(t, "REF1", first.Accounts[0].Details[0].BankReferenceNumber)

	second := f.Groups[1]
	require.Equal(t, "031009999", second.Receiver)
	require.Equal(t, "040625", second.AsOfDate)
	require.Equal(t, "1200", second.AsOfTime)
	require.Equal(t, "1500000", second.GroupControlTotal)
	require.Len(t, second.Accounts, 1)
	require.Equal(t, "2222222222", second.Accounts[0].AccountNumber)
	require.Len(t, second.Accounts[0].Details, 1)
	require.Equal(t, "REF2", second.Accounts[0].Details[0].BankReferenceNumber)
}

func TestFileMissingAccountAndGroupTrailers(t *testing.T) {
	raw := "01,122099999,123456789,040621,0200,1,,,2/\n" +
		"02,031001234,122099999,1,040620,2359,,2/\n" +
		"03,1111111111,,010,500000,,/\n" +
		"16,165,100000,0,REF1,,FIRST GROUP ACCOUNT\n" +
		"02,031009999,122099999,1,040625,1200,,2/\n" +
		"03,2222222222,,010,700000,,/\n" +
		"16,165,200000,0,REF2,,SECOND GROUP ACCOUNT\n" +
		"49,900000,3/\n" +
		"98,1500000,2,8/\n" +
		"99,1500000,2,10/\n"

	scan := NewBai2Scanner(strings.NewReader(raw))
	f := NewBai2()
	require.NoError(t, f.Read(&scan))

	require.Len(t, f.Groups, 2)
	require.Equal(t, "040620", f.Groups[0].AsOfDate)
	require.Len(t, f.Groups[0].Accounts, 1)
	require.Equal(t, "1111111111", f.Groups[0].Accounts[0].AccountNumber)
	require.Equal(t, "REF1", f.Groups[0].Accounts[0].Details[0].BankReferenceNumber)

	require.Equal(t, "040625", f.Groups[1].AsOfDate)
	require.Len(t, f.Groups[1].Accounts, 1)
	require.Equal(t, "2222222222", f.Groups[1].Accounts[0].AccountNumber)
	require.Equal(t, "REF2", f.Groups[1].Accounts[0].Details[0].BankReferenceNumber)
}
