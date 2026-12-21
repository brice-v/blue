import math

assert(math.exp(0.0) == 1.0);
assert(math.exp(1.0) > 2.7);
assert(math.exp(1.0) < 2.8);

assert(math.exp2(0.0) == 1.0);
assert(math.exp2(3.0) == 8.0);

assert(math.expm1(0.0) == 0.0);
assert(math.expm1(1.0) > 1.7);
assert(math.expm1(1.0) < 1.8);

assert(math.fmod(9.5, 3.0) == 0.5);

assert(math.pow(2.0, 8.0) == 256.0);
assert(math.pow(3.0, 2.0) == 9.0);
assert(math.pow(10.0, 0.0) == 1.0);

assert(math.signum(-5.0) == -1.0);
assert(math.signum(5.0) == 1.0);
assert(math.signum(0.0) == 0.0);

var seeded = math.seed(42);
assert(seeded == true);

var g1 = math.gauss(0.0, 1.0);
var g2 = math.gauss(2.5, 0.5);
println("gauss values:", g1, g2);

var items = [10, 20, 30];
var weights = [1.0, 1.0, 1.0];
var chosen = math.weighted_choice(items, weights);
println("weighted choice:", chosen);

assert(math.max(2, 5) == 5);
assert(math.max(2.0, 5) == 5.0);
assert(math.max(2, 5.0) == 5.0);
assert(math.min(2, 5) == 2);
assert(math.min(2.5, 1.5) == 1.5);
assert(math.abs(-7) == 7);
assert(math.abs(-2.5) == 2.5);
assert(math.sqrt(81) == 9.0);
assert(math.sqrt(2.25) == 1.5);
assert(math.sum([1, 2, 3, 4]) == 10);
assert(math.sum([1.5, 2.0]) == 3.5);
assert(math.sum([0u1, 0u2]) == 0u3);

val big = 2 ** 100;
assert(math.max(big, 5) == big);
assert(math.abs(-big) == big);
assert(math.sum([big, 1]) == big + 1);
