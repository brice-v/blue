package object

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"unsafe"
)

type netConnReader struct {
	mu sync.Mutex
	r  *bufio.Reader
}

var netReaders = struct {
	sync.Mutex
	m map[net.Conn]*netConnReader
}{m: make(map[net.Conn]*netConnReader)}

func netReaderFor(conn net.Conn) *netConnReader {
	netReaders.Lock()
	defer netReaders.Unlock()
	r := netReaders.m[conn]
	if r == nil {
		r = &netConnReader{r: bufio.NewReader(conn)}
		netReaders.m[conn] = r
	}
	return r
}

func removeNetReader(conn net.Conn) {
	netReaders.Lock()
	delete(netReaders.m, conn)
	netReaders.Unlock()
}

func readNetBytes(r *bufio.Reader, buf []byte) (int, error) {
	n := r.Buffered()
	if n == 0 {
		return r.Read(buf)
	}
	if n > len(buf) {
		n = len(buf)
	}
	read, _ := r.Read(buf[:n])
	if read == len(buf) {
		return read, nil
	}
	rest, err := r.Read(buf[read:])
	return read + rest, err
}

func stringBytesNoCopy(s string) []byte {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Slice(unsafe.StringData(s), len(s))
}

func writeNetWithEnd(conn net.Conn, payload []byte, appendByte byte) Object {
	var end [1]byte
	end[0] = appendByte
	if len(payload) == 0 {
		n, err := conn.Write(end[:])
		if err != nil {
			return newError("`net_write` error: %s", err.Error())
		}
		if n != 1 {
			return newError("`net_write` error: did not write the entire length got=%d, want=%d", n, 1)
		}
		return NULL
	}
	want := len(payload) + 1
	bufs := net.Buffers{payload, end[:]}
	n, err := bufs.WriteTo(conn)
	if err != nil {
		return newError("`net_write` error: %s", err.Error())
	}
	if n != int64(want) {
		return newError("`net_write` error: did not write the entire length got=%d, want=%d", n, want)
	}
	return NULL
}

func writeNetValue(conn net.Conn, value Object, appendByte byte, hasAppendByte bool) Object {
	if hasAppendByte {
		if s, ok := value.(*Stringo); ok {
			return writeNetWithEnd(conn, stringBytesNoCopy(s.Value), appendByte)
		}
		return writeNetWithEnd(conn, value.(*Bytes).Value, appendByte)
	}
	if s, ok := value.(*Stringo); ok {
		n, err := conn.Write(stringBytesNoCopy(s.Value))
		if err != nil {
			return newError("`net_write` error: %s", err.Error())
		}
		if n != len(s.Value) {
			return newError("`net_write` error: did not write the entire length got=%d, want=%d", n, len(s.Value))
		}
		return NULL
	}
	bs := value.(*Bytes).Value
	n, err := conn.Write(bs)
	if err != nil {
		return newError("`net_write` error: %s", err.Error())
	}
	if n != len(bs) {
		return newError("`net_write` error: did not write the entire length got=%d, want=%d", n, len(bs))
	}
	return NULL
}

var NetBuiltins = []*Builtin{
	{
		Name: "_connect",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("connect", len(args), 3, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("connect", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("connect", 2, STRING_OBJ, args[1].Type())
			}
			if args[2].Type() != STRING_OBJ {
				return newPositionalTypeError("connect", 3, STRING_OBJ, args[2].Type())
			}
			transport := strings.ToLower(args[0].(*Stringo).Value)
			addr := args[1].(*Stringo).Value
			port := args[2].(*Stringo).Value
			addrStr := net.JoinHostPort(addr, port)
			conn, err := net.Dial(transport, addrStr)
			if err != nil {
				return newError("`connect` error: %s", err.Error())
			}
			return CreateBasicMapObjectForGoObj("net", NewGoObj(conn))
		},
		help: helpStrArgs{
			explanation: "`connect` connects to the given transport://addr:port",
			signature:   "connect(transport: str('tcp'|'tcp4'|'tcp6'|'udp'|'udp4'|'udp6'|'ip'|'ip4'|'ip6'|'unix'|'unixgram'|'unixpacket')='tcp',\n\t\taddr: str='localhost', port: str='18650') -> {t: 'net', v: GoObj[net.Conn]}",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "connect() => {t: 'net', v: GoObj[net.Conn]}",
		},
	},
	{
		Name: "_listen",
		Fun: func(args ...Object) Object {
			if len(args) != 3 {
				return newInvalidArgCountError("listen", len(args), 3, "")
			}
			if args[0].Type() != STRING_OBJ {
				return newPositionalTypeError("listen", 1, STRING_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("listen", 2, STRING_OBJ, args[1].Type())
			}
			if args[2].Type() != STRING_OBJ {
				return newPositionalTypeError("listen", 3, STRING_OBJ, args[2].Type())
			}
			transport := strings.ToLower(args[0].(*Stringo).Value)
			addr := args[1].(*Stringo).Value
			port := args[2].(*Stringo).Value
			addrStr := net.JoinHostPort(addr, port)
			if strings.Contains(transport, "udp") {
				s, err := net.ResolveUDPAddr(transport, addrStr)
				if err != nil {
					return newError("`listen` udp error: %s", err.Error())
				}
				l, err := net.ListenUDP(transport, s)
				if err != nil {
					return newError("`listen` udp error: %s", err.Error())
				}
				return CreateBasicMapObjectForGoObj("net/udp", NewGoObj(l))
			}
			l, err := net.Listen(transport, addrStr)
			if err != nil {
				return newError("`listen` error: %s", err.Error())
			}
			return CreateBasicMapObjectForGoObj("net/tcp", NewGoObj(l))
		},
		help: helpStrArgs{
			explanation: "`listen` listens for connections on the given transport://addr:port",
			signature:   "listen(transport: str('tcp'|'tcp4'|'tcp6'|'udp'|'udp4'|'udp6'|'ip'|'ip4'|'ip6'|'unix'|'unixgram'|'unixpacket')='tcp',\n\t\taddr: str='localhost', port: str='18650') -> {t: 'net/tcp'|'net/udp', v: GoObj[net.Listener]|GoObj[*net.UDPConn]}",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "listen() => {t: 'net/tcp', v: GoObj[net.Listener]}",
		},
	},
	{
		Name: "_accept",
		Fun: func(args ...Object) Object {
			if len(args) != 1 {
				return newInvalidArgCountError("accept", len(args), 1, "")
			}
			if args[0].Type() != GO_OBJ {
				return newPositionalTypeError("accept", 1, GO_OBJ, args[0].Type())
			}
			l, ok := args[0].(*GoObj[net.Listener])
			if !ok {
				return newPositionalTypeErrorForGoObj("accept", 1, "net.Listener", args[0])
			}
			conn, err := l.Value.Accept()
			if err != nil {
				return newError("`accept` error: %s", err.Error())
			}
			return CreateBasicMapObjectForGoObj("net", NewGoObj(conn))
		},
		help: helpStrArgs{
			explanation: "`accept` accepts connections on the given listener",
			signature:   "accept(l: {t: 'net/tcp', v: GoObj[net.Listener]}) -> {t: 'net', v: GoObj[net.Conn]}",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "accept(l) => {t: 'net', v: GoObj[net.Conn]}",
		},
	},
	{
		Name: "_net_close",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("net_close", len(args), 2, "")
			}
			if args[0].Type() != GO_OBJ {
				return newPositionalTypeError("net_close", 1, GO_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("net_close", 2, STRING_OBJ, args[1].Type())
			}
			t := args[1].(*Stringo).Value
			switch t {
			case "net/udp":
				c, ok := args[0].(*GoObj[*net.UDPConn])
				if !ok {
					return newPositionalTypeErrorForGoObj("net_close", 1, "*net.UDPConn", args[0])
				}
				removeNetReader(c.Value)
				err := c.Value.Close()
				if err != nil {
					return newError("`net_close` error: %s", err.Error())
				}
			case "net/tcp":
				listener, ok := args[0].(*GoObj[net.Listener])
				if !ok {
					return newPositionalTypeErrorForGoObj("net_close", 1, "net.Listener", args[0])
				}
				err := listener.Value.Close()
				if err != nil {
					return newError("`net_close` error: %s", err.Error())
				}
			case "net":
				conn, ok := args[0].(*GoObj[net.Conn])
				if !ok {
					return newPositionalTypeErrorForGoObj("net_close", 1, "net.Conn", args[0])
				}
				removeNetReader(conn.Value)
				err := conn.Value.Close()
				if err != nil {
					return newError("`net_close` error: %s", err.Error())
				}
			default:
				return newError("`net_close` expects type of 'net/tcp', 'net/udp', or 'net'")
			}
			return NULL
		},
		help: helpStrArgs{
			explanation: "`net_close` closes the given connection/listener",
			signature:   "net_close(c: {t: 'net/tcp', v: GoObj[net.Listener]}|{t: 'net/udp', v: GoObj[*net.UDPConn]}|{t: 'net', v: GoObj[net.Conn]}) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "net_close(c) => null",
		},
	},
	{
		Name: "_net_read",
		Fun: func(args ...Object) Object {
			if len(args) != 4 {
				return newInvalidArgCountError("net_read", len(args), 4, "")
			}
			if args[0].Type() != GO_OBJ {
				return newPositionalTypeError("net_read", 1, GO_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("net_read", 2, STRING_OBJ, args[1].Type())
			}
			if args[2].Type() != NULL_OBJ && args[2].Type() != STRING_OBJ && args[2].Type() != INTEGER_OBJ {
				return newPositionalTypeError("net_read", 3, "NULL or STRING or INTEGER", args[2].Type())
			}
			if args[3].Type() != BOOLEAN_OBJ {
				return newPositionalTypeError("net_read", 4, BOOLEAN_OBJ, args[3].Type())
			}
			t := args[1].(*Stringo).Value
			var conn net.Conn
			if t == "net/udp" {
				c, ok := args[0].(*GoObj[*net.UDPConn])
				if !ok {
					return newPositionalTypeErrorForGoObj("net_read", 1, "*net.UDPConn", args[0])
				}
				conn = c.Value
			} else {
				c, ok := args[0].(*GoObj[net.Conn])
				if !ok {
					return newPositionalTypeErrorForGoObj("net_read", 1, "net.Conn", args[0])
				}
				conn = c.Value
			}
			if args[2].Type() == INTEGER_OBJ {
				asBytes := args[3].(*Boolean).Value
				bufLen := args[2].(*Integer).Value
				if bufLen == 0 {
					return newError("`net_read` error: len must not be 0")
				}
				buf := make([]byte, bufLen)
				r := netReaderFor(conn)
				r.mu.Lock()
				readLen, err := readNetBytes(r.r, buf)
				r.mu.Unlock()
				if err != nil {
					return newError("`net_read` error: %s", err.Error())
				}
				if readLen != int(bufLen) {
					return newError("`net_read` error: read length (%d) does not match buffer length (%d)", readLen, bufLen)
				}
				if asBytes {
					return &Bytes{Value: buf}
				} else {
					return &Stringo{Value: string(buf)}
				}
			}
			var endByte byte
			if args[2].Type() == NULL_OBJ {
				endByte = '\n'
			} else {
				endByteString := args[2].(*Stringo).Value
				if len(endByteString) != 1 {
					return newError("`net_read` error: end byte given was not length 1, got=%d", len(endByteString))
				}
				endByte = endByteString[0]
			}
			r := netReaderFor(conn)
			r.mu.Lock()
			s, err := r.r.ReadString(endByte)
			r.mu.Unlock()
			if err != nil {
				return newError("`net_read` error: %s", err.Error())
			}
			return &Stringo{Value: s[:len(s)-1]}
		},
		help: helpStrArgs{
			explanation: "`net_read` reads on the given connection to end_byte (default '\\n') or the buffer length, returning a string or bytes if as_bytes is true",
			signature:   "net_read(conn_v: GoObj[*net.UDPConn]|GoObj[net.Conn], conn_t: 'net/tcp'|'net/udp'|'net', end_byte_or_len: str|int|null=null, as_bytes: bool=false) -> str|bytes",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "net_read(c.v, c.t) => 'test'",
		},
	},
	{
		Name: "_net_write",
		Fun: func(args ...Object) Object {
			if len(args) != 3 && len(args) != 4 {
				return newInvalidArgCountError("net_write", len(args), 3, "or 4")
			}
			if args[0].Type() != GO_OBJ {
				return newPositionalTypeError("net_write", 1, GO_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("net_write", 2, STRING_OBJ, args[1].Type())
			}
			if args[2].Type() != STRING_OBJ && args[2].Type() != BYTES_OBJ {
				return newPositionalTypeError("net_write", 3, "STRING or BYTES", args[2].Type())
			}
			if len(args) == 4 && args[3].Type() != NULL_OBJ && args[3].Type() != STRING_OBJ {
				return newPositionalTypeError("net_write", 4, "NULL or STRING", args[3].Type())
			}
			t := args[1].(*Stringo).Value
			var conn net.Conn
			if t == "net/udp" {
				c, ok := args[0].(*GoObj[*net.UDPConn])
				if !ok {
					return newPositionalTypeErrorForGoObj("net_write", 1, "*net.UDPConn", args[0])
				}
				conn = c.Value
			} else {
				c, ok := args[0].(*GoObj[net.Conn])
				if !ok {
					return newPositionalTypeErrorForGoObj("net_write", 1, "net.Conn", args[0])
				}
				conn = c.Value
			}
			var appendByte byte
			hasAppendByte := false
			if len(args) == 4 && args[3].Type() == STRING_OBJ {
				endByteString := args[3].(*Stringo).Value
				if len(endByteString) != 1 {
					return newError("`net_read` error: end byte given was not length 1, got=%d", len(endByteString))
				}
				appendByte = endByteString[0]
				hasAppendByte = true
			}
			return writeNetValue(conn, args[2], appendByte, hasAppendByte)
		},
		help: helpStrArgs{
			explanation: "`net_write` writes the string/bytes on the given connection in full or to the end_byte (default null)",
			signature:   "net_write(conn_v: GoObj[*net.UDPConn]|GoObj[net.Conn], conn_t: 'net/tcp'|'net/udp'|'net', value: str|bytes, end_byte: str|null=null) -> null",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "net_write(c.v, c.t, 'test') => null",
		},
	},
	{
		Name: "_inspect",
		Fun: func(args ...Object) Object {
			if len(args) != 2 {
				return newInvalidArgCountError("inspect", len(args), 2, "")
			}
			if args[0].Type() != GO_OBJ {
				return newPositionalTypeError("inspect", 1, GO_OBJ, args[0].Type())
			}
			if args[1].Type() != STRING_OBJ {
				return newPositionalTypeError("inspect", 2, STRING_OBJ, args[1].Type())
			}
			t := args[1].(*Stringo).Value
			switch t {
			case "net/udp":
				c, ok := args[0].(*GoObj[*net.UDPConn])
				if !ok {
					return newPositionalTypeErrorForGoObj("inspect", 1, "*net.UDPConn", args[0])
				}
				m := NewMapWithSize(4)
				m.SetStrKey("remote_addr", &Stringo{Value: c.Value.RemoteAddr().String()})
				m.SetStrKey("local_addr", &Stringo{Value: c.Value.LocalAddr().String()})
				m.SetStrKey("remote_addr_network", &Stringo{Value: c.Value.RemoteAddr().Network()})
				m.SetStrKey("local_addr_network", &Stringo{Value: c.Value.LocalAddr().Network()})
				return m
			case "net/tcp":
				l, ok := args[0].(*GoObj[net.Listener])
				if !ok {
					return newPositionalTypeErrorForGoObj("inspect", 1, "net.Listener", args[0])
				}
				m := NewMapWithSize(2)
				m.SetStrKey("addr", &Stringo{Value: l.Value.Addr().String()})
				m.SetStrKey("addr_network", &Stringo{Value: l.Value.Addr().Network()})
				return m
			case "net":
				c, ok := args[0].(*GoObj[net.Conn])
				if !ok {
					return newPositionalTypeErrorForGoObj("inspect", 1, "net.Conn", args[0])
				}
				m := NewMapWithSize(4)
				m.SetStrKey("remote_addr", &Stringo{Value: c.Value.RemoteAddr().String()})
				m.SetStrKey("local_addr", &Stringo{Value: c.Value.LocalAddr().String()})
				m.SetStrKey("remote_addr_network", &Stringo{Value: c.Value.RemoteAddr().Network()})
				m.SetStrKey("local_addr_network", &Stringo{Value: c.Value.LocalAddr().Network()})
				return m
			default:
				return newError("`inspect` expects type of 'net/tcp', 'net/udp', or 'net'")
			}
		},
		help: helpStrArgs{
			explanation: "`inspect` returns a map of info for the given net object",
			signature:   "inspect(conn_v: GoObj[*net.UDPConn]|GoObj[net.Conn]|GoObj[net.Listener], conn_t: 'net/tcp'|'net/udp'|'net') -> map[str:str]",
			errors:      "InvalidArgCount,PositionalType,CustomError",
			example:     "inspect(c.v, c.t) => {'addr': '127.0.0.1', 'addr_network': 'tcp'}",
		},
	},
}
