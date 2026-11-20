import net

fun something(parent_pid) {
    println("Spawning Listener...");
    val c = net.listen(transport="udp", addr="127.0.0.1");
    println("c = #{c}");
    parent_pid.send("ready");
    var x = c.read();
    println("x = #{x}");
    parent_pid.send(true);
}

val parent_pid = self();

val child_pid = spawn(something, [parent_pid]);

println("parent_pid = #{parent_pid}, child_pid = #{child_pid}");

import time
val ready = parent_pid.recv()
assert(ready == "ready");

# fail quickly if the udp listener never comes up.
var connected = false;
for (var i = 0; i < 100; i += 1) {
    try {
        val connection = net.connect(transport="udp", addr="127.0.0.1");
        try {
            connection.write("SOMETHING!!!!");
        } catch (e) {
            println("error: #{e}");
            break;
        }
        connected = true;
        break;
    } catch (e) {
        time.sleep(100);
        continue;
    }
}
assert(connected, "net.connect to the spawned udp listener never succeeded within 100 attempts");

val x = parent_pid.recv()
assert(x, "expected the spawned udp listener to report it read the message");
println("DONE");

assert(true);
