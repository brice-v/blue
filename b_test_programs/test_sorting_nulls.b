# Sorting with null and boolean values and null sort keys.
val ints = [3, null, 1, 2];
assert(ints.sort() == [1, 2, 3, null]);

var ints_rev = [3, null, 1, 2];
assert(ints_rev.sorted(reverse=true) == null);
assert(ints_rev == [null, 3, 2, 1]);

val users = [{name: "a", age: 2}, {name: "b", age: null}, {name: "c", age: 1}];
val by_age = users.sort(key=|u| => u.age);
assert(by_age == [{name: "c", age: 1}, {name: "a", age: 2}, {name: "b", age: null}]);

val by_age_rev = users.sort(key=|u| => u.age, reverse=true);
assert(by_age_rev == [{name: "b", age: null}, {name: "a", age: 2}, {name: "c", age: 1}]);

var users_mut = new(users);
assert(users_mut.sorted(key=[|u| => u.age, |u| => u.name]) == null);
assert(users_mut == [{name: "c", age: 1}, {name: "a", age: 2}, {name: "b", age: null}]);

val bools = [true, false, true, false];
assert(bools.sort() == [false, false, true, true]);
assert(bools.sort(reverse=true) == [true, true, false, false]);
var bools_mut = new(bools);
assert(bools_mut.sorted() == null);
assert(bools_mut == [false, false, true, true]);
val bools_rev = new(bools);
assert(bools_rev.sorted(reverse=true) == null);
assert(bools_rev == [true, true, false, false]);

val bool_nulls = [true, null, false];
assert(bool_nulls.sort() == [false, true, null]);
assert(bool_nulls.sort(reverse=true) == [null, true, false]);

val map_nulls = {2: "b", null: "n", 1: "a"};
assert(map_nulls.sort().keys() == [1, 2, null]);
assert(map_nulls.sort(reverse=true).keys() == [null, 2, 1]);
assert(map_nulls.sort(key=|k| => k).keys() == [1, 2, null]);

val set_nulls = {2, null, 1};
assert(to_list(set_nulls.sort()) == [1, 2, null]);
assert(to_list(set_nulls.sort(reverse=true)) == [null, 2, 1]);
