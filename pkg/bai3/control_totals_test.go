// Copyright 2022 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package bai3

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/moov-io/bai2/pkg/util"
	"github.com/stretchr/testify/require"
)

func TestStrictControlTotals_ContinuationPhysicalRecords(t *testing.T) {
	raw, err := os.ReadFile(testdata("x9-continuation-16.txt"))
	require.NoError(t, err)

	// The account has five physical records (03, 16, 88, 88, 49), but the 49
	// trailer says 4. Strict validation reports that mismatch. Without a
	// parse-time count, SumRecords would re-serialize the account and report 3.
	scan := util.NewScanner(strings.NewReader(string(raw)))
	file := NewFile()
	require.NoError(t, file.Read(&scan))

	require.Len(t, file.Banks, 1)
	require.Len(t, file.Banks[0].Accounts, 1)
	account := file.Banks[0].Accounts[0]
	require.Equal(t, int64(4), account.NumberRecords)
	require.Equal(t, int64(5), account.physicalRecordCount)
	require.Equal(t, int64(5), account.recordCount(file.PhysicalRecordLength))
	require.Equal(t, int64(3), account.SumRecords(file.PhysicalRecordLength))

	strictScan := util.NewScanner(strings.NewReader(string(raw)))
	strict := NewFileWith(Options{StrictControlTotals: true})
	err = strict.Read(&strictScan)
	require.Error(t, err)
	require.Contains(t, err.Error(), "account 1234567890 record count 4 does not match computed 5")
}

func TestStrictControlTotals_StatusSummaryDetail(t *testing.T) {
	raw, err := os.ReadFile(testdata("x9-status-summary-detail.txt"))
	require.NoError(t, err)

	scan := util.NewScanner(strings.NewReader(string(raw)))
	file := NewFileWith(Options{StrictControlTotals: true})
	require.NoError(t, file.Read(&scan))

	tampered := strings.Replace(string(raw), "49,70525000,3/", "49,70525000,2/", 1)
	if tampered == string(raw) {
		t.Fatal("expected to find account trailer 49,70525000,3/")
	}
	tamperScan := util.NewScanner(strings.NewReader(tampered))
	err = NewFileWith(Options{StrictControlTotals: true}).Read(&tamperScan)
	require.Error(t, err)
	require.Contains(t, err.Error(), "record count 2 does not match computed 3")
}

func TestCreate_AccountWithMoreThan10000Records(t *testing.T) {
	f := NewFile()
	f.Sender = "122099999"
	f.Receiver = "123456789"
	f.FileCreatedDate = "150623"
	f.FileCreatedTime = "0200"
	f.FileIdNumber = "1"

	account := Account{
		AccountNumber: "0987654321",
		CurrencyCode:  "GBP",
		Summaries:     []AccountSummary{{TypeCode: "010", Amount: "500000"}},
	}
	// 03 + 10,000 16 records + 49 = 10,002 records in the account.
	for i := 0; i < 10000; i++ {
		account.Details = append(account.Details, Detail{
			TypeCode:                "475",
			Amount:                  "100",
			CustomerReferenceNumber: strconv.Itoa(100000 + i),
		})
	}
	f.Banks = []Bank{{
		BankIdentification: "122099999",
		GroupStatus:        1,
		AsOfDate:           "150622",
		AsOfDateModifier:   2,
		Accounts:           []Account{account},
	}}

	require.NoError(t, f.Create())
	require.Equal(t, int64(10002), f.Banks[0].Accounts[0].NumberRecords)
	require.Equal(t, int64(10004), f.Banks[0].NumberOfRecords)
	require.Equal(t, int64(10006), f.NumberOfRecords)

	scan := util.NewScanner(strings.NewReader(f.String()))
	parsed := NewFileWith(Options{StrictControlTotals: true})
	require.NoError(t, parsed.Read(&scan))
}

func newRecordLimitFile(details int) *File {
	f := NewFile()
	f.Sender = "122099999"
	f.Receiver = "123456789"
	f.FileCreatedDate = "150623"
	f.FileCreatedTime = "0200"
	f.FileIdNumber = "1"

	account := Account{
		AccountNumber: "0123456789",
		CurrencyCode:  "GBP",
		Summaries:     []AccountSummary{{TypeCode: "010", Amount: "500000"}},
	}
	for i := 0; i < details; i++ {
		account.Details = append(account.Details, Detail{TypeCode: "475", Amount: "100", CustomerReferenceNumber: strconv.Itoa(100000 + i)})
	}
	f.Banks = []Bank{{BankIdentification: "122099999", GroupStatus: 1, AsOfDate: "150622", AsOfDateModifier: 2, Accounts: []Account{account}}}
	return f
}

func TestCreate_AccountRecordLimit(t *testing.T) {
	require.Equal(t, 10_000_000, MaxAccountRecords)

	old := maxAccountRecords
	maxAccountRecords = 5
	t.Cleanup(func() { maxAccountRecords = old })

	// 03 + 3 16 records + 49 = 5 records, which is at the limit.
	atLimit := newRecordLimitFile(3)
	require.NoError(t, atLimit.Create())
	require.Equal(t, int64(5), atLimit.Banks[0].Accounts[0].NumberRecords)

	// 03 + 4 16 records + 49 = 6 records, which is over the limit.
	overLimit := newRecordLimitFile(4)
	err := overLimit.Create()
	require.Error(t, err)
	require.Contains(t, err.Error(), "account 0123456789 has more than 5 records")
}
