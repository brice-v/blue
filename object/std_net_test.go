package object

import (
	"database/sql"
	"log"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func netBuiltinFn(t *testing.T, name string) BuiltinFunction {
	t.Helper()
	for _, b := range NetBuiltins {
		if b.Name == name {
			if b.Fun == nil {
				t.Fatalf("net builtin %q has nil Fun", name)
			}
			return b.Fun
		}
	}
	t.Fatalf("net builtin %q not found", name)
	return nil
}

func goObjValue[T any](t *testing.T, res Object) T {
	t.Helper()
	m, ok := res.(*Map)
	if !ok {
		t.Fatalf("expected MAP result, got %T %v", res, res.Inspect())
	}
	v := mapGetString(t, m, "v")
	g, ok := v.(*GoObj[T])
	if !ok {
		t.Fatalf("expected GoObj value field, got %T", v)
	}
	return g.Value
}

func TestNetRegistry(t *testing.T) {
	seen := make(map[string]bool)
	for _, b := range NetBuiltins {
		if b.Name == "" || b.HelpText() == "" {
			t.Fatalf("net builtin %q missing Name or HelpStr", b.Name)
		}
		if seen[b.Name] {
			t.Errorf("duplicate net builtin name %q", b.Name)
		}
		seen[b.Name] = true
		if b.Fun == nil {
			t.Errorf("net builtin %q has nil Fun", b.Name)
		}
	}
}

func TestConnectBuiltin(t *testing.T) {
	connectFn := netBuiltinFn(t, "_connect")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := l.Close(); closeErr != nil {
			log.Printf("Failed to close listener, error: %s", closeErr.Error())
		}
	}()
	go func() {
		c, aerr := l.Accept()
		if aerr == nil {
			if closeErr := c.Close(); closeErr != nil {
				log.Printf("Failed to close accepted connection, error: %s", closeErr.Error())
			}
		}
	}()
	host, port, _ := net.SplitHostPort(l.Addr().String())

	res := connectFn(&Stringo{Value: "tcp"}, &Stringo{Value: host}, &Stringo{Value: port})
	conn := goObjValue[net.Conn](t, res)
	if conn == nil {
		t.Fatal("connect returned nil conn")
	}
	if ts := mapGetString(t, res.(*Map), "t").(*Stringo).Value; ts != "net" {
		t.Errorf("connect 't' field = %q, want 'net'", ts)
	}
	if res2 := netBuiltinFn(t, "_net_close")(NewGoObj(conn), &Stringo{Value: "net"}); res2 != NULL {
		t.Errorf("net_close(conn) = %s, want NULL", res2.Inspect())
	}

	refused := connectFn(&Stringo{Value: "tcp"}, &Stringo{Value: "127.0.0.1"}, &Stringo{Value: "1"})
	errObj, ok := refused.(*Error)
	if !ok || !strings.Contains(errObj.Message, "`connect` error") {
		t.Errorf("connect to closed port should error, got %#v", refused)
	}

	tests := []builtinTestCase{
		{name: "transport not string", args: []Object{in(1), &Stringo{Value: host}, &Stringo{Value: port}}, err: "PositionalTypeError"},
		{name: "addr not string", args: []Object{&Stringo{Value: "tcp"}, in(1), &Stringo{Value: port}}, err: "PositionalTypeError"},
		{name: "port not string", args: []Object{&Stringo{Value: "tcp"}, &Stringo{Value: host}, in(1)}, err: "PositionalTypeError"},
		{name: "two args", args: []Object{&Stringo{Value: "tcp"}, &Stringo{Value: host}}, err: "InvalidArgCountError"},
	}
	runBuiltinTestsFor(t, NetBuiltins, "_connect", tests)
}

func TestListenAcceptReadWriteCloseTcp(t *testing.T) {
	connectFn := netBuiltinFn(t, "_connect")
	listenFn := netBuiltinFn(t, "_listen")
	acceptFn := netBuiltinFn(t, "_accept")
	readFn := netBuiltinFn(t, "_net_read")
	writeFn := netBuiltinFn(t, "_net_write")
	closeFn := netBuiltinFn(t, "_net_close")
	inspectFn := netBuiltinFn(t, "_inspect")

	lMap := listenFn(&Stringo{Value: "tcp"}, &Stringo{Value: "127.0.0.1"}, &Stringo{Value: "0"})
	listener := goObjValue[net.Listener](t, lMap)
	if ts := mapGetString(t, lMap.(*Map), "t").(*Stringo).Value; ts != "net/tcp" {
		t.Errorf("listen 't' field = %q, want 'net/tcp'", ts)
	}

	info := inspectFn(NewGoObj(net.Listener(listener)), &Stringo{Value: "net/tcp"}).(*Map)
	if addr := mapGetString(t, info, "addr").(*Stringo).Value; addr != listener.Addr().String() {
		t.Errorf("listener addr = %q, want %q", addr, listener.Addr().String())
	}
	if netw := mapGetString(t, info, "addr_network").(*Stringo).Value; netw != "tcp" {
		t.Errorf("listener network = %q, want tcp", netw)
	}

	host, port, _ := net.SplitHostPort(listener.Addr().String())
	dialCh := make(chan Object, 1)
	go func() {
		dialCh <- connectFn(&Stringo{Value: "tcp"}, &Stringo{Value: host}, &Stringo{Value: port})
	}()

	acceptRes := acceptFn(NewGoObj(net.Listener(listener)))
	clientRes := <-dialCh
	if _, isErr := clientRes.(*Error); isErr {
		t.Fatalf("background dial failed: %s", clientRes.Inspect())
	}
	serverConn := goObjValue[net.Conn](t, acceptRes)
	clientConn := goObjValue[net.Conn](t, clientRes)
	deadline := time.Now().Add(10 * time.Second)
	if err := serverConn.SetDeadline(deadline); err != nil {
		log.Printf("Failed to set server deadline, error: %s", err.Error())
	}
	if err := clientConn.SetDeadline(deadline); err != nil {
		log.Printf("Failed to set client deadline, error: %s", err.Error())
	}

	if res := writeFn(NewGoObj(clientConn), &Stringo{Value: "net"}, &Stringo{Value: "hello"}, &Stringo{Value: "\n"}); res != NULL {
		t.Errorf("net_write with end byte = %s, want NULL", res.Inspect())
	}
	rd := readFn(NewGoObj(serverConn), &Stringo{Value: "net"}, NULL, FALSE)
	if s, ok := rd.(*Stringo); !ok || s.Value != "hello" {
		t.Errorf("net_read(end byte) = %#v, want 'hello'", rd.Inspect())
	}

	if res := writeFn(NewGoObj(serverConn), &Stringo{Value: "net"}, &Bytes{Value: []byte("abcd")}); res != NULL {
		t.Errorf("3-arg net_write with BYTES = %s, want NULL", res.Inspect())
	}
	rdb := readFn(NewGoObj(clientConn), &Stringo{Value: "net"}, in(4), TRUE)
	if bs, ok := rdb.(*Bytes); !ok || string(bs.Value) != "abcd" {
		t.Errorf("net_read(len=4, as_bytes) = %#v, want 'abcd' bytes", rdb.Inspect())
	}

	writeFn(NewGoObj(clientConn), &Stringo{Value: "net"}, &Stringo{Value: "xyz"})
	mismatch := readFn(NewGoObj(serverConn), &Stringo{Value: "net"}, in(5), FALSE)
	errObj, ok := mismatch.(*Error)
	if !ok || !strings.Contains(errObj.Message, "does not match buffer length") {
		t.Errorf("length mismatch should error, got %#v", mismatch)
	}

	for _, tc := range []builtinTestCase{
		{name: "len zero", args: []Object{NewGoObj(serverConn), &Stringo{Value: "net"}, in(0), FALSE}, err: "must not be 0"},
		{name: "end byte too long", args: []Object{NewGoObj(serverConn), &Stringo{Value: "net"}, &Stringo{Value: "ab"}, FALSE}, err: "not length 1"},
	} {
		res := readFn(tc.args...)
		if _, isErr := res.(*Error); !isErr {
			t.Errorf("%s should error, got %v", tc.name, res.Inspect())
		}
	}
	runBuiltinTestsFor(t, NetBuiltins, "_net_read", []builtinTestCase{
		{name: "conn not goobj", args: []Object{in(1), &Stringo{Value: "net"}, NULL, FALSE}, err: "PositionalTypeError"},
		{name: "conn_t not string", args: []Object{NewGoObj(serverConn), in(1), NULL, FALSE}, err: "PositionalTypeError"},
		{name: "end byte wrong type", args: []Object{NewGoObj(serverConn), &Stringo{Value: "net"}, fl(1), FALSE}, err: "PositionalTypeError"},
		{name: "as_bytes wrong type", args: []Object{NewGoObj(serverConn), &Stringo{Value: "net"}, NULL, in(1)}, err: "PositionalTypeError"},
		{name: "three args", args: []Object{NewGoObj(serverConn), &Stringo{Value: "net"}, NULL}, err: "InvalidArgCountError"},
	})
	runBuiltinTestsFor(t, NetBuiltins, "_net_write", []builtinTestCase{
		{name: "value wrong type", args: []Object{NewGoObj(serverConn), &Stringo{Value: "net"}, TRUE}, err: "PositionalTypeError"},
		{name: "end byte wrong type", args: []Object{NewGoObj(serverConn), &Stringo{Value: "net"}, &Stringo{Value: "x"}, in(1)}, err: "PositionalTypeError"},
		{name: "five args", args: []Object{NewGoObj(serverConn), &Stringo{Value: "net"}, &Stringo{Value: "x"}, NULL, NULL}, err: "InvalidArgCountError"},
	})

	if res := closeFn(NewGoObj(clientConn), &Stringo{Value: "net"}); res != NULL {
		t.Errorf("net_close client = %s, want NULL", res.Inspect())
	}
	if res := closeFn(NewGoObj(serverConn), &Stringo{Value: "net"}); res != NULL {
		t.Errorf("net_close server = %s, want NULL", res.Inspect())
	}
	if res := closeFn(NewGoObj(net.Listener(listener)), &Stringo{Value: "net/tcp"}); res != NULL {
		t.Errorf("net_close listener = %s, want NULL", res.Inspect())
	}
	doubleClose := closeFn(NewGoObj(net.Listener(listener)), &Stringo{Value: "net/tcp"})
	if _, isErr := doubleClose.(*Error); !isErr {
		t.Errorf("double close should error, got %v", doubleClose.Inspect())
	}
	badType := closeFn(NewGoObj(clientConn), &Stringo{Value: "bogus"})
	if _, isErr := badType.(*Error); !isErr {
		t.Error("net_close unknown type should error")
	}
	badInspect := inspectFn(NewGoObj(clientConn), &Stringo{Value: "bogus"})
	if _, isErr := badInspect.(*Error); !isErr {
		t.Error("inspect unknown type should error")
	}
	acceptBad := acceptFn(NewGoObj(net.Listener(listener)))
	if _, isErr := acceptBad.(*Error); !isErr {
		t.Error("accept on closed listener should error")
	}
	runBuiltinTestsFor(t, NetBuiltins, "_accept", []builtinTestCase{
		{name: "not goobj", args: []Object{in(1)}, err: "PositionalTypeError"},
	})
	runBuiltinTestsFor(t, NetBuiltins, "_inspect", []builtinTestCase{
		{name: "not goobj", args: []Object{in(1), &Stringo{Value: "net"}}, err: "PositionalTypeError"},
		{name: "wrong inner type", args: []Object{NewGoObj("str"), &Stringo{Value: "net"}}, err: "PositionalTypeError"},
		{name: "one arg", args: []Object{NewGoObj("str")}, err: "InvalidArgCountError"},
	})
	runBuiltinTestsFor(t, NetBuiltins, "_net_close", []builtinTestCase{
		{name: "not goobj", args: []Object{in(1), &Stringo{Value: "net"}}, err: "PositionalTypeError"},
		{name: "type not string", args: []Object{NewGoObj("str"), in(1)}, err: "PositionalTypeError"},
		{name: "one arg", args: []Object{NewGoObj("str")}, err: "InvalidArgCountError"},
	})
}

func TestUdpListenReadWriteClose(t *testing.T) {
	listenFn := netBuiltinFn(t, "_listen")
	readFn := netBuiltinFn(t, "_net_read")
	writeFn := netBuiltinFn(t, "_net_write")
	closeFn := netBuiltinFn(t, "_net_close")
	inspectFn := netBuiltinFn(t, "_inspect")

	lMap := listenFn(&Stringo{Value: "udp"}, &Stringo{Value: "127.0.0.1"}, &Stringo{Value: "0"})
	serverUDP := goObjValue[*net.UDPConn](t, lMap)
	if ts := mapGetString(t, lMap.(*Map), "t").(*Stringo).Value; ts != "net/udp" {
		t.Errorf("udp listen 't' field = %q, want 'net/udp'", ts)
	}
	if ip := serverUDP.LocalAddr().(*net.UDPAddr).IP.String(); ip != "127.0.0.1" {
		t.Errorf("udp listen addr = %q, want 127.0.0.1", ip)
	}
	if err := serverUDP.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		log.Printf("Failed to set udp server deadline, error: %s", err.Error())
	}
	udpAddr := serverUDP.LocalAddr().(*net.UDPAddr)

	clientUDP, err := net.DialUDP("udp", nil, udpAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := clientUDP.Close(); closeErr != nil {
			log.Printf("Failed to close udp client, error: %s", closeErr.Error())
		}
	}()
	if err := clientUDP.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		log.Printf("Failed to set udp client deadline, error: %s", err.Error())
	}

	winfo := inspectFn(NewGoObj(clientUDP), &Stringo{Value: "net/udp"}).(*Map)
	ra := mapGetString(t, winfo, "remote_addr").(*Stringo).Value
	if !strings.HasSuffix(ra, ":"+strconv.Itoa(udpAddr.Port)) {
		t.Errorf("udp remote_addr = %q, want port %d", ra, udpAddr.Port)
	}

	if res := writeFn(NewGoObj(clientUDP), &Stringo{Value: "net/udp"}, &Stringo{Value: "hi"}, &Stringo{Value: "\n"}); res != NULL {
		t.Fatalf("udp net_write = %s, want NULL", res.Inspect())
	}
	rd := readFn(NewGoObj(serverUDP), &Stringo{Value: "net/udp"}, &Stringo{Value: "\n"}, FALSE)
	if s, ok := rd.(*Stringo); !ok || s.Value != "hi" {
		t.Errorf("udp net_read = %#v, want 'hi'", rd.Inspect())
	}

	if res := closeFn(NewGoObj(serverUDP), &Stringo{Value: "net/udp"}); res != NULL {
		t.Errorf("udp net_close = %s, want NULL", res.Inspect())
	}

	badPort := listenFn(&Stringo{Value: "tcp"}, &Stringo{Value: "127.0.0.1"}, &Stringo{Value: "not-a-port"})
	if _, isErr := badPort.(*Error); !isErr {
		t.Errorf("listen with bad port should error, got %v", badPort.Inspect())
	}
	runBuiltinTestsFor(t, NetBuiltins, "_listen", []builtinTestCase{
		{name: "transport not string", args: []Object{in(1), &Stringo{Value: "h"}, &Stringo{Value: "0"}}, err: "PositionalTypeError"},
		{name: "addr not string", args: []Object{&Stringo{Value: "tcp"}, in(1), &Stringo{Value: "0"}}, err: "PositionalTypeError"},
		{name: "port not string", args: []Object{&Stringo{Value: "tcp"}, &Stringo{Value: "h"}, in(1)}, err: "PositionalTypeError"},
		{name: "four args", args: []Object{&Stringo{Value: "tcp"}, &Stringo{Value: "h"}, &Stringo{Value: "0"}, NULL}, err: "InvalidArgCountError"},
	})
}
func netStreamBuiltinFn(t *testing.T, name string) BuiltinFunction {
	t.Helper()
	for _, b := range NetBuiltins {
		if b.Name == name {
			return b.Fun
		}
	}
	t.Fatalf("net builtin %q not found", name)
	return nil
}

func TestNetReadReusesBufferedData(t *testing.T) {
	readFn := netStreamBuiltinFn(t, "_net_read")
	writeFn := netStreamBuiltinFn(t, "_net_write")
	closeFn := netStreamBuiltinFn(t, "_net_close")

	server, client := net.Pipe()
	defer func() { _ = client.Close() }()
	deadline := time.Now().Add(5 * time.Second)
	if err := server.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if err := client.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	done := make(chan Object, 1)
	go func() {
		done <- writeFn(NewGoObj(client), &Stringo{Value: "net"}, &Stringo{Value: "one\ntwo\nthree\n"})
	}()
	for _, want := range []string{"one", "two", "three"} {
		res := readFn(NewGoObj(server), &Stringo{Value: "net"}, NULL, FALSE)
		s, ok := res.(*Stringo)
		if !ok || s.Value != want {
			t.Fatalf("sequential net_read = %s, want %q", res.Inspect(), want)
		}
	}
	if res := <-done; res != NULL {
		t.Fatalf("net_write = %s, want NULL", res.Inspect())
	}
	if res := closeFn(NewGoObj(server), &Stringo{Value: "net"}); res != NULL {
		t.Fatalf("net_close = %s, want NULL", res.Inspect())
	}
	netReaders.Lock()
	_, exists := netReaders.m[server]
	netReaders.Unlock()
	if exists {
		t.Error("net reader entry was not removed on close")
	}
}

func TestNetReadLengthAfterLineUsesBufferedBytes(t *testing.T) {
	readFn := netStreamBuiltinFn(t, "_net_read")
	writeFn := netStreamBuiltinFn(t, "_net_write")

	server, client := net.Pipe()
	defer func() { _ = server.Close() }()
	defer func() { _ = client.Close() }()
	deadline := time.Now().Add(5 * time.Second)
	if err := server.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if err := client.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	go func() {
		writeFn(NewGoObj(client), &Stringo{Value: "net"}, &Stringo{Value: "hi\nabcd"})
	}()
	line := readFn(NewGoObj(server), &Stringo{Value: "net"}, NULL, FALSE)
	if s, ok := line.(*Stringo); !ok || s.Value != "hi" {
		t.Fatalf("net_read line = %s, want 'hi'", line.Inspect())
	}
	rest := readFn(NewGoObj(server), &Stringo{Value: "net"}, in(4), TRUE)
	if bs, ok := rest.(*Bytes); !ok || string(bs.Value) != "abcd" {
		t.Fatalf("net_read buffered bytes = %s, want 'abcd'", rest.Inspect())
	}
}
func TestDbColumnKindNormalizePrecomputesSortedFields(t *testing.T) {
	raw := `STRUCT(z INTEGER, a VARCHAR, m DOUBLE)`
	kind := parseDbColumnKind(raw)
	kind.name = raw
	kind.normalize()
	if kind.normalizedName != "STRUCT(Z INTEGER, A VARCHAR, M DOUBLE)" {
		t.Errorf("normalizedName = %q", kind.normalizedName)
	}
	if len(kind.sortedFields) != 3 || kind.sortedFields[0] != "a" || kind.sortedFields[1] != "m" || kind.sortedFields[2] != "z" {
		t.Fatalf("sortedFields = %v, want [a m z]", kind.sortedFields)
	}
	input := map[string]any{
		"z": int64(3),
		"a": "hello",
		"m": float64(1.5),
	}
	for range 2 {
		obj := createObjectFromDbInterface(input, kind)
		bs, ok := obj.(*BlueStruct)
		if !ok {
			t.Fatalf("struct conversion returned %T", obj)
		}
		want := []string{"a", "m", "z"}
		if len(bs.Fields) != len(want) {
			t.Fatalf("fields = %v, want %v", bs.Fields, want)
		}
		for i := range want {
			if bs.Fields[i] != want[i] {
				t.Fatalf("fields = %v, want %v", bs.Fields, want)
			}
		}
	}
}

func TestDbNormalizedKindNameUsedForTimeFormatting(t *testing.T) {
	ts := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	kind := dbColumnKind{base: dbColString, name: " timestamp "}
	kind.normalize()
	obj := createObjectFromDbInterface(ts, kind)
	s, ok := obj.(*Stringo)
	if !ok || s.Value != "2024-01-02 03:04:05" {
		t.Fatalf("timestamp conversion = %s, want 2024-01-02 03:04:05", obj.Inspect())
	}
}
func dbQueryTestBuiltinFn(t *testing.T, name string) BuiltinFunction {
	t.Helper()
	for _, b := range DbBuiltins {
		if b.Name == name {
			return b.Fun
		}
	}
	t.Fatalf("db builtin %q not found", name)
	return nil
}

func TestDbQueryNamedAndUnnamedRows(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("failed to close db: %v", err)
		}
	}()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("CREATE TABLE items (id INTEGER, name TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO items (id, name) VALUES (1, 'a'), (2, 'b')"); err != nil {
		t.Fatal(err)
	}
	queryFn := dbQueryTestBuiltinFn(t, "_db_query")
	emptyArgs := &List{Elements: []Object{}}

	unnamedRes := queryFn(NewGoObj(db), &Stringo{Value: "SELECT id, name FROM items ORDER BY id"}, emptyArgs, FALSE)
	unnamed, ok := unnamedRes.(*List)
	if !ok || len(unnamed.Elements) != 2 {
		t.Fatalf("unnamed db_query = %s", unnamedRes.Inspect())
	}
	firstRow, ok := unnamed.Elements[0].(*List)
	if !ok || len(firstRow.Elements) != 2 {
		t.Fatalf("first unnamed row = %s", unnamed.Elements[0].Inspect())
	}
	if id, ok := firstRow.Elements[0].(*Integer); !ok || id.Value != 1 {
		t.Errorf("first id = %s, want integer 1", firstRow.Elements[0].Inspect())
	}
	if name, ok := firstRow.Elements[1].(*Stringo); !ok || name.Value != "a" {
		t.Errorf("first name = %s, want 'a'", firstRow.Elements[1].Inspect())
	}

	namedRes := queryFn(NewGoObj(db), &Stringo{Value: "SELECT id, name FROM items ORDER BY id"}, emptyArgs, TRUE)
	named, ok := namedRes.(*List)
	if !ok || len(named.Elements) != 2 {
		t.Fatalf("named db_query = %s", namedRes.Inspect())
	}
	secondMap, ok := named.Elements[1].(*Map)
	if !ok {
		t.Fatalf("named row is %T, want *Map", named.Elements[1])
	}
	if id, ok := mapGetString(t, secondMap, "id").(*Integer); !ok || id.Value != 2 {
		t.Errorf("second id = %s, want integer 2", mapGetString(t, secondMap, "id").Inspect())
	}
	if name, ok := mapGetString(t, secondMap, "name").(*Stringo); !ok || name.Value != "b" {
		t.Errorf("second name = %s, want 'b'", mapGetString(t, secondMap, "name").Inspect())
	}
}
func psutilDirectBuiltinFn(t *testing.T, name string) BuiltinFunction {
	t.Helper()
	for _, b := range PsutilBuiltins {
		if b.Name == name {
			return b.Fun
		}
	}
	t.Fatalf("psutil builtin %q not found", name)
	return nil
}

func isNumericObject(obj Object) bool {
	switch obj.Type() {
	case INTEGER_OBJ, UINTEGER_OBJ, BIG_INTEGER_OBJ, FLOAT_OBJ, BIG_FLOAT_OBJ:
		return true
	}
	return false
}

func TestPsutilBuiltinsReturnMapsDirectly(t *testing.T) {
	memRes := psutilDirectBuiltinFn(t, "_mem_virt_info")()
	memMap, ok := memRes.(*Map)
	if !ok {
		t.Fatalf("_mem_virt_info returned %T, want *Map", memRes)
	}
	for _, key := range []string{"total", "available", "used", "usedPercent", "free"} {
		if !isNumericObject(mapGetString(t, memMap, key)) {
			t.Errorf("mem key %q is %s, want numeric", key, mapGetString(t, memMap, key).Inspect())
		}
	}

	swapMap, ok := psutilDirectBuiltinFn(t, "_mem_swap_info")().(*Map)
	if !ok {
		t.Fatal("_mem_swap_info did not return *Map")
	}
	for _, key := range []string{"total", "used", "free", "usedPercent"} {
		if !isNumericObject(mapGetString(t, swapMap, key)) {
			t.Errorf("swap key %q is %s, want numeric", key, mapGetString(t, swapMap, key).Inspect())
		}
	}

	hostMap, ok := psutilDirectBuiltinFn(t, "_host_info")().(*Map)
	if !ok {
		t.Fatal("_host_info did not return *Map")
	}
	if _, ok := mapGetString(t, hostMap, "hostname").(*Stringo); !ok {
		t.Errorf("hostname is not string: %s", mapGetString(t, hostMap, "hostname").Inspect())
	}

	cpuInfo, ok := psutilDirectBuiltinFn(t, "_cpu_info")().(*List)
	if !ok || len(cpuInfo.Elements) == 0 {
		t.Fatalf("_cpu_info = %s, want non-empty list", psutilDirectBuiltinFn(t, "_cpu_info")().Inspect())
	}
	firstCPU, ok := cpuInfo.Elements[0].(*Map)
	if !ok {
		t.Fatalf("cpu info entry is %T, want *Map", cpuInfo.Elements[0])
	}
	if _, ok := mapGetString(t, firstCPU, "cpu").(*Integer); !ok {
		t.Errorf("cpu.cpu = %s, want integer", mapGetString(t, firstCPU, "cpu").Inspect())
	}
	if _, ok := mapGetString(t, firstCPU, "vendorId").(*Stringo); !ok {
		t.Errorf("cpu.vendorId = %s, want string", mapGetString(t, firstCPU, "vendorId").Inspect())
	}

	timeInfo, ok := psutilDirectBuiltinFn(t, "_cpu_time_info")().(*List)
	if !ok || len(timeInfo.Elements) == 0 {
		t.Fatal("_cpu_time_info did not return non-empty list")
	}
	firstTime, ok := timeInfo.Elements[0].(*Map)
	if !ok {
		t.Fatalf("cpu time entry is %T, want *Map", timeInfo.Elements[0])
	}
	for _, key := range []string{"user", "system", "idle", "nice", "iowait", "irq", "softirq", "steal", "guest", "guestNice"} {
		if _, ok := mapGetString(t, firstTime, key).(*Float); !ok {
			t.Errorf("cpu time %q = %s, want float", key, mapGetString(t, firstTime, key).Inspect())
		}
	}

	partitions, ok := psutilDirectBuiltinFn(t, "_disk_partitions")().(*List)
	if !ok {
		t.Fatal("_disk_partitions did not return *List")
	}
	if len(partitions.Elements) > 0 {
		firstPart, ok := partitions.Elements[0].(*Map)
		if !ok {
			t.Fatalf("partition entry is %T, want *Map", partitions.Elements[0])
		}
		if _, ok := mapGetString(t, firstPart, "device").(*Stringo); !ok {
			t.Errorf("partition device = %s, want string", mapGetString(t, firstPart, "device").Inspect())
		}
	}

	dict := psutilDirectBuiltinFn(t, "_disk_io_info")().(*Map)
	if dict.Pairs.Len() > 0 {
		mp, _ := dict.Pairs.Get(dict.Pairs.Keys[0])
		if _, ok := mp.Value.(*Map); !ok {
			t.Errorf("disk io value is %T, want *Map", mp.Value)
		}
	}
	usage, ok := psutilDirectBuiltinFn(t, "_disk_usage")(&Stringo{Value: "."}).(*Map)
	if !ok {
		t.Fatal("_disk_usage did not return *Map")
	}
	if _, ok := mapGetString(t, usage, "path").(*Stringo); !ok {
		t.Errorf("disk usage path = %s, want string", mapGetString(t, usage, "path").Inspect())
	}
}
