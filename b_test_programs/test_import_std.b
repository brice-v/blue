import http
import time

fun fact_handler() {
    '{"fact": "blue tests should not need the internet", "length": 37}'
}

http.handle("/fact", fact_handler, method="GET");

fun run_server() {
    http.serve("localhost:3101");
}

val server_pid = spawn(run_server, []);
println("server_pid = #{server_pid}");

# Bounded wait: if the server never starts, fail instead of hanging.
var server_up = false;
for (var i = 0; i < 30; i += 1) {
    time.sleep(500);
    try {
        http.get("http://localhost:3101/fact");
        server_up = true;
        break;
    } catch (ignored) {
        continue;
    }
}
assert(server_up, "local http server on localhost:3101 never came up within 30 attempts");

val url = "http://localhost:3101/fact";
val res = http.get(url);

println("url='#{url}', res=`#{res}`");

assert(res != "");

try {
    http.get(1);
    assert(false);
} catch (e) {
    println("#{e}");
    assert(true);
}

http.shutdown_server();
