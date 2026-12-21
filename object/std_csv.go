package object

import (
	"encoding/csv"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

func csvFormatCell(obj Object) string {
	switch v := obj.(type) {
	case *Stringo:
		return v.Value
	case *Integer:
		return strconv.FormatInt(v.Value, 10)
	case *UInteger:
		return strconv.FormatUint(v.Value, 10)
	case *Boolean:
		if v.Value {
			return "true"
		}
		return "false"
	case *Null:
		return "null"
	case *Float:
		s := strconv.FormatFloat(v.Value, 'g', -1, 64)
		if !strings.ContainsAny(s, ".eE") && !math.IsInf(v.Value, 0) && !math.IsNaN(v.Value) {
			s += ".0"
		}
		return s
	case *BigInteger:
		return v.Value.String()
	case *BigFloat:
		return v.Value.String()
	default:
		return obj.Inspect()
	}
}

func closeCsvSource(closer io.Closer) {
	if err := closer.Close(); err != nil {
		log.Printf("Failed to close csv source, error: %s", err.Error())
	}
}

func csvMapVals(mps *OrderedMap2[HashKey, MapPair]) ([]MapPair, bool) {
	if mps.Small() {
		return mps.vals, true
	}
	return nil, false
}

var CsvBuiltins = []*Builtin{
	{
		Name: "_parse",
		Fun: func(args ...Object) Object {
			if len(args) != 6 {
				return newInvalidArgCountError("parse", len(args), 6, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("parse", 1, STRING_OBJ, args[0].Type())
			}
			// parse(data, delimiter=',', named_fields=false, comment=null, lazy_quotes=false, trim_leading_space=false) {
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("parse", 2, STRING_OBJ, args[1].Type())
			}
			if args[2].Type() != BOOLEAN_OBJ {
				return newPositionalTypeError("parse", 3, BOOLEAN_OBJ, args[2].Type())
			}
			if args[3].Type() != NULL_OBJ && args[3].Type() != STRING_OBJ {
				return newPositionalTypeError("parse", 4, "NULL or STRING", args[3].Type())
			}
			if args[4].Type() != BOOLEAN_OBJ {
				return newPositionalTypeError("parse", 5, BOOLEAN_OBJ, args[4].Type())
			}
			if args[5].Type() != BOOLEAN_OBJ {
				return newPositionalTypeError("parse", 6, BOOLEAN_OBJ, args[5].Type())
			}
			data := args[0].(*Stringo).Value
			delimiter := args[1].(*Stringo).Value
			var source io.Reader = strings.NewReader(data)
			var closer io.Closer
			if strings.HasPrefix(data, "http://") || strings.HasPrefix(data, "https://") {
				resp, err := http.Get(data)
				if err != nil {
					return newError("`parse` error: failed to download `%s`: %s", data, err.Error())
				}
				source = resp.Body
				closer = resp.Body
			} else if strings.HasSuffix(strings.TrimSpace(data), ".csv") || strings.HasSuffix(strings.TrimSpace(data), ".tsv") {
				if strings.HasSuffix(strings.TrimSpace(data), ".tsv") {
					delimiter = "\t"
				}
				f, err := os.Open(data)
				if err != nil {
					return newError("`parse` error: failed to read file `%s`: %s", data, err.Error())
				}
				source = f
				closer = f
			}
			if closer != nil {
				defer closeCsvSource(closer)
			}
			namedFields := args[2].(*Boolean).Value
			useComment := false
			var comment rune
			if args[3].Type() == NULL_OBJ {
				useComment = true
			} else {
				c := args[3].(*Stringo).Value
				if utf8.RuneCountInString(c) != 1 {
					return newError("parse error: comment length is not 1. got=%d '%s'", utf8.RuneCountInString(c), c)
				}
				comment = []rune(c)[0]
			}
			lazyQuotes := args[4].(*Boolean).Value
			trimLeadingSpace := args[5].(*Boolean).Value
			if utf8.RuneCountInString(delimiter) != 1 {
				return newError("parse error: delimiter length is not 1. got=%d '%s'", utf8.RuneCountInString(delimiter), delimiter)
			}
			dRune := []rune(delimiter)[0]

			reader := csv.NewReader(source)
			reader.Comma = dRune
			if useComment {
				reader.Comment = comment
			}
			reader.LazyQuotes = lazyQuotes
			reader.TrimLeadingSpace = trimLeadingSpace
			reader.ReuseRecord = true

			if !namedFields {
				allRows := &List{
					Elements: make([]Object, 0, 16),
				}
				for {
					row, err := reader.Read()
					if err == io.EOF {
						break
					}
					if err != nil {
						return newError("parse error: %s", err.Error())
					}
					rowList := &List{
						Elements: make([]Object, len(row)),
					}
					for j, e := range row {
						rowList.Elements[j] = NewString(e)
					}
					allRows.Elements = append(allRows.Elements, rowList)
				}
				return allRows
			}

			headerRow, err := reader.Read()
			if err == io.EOF {
				return newError("parse error: named fields requires at least 1 row in the csv to act as the header")
			}
			if err != nil {
				return newError("parse error: %s", err.Error())
			}
			headerRow = append([]string(nil), headerRow...)
			type headerEntry struct {
				hashKey HashKey
				keyObj  *Stringo
				col     int
			}
			headerEntries := make([]headerEntry, 0, len(headerRow))
			headerIndex := make(map[HashKey]int, len(headerRow))
			for j, h := range headerRow {
				hk := HashKey{Type: STRING_OBJ, Value: stringHash(h)}
				if idx, ok := headerIndex[hk]; ok {
					headerEntries[idx].col = j
					continue
				}
				headerIndex[hk] = len(headerEntries)
				headerEntries = append(headerEntries, headerEntry{
					hashKey: hk,
					keyObj:  &Stringo{Value: h},
					col:     j,
				})
			}
			allRows := &List{
				Elements: make([]Object, 0, 16),
			}
			for {
				row, err := reader.Read()
				if err == io.EOF {
					break
				}
				if err != nil {
					return newError("parse error: %s", err.Error())
				}
				if len(row) != len(headerRow) {
					return newError("parse error: row length did not match header row length. got=%d, want=%d", len(row), len(headerRow))
				}
				m := NewMapWithSize(len(headerEntries))
				if len(headerEntries) <= smallMapThreshold {
					for _, entry := range headerEntries {
						m.Pairs.appendSmall(entry.hashKey, MapPair{Key: entry.keyObj, Value: NewString(row[entry.col])})
					}
				} else {
					for _, entry := range headerEntries {
						m.Pairs.Set(entry.hashKey, MapPair{Key: entry.keyObj, Value: NewString(row[entry.col])})
					}
				}
				allRows.Elements = append(allRows.Elements, m)
			}
			return allRows
		},
		help: helpStrArgs{
			explanation: "`parse` parses the string or bytes as a CSV and returns the data as a list of objects",
			signature:   "parse(data: str|bytes, delimiter: str=',', named_fields: bool=false, comment: str|null=null, lazy_quotes: bool=false, trim_leading_space: bool=false) -> list[any]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "parse(data) => list[any]",
		},
	},
	{
		Name: "_dump",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("dump", len(args), 3, "")
			}
			if args[0].Type() != LIST_OBJ {
				return newPositionalTypeError("dump", 1, LIST_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("dump", 2, STRING_OBJ, args[1].Type())
			}
			if args[2].Type() != BOOLEAN_OBJ {
				return newPositionalTypeError("dump", 3, BOOLEAN_OBJ, args[2].Type())
			}
			l := args[0].(*List).Elements
			comma := args[1].(*Stringo).Value
			if utf8.RuneCountInString(comma) != 1 {
				return newError("dump error: comma needs to be 1 character long. got=%d", utf8.RuneCountInString(comma))
			}
			c := []rune(comma)[0]
			useCrlf := args[2].(*Boolean).Value
			if len(l) < 1 {
				return newError("dump error: list was empty. got=%d", len(l))
			}
			if l[0].Type() != MAP_OBJ && l[0].Type() != LIST_OBJ {
				return newError("dump error: list should be a list of maps, or list of lists. got=%s", l[0].Type())
			}
			sb := &strings.Builder{}
			w := csv.NewWriter(sb)
			w.Comma = c
			w.UseCRLF = useCrlf
			row := make([]string, 0, 16)
			writeRow := func() Object {
				if err := w.Write(row); err != nil {
					return newError("dump error: csv writer error: %s", err.Error())
				}
				return nil
			}

			if l[0].Type() == MAP_OBJ {
				var keys []HashKey
				for i, e := range l {
					if e.Type() != MAP_OBJ {
						return newError("dump error: invalid data. for rows that should be MAPs, found %s", e.Type())
					}
					mps := e.(*Map).Pairs
					pairs, direct := csvMapVals(&mps)
					if keys == nil && i == 0 {
						keys = append(keys, mps.Keys...)
						row = row[:0]
						if direct {
							for _, mp := range pairs {
								row = append(row, csvFormatCell(mp.Key))
							}
						} else {
							for _, k := range mps.Keys {
								mp, _ := mps.Get(k)
								row = append(row, csvFormatCell(mp.Key))
							}
						}
						if errObj := writeRow(); errObj != nil {
							return errObj
						}
						row = row[:0]
						if direct {
							for _, mp := range pairs {
								row = append(row, csvFormatCell(mp.Value))
							}
						} else {
							for _, k := range mps.Keys {
								mp, _ := mps.Get(k)
								row = append(row, csvFormatCell(mp.Value))
							}
						}
						if errObj := writeRow(); errObj != nil {
							return errObj
						}
					} else {
						if len(keys) != len(mps.Keys) {
							return newError("dump error: invalid data. found a row where number of keys did not match")
						}
						row = row[:0]
						if direct {
							for j, mp := range pairs {
								if keys[j] != mps.Keys[j] {
									return newError("dump error: invalid data. found a row where the key at a certain position did not match the expected")
								}
								row = append(row, csvFormatCell(mp.Value))
							}
						} else {
							for j, k := range mps.Keys {
								if keys[j] != k {
									return newError("dump error: invalid data. found a row where the key at a certain position did not match the expected")
								}
								mp, _ := mps.Get(k)
								row = append(row, csvFormatCell(mp.Value))
							}
						}
						if errObj := writeRow(); errObj != nil {
							return errObj
						}
					}
				}
			} else {
				for _, e := range l {
					if e.Type() != LIST_OBJ {
						return newError("dump error: invalid data. for rows that should be LISTs, found %s", e.Type())
					}
					rowL := e.(*List).Elements
					row = row[:0]
					for _, elem := range rowL {
						row = append(row, csvFormatCell(elem))
					}
					if errObj := writeRow(); errObj != nil {
						return errObj
					}
				}
			}
			w.Flush()
			if err := w.Error(); err != nil {
				return newError("dump error: csv writer error: %s", err.Error())
			}
			return &Stringo{Value: sb.String()}
		},
		help: helpStrArgs{
			explanation: "`dump` dumps the data to a CSV",
			signature:   "dump(data: list[any], comma: str=',', use_crlf: bool=false) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "dump(data) => null",
		},
	},
}
