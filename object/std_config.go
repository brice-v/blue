package object

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gookit/config/v2"
	"github.com/gookit/config/v2/ini"
	"github.com/gookit/config/v2/properties"
	"github.com/gookit/config/v2/toml"
	"github.com/gookit/config/v2/yamlv3"
	"github.com/gookit/ini/v2/dotenv"
)

func blueIntegerFromUint64(v uint64) Object {
	if v <= math.MaxInt64 {
		return NewInteger(int64(v))
	}
	return &BigInteger{Value: new(big.Int).SetUint64(v)}
}

func blueNumberFromFloat(f float64, bitSize int) Object {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return &Float{Value: f}
	}
	abs := math.Abs(f)
	format := byte('f')
	if abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		format = 'e'
	}
	return convertJsonNumber(strconv.FormatFloat(f, format, -1, bitSize))
}

func blueMapFromStringAnyMap(mp map[string]any) *Map {
	keys := make([]string, 0, len(mp))
	for k := range mp {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	m := NewMapWithSize(len(keys))
	for _, k := range keys {
		m.SetStrKey(k, blueObjectFromGoValue(mp[k]))
	}
	return m
}

func blueObjectFromGoValue(v any) Object {
	if v == nil {
		return NULL
	}
	switch x := v.(type) {
	case Object:
		return x
	case string:
		return NewString(x)
	case []byte:
		return NewString(base64.StdEncoding.EncodeToString(x))
	case bool:
		return nativeToBooleanObject(x)
	case int:
		return NewInteger(int64(x))
	case int8:
		return NewInteger(int64(x))
	case int16:
		return NewInteger(int64(x))
	case int32:
		return NewInteger(int64(x))
	case int64:
		return NewInteger(x)
	case uint:
		return blueIntegerFromUint64(uint64(x))
	case uint8:
		return blueIntegerFromUint64(uint64(x))
	case uint16:
		return blueIntegerFromUint64(uint64(x))
	case uint32:
		return blueIntegerFromUint64(uint64(x))
	case uint64:
		return blueIntegerFromUint64(x)
	case float32:
		return blueNumberFromFloat(float64(x), 32)
	case float64:
		return blueNumberFromFloat(x, 64)
	case json.Number:
		return convertJsonNumber(x.String())
	case time.Time:
		return NewString(x.Format(time.RFC3339Nano))
	case map[string]any:
		return blueMapFromStringAnyMap(x)
	case []any:
		l := &List{Elements: make([]Object, len(x))}
		for i, e := range x {
			l.Elements[i] = blueObjectFromGoValue(e)
		}
		return l
	}
	return blueObjectFromReflectValue(reflect.ValueOf(v))
}

func blueMapKeyString(rv reflect.Value) string {
	for rv.Kind() == reflect.Interface || rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return "null"
		}
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.String {
		return rv.String()
	}
	if rv.CanInterface() {
		return fmt.Sprint(rv.Interface())
	}
	return ""
}

func blueObjectFromReflectValue(rv reflect.Value) Object {
	if !rv.IsValid() {
		return NULL
	}
	for rv.Kind() == reflect.Interface || rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return NULL
		}
		rv = rv.Elem()
	}
	if rv.Type() == reflect.TypeFor[time.Time]() {
		return NewString(rv.Interface().(time.Time).Format(time.RFC3339Nano))
	}
	switch rv.Kind() {
	case reflect.Bool:
		return nativeToBooleanObject(rv.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return NewInteger(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return blueIntegerFromUint64(rv.Uint())
	case reflect.Float32:
		return blueNumberFromFloat(rv.Float(), 32)
	case reflect.Float64:
		return blueNumberFromFloat(rv.Float(), 64)
	case reflect.String:
		return NewString(rv.String())
	case reflect.Slice:
		if rv.IsNil() {
			return NULL
		}
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			return NewString(base64.StdEncoding.EncodeToString(rv.Bytes()))
		}
		fallthrough
	case reflect.Array:
		l := &List{Elements: make([]Object, rv.Len())}
		for i := 0; i < rv.Len(); i++ {
			l.Elements[i] = blueObjectFromReflectValue(rv.Index(i))
		}
		return l
	case reflect.Map:
		if rv.IsNil() {
			return NULL
		}
		type mapEntry struct {
			key   string
			value Object
		}
		entries := make([]mapEntry, 0, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			entries = append(entries, mapEntry{key: blueMapKeyString(iter.Key()), value: blueObjectFromReflectValue(iter.Value())})
		}
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].key < entries[j].key
		})
		m := NewMapWithSize(len(entries))
		for _, entry := range entries {
			m.SetStrKey(entry.key, entry.value)
		}
		return m
	case reflect.Struct:
		return blueMapFromStruct(rv)
	default:
		return NULL
	}
}

func blueMapFromStruct(rv reflect.Value) *Map {
	t := rv.Type()
	m := NewMapWithSize(rv.NumField())
	for i := 0; i < rv.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		name := sf.Name
		omitEmpty := false
		skip := false
		if tag := sf.Tag.Get("json"); tag != "" {
			parts := strings.Split(tag, ",")
			if parts[0] == "-" {
				skip = true
			} else if parts[0] != "" {
				name = parts[0]
			}
			if slices.Contains(parts[1:], "omitempty") {
				omitEmpty = true
			}
		}
		if skip {
			continue
		}
		fv := rv.Field(i)
		if omitEmpty && fv.IsZero() {
			continue
		}
		m.SetStrKey(name, blueObjectFromReflectValue(fv))
	}
	return m
}

var ConfigBuiltins = []*Builtin{
	{
		Name: "_load_file",
		Fun: func(args ...Object) Object {
			if len(args) != 1 && len(args) != 2 {
				return newInvalidArgCountError("load_file", len(args), 1, "or 2")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("load_file", 1, STRING_OBJ, args[0].Type())
			}
			asObject := false
			if len(args) == 2 {
				if args[1].Type() != BOOLEAN_OBJ {
					return newPositionalTypeError("load_file", 2, BOOLEAN_OBJ, args[1].Type())
				}
				asObject = args[1].(*Boolean).Value
			}
			c := config.NewWithOptions("config", config.ParseEnv, config.Readonly)
			c.WithDriver(yamlv3.Driver, ini.Driver, toml.Driver, properties.Driver)
			fpath := args[0].(*Stringo).Value
			err := c.LoadFiles(fpath)
			if err != nil {
				if err.Error() == "not register decoder for the format: env" {
					err = dotenv.LoadFiles(fpath)
					Builtinobjs["ENV"] = &BuiltinObj{
						Name:   "ENV",
						Module: "builtinobj",
						Obj:    PopulateENVObj(),
					}
					if err != nil {
						return newError("`load_file` error: %s", err.Error())
					} else {
						if asObject {
							return NewMapWithSize(0)
						}
						return &Stringo{Value: "{}"}
					}
				}
				return newError("`load_file` error: %s", err.Error())
			}
			if asObject {
				return blueObjectFromGoValue(c.Data())
			}
			return &Stringo{Value: c.ToJSON()}
		},
		help: helpStrArgs{
			explanation: "`load_file` returns the object version of the parsed config file (yaml, ini, toml, properties, json)",
			signature:   "load_file(fpath: str) -> str(json)",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "load_file(fpath) => {}",
		},
	},
	{
		Name: "_dump_config",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("dump_config", len(args), 3, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("dump_config", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("dump_config", 2, STRING_OBJ, args[1].Type())
			}
			if args[2].Type() != STRING_OBJ {
				return newPositionalTypeError("dump_config", 3, STRING_OBJ, args[2].Type())
			}
			configAsJson := args[0].(*Stringo).Value
			fpath := args[1].(*Stringo).Value
			format := args[2].(*Stringo).Value
			if format == "JSON" {
				trimmed := strings.TrimSpace(configAsJson)
				if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid([]byte(configAsJson)) {
					return newError("`dump_config` error: failed to load config, error: invalid json")
				}
				f, err := os.OpenFile(fpath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
				if err != nil {
					return newError("`dump_config` error: %s", err.Error())
				}
				_, writeErr := io.WriteString(f, configAsJson)
				if writeErr == nil && !strings.HasSuffix(configAsJson, "\n") {
					_, writeErr = io.WriteString(f, "\n")
				}
				closeErr := f.Close()
				if writeErr != nil {
					return newError("`dump_config` error: %s", writeErr.Error())
				}
				if closeErr != nil {
					return newError("`dump_config` error: %s", closeErr.Error())
				}
				return NULL
			}
			c := config.NewWithOptions("config")
			c.WithDriver(yamlv3.Driver, ini.Driver, toml.Driver, properties.Driver)
			err := c.LoadStrings(config.JSON, configAsJson)
			if err != nil {
				return newError("`dump_config` error: failed to load config, error: %s", err.Error())
			}
			out := new(bytes.Buffer)
			switch format {
			case "TOML":
				_, err = c.DumpTo(out, config.Toml)
			case "YAML":
				_, err = c.DumpTo(out, config.Yaml)
			case "INI":
				_, err = c.DumpTo(out, config.Ini)
			case "PROPERTIES":
				_, err = c.DumpTo(out, config.Prop)
			default:
				return newError("`dump_config` error: unknown format %q", format)
			}
			if err != nil {
				return newError("`dump_config` error: failed to dump to output, error: %s", err.Error())
			}
			err = os.WriteFile(fpath, out.Bytes(), 0644)
			if err != nil {
				return newError("`dump_config` error: %s", err.Error())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`dump_config` takes the config map and writes it to a file in the given format",
			signature:   "dump_config(c: str(json), fpath: str, format: str('JSON'|'TOML'|'YAML'|'INI'|'PROPERTIES')='JSON') -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "dump_config(c, 'test.json') => null",
		},
	},
}
