package object

import (
	"sync"
	"time"

	"github.com/golang-module/carbon/v2"
)

var timeParseLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02",
	"15:04:05",
	"Mon, Jan 2, 2006 3:04 PM",
	"2006-01-02 15:04:05 -0700 MST",
	"2006-01-02T15:04:05Z07:00",
	"2006-01-02T15:04:05-07:00",
	"2006-01-02T15:04:05-0700",
	"2006-01-02T15:04:05",
}

var timeLocationCache sync.Map

func loadTimeLocationCached(tz string) (*time.Location, bool) {
	if tz == "" {
		return nil, false
	}
	if loc, ok := timeLocationCache.Load(tz); ok {
		return loc.(*time.Location), true
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, false
	}
	actual, _ := timeLocationCache.LoadOrStore(tz, loc)
	return actual.(*time.Location), true
}

func parseTimeFast(s string) (time.Time, bool) {
	switch s {
	case "now":
		return time.Now().UTC(), true
	case "yesterday":
		return time.Now().UTC().AddDate(0, 0, -1), true
	case "tomorrow":
		return time.Now().UTC().AddDate(0, 0, 1), true
	}
	for _, layout := range timeParseLayouts {
		if tm, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return tm, true
		}
	}
	return time.Time{}, false
}

var TimeBuiltins = []*Builtin{
	{
		Name: "_sleep",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("sleep", len(args), 1, "")
			}
			if args[0].Type() != INTEGER_OBJ {
				return newPositionalTypeError("sleep", 1, INTEGER_OBJ, args[0].Type())
			}
			i := args[0].(*Integer).Value
			if i < 0 {
				return newError("`sleep` error: argument must be >= 0, got %d", i)
			}
			time.Sleep(time.Duration(i) * time.Millisecond)
			return NULL
		},
		help: helpStrArgs{
			explanation: "`sleep` will sleep and block for the given INTEGER by milliseconds",
			signature:   "sleep(i: int) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "sleep(100) => null",
		},
	},
	{
		Name: "_now",
		Fun: func(args ...Object) Object {
			if len(args) != 0 {
				return newInvalidArgCountError("now", len(args), 0, "")
			}
			return &Integer{Value: time.Now().UnixMilli()}
		},
		help: helpStrArgs{
			explanation: "`now` returns the current unix timestamp in milliseconds as an INTEGER",
			signature:   "now() -> int",
			errors:      "InvalidArgCount",
			example:     "now() => 1703479130205",
		},
	},
	{
		Name: "_parse",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("parse", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("parse", 1, STRING_OBJ, args[0].Type())
			}
			s := args[0].(*Stringo).Value
			if tm, ok := parseTimeFast(s); ok {
				return NewInteger(tm.UnixMilli())
			}
			c := carbon.Parse(s)
			if c.HasError() {
				return newError("`parse` error: invalid time string %q", s)
			}
			return NewInteger(c.StdTime().UnixMilli())
		},
		help: helpStrArgs{
			explanation: "`parse` returns the parsed timestamp a unix timestamp in milliseconds as an INTEGER",
			signature:   "parse(s: str) -> int",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "parse('now') => 1703479130205",
		},
	},
	{
		Name: "_to_str",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("to_str", len(args), 2, "")
			}
			if args[0].Type() != INTEGER_OBJ {
				return newPositionalTypeError("to_str", 1, INTEGER_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ && args[1].Type() != NULL_OBJ {
				return newPositionalTypeError("to_str", 2, "STRING or NULL", args[1].Type())
			}
			i := args[0].(*Integer).Value
			tm := time.UnixMilli(i)
			const layout = "2006-01-02 15:04:05.999"
			if args[1].Type() == STRING_OBJ {
				loc, ok := loadTimeLocationCached(args[1].(*Stringo).Value)
				if !ok {
					return &Stringo{Value: ""}
				}
				return &Stringo{Value: tm.In(loc).Format(layout)}
			}
			return &Stringo{Value: tm.Format(layout)}
		},
		help: helpStrArgs{
			explanation: "`to_str` returns the string fomratted version of a unix timestamp value",
			signature:   "to_str(i: int) -> str",
			errors:      "InvalidArgCount,PositionalType",
			example:     "to_str(1703479130205) => '2023-12-24 23:42:28.144'",
		},
	},
}
