package object

import (
	"github.com/golang-module/carbon/v2"
	"regexp"
	"strings"
	"testing"
	"time"
)

func timeBuiltinFn(t *testing.T, name string) BuiltinFunction {
	t.Helper()
	for _, b := range TimeBuiltins {
		if b.Name == name {
			if b.Fun == nil {
				t.Fatalf("time builtin %q has nil Fun", name)
			}
			return b.Fun
		}
	}
	t.Fatalf("time builtin %q not found", name)
	return nil
}

func TestTimeRegistry(t *testing.T) {
	seen := make(map[string]bool)
	for _, b := range TimeBuiltins {
		if b.Name == "" || b.HelpText() == "" {
			t.Fatalf("time builtin %q missing Name or HelpStr", b.Name)
		}
		if seen[b.Name] {
			t.Errorf("duplicate time builtin name %q", b.Name)
		}
		seen[b.Name] = true
		if b.Fun == nil {
			t.Errorf("time builtin %q has nil Fun", b.Name)
		}
	}
}

func TestSleepBuiltin(t *testing.T) {
	sleepFn := timeBuiltinFn(t, "_sleep")
	start := time.Now()
	res := sleepFn(in(1))
	if res != NULL {
		t.Errorf("sleep(1) = %s, want NULL", res.Inspect())
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("sleep(1) took %v, should be ~1ms", elapsed)
	}
	runBuiltinTestsFor(t, TimeBuiltins, "_sleep", []builtinTestCase{
		{name: "negative", args: []Object{in(-1)}, err: "must be >= 0"},
		{name: "not an int", args: []Object{fl(1)}, err: "PositionalTypeError"},
		{name: "no args", args: []Object{}, err: "InvalidArgCountError"},
		{name: "too many args", args: []Object{in(1), in(2)}, err: "InvalidArgCountError"},
	})
}

func TestNowBuiltin(t *testing.T) {
	nowFn := timeBuiltinFn(t, "_now")
	before := time.Now().UnixMilli() - 5000
	res := nowFn()
	after := time.Now().UnixMilli() + 5000
	n, ok := res.(*Integer)
	if !ok {
		t.Fatalf("_now returned %T, want *Integer", res)
	}
	if n.Value < before || n.Value > after {
		t.Errorf("_now() = %d, want within [%d, %d]", n.Value, before, after)
	}
	runBuiltinTestsFor(t, TimeBuiltins, "_now", []builtinTestCase{
		{name: "takes no args", args: []Object{in(1)}, err: "InvalidArgCountError"},
	})
}

func TestParseBuiltin(t *testing.T) {
	parseFn := timeBuiltinFn(t, "_parse")
	tests := []string{
		"2024-01-02T03:04:05Z",
		"2024-01-02T03:04:05+00:00",
	}
	for _, s := range tests {
		ref, refErr := time.Parse(time.RFC3339, "2024-01-02T03:04:05Z")
		if refErr != nil {
			t.Fatal(refErr)
		}
		want := ref.UnixMilli()
		res := parseFn(&Stringo{Value: s})
		got, ok := res.(*Integer)
		if !ok {
			t.Errorf("parse(%q) returned %T, want *Integer", s, res)
			continue
		}
		if got.Value != want {
			t.Errorf("parse(%q) = %d, want %d (RFC3339 reference)", s, got.Value, want)
		}
	}
	badRes := parseFn(&Stringo{Value: "this is not a date"})
	badErr, ok := badRes.(*Error)
	if !ok {
		t.Errorf("parse(garbage) returned %T, want *Error", badRes)
	} else if !strings.Contains(badErr.Message, "invalid time string") {
		t.Errorf("parse(garbage) error = %q, want it to mention invalid time string", badErr.Message)
	}
	runBuiltinTestsFor(t, TimeBuiltins, "_parse", []builtinTestCase{
		{name: "wrong type", args: []Object{in(123)}, err: "PositionalTypeError"},
		{name: "no args", args: []Object{}, err: "InvalidArgCountError"},
		{name: "too many args", args: []Object{&Stringo{Value: "a"}, &Stringo{Value: "b"}}, err: "InvalidArgCountError"},
	})
}

func TestToStrBuiltin(t *testing.T) {
	toStrFn := timeBuiltinFn(t, "_to_str")
	ts := int64(1703479130144)

	localRes := toStrFn(in(ts), NULL)
	s, ok := localRes.(*Stringo)
	if !ok {
		t.Fatalf("to_str(ts, null) returned %T, want *Stringo", localRes)
	}
	wantLocal := time.UnixMilli(ts).Format("2006-01-02 15:04:05.999")
	if s.Value != wantLocal {
		t.Errorf("to_str(ts, null) = %q, want %q", s.Value, wantLocal)
	}

	utcRes := toStrFn(in(ts), &Stringo{Value: "UTC"})
	u := utcRes.(*Stringo)
	wantUTC := time.UnixMilli(ts).UTC().Format("2006-01-02 15:04:05.999")
	if u.Value != wantUTC {
		t.Errorf("to_str(ts, 'UTC') = %q, want %q", u.Value, wantUTC)
	}

	pattern := regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}(\.\d{1,3})?$`)
	if !pattern.MatchString(s.Value) || !pattern.MatchString(u.Value) {
		t.Errorf("formatted output does not match datetime pattern: %q / %q", s.Value, u.Value)
	}

	roundTrip := timeBuiltinFn(t, "_parse")(&Stringo{Value: u.Value})
	back, ok := roundTrip.(*Integer)
	if !ok {
		t.Fatalf("parse(to_str(ts,'UTC')) returned %T", roundTrip)
	}
	if back.Value < ts-60000 || back.Value > ts+60000 {
		t.Errorf("round trip through UTC string drifted too far: got %d, started at %d", back.Value, ts)
	}

	runBuiltinTestsFor(t, TimeBuiltins, "_to_str", []builtinTestCase{
		{name: "timestamp not int", args: []Object{&Float{Value: 1.5}, NULL}, err: "PositionalTypeError"},
		{name: "tz not string or null", args: []Object{in(ts), in(0)}, err: "PositionalTypeError"},
		{name: "no args", args: []Object{}, err: "InvalidArgCountError"},
		{name: "one arg", args: []Object{in(ts)}, err: "InvalidArgCountError"},
	})
}
func TestTimeParseFastPathMatchesCarbon(t *testing.T) {
	parseFn := timeBuiltinFn(t, "_parse")
	inputs := []string{
		"2024-01-02 03:04:05",
		"2024-01-02",
		"15:04:05",
		"Mon, Jan 2, 2006 3:04 PM",
		"2006-01-02 15:04:05 -0700 MST",
		"2024-01-02T03:04:05Z",
		"2024-01-02T03:04:05+02:00",
		"2024-01-02T03:04:05-0700",
		"2024-01-02T03:04:05",
		"2024-01-02 03:04:05.205",
	}
	for _, input := range inputs {
		if _, ok := parseTimeFast(input); !ok {
			t.Errorf("parseTimeFast(%q) missed fast path", input)
		}
		got, ok := parseFn(&Stringo{Value: input}).(*Integer)
		if !ok {
			t.Errorf("_parse(%q) did not return *Integer", input)
			continue
		}
		c := carbon.Parse(input)
		if c.HasError() {
			t.Fatalf("carbon.Parse(%q) failed unexpectedly", input)
		}
		want := c.StdTime().UnixMilli()
		if got.Value != want {
			t.Errorf("_parse(%q) = %d, want %d", input, got.Value, want)
		}
	}
}

func TestTimeLocationCacheAndInvalidTimezone(t *testing.T) {
	locA, ok := loadTimeLocationCached("America/New_York")
	if !ok || locA == nil {
		t.Fatal("loadTimeLocationCached failed for America/New_York")
	}
	locB, ok := loadTimeLocationCached("America/New_York")
	if !ok || locA != locB {
		t.Fatal("loadTimeLocationCached did not reuse cached location")
	}
	if _, ok := loadTimeLocationCached(""); ok {
		t.Fatal("empty timezone should not be treated as valid")
	}
	toStr := timeBuiltinFn(t, "_to_str")
	if got := toStr(in(1703479130205), &Stringo{Value: "UTC"}).(*Stringo).Value; got != "2023-12-25 04:38:50.205" {
		t.Errorf("to_str UTC = %q", got)
	}
	if got := toStr(in(0), &Stringo{Value: ""}).(*Stringo).Value; got != "" {
		t.Errorf("to_str empty timezone = %q, want empty string", got)
	}
	if got := toStr(in(0), &Stringo{Value: "Not/AZone"}).(*Stringo).Value; got != "" {
		t.Errorf("to_str invalid timezone = %q, want empty string", got)
	}
}

func TestTimeParseNowStaysCloseToClock(t *testing.T) {
	parseFn := timeBuiltinFn(t, "_parse")
	before := time.Now().UnixMilli() - 5000
	got, ok := parseFn(&Stringo{Value: "now"}).(*Integer)
	after := time.Now().UnixMilli() + 5000
	if !ok || got.Value < before || got.Value > after {
		t.Fatalf("_parse('now') = %v, want within [%d,%d]", got, before, after)
	}
}
