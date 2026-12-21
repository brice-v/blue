package cmd

import (
	"blue/bluec"
	"blue/compiler"
	"blue/object"
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestCutModuleMember(t *testing.T) {
	cases := []struct {
		name   string
		mod    string
		member string
		wantOk bool
	}{
		{"math.rand", "math", "rand", true},
		{"./sub/mod.b.pi", "./sub/mod.b", "pi", true},
		{"nope", "", "", false},
		{".x", "", "", false},
		{"x.", "", "", false},
	}
	for _, tc := range cases {
		mod, member, ok := cutModuleMember(tc.name)
		if ok != tc.wantOk || mod != tc.mod || member != tc.member {
			t.Errorf("cutModuleMember(%q) = (%q, %q, %v), want (%q, %q, %v)", tc.name, mod, member, ok, tc.mod, tc.member, tc.wantOk)
		}
	}
}

func TestDocStringForStdModuleMember(t *testing.T) {
	docStr := getDocStringFor("math.rand")
	if strings.TrimSpace(docStr) == "" {
		t.Fatal("no documentation produced for `math.rand`")
	}
	if !strings.Contains(docStr, "`rand` returns a random float between 0 and 1") {
		t.Errorf("documentation = %q, want the rand function's own docs", docStr)
	}
}

func TestDocStringForStdModuleMemberBuiltinAlias(t *testing.T) {
	docStr := getDocStringFor("math.acos")
	if !strings.Contains(docStr, "arccosine") {
		t.Errorf("documentation = %q, want the wrapped builtin's help", docStr)
	}
}

func TestDocStringForStdModuleMemberWrapped(t *testing.T) {
	docStr := getDocStringFor("color.style")
	if !strings.Contains(docStr, "takes a text style") || !strings.Contains(docStr, "builtin__style") {
		t.Errorf("documentation = %q, want own docs plus the wrapped builtin's", docStr)
	}
}

func TestDocStringForMemberOfLocalFile(t *testing.T) {
	dir := t.TempDir()
	fpath := filepath.Join(dir, "util.b")
	source := "## utility helpers for the demo\nfun greeting(name) {\n    ## `greeting` returns a greeting for name\n    \"hello \" + name\n}\n"
	if err := os.WriteFile(fpath, []byte(source), 0o644); err != nil {
		t.Fatalf("failed to write scratch module: %v", err)
	}

	docStr := getDocStringFor(fpath + ".greeting")
	if !strings.Contains(docStr, "`greeting` returns a greeting for name") {
		t.Errorf("documentation = %q, want the local function's docs", docStr)
	}
}

func TestDocStringForLocalModuleWithoutExtension(t *testing.T) {
	dir := t.TempDir()
	fpath := filepath.Join(dir, "mod", "util.b")
	if err := os.MkdirAll(filepath.Dir(fpath), 0o755); err != nil {
		t.Fatalf("failed to make scratch dir: %v", err)
	}
	source := "## utility helpers for the demo\nfun greeting(name) {\n    ## `greeting` returns a greeting for name\n    \"hello \" + name\n}\n"
	if err := os.WriteFile(fpath, []byte(source), 0o644); err != nil {
		t.Fatalf("failed to write scratch module: %v", err)
	}

	oldWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working dir: %v", err)
	}
	if err := os.Chdir(filepath.Dir(fpath)); err != nil {
		t.Fatalf("failed to change to scratch dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWd) })

	docStr := getDocStringFor("util")
	if !strings.Contains(docStr, "MODULE `util`") || !strings.Contains(docStr, "greeting") {
		t.Errorf("`blue doc util` output = %q, want the whole module with its function listed", docStr)
	}

	docMember := getDocStringFor("util.greeting")
	if !strings.Contains(docMember, "`greeting` returns a greeting for name") {
		t.Errorf("`blue doc util.greeting` output = %q, want the function's docs", docMember)
	}
}

func TestDocStringForMemberNotFound(t *testing.T) {
	for _, name := range []string{"math.PI", "nope.nope", "1.5"} {
		if docStr := getDocStringFor(name); strings.TrimSpace(docStr) != "" {
			t.Errorf("getDocStringFor(%q) = %q, want empty", name, docStr)
		}
	}
}

func TestDocStringForStdModuleMatchesHelpOutput(t *testing.T) {
	docStr := getDocStringFor("math")
	if !strings.HasPrefix(docStr, "MODULE `math`:") {
		t.Errorf("`blue doc math` output = %q, want the module's help header", docStr)
	}
	if !strings.Contains(docStr, "PUBLIC FUNCTIONS:") {
		t.Errorf("`blue doc math` output = %q, want a public functions section", docStr)
	}
	if !strings.Contains(docStr, "rand | `rand` returns a random float between 0 and 1") {
		t.Errorf("`blue doc math` output = %q, want rand's docs in the help layout", docStr)
	}
	if !strings.Contains(docStr, "\n     |  rand() -> float") {
		t.Errorf("`blue doc math` output = %q, want continuation lines to keep the | gutter", docStr)
	}
}

func TestDocStringForStdListsAllStdModules(t *testing.T) {
	docStr := getDocStringFor("std")
	if !strings.HasPrefix(docStr, "MODULE `") {
		t.Fatalf("`blue doc std` returned %q, want the std module index rather than the ml `std` builtin", strings.Split(docStr, "\n")[0])
	}
	for _, mod := range compiler.StdModuleNames() {
		if !strings.Contains(docStr, "MODULE `"+mod+"`:") {
			t.Errorf("`blue doc std` output is missing module %q", mod)
		}
	}
}

func TestHandleDocCommandUnknownNameFails(t *testing.T) {
	if err := handleDocCommand(2, []string{"doc", "no.such_thing"}); err == nil {
		t.Error("handleDocCommand succeeded on an unknown name, want an error")
	}
	if err := handleDocCommand(1, []string{"doc"}); err == nil {
		t.Error("handleDocCommand succeeded without its argument, want an error")
	}
}

func TestDocStringForStdMatchesPerModuleDocs(t *testing.T) {
	mods := compiler.StdModuleNames()
	sort.Strings(mods)
	var want strings.Builder
	for i, mod := range mods {
		want.WriteString(getDocStringFor(mod))
		if i != len(mods)-1 {
			want.WriteByte('\n')
		}
	}
	if got := getDocStringFor("std"); got != want.String() {
		t.Fatal("getDocStringFor(\"std\") differs from concatenated per-module documentation")
	}
}

func TestParseNumLiteralFastPaths(t *testing.T) {
	cases := []struct {
		input string
		typ   object.Type
		value string
	}{
		{"123", object.INTEGER_OBJ, "123"},
		{"-456", object.INTEGER_OBJ, "-456"},
		{"0", object.INTEGER_OBJ, "0"},
		{"1_000", object.INTEGER_OBJ, "1000"},
		{"0123", object.INTEGER_OBJ, "83"},
		{"08", object.BIG_INTEGER_OBJ, "8"},
		{"0x1f", object.UINTEGER_OBJ, "31"},
		{"0o17", object.UINTEGER_OBJ, "15"},
		{"0b1010", object.UINTEGER_OBJ, "10"},
		{"0u42", object.UINTEGER_OBJ, "42"},
		{"1.5", object.FLOAT_OBJ, "1.5"},
		{"-1.5", object.FLOAT_OBJ, "-1.5"},
		{"0.10000000000000000555", object.BIG_FLOAT_OBJ, "0.10000000000000000555"},
		{"123n", object.BIG_INTEGER_OBJ, "123"},
		{"-123n", object.BIG_INTEGER_OBJ, "-123"},
		{"1.5n", object.BIG_FLOAT_OBJ, "1.5"},
		{" 42 ", object.INTEGER_OBJ, "42"},
		{"123;", object.INTEGER_OBJ, "123"},
	}
	for _, tc := range cases {
		got := parseNumLiteral(tc.input)
		errObj, isErr := got.(*object.Error)
		if isErr {
			t.Errorf("parseNumLiteral(%q) returned error: %s", tc.input, errObj.Message)
			continue
		}
		if got.Type() != tc.typ {
			t.Errorf("parseNumLiteral(%q) type = %s, want %s (got %s)", tc.input, got.Type(), tc.typ, got.Inspect())
			continue
		}
		if got.Inspect() != tc.value {
			t.Errorf("parseNumLiteral(%q) = %s, want %s", tc.input, got.Inspect(), tc.value)
		}
	}
}

func TestParseNumLiteralInvalidInputs(t *testing.T) {
	for _, input := range []string{"", "abc", "1+2", "--1", "0xZZ", "1__2"} {
		got := parseNumLiteral(input)
		errObj, ok := got.(*object.Error)
		if !ok {
			t.Errorf("parseNumLiteral(%q) = %s (%s), want error", input, got.Inspect(), got.Type())
			continue
		}
		if !strings.Contains(errObj.Message, "parse_num") {
			t.Errorf("parseNumLiteral(%q) error = %q, want parse_num message", input, errObj.Message)
		}
	}
}

func TestLoadImageIfLooksLikeExtensionlessImage(t *testing.T) {
	bc := compileForRunTest(t, `2 + 3`)
	data, err := bluec.Encode(bc, bluec.EncodeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	imagePath := filepath.Join(t.TempDir(), "image_without_extension")
	if err := os.WriteFile(imagePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	img, ok, err := loadImageIfLooksLike(imagePath)
	if err != nil {
		t.Fatalf("loadImageIfLooksLike returned error: %v", err)
	}
	if !ok || img == nil {
		t.Fatal("loadImageIfLooksLike did not recognize extensionless image")
	}
	if !bytes.Equal(img.Instructions, bc.Instructions) {
		t.Fatal("loaded image instructions differ")
	}
	if !looksLikeImage(imagePath) {
		t.Fatal("looksLikeImage disagrees with loader")
	}
	sourcePath := filepath.Join(t.TempDir(), "source.b")
	if err := os.WriteFile(sourcePath, []byte("println(1)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := loadImageIfLooksLike(sourcePath); ok || err != nil {
		t.Fatalf("source file reported as image: ok=%v err=%v", ok, err)
	}
}
