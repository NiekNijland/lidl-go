package jsontree_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/NiekNijland/lidl-go/internal/jsontree"
)

func parse(t *testing.T, src string) any {
	t.Helper()

	value, err := jsontree.Parse(src, jsontree.MaxDepth)
	if err != nil {
		t.Fatalf("Parse(%q): %v", src, err)
	}

	return value
}

func TestScalarsKeepTheirTypesAndLiterals(t *testing.T) {
	t.Parallel()

	cases := map[string]any{
		`null`:                nil,
		`true`:                true,
		`false`:               false,
		`0`:                   int64(0),
		`-5`:                  int64(-5),
		`9223372036854775807`: int64(9223372036854775807),
		`9223372036854775808`: jsontree.Number("9223372036854775808"),
		`3.9`:                 jsontree.Number("3.9"),
		`100.0`:               jsontree.Number("100.0"),
		`-0`:                  jsontree.Number("-0"),
		`1e3`:                 jsontree.Number("1e3"),
		`1E+3`:                jsontree.Number("1E+3"),
		`-0.5e-2`:             jsontree.Number("-0.5e-2"),
		`"text"`:              "text",
		`""`:                  "",
		`"é\n\t\"\\\/"`:       "é\n\t\"\\/",
		`"😀"`:                 "\U0001F600",
		`"\b\f\r"`:            "\b\f\r",
		"\" \"":               " ",
	}

	for src, want := range cases {
		if got := parse(t, src); got != want {
			t.Fatalf("Parse(%q) = %#v, want %#v", src, got, want)
		}
	}
}

func TestSurroundingWhitespaceIsIgnored(t *testing.T) {
	t.Parallel()

	if got := parse(t, " \t\r\n\"padded\" \n"); got != "padded" {
		t.Fatalf("got %#v", got)
	}
}

func TestObjectsKeepKeyOrderAndLaterDuplicatesWin(t *testing.T) {
	t.Parallel()

	object, ok := parse(t, `{"b":1,"a":2,"b":3,"":4,"c":{"d":[1,{"e":null}]}}`).(*jsontree.Object)
	if !ok {
		t.Fatal("expected an object")
	}

	keys := object.Keys()
	if strings.Join(keys, ",") != "b,a,,c" {
		t.Fatalf("keys %v", keys)
	}

	if object.Len() != 4 || object.Get("b") != int64(3) || object.Get("missing") != nil {
		t.Fatalf("unexpected content")
	}

	keys[0] = "changed"

	if object.Keys()[0] != "b" {
		t.Fatal("Keys must return a copy")
	}

	nested, _ := object.Get("c").(*jsontree.Object)
	list, _ := nested.Get("d").([]any)

	if len(list) != 2 {
		t.Fatalf("unexpected list %v", list)
	}
}

func TestNilObjectsAreSafe(t *testing.T) {
	t.Parallel()

	var object *jsontree.Object

	if object.Get("a") != nil || object.Len() != 0 || object.Keys() != nil {
		t.Fatal("a nil object must behave like an empty one")
	}

	built := jsontree.NewObject()
	built.Set("a", int64(1))
	built.Set("b", int64(2))
	built.Set("a", int64(3))

	if strings.Join(built.Keys(), ",") != "a,b" || built.Get("a") != int64(3) {
		t.Fatal("Set must replace in place")
	}
}

func TestEmptyContainers(t *testing.T) {
	t.Parallel()

	if list, ok := parse(t, `[]`).([]any); !ok || list == nil || len(list) != 0 {
		t.Fatal("expected an empty non-nil list")
	}

	if object, ok := parse(t, ` { } `).(*jsontree.Object); !ok || object.Len() != 0 {
		t.Fatal("expected an empty object")
	}
}

func TestInvalidDocumentsAreRejected(t *testing.T) {
	t.Parallel()

	invalid := []string{
		``, ` `, `{`, `}`, `[`, `]`, `[1,]`, `{"a":1,}`, `{"a"}`, `{"a":}`, `{a:1}`, `{'a':1}`, `[1 2]`, `{"a":1 "b":2}`,
		`truee`, `nulx`, `True`, `NaN`, `Infinity`, `-`, `-a`, `01`, `1.`, `.5`, `1e`, `1e+`, `+1`, `0x10`, `1 2`, `[] []`,
		`"unterminated`, `"bad\escape"`, `"\u12"`, `"\u12G4"`, `"\ud83d"`, `"\ude00"`, `"\ud83dA"`, `"line
break"`, "\"tab\there\"", "\"\x01\"", "\"\xff\"", `{"a":1}x`, `[1]]`, `{"a":1}}`, `"\`, `{"a":[}`,
	}

	for _, src := range invalid {
		_, err := jsontree.Parse(src, jsontree.MaxDepth)
		if err == nil {
			t.Fatalf("Parse(%q) must fail", src)
		}

		if !errors.Is(err, jsontree.ErrInvalid) {
			t.Fatalf("Parse(%q) error %v does not wrap ErrInvalid", src, err)
		}
	}
}

func TestNestingIsLimited(t *testing.T) {
	t.Parallel()

	nested := func(depth int, open, closing string) string {
		return strings.Repeat(open, depth) + strings.Repeat(closing, depth)
	}

	for _, pair := range [][2]string{{"[", "]"}, {`{"a":`, "}"}} {
		open, closing := pair[0], pair[1]
		src := func(depth int) string {
			if open == "[" {
				return nested(depth, open, closing)
			}

			return strings.Repeat(open, depth) + "1" + strings.Repeat(closing, depth)
		}

		if _, err := jsontree.Parse(src(jsontree.MaxDepth), jsontree.MaxDepth); err != nil {
			t.Fatalf("depth %d must parse: %v", jsontree.MaxDepth, err)
		}

		if _, err := jsontree.Parse(src(jsontree.MaxDepth+1), jsontree.MaxDepth); err == nil {
			t.Fatalf("depth %d must fail", jsontree.MaxDepth+1)
		}
	}

	if _, err := jsontree.Parse("[[1]]", 1); err == nil {
		t.Fatal("custom depth must apply")
	}
}

func TestInvalidUTF8InStringsIsRejectedAndValidKept(t *testing.T) {
	t.Parallel()

	if _, err := jsontree.Parse("\"a\xc3\x28\"", jsontree.MaxDepth); err == nil {
		t.Fatal("invalid UTF-8 must fail")
	}

	if got := parse(t, "\"café \U0001F600\""); got != "café \U0001F600" {
		t.Fatalf("got %q", got)
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{`{"a":[1,2.5,"x",null,true]}`, `[]`, `"😀"`, `-0.0e+10`, `{"a":`, "\x00"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, src string) {
		value, err := jsontree.Parse(src, jsontree.MaxDepth)
		if err != nil {
			if !errors.Is(err, jsontree.ErrInvalid) {
				t.Fatalf("unexpected error type %v", err)
			}

			return
		}

		_ = value
	})
}
