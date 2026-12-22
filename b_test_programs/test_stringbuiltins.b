val hello = "HELLO";
val x = "     #{hello}     ";

println(len(x));
val centered_hello = hello.center(15);
println(centered_hello);
println(len(centered_hello));
assert(len(x) == len(centered_hello));
assert(x == centered_hello);

val y = "*****#{hello}*****";
val centered_with_stars_hello = hello.center(15, "*");
assert(len(y) == len(centered_with_stars_hello));
assert(y == centered_with_stars_hello);

val z = "12312#{hello}12312";
val centered_with_123_hello = hello.center(15, "123");
assert(len(z) == len(centered_with_123_hello));
assert(z == centered_with_123_hello);

val right_justified = "     HELLO";
assert(hello.rjust(10) == right_justified);
val left_justified = "HELLO     ";
assert(hello.ljust(10) == left_justified);

val right_justified1 = "12312HELLO";
assert(hello.rjust(10, pad="123") == right_justified1);
val left_justified1 = "HELLO12312";
assert(hello.ljust(10, "123") == left_justified1);

val padded_lr_hello = " #{hello} ";
assert(padded_lr_hello.rstrip() == " #{hello}");
assert(padded_lr_hello.lstrip() == "#{hello} ");

val hello2 = hello;
assert(hello2.reverse() == "OLLEH");
println("hello = #{hello}, hello2 = #{hello2}")
assert(hello.to_title() == "Hello");
assert("hello-world".to_camel() == "helloWorld");
assert("Hello-World".to_snake() == "hello_world");
assert("Hello World".to_kebab() == "hello-world");


val example_string_to_match = "Some odd string with another woRd";
val regex_to_use = ".*\\swoRd$";
assert(example_string_to_match.matches(regex_to_use));
val example_string_to_not_match = "Some odd string with anotherwoRd";
assert(!example_string_to_not_match.matches(regex_to_use));


val input_for_regex_split = "90 Hello";
val re_for_split = r/\d\d\s/;
val result_for_re_split = input_for_regex_split.split(re_for_split);
println(result_for_re_split)
assert(result_for_re_split == ['', "Hello"])