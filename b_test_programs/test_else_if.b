var x = if (false) {
    assert(false);
    1
} else if (false) {
    assert(false);
    2
} else if (1 != 1) {
    assert(false);
    3
} else {
    assert(true);
    true
}

assert(x);