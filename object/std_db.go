package object

import (
	"database/sql"
	"fmt"
	"log"

	_ "modernc.org/sqlite"
)

var DbBuiltins = []*Builtin{
	{
		Name: "_db_open",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("db_open", len(args), 1, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("db_open", 1, STRING_OBJ, args[0].Type())
			}
			dbName := args[0].(*Stringo).Value
			if dbName == "" {
				return newError("`db_open` error: db_name argument is empty")
			}
			db, err := sql.Open("sqlite", dbName)
			if err != nil {
				return newError("`db_open` error: %s", err.Error())
			}
			return NewGoObj(db)
		},
		help: helpStrArgs{
			explanation: "`db_open` opens a connection to the builtin sqlite db and returns the DB obj",
			signature:   "db_open(db_name: str=':memory:') -> GoObj[*sql.DB]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "db_open() => GoObj[*sql.DB]",
		},
	},
	{
		Name: "_db_ping",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("db_ping", len(args), 1, "")
			}
			if args[0].Type() != GO_OBJ {
				return newPositionalTypeError("db_ping", 1, GO_OBJ, args[0].Type())
			}
			db, ok := args[0].(*GoObj[*sql.DB])
			if !ok {
				return newPositionalTypeErrorForGoObj("db_ping", 1, "*sql.DB", args[0])
			}
			err := db.Value.Ping()
			if err != nil {
				return &Stringo{Value: err.Error()}
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`db_ping` pings the connection to the DB to verify connectivity. if no error, null is returned",
			signature:   "db_ping(db: GoObj[*sql.DB]) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "db_ping(db) => null",
		},
	},
	{
		Name: "_db_close",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("db_close", len(args), 1, "")
			}
			if args[0].Type() != GO_OBJ {
				return newPositionalTypeError("db_close", 1, GO_OBJ, args[0].Type())
			}
			db, ok := args[0].(*GoObj[*sql.DB])
			if !ok {
				return newPositionalTypeErrorForGoObj("db_close", 1, "*sql.DB", args[0])
			}
			err := db.Value.Close()
			if err != nil {
				return newError("`db_close` error: %s", err.Error())
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`db_close` closes the connection to the DB",
			signature:   "db_close(db: GoObj[*sql.DB]) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "db_close(db) => null",
		},
	},
	{
		Name: "_db_exec",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("db_exec", len(args), 3, "")
			}
			if args[0].Type() != GO_OBJ {
				return newPositionalTypeError("db_exec", 1, GO_OBJ, args[0].Type())
			}
			db, ok := args[0].(*GoObj[*sql.DB])
			if !ok {
				return newPositionalTypeErrorForGoObj("db_exec", 1, "*sql.DB", args[0])
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("db_exec", 2, STRING_OBJ, args[1].Type())
			}
			if args[2].Type() != LIST_OBJ {
				return newPositionalTypeError("db_exec", 3, LIST_OBJ, args[2].Type())
			}
			s := args[1].(*Stringo).Value
			l := args[2].(*List).Elements

			var result sql.Result
			var err error
			if len(l) >= 1 {
				execArgs, err1 := getArgsAsGoObjs("db_exec", l)
				if err1 != nil {
					return newError("%s", err1.Error())
				}
				result, err = db.Value.Exec(s, execArgs...)
			} else {
				result, err = db.Value.Exec(s)
			}
			if err != nil {
				return newError("`db_exec` error: %s", err.Error())
			}
			lastInsertId, err := result.LastInsertId()
			if err != nil {
				return newError("`db_exec` error: %s", err.Error())
			}
			rowsAffected, err := result.RowsAffected()
			if err != nil {
				return newError("`db_exec` error: %s", err.Error())
			}
			m := NewMapWithSize(2)
			m.SetStrKey("last_insert_id", NewInteger(lastInsertId))
			m.SetStrKey("rows_affected", NewInteger(rowsAffected))
			return m
		},
		help: helpStrArgs{
			explanation: "`db_exec` is used to execute queries against the DB that affect rows (ie. INSERT statments)",
			signature:   "db_exec(db: GoObj[*sql.DB], exec_query: str, exec_query_args: list[any]) -> {last_insert_id: _, rows_affected: _}",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "db_exec(db, 'CREATE TABLE ABC;', []) => {last_insert_id: 1, rows_affected: 1}",
		},
	},
	{
		Name: "_db_query",
		Fun: func(args ...Object) Object {
			if len(args) != 4 {
				return newInvalidArgCountError("db_query", len(args), 4, "")
			}
			if args[0].Type() != GO_OBJ {
				return newPositionalTypeError("db_query", 1, GO_OBJ, args[0].Type())
			}
			db, ok := args[0].(*GoObj[*sql.DB])
			if !ok {
				return newPositionalTypeErrorForGoObj("db_query", 1, "*sql.DB", args[0])
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("db_query", 2, STRING_OBJ, args[1].Type())
			}
			if args[2].Type() != LIST_OBJ {
				return newPositionalTypeError("db_query", 3, LIST_OBJ, args[2].Type())
			}
			if args[3].Type() != BOOLEAN_OBJ {
				return newPositionalTypeError("db_query", 4, BOOLEAN_OBJ, args[3].Type())
			}
			s := args[1].(*Stringo).Value
			l := args[2].(*List).Elements
			isNamedCols := args[3].(*Boolean).Value
			var rows *sql.Rows
			var err error
			if len(l) >= 1 {
				execArgs, err1 := getArgsAsGoObjs("db_query", l)
				if err1 != nil {
					return newError("%s", err1.Error())
				}
				rows, err = db.Value.Query(s, execArgs...)
			} else {
				rows, err = db.Value.Query(s)
			}
			if rows != nil {
				defer func() {
					err := rows.Close()
					if err != nil {
						log.Printf("Failed to close rows, error: %s", err.Error())
					}
				}()
			}
			if err != nil {
				return newError("`db_query` error: %s", err.Error())
			}
			colNames, err := rows.Columns()
			if err != nil {
				return newError("`db_query` error: %s", err.Error())
			}
			cols := make([]any, len(colNames))
			colPtrs := make([]any, len(colNames))
			for i := range colNames {
				colPtrs[i] = &cols[i]
			}
			returnList := &List{
				Elements: make([]Object, 0, 16),
			}
			for rows.Next() {
				err = rows.Scan(colPtrs...)
				if err != nil {
					return newError("`db_query` error: %s", err.Error())
				}
				if isNamedCols {
					rowMap := NewMapWithSize(len(cols))
					for idx, e := range cols {
						rowMap.SetStrKey(colNames[idx], createObjectFromDbInterface(e))
					}
					returnList.Elements = append(returnList.Elements, rowMap)
				} else {
					rowList := &List{
						Elements: make([]Object, len(cols)),
					}
					for idx, e := range cols {
						rowList.Elements[idx] = createObjectFromDbInterface(e)
					}
					returnList.Elements = append(returnList.Elements, rowList)
				}
			}
			if err := rows.Err(); err != nil {
				return newError("`db_query` error: %s", err.Error())
			}
			return returnList
		},
		help: helpStrArgs{
			explanation: "`db_query` is used to query the DB (ie. SELECT)",
			signature:   "db_query(db: GoObj[*sql.DB], query: str, query_args: list[any], named_cols: bool) -> list[any]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "db_query(db, 'SELECT * FROM ABC;', [], false) => list[any]",
		},
	},
}

func getArgsAsGoObjs(name string, l []Object) ([]any, error) {
	args := make([]any, len(l))
	for idx, e := range l {
		switch e.Type() {
		case STRING_OBJ:
			args[idx] = e.(*Stringo).Value
		case INTEGER_OBJ:
			args[idx] = e.(*Integer).Value
		case UINTEGER_OBJ:
			args[idx] = e.(*UInteger).Value
		case BIG_INTEGER_OBJ:
			args[idx] = e.(*BigInteger).Value
		case FLOAT_OBJ:
			args[idx] = e.(*Float).Value
		case BIG_FLOAT_OBJ:
			args[idx] = e.(*BigFloat).Value.String()
		case NULL_OBJ:
			args[idx] = nil
		case BOOLEAN_OBJ:
			args[idx] = e.(*Boolean).Value
		case BYTES_OBJ:
			args[idx] = e.(*Bytes).Value
		default:
			return nil, fmt.Errorf("argument list to `%s` included invalid type. got=%s", name, e.Type())
		}
	}
	return args, nil
}

func createObjectFromDbInterface(input any) Object {
	switch x := input.(type) {
	case nil:
		return NULL
	case int64:
		return NewInteger(x)
	case string:
		return NewString(x)
	case float64:
		return &Float{Value: x}
	case []byte:
		return &Bytes{Value: x}
	case bool:
		return &Boolean{Value: x}
	default:
		return NULL
	}
}
