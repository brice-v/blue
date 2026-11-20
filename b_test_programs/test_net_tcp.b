import net

fun something(parent_pid) {
    println("Spawning Listener...");
    val l = net.listen(addr="127.0.0.1");
    println("l = #{l}");
    parent_pid.send("ready");

    var c = l.accept();
    println("c = #{c}");
    println("c.inspect() = #{net.inspect(c)}");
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

# fail quickly if the listener never accepts.
var connected = false;
for (var i = 0; i < 100; i += 1) {
    try {
        val connection = net.connect(addr="127.0.0.1");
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
assert(connected, "net.connect to the spawned tcp listener never succeeded within 100 attempts");

val x = parent_pid.recv()
assert(x, "expected the spawned tcp listener to report it read the message");
println("DONE");

assert(true);
