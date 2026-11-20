import http
import time

fun cookie_body_handler(ctx) {
    ctx.set_cookie({'name': 'LOCAL', 'value': 'COOKIE'});
    "<html><body>hello from the local blue http server</body></html>"
}

http.handle("/", cookie_body_handler, method="GET");

fun run_server() {
    http.serve("localhost:3102");
}

val server_pid = spawn(run_server, []);
println("server_pid = #{server_pid}");

# Bounded wait: if the server never starts, fail instead of hanging.
var server_up = false;
for (var i = 0; i < 30; i += 1) {
    time.sleep(500);
    try {
        http.get("http://localhost:3102/");
        server_up = true;
        break;
    } catch (ignored) {
        continue;
    }
}
assert(server_up, "local http server on localhost:3102 never came up within 30 attempts");

val URL = "http://localhost:3102/";
val resp = fetch(URL)
for ([k, v] in resp) {
    if (k == 'body') {
        continue;
    }
    println("#{k}=#{v}");
}
assert(resp.body != null);
assert(len(resp.body) > 10);
assert(resp.status == 200);
assert(len(resp.headers) != 0);
assert(len(resp.cookies) != 0);
assert(resp.cookies[0].name == 'LOCAL');
assert(resp.cookies[0].value == 'COOKIE');
assert(resp.proto == 'HTTP/1.1');
assert(!resp.uncompressed);
assert(resp.request == {method: 'GET', proto: 'HTTP/1.1', url: URL});

http.shutdown_server();
