val original = ['a', 'n', 1, 0x01, {'abc': 123}, {4, 5, 6}, [90]];
val original_reversed = original.reverse();
assert(original_reversed == [[90], {4, 5, 6}, {'abc': 123}, 0x01, 1, 'n', 'a']);
assert(original == ['a', 'n', 1, 0x01, {'abc': 123}, {4, 5, 6}, [90]]);

val list_to_reverse = ['a', 'b', 'c'];
val same_list = list_to_reverse.reversed();
assert(same_list == ['c', 'b', 'a']);
assert(list_to_reverse == ['c', 'b', 'a']);

val original_string = "abc";
assert(original_string.reverse() == "cba");
assert(original_string == "abc");
assert(original_string.reversed() == "cba");
assert(original_string == "abc");

val map_orig = {'b': 2, 'a': 1};
val map_copy = map_orig.reverse();
assert(map_copy.keys() == ['a', 'b']);
assert(map_orig.keys() == ['b', 'a']);
var map_mut = {'b': 2, 'a': 1};
val map_same = map_mut.reversed();
assert(map_same == map_mut);
assert(map_mut.keys() == ['a', 'b']);

val set_orig = {1, 2, 3};
val set_copy = set_orig.reverse();
assert(to_list(set_copy) == [3, 2, 1]);
assert(to_list(set_orig) == [1, 2, 3]);
var set_mut = {1, 2, 3};
val set_same = set_mut.reversed();
assert(set_same == set_mut);
assert(to_list(set_mut) == [3, 2, 1]);

val st_orig = @{a: 1, b: 2};
val st_copy = st_orig.reverse();
assert("#{st_copy}" == "@{b: 2, a: 1}");
assert("#{st_orig}" == "@{a: 1, b: 2}");
var st_mut = @{a: 1, b: 2};
val st_same = st_mut.reversed();
assert(st_same == st_mut);
assert("#{st_mut}" == "@{b: 2, a: 1}");
assert(st_mut.a == 1);

var nested = [[1, 2], [3, 4]];
var nested_copy = nested.reverse();
assert(nested_copy == [[3, 4], [1, 2]]);
assert(nested == [[1, 2], [3, 4]]);
nested_copy[0][0] = 99;
assert(nested == [[1, 2], [3, 4]]);
