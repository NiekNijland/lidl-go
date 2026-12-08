package lidl_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	lidl "github.com/NiekNijland/lidl-go"
)

func TestCanonicalJSONIsUnescapedTwoSpaceIndentedAndNewlineTerminated(t *testing.T) {
	t.Parallel()

	type sample struct {
		Text   string       `json:"text"`
		Number *lidl.Number `json:"number"`
		List   []int        `json:"list"`
		Empty  []string     `json:"empty"`
		Null   *string      `json:"null"`
	}

	number := lidl.Number("100.0")
	encoded, err := lidl.CanonicalJSON(sample{Text: "<a href=\"x\">&/ \u2028\u2029 \u00e9 \U0001F600</a>", Number: &number, List: []int{1, 2}, Empty: []string{}})

	mustNoError(t, err)

	want := "{\n  \"text\": \"<a href=\\\"x\\\">&/ \u2028\u2029 \u00e9 \U0001F600</a>\",\n  \"number\": 100.0,\n  \"list\": [\n    1,\n    2\n  ],\n  \"empty\": [],\n  \"null\": null\n}\n"
	equal(t, string(encoded), want)
}

func TestCanonicalJSONKeepsEscapedBackslashesBeforeU2028(t *testing.T) {
	t.Parallel()

	encoded, err := lidl.CanonicalJSON(map[string]string{"a": `\u2028`, "b": "x\\", "c": "\\\u2028", "d": `\\u2029`})

	mustNoError(t, err)

	want := "{\n  \"a\": \"\\\\u2028\",\n  \"b\": \"x\\\\\",\n  \"c\": \"\\\\\u2028\",\n  \"d\": \"\\\\\\\\u2029\"\n}\n"
	equal(t, string(encoded), want)

	var decoded map[string]string
	mustNoError(t, json.Unmarshal(encoded, &decoded))
	equal(t, decoded["c"], "\\\u2028")
	equal(t, decoded["a"], `\u2028`)
}

func TestUnescapeLineSeparatorsHandlesEdges(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		``:                    ``,
		`\`:                   `\`,
		`\u202`:               `\u202`,
		`\u2028`:              "\u2028",
		`\u2029x`:             "\u2029x",
		`\\u2028`:             `\\u2028`,
		`\\\u2028`:            "\\\\\u2028",
		`\u2027`:              `\u2027`,
		`\n\u2028\t`:          "\\n\u2028\\t",
		`plain`:               `plain`,
		`\"\u2028\"`:          "\\\"\u2028\\\"",
		`\u2028\u2029`:        "\u2028\u2029",
		`trailing backslash\`: `trailing backslash\`,
	}

	for input, want := range cases {
		if got := string(lidl.UnescapeLineSeparators([]byte(input))); got != want {
			t.Fatalf("UnescapeLineSeparators(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCanonicalJSONFailsForUnsupportedValues(t *testing.T) {
	t.Parallel()

	_, err := lidl.CanonicalJSON(make(chan int))

	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestNumberKeepsTheLiteralAndParses(t *testing.T) {
	t.Parallel()

	number := lidl.Number("3.90")

	value, err := number.Float64()
	mustNoError(t, err)
	equal(t, value, 3.9)
	equal(t, number.String(), "3.90")

	whole, err := lidl.Number("42").Int64()
	mustNoError(t, err)
	equal(t, whole, int64(42))

	if _, err = number.Int64(); err == nil {
		t.Fatal("3.90 is not a whole number")
	}

	if _, err = lidl.Number("abc").Float64(); err == nil {
		t.Fatal("abc is not a number")
	}

	encoded, err := json.Marshal(number)
	mustNoError(t, err)
	equal(t, string(encoded), "3.90")

	for _, bad := range []lidl.Number{"", "abc", "1,5", "NaN", "0x10", "+1", " 1"} {
		if _, err := json.Marshal(bad); err == nil {
			t.Fatalf("Marshal(%q) must fail", string(bad))
		}
	}
}

func TestNumberLiteralsRoundTripThroughTheFixtures(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"flyer-hah-wk50-2026.json", "stores-nearby.json", "stores-total.json", "store-single-NL00135.json", "pdok-postcode-1012JS.json"} {
		fixture := readFixture(t, name)

		var buffer bytes.Buffer
		mustNoError(t, json.Indent(&buffer, []byte(fixture), "", "  "))

		decoded, err := lidl.ParseJSONValue(fixture)
		mustNoError(t, err)
		equal(t, decoded != nil, true)
		equal(t, strings.Contains(fixture, "\u2028"), strings.Contains(buffer.String(), "\u2028"))
	}
}
