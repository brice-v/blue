val insensitive = r/abc/i;
assert("ABC".matches(insensitive));
assert("aBc".matches(insensitive));
assert(insensitive.type() == Type.REGEX);
val re_i = re("abc", "i");
val re_g = re("abc", "g");
assert("abc".matches(re_i));
assert("abc".matches(re_g));

val multiline = r/^foo$/m;
assert(multiline.matches("foo"));
assert(multiline.matches("bar\nfoo\nbaz"));
assert(!r/^foo$/ .matches("bar\nfoo\nbaz"));

val classified = match "hello123" {
    r/^[a-z]+$/ => { "letters" },
    r/[0-9]+/ => { "digits" },
    _ => { "none" }
};
assert(classified == "digits");

val insensitive_match = match "HELLO" {
    r/^hello$/i => { "yes" },
    _ => { "no" }
};
assert(insensitive_match == "yes");

val no_match = match "hello" {
    r/^[0-9]+$/ => { "digits" },
    r/^world$/ => { "world" },
    _ => { "none" }
};
assert(no_match == "none");

assert(match "abc" {
    r/b/ => { "substring" },
    _ => { "no" }
} == "substring");

assert(match ["abc"] {
    [r/b/] => { "nested list" },
    _ => { "no" }
} == "nested list");

assert(match ({x: "abc"}) {
    {x: r/b/} => { "nested map" },
    _ => { "no" }
} == "nested map");

var naughty = "";
try {
    re("abc", "z");
} catch (e) {
    naughty = e;
}
assert(naughty == "`re` error: invalid regex flag 'z'");

val groups_re = r/([a-z]+)([0-9]+)/;
assert(find_groups("abc123", groups_re) == ["abc123", "abc", "123"]);
assert(find_groups("abc", groups_re) == null);
assert(find_all_groups("a1 b2", r/([a-z])([0-9])/) == [["a1", "a", "1"], ["b2", "b", "2"]]);
assert(find_index("abc123", r/[0-9]+/) == [3, 6]);
assert(find_all_index("a1b22", r/[0-9]+/) == [[1, 2], [3, 5]]);
assert(num_subexp(r/(a)(b)/) == 2);
assert(subexp_names(r/(?P<word>[a-z]+)/) == ["", "word"]);
assert(quote_regex("a.b") == "a\\.b");
assert(replace_regex_literal("a1b2", r/[0-9]/, "$1") == "a$1b$1");
