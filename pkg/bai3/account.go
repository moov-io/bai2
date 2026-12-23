// Copyright 2022 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package bai3

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/moov-io/bai2/pkg/util"
)

/*

FILE STRUCTURE

To simplify processing, balance reporting transmission files are divided into “envelopes” of data.
These envelopes organize data at the following levels:
• Account
• Group
• File

Account:
	The first level of organization is the account. An account envelope includes balance and transaction data.
	Example: Account #1256793 at Last National Bank, previous day information as of midnight.

*/

// Creating new account object
func NewAccount() *Account {
	return &Account{}
}

// Account Format
type Account struct {
	// Account Identifier
	AccountNumber string           `json:"accountNumber"`
	CurrencyCode  string           `json:"currencyCode,omitempty"`
	Summaries     []AccountSummary `json:"summaries,omitempty"`

	// Account Trailer
	AccountControlTotal string `json:"accountControlTotal"`
	NumberRecords       int64  `json:"numberRecords"`

	Details []Detail

	// physicalRecordCount is the number of 03, 16, 88, and 49 records seen
	// during Read. It is 0 for accounts that are built in memory.
	physicalRecordCount int64

	header  accountIdentifier
	trailer accountTrailer
}

func (r *Account) copyRecords() {

	r.header = accountIdentifier{
		AccountNumber: r.AccountNumber,
		CurrencyCode:  r.CurrencyCode,
		Summaries:     r.Summaries,
	}

	r.trailer = accountTrailer{
		AccountControlTotal: r.AccountControlTotal,
		NumberRecords:       r.NumberRecords,
	}

}

var accountIdentifierCountExpression = regexp.MustCompile(`(?m:^(?:(?:03)|(?:16)|(?:49)|(?:88)))`)

// MaxAccountRecords is the largest number of 03, 16, 88 and 49 records that
// one account can have. Create returns an error for an account with more records.
const MaxAccountRecords = 10_000_000

// maxAccountRecords is MaxAccountRecords. Tests can set a smaller value.
var maxAccountRecords int64 = MaxAccountRecords

// Sums the number of 03,16,88,49 records in the account. Maps to the NumberRecords field.
// The count stops at one more than MaxAccountRecords.
func (a *Account) SumRecords(opts ...int64) int64 {
	acctString := a.String(opts...)
	result := accountIdentifierCountExpression.FindAllStringIndex(acctString, int(maxAccountRecords)+1)
	return int64(len(result))
}

// recordCount is the number of physical 03, 16, 88, and 49 records in the
// account. After a successful Read, this is the count from the input file.
// For an account that is built in memory, this is SumRecords with the given
// physical record length, which matches the wrap that String() writes.
func (a *Account) recordCount(recordLength int64) int64 {
	if a.physicalRecordCount > 0 {
		return a.physicalRecordCount
	}
	return a.SumRecords(recordLength)
}

// SumDetailAmounts is the algebraic sum of every Amount field on the 03 record
// and its 16 records, matching the Account Control Total definition in the spec.
// Funds Type amounts and item counts are not included. Empty amounts are zero.
func (a *Account) SumDetailAmounts() (string, error) {
	if err := a.Validate(); err != nil {
		return "0", err
	}
	return a.sumAmounts()
}

func (a *Account) sumAmounts() (string, error) {
	var sum int64
	for _, summary := range a.Summaries {
		amt, err := parseAmount(summary.Amount)
		if err != nil {
			return "0", err
		}
		sum += amt
	}
	for _, detail := range a.Details {
		amt, err := parseAmount(detail.Amount)
		if err != nil {
			return "0", err
		}
		sum += amt
	}
	return formatAmount(sum), nil
}

func (r *Account) String(opts ...int64) string {

	r.copyRecords()

	var buf bytes.Buffer
	buf.WriteString(r.header.string(opts...) + "\n")
	for i := range r.Details {
		buf.WriteString(r.Details[i].String(opts...) + "\n")
	}
	buf.WriteString(r.trailer.string())

	return buf.String()
}

func (r *Account) Validate() error {

	r.copyRecords()

	if err := r.header.validate(); err != nil {
		return err
	}

	for i := range r.Details {
		if err := r.Details[i].Validate(); err != nil {
			return err
		}
	}

	if err := r.trailer.validate(); err != nil {
		return err
	}

	return nil
}

func (r *Account) Read(scan *util.Scanner, useCurrentLine bool) error {
	if scan == nil {
		return errors.New("invalid bai3 scanner")
	}

	parseAccountIdentifier := func(raw string) error {
		if raw == "" {
			return nil
		}

		newRecord := accountIdentifier{}
		_, err := newRecord.parse(raw)
		if err != nil {
			return fmt.Errorf("ERROR parsing account identifier on line %d (%v)", scan.GetLineIndex(), err)
		}

		r.AccountNumber = newRecord.AccountNumber
		r.CurrencyCode = newRecord.CurrencyCode
		r.Summaries = newRecord.Summaries

		return nil
	}

	r.physicalRecordCount = 0

	var rawData string
	find := false

	for line := scan.ScanLine(useCurrentLine); line != ""; line = scan.ScanLine(useCurrentLine) {
		// find record code
		if len(line) < 3 {
			continue
		}

		useCurrentLine = false
		switch line[:2] {
		case util.AccountIdentifierCode:
			if find {
				// The account has no 49 record. Close it here and leave the
				// next 03 record for the caller, so that the next account
				// starts with its own header and details.
				if err := parseAccountIdentifier(rawData); err != nil {
					return err
				}
				return nil
			}

			r.physicalRecordCount++
			rawData = line
			find = true

		case util.ContinuationCode:
			if rawData == "" {
				return fmt.Errorf("ERROR parsing account on line %d (continuation without a preceding record)", scan.GetLineIndex())
			}
			if strings.HasSuffix(rawData, "/") {
				rawData = rawData[:len(rawData)-1] + "," + line[3:]
			} else {
				rawData = rawData + "," + line[3:]
			}
			r.physicalRecordCount++

		case util.AccountTrailerCode:
			if err := parseAccountIdentifier(rawData); err != nil {
				return err
			}

			newRecord := accountTrailer{}
			_, err := newRecord.parse(line)
			if err != nil {
				return fmt.Errorf("ERROR parsing account trailer on line %d (%v)", scan.GetLineIndex(), err)
			}

			r.AccountControlTotal = newRecord.AccountControlTotal
			r.NumberRecords = newRecord.NumberRecords
			r.physicalRecordCount++

			return nil

		case util.TransactionDetailCode:
			if err := parseAccountIdentifier(rawData); err != nil {
				return err
			} else {
				rawData = ""
			}

			detail := NewDetail()
			n, err := detail.readAndCount(scan, true)
			if err != nil {
				return err
			}

			r.physicalRecordCount += n
			r.Details = append(r.Details, *detail)
			useCurrentLine = true
		case util.GroupHeaderCode, util.GroupTrailerCode:
			if find {
				// The account has no 49 record, and the group ends or a new
				// group starts. Close the account and leave this record for
				// the caller.
				if err := parseAccountIdentifier(rawData); err != nil {
					return err
				}
				return nil
			}
			return fmt.Errorf("ERROR parsing account on line %d (unable to read record type %s)", scan.GetLineIndex(), line[0:2])

		default:
			return fmt.Errorf("ERROR parsing account on line %d (unable to read record type %s)", scan.GetLineIndex(), line[0:2])

		}
	}

	if err := scan.Err(); err != nil {
		return err
	}
	return errors.New("missing account trailer (49)")
}
