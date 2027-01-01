// Copyright 2022 The Moov Authors
// Use of this source code is governed by an Apache License
// license that can be found in the LICENSE file.

package util

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode"
)

type Scanner struct {
	reader               *bufio.Reader
	currentLine          *bytes.Buffer
	index                int
	err                  error
	physicalRecordLength int64
}

func NewScanner(fd io.Reader) Scanner {
	reader := bufio.NewReader(fd)
	// Windows/export tools often prefix files with a UTF-8 BOM.
	if b, err := reader.Peek(3); err == nil && len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		_, _ = reader.Discard(3)
	}
	currentLine := new(bytes.Buffer)
	return Scanner{reader: reader, currentLine: currentLine}
}

func (b *Scanner) GetLineIndex() int {
	return b.index
}

func (b *Scanner) GetLine() string {
	return strings.TrimSpace(b.currentLine.String())
}

func (b *Scanner) Err() error {
	return b.err
}

// SetPhysicalRecordLength limits each physical record to n characters when the
// file has no newlines (blocked/mainframe style). n <= 0 disables the limit.
func (b *Scanner) SetPhysicalRecordLength(n int64) {
	b.physicalRecordLength = n
}

// ScanLine returns a line from the underlying reader
// arg[0]: useCurrentLine (if false read a new line)
func (b *Scanner) ScanLine(arg ...bool) string {

	useCurrentLine := false
	if len(arg) > 0 {
		useCurrentLine = arg[0]
	}

	if useCurrentLine {
		return b.GetLine()
	}

	// Reset the read buffer every time we read a new line.
	b.currentLine.Reset()

	physicalCount := 0
	for {
		// Read each rune in the file until a newline or a `/` or EOF.
		r, _, err := b.reader.ReadRune()
		if err != nil {
			if err != io.EOF {
				b.err = err
			}
			break
		}

		char := string(r)
		switch char {
		case "/":
			physicalCount++
			// Add `/` to line if it exists. Parsers use this to help internally represent the delineation
			// between records.
			b.currentLine.WriteString(char)
			// On observing a `/` character, check to see if we have a full record available
			// for processing -- with exception for transaction or continuation records. For those records,
			// the record is terminated by a newline followed by record code.
			line := strings.TrimSpace(b.currentLine.String())
			if strings.HasPrefix(line, TransactionDetailCode) || strings.HasPrefix(line, ContinuationCode) {
				if b.atPhysicalLimit(physicalCount) {
					goto fullLine
				}
				continue
			}
			b.skipPhysicalPadding(&physicalCount)
			goto fullLine
		case "\n", "\r":
			// On observing a newline character, check to see if we have a full record available for processing.
			goto fullLine
		default:
			// Each physical record starts with its record code. Blank characters before the code are the
			// padding of the previous record, so they are not part of this one.
			if b.physicalRecordLength > 0 && b.currentLine.Len() == 0 && unicode.IsSpace(r) {
				continue
			}
			physicalCount++
			b.currentLine.WriteString(char)
		}

		if b.atPhysicalLimit(physicalCount) {
			goto fullLine
		}

		continue

		// This routine processes a "full line". In the context of a BAI2 file, a line is a single record
		// and may be terminated either by a `/` or a newline character. In specific circumstances, a logical record
		// ("line") may continue onto the next line, and in that event, processing should read the contents of
		// the following line before considering the record "complete".
	fullLine:
		line := strings.TrimSpace(b.currentLine.String())
		// If the current line has only white space, ignore it and continue reading.
		if blankLine(line) {
			b.currentLine.Reset()
			continue
		}

		// If the line ends with a `/` delimiter, treat it as a complete record and process it as is.
		if strings.HasSuffix(line, "/") {
			break
		}

		// If a line ends with a newline character, look ahead to the next three bytes. If the next line
		// is a new record, it will have a defined and valid record code. If a valid record code is not
		// observed, continue parsing lines until a distinct record is observed.
		peeked, err := b.reader.Peek(3)
		if err != nil && err != io.EOF {
			b.err = err
			break
		}

		// If the next three bytes are any of the defined BAI2 record codes (followed by a comma), we consider the next line
		// as a new record and process the current line up to this point.
		nextThreeBytes := string(peeked)
		headerCodes := []string{FileHeaderCode, GroupHeaderCode, AccountIdentifierCode, TransactionDetailCode, ContinuationCode, AccountTrailerCode, GroupTrailerCode, FileTrailerCode}
		nextLineHasNewRecord := false
		for _, header := range headerCodes {
			if nextThreeBytes == fmt.Sprintf("%s,", header) {
				padded := bytes.TrimRight(b.currentLine.Bytes(), " \t")
				b.currentLine.Reset()
				b.currentLine.Write(padded)
				b.currentLine.WriteString("/")
				nextLineHasNewRecord = true
				break
			}
		}

		if nextLineHasNewRecord {
			break
		}

		// Here, the current line "continued" onto the next line without a delimiter and without a new record code on
		// the subsequent line. Parse the next line as though it is a continuation of the current line.
		// The next character is the first one of a new physical record.
		physicalCount = 0
		continue
	}

	b.index++
	return b.GetLine()
}

func (b *Scanner) atPhysicalLimit(count int) bool {
	return b.physicalRecordLength > 0 && int64(count) >= b.physicalRecordLength
}

func (b *Scanner) skipPhysicalPadding(count *int) {
	if b.physicalRecordLength <= 0 {
		return
	}
	for int64(*count) < b.physicalRecordLength {
		r, _, err := b.reader.ReadRune()
		if err != nil {
			if err != io.EOF {
				b.err = err
			}
			return
		}
		if r == '\n' || r == '\r' {
			if unreadErr := b.reader.UnreadRune(); unreadErr != nil {
				b.err = unreadErr
			}
			return
		}
		*count++
	}
}

func blankLine(line string) bool {
	for _, r := range line {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}
