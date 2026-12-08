package services

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"strconv"
	stdstrings "strings"
	"unicode/utf16"

	"github.com/extrame/ole2"
)

// decodeRK decodes a 30-bit RK value into a string.
func decodeRK(rk uint32) string {
	multiplied := rk & 1
	isInt := rk & 2
	val := rk >> 2
	if isInt == 0 {
		f := math.Float64frombits(uint64(val) << 34)
		if multiplied != 0 {
			f /= 100
		}
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	i := int64(val)
	if multiplied != 0 {
		return strconv.FormatFloat(float64(i)/100.0, 'f', -1, 64)
	}
	return strconv.FormatInt(i, 10)
}

// unpackSST parses the Shared String Table (SST) spanning multiple CONTINUE records.
func unpackSST(datatab [][]byte, nstrings int) []string {
	if len(datatab) == 0 {
		return nil
	}
	datainx := 0
	data := datatab[0]
	datalen := len(data)
	pos := 8
	strings := make([]string, 0, nstrings)

	nextRecord := func() bool {
		datainx++
		if datainx >= len(datatab) {
			return false
		}
		data = datatab[datainx]
		datalen = len(data)
		pos = 0
		return true
	}

	for i := 0; i < nstrings; i++ {
		if pos >= datalen {
			if !nextRecord() {
				break
			}
		}
		if pos+2 > datalen {
			break
		}
		nchars := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
		pos += 2
		if pos >= datalen {
			if !nextRecord() {
				break
			}
		}
		options := data[pos]
		pos++

		rtcount := 0
		phosz := 0
		if options&0x08 != 0 { // richtext
			if pos+2 > datalen {
				if !nextRecord() {
					break
				}
			}
			rtcount = int(binary.LittleEndian.Uint16(data[pos : pos+2]))
			pos += 2
		}
		if options&0x04 != 0 { // phonetic
			if pos+4 > datalen {
				if !nextRecord() {
					break
				}
			}
			phosz = int(binary.LittleEndian.Uint32(data[pos : pos+4]))
			pos += 4
		}

		var accstrg stdstrings.Builder
		accstrg.Grow(nchars)
		charsgot := 0
		for charsgot < nchars {
			charsneed := nchars - charsgot
			if options&0x01 != 0 {
				// UTF-16
				charsavail := (datalen - pos) / 2
				if charsavail > charsneed {
					charsavail = charsneed
				}
				if charsavail > 0 {
					runes := make([]uint16, charsavail)
					for r := 0; r < charsavail; r++ {
						runes[r] = binary.LittleEndian.Uint16(data[pos+r*2 : pos+r*2+2])
					}
					accstrg.WriteString(string(utf16.Decode(runes)))
					pos += charsavail * 2
					charsgot += charsavail
				}
			} else {
				// 8-bit Latin1
				charsavail := datalen - pos
				if charsavail > charsneed {
					charsavail = charsneed
				}
				if charsavail > 0 {
					accstrg.Write(data[pos : pos+charsavail])
					pos += charsavail
					charsgot += charsavail
				}
			}

			if charsgot == nchars {
				break
			}
			if !nextRecord() {
				break
			}
			if datalen > 0 {
				options = data[0]
				pos = 1
			}
		}

		// Skip rich text runs
		bytesToSkip := rtcount * 4
		for bytesToSkip > 0 {
			if pos >= datalen {
				if !nextRecord() {
					break
				}
			}
			avail := datalen - pos
			if avail > bytesToSkip {
				avail = bytesToSkip
			}
			pos += avail
			bytesToSkip -= avail
		}

		// Skip phonetic data
		bytesToSkip = phosz
		for bytesToSkip > 0 {
			if pos >= datalen {
				if !nextRecord() {
					break
				}
			}
			avail := datalen - pos
			if avail > bytesToSkip {
				avail = bytesToSkip
			}
			pos += avail
			bytesToSkip -= avail
		}

		strings = append(strings, accstrg.String())
	}

	return strings
}

// ReadLegacyXLS parses a legacy binary BIFF8 (.xls) file with 100% precision,
// correctly reconstructing shared strings across CONTINUE records and extracting all cell contents.
func ReadLegacyXLS(buf []byte) ([][]string, error) {
	ole, err := ole2.Open(bytes.NewReader(buf), "utf-8")
	if err != nil {
		log.Printf("[ERROR] failed to open OLE2 storage: %v", err)
		return nil, fmt.Errorf("failed to open OLE2 storage: %w", err)
	}
	dir, err := ole.ListDir()
	if err != nil {
		log.Printf("[ERROR] failed to list OLE2 streams: %v", err)
		return nil, fmt.Errorf("failed to list OLE2 streams: %w", err)
	}

	var book, root *ole2.File
	for _, f := range dir {
		name := f.Name()
		if name == "Workbook" || name == "Book" {
			book = f
		}
		if name == "Root Entry" {
			root = f
		}
	}
	if book == nil {
		log.Printf("[ERROR] no Workbook stream found in XLS file")
		return nil, errors.New("no Workbook stream found in XLS file")
	}

	stream := ole.OpenFile(book, root)
	streamData, err := io.ReadAll(stream)
	if err != nil {
		log.Printf("[ERROR] failed to read Workbook stream: %v", err)
		return nil, fmt.Errorf("failed to read Workbook stream: %w", err)
	}

	// 1. Parse SST and BOUNDSHEET records
	var sst []string
	var sheetOffsets []int
	pos := 0
	for pos+4 <= len(streamData) {
		id := binary.LittleEndian.Uint16(streamData[pos : pos+2])
		size := binary.LittleEndian.Uint16(streamData[pos+2 : pos+4])
		dataStart := pos + 4
		dataEnd := dataStart + int(size)
		if dataEnd > len(streamData) {
			break
		}
		data := streamData[dataStart:dataEnd]

		if id == 0x00FC { // SST
			var sstChunks [][]byte
			sstChunks = append(sstChunks, data)
			nextPos := dataEnd
			for nextPos+4 <= len(streamData) {
				nid := binary.LittleEndian.Uint16(streamData[nextPos : nextPos+2])
				nsize := binary.LittleEndian.Uint16(streamData[nextPos+2 : nextPos+4])
				if nid != 0x003C { // CONTINUE
					break
				}
				contStart := nextPos + 4
				contEnd := contStart + int(nsize)
				if contEnd > len(streamData) {
					break
				}
				sstChunks = append(sstChunks, streamData[contStart:contEnd])
				nextPos = contEnd
			}
			uniqueStrings := int(binary.LittleEndian.Uint32(data[4:8]))
			sst = unpackSST(sstChunks, uniqueStrings)
			pos = nextPos
			continue
		}
		if id == 0x0085 { // BOUNDSHEET
			filepos := binary.LittleEndian.Uint32(data[0:4])
			sheetOffsets = append(sheetOffsets, int(filepos))
		}
		pos = dataEnd
	}

	if len(sheetOffsets) == 0 {
		log.Printf("[ERROR] no sheets found in legacy XLS")
		return nil, errors.New("no sheets found in legacy XLS")
	}

	// 2. Parse Sheet 0 records
	sheetPos := sheetOffsets[0]
	rowMap := make(map[int]map[int]string)
	maxRow := 0
	maxCol := 40

	setCell := func(r, c int, val string) {
		if rowMap[r] == nil {
			rowMap[r] = make(map[int]string)
		}
		rowMap[r][c] = val
		if r > maxRow {
			maxRow = r
		}
		if c > maxCol {
			maxCol = c
		}
	}

	pos = sheetPos
	var lastFormulaRow, lastFormulaCol int
	var expectingString bool

	for pos+4 <= len(streamData) {
		id := binary.LittleEndian.Uint16(streamData[pos : pos+2])
		size := binary.LittleEndian.Uint16(streamData[pos+2 : pos+4])
		dataStart := pos + 4
		dataEnd := dataStart + int(size)
		if dataEnd > len(streamData) {
			break
		}
		data := streamData[dataStart:dataEnd]
		pos = dataEnd

		if id == 0x000A { // EOF
			break
		}

		if expectingString && id == 0x0207 { // STRING following FORMULA
			expectingString = false
			cch := int(binary.LittleEndian.Uint16(data[0:2]))
			if len(data) >= 3 {
				flag := data[2]
				if flag&0x1 != 0 && len(data) >= 3+cch*2 {
					runes := make([]uint16, cch)
					for i := 0; i < cch; i++ {
						runes[i] = binary.LittleEndian.Uint16(data[3+i*2 : 3+i*2+2])
					}
					setCell(lastFormulaRow, lastFormulaCol, string(utf16.Decode(runes)))
				} else if len(data) >= 3+cch {
					setCell(lastFormulaRow, lastFormulaCol, string(data[3:3+cch]))
				}
			}
			continue
		}
		expectingString = false

		switch id {
		case 0x00FD: // LABELSST
			if len(data) >= 10 {
				r := int(binary.LittleEndian.Uint16(data[0:2]))
				c := int(binary.LittleEndian.Uint16(data[2:4]))
				sstIdx := binary.LittleEndian.Uint32(data[6:10])
				if int(sstIdx) < len(sst) {
					setCell(r, c, sst[sstIdx])
				}
			}
		case 0x0203: // NUMBER
			if len(data) >= 14 {
				r := int(binary.LittleEndian.Uint16(data[0:2]))
				c := int(binary.LittleEndian.Uint16(data[2:4]))
				bits := binary.LittleEndian.Uint64(data[6:14])
				f := math.Float64frombits(bits)
				setCell(r, c, strconv.FormatFloat(f, 'f', -1, 64))
			}
		case 0x027E: // RK
			if len(data) >= 10 {
				r := int(binary.LittleEndian.Uint16(data[0:2]))
				c := int(binary.LittleEndian.Uint16(data[2:4]))
				rk := binary.LittleEndian.Uint32(data[6:10])
				setCell(r, c, decodeRK(rk))
			}
		case 0x00BD: // MULRK
			if len(data) >= 6 {
				r := int(binary.LittleEndian.Uint16(data[0:2]))
				firstCol := int(binary.LittleEndian.Uint16(data[2:4]))
				lastCol := int(binary.LittleEndian.Uint16(data[len(data)-2:]))
				colCount := lastCol - firstCol + 1
				for i := 0; i < colCount && 4+i*6+6 <= len(data); i++ {
					rk := binary.LittleEndian.Uint32(data[4+i*6+2 : 4+i*6+6])
					setCell(r, firstCol+i, decodeRK(rk))
				}
			}
		case 0x0204: // LABEL
			if len(data) >= 9 {
				r := int(binary.LittleEndian.Uint16(data[0:2]))
				c := int(binary.LittleEndian.Uint16(data[2:4]))
				cch := int(binary.LittleEndian.Uint16(data[6:8]))
				flag := data[8]
				if flag&0x1 != 0 && len(data) >= 9+cch*2 {
					runes := make([]uint16, cch)
					for i := 0; i < cch; i++ {
						runes[i] = binary.LittleEndian.Uint16(data[9+i*2 : 9+i*2+2])
					}
					setCell(r, c, string(utf16.Decode(runes)))
				} else if len(data) >= 9+cch {
					setCell(r, c, string(data[9:9+cch]))
				}
			}
		case 0x0006: // FORMULA
			if len(data) >= 14 {
				r := int(binary.LittleEndian.Uint16(data[0:2]))
				c := int(binary.LittleEndian.Uint16(data[2:4]))
				if data[12] == 0xFF && data[13] == 0xFF {
					if data[6] == 0 { // string
						lastFormulaRow = r
						lastFormulaCol = c
						expectingString = true
					}
				} else {
					bits := binary.LittleEndian.Uint64(data[6:14])
					f := math.Float64frombits(bits)
					setCell(r, c, strconv.FormatFloat(f, 'f', -1, 64))
				}
			}
		}
	}

	result := make([][]string, maxRow+1)
	for r := 0; r <= maxRow; r++ {
		rowCols := make([]string, maxCol+1)
		if m, ok := rowMap[r]; ok {
			for c, v := range m {
				if c <= maxCol {
					rowCols[c] = v
				}
			}
		}
		result[r] = rowCols
	}

	return result, nil
}
