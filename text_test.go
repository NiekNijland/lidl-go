package lidl_test

import (
	"strings"
	"testing"
	"time"

	lidl "github.com/NiekNijland/lidl-go"
)

func TestCentsRoundsHalfAwayFromZeroAndRejectsBadValues(t *testing.T) {
	t.Parallel()

	good := []struct {
		name  string
		value any
		want  int
	}{
		{"float", lidl.Number("1.99"), 199},
		{"whole", int64(2), 200},
		{"zero", int64(0), 0},
		{"half cent rounds up", lidl.Number("0.005"), 1},
		{"binary noise stays", lidl.Number("1.005"), 100},
		{"numeric string", "3.50", 350},
		{"integer string", "7", 700},
		{"exponent", lidl.Number("1.5e1"), 1500},
	}

	for _, test := range good {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			value := test.value
			if number, ok := value.(lidl.Number); ok {
				decoded, err := lidl.ParseJSONValue(string(number))
				mustNoError(t, err)

				value = decoded
			}

			got, ok := lidl.Cents(value)
			equal(t, ok, true)
			equal(t, got, test.want)
		})
	}

	for _, value := range []any{nil, true, "abc", "-1", "1,5", " 1", "", lidl.Number("-0.01"), lidl.Number("1e13"), []any{}, "1e3", 1.99} {
		if number, isNumber := value.(lidl.Number); isNumber {
			decoded, err := lidl.ParseJSONValue(string(number))
			mustNoError(t, err)

			value = decoded
		}

		if _, ok := lidl.Cents(value); ok {
			t.Fatalf("expected %v to be rejected", value)
		}
	}
}

func TestCleanTextStripsTagsDecodesEntitiesAndCollapsesWhitespace(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"<p>Hello</p><p>world</p>":                      "Hello world",
		"  a \n\t b c d  ":                              "a b c d",
		"Fish &amp; chips":                              "Fish & chips",
		"pi&ntilde;ata &lt;3 &quot;x&quot; &#39;y&#39;": "piñata <3 \"x\" 'y'",
		"&#x41;&#66;&#X43;":                             "ABC",
		"a<br/>b":                                       "a b",
		"x<!-- c -->y":                                  "x y",
		"bad \xff byte":                                 "bad ? byte",
		"&amp;amp;":                                     "&amp;",
		"1 < 2 and 3 > 2":                               "1 2",
		"&nbsp;x&nbsp;":                                 "x",
		"tab\x0bvertical":                               "tab vertical",
	}

	for input, want := range cases {
		got := lidl.CleanText(input)
		if got == nil || *got != want {
			t.Fatalf("CleanText(%q) = %v, want %q", input, got, want)
		}
	}

	for _, empty := range []string{"", "   ", "<br>", "<p> </p>", "&nbsp;", "\x00"} {
		if got := lidl.CleanText(empty); got != nil {
			t.Fatalf("CleanText(%q) = %q, want nil", empty, *got)
		}
	}
}

func TestEntityDecodingFollowsTheHTML5RulesOfTheReference(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"&amp;":                             "&",
		"&AMP;":                             "&",
		"&notanentity;":                     "&notanentity;",
		"&amp":                              "&amp",
		"&unknown;":                         "&unknown;",
		"&#0;":                              "&#0;",
		"&#1;":                              "&#1;",
		"&#x0;":                             "&#x0;",
		"&#9;&#10;&#12;&#13;":               "\t\n\f&#13;",
		"&#11;":                             "&#11;",
		"&#128;":                            "&#128;",
		"&#160;":                            " ",
		"&#xD800;":                          "&#xD800;",
		"&#xE000;":                          "",
		"&#xFFFE;":                          "&#xFFFE;",
		"&#xFDD0;":                          "&#xFDD0;",
		"&#x1F600;":                         "\U0001F600",
		"&#x110000;":                        "&#x110000;",
		"&#;":                               "&#;",
		"&#x;":                              "&#x;",
		"&#+65;":                            "&#+65;",
		"&#-65;":                            "&#-65;",
		"&#99999999999;":                    "&#99999999999;",
		"&;":                                "&;",
		"&a b;":                             "&a b;",
		"a & b":                             "a & b",
		"&" + strings.Repeat("a", 40) + ";": "&" + strings.Repeat("a", 40) + ";",
		"&lt;&gt;":                          "<>",
		"&hellip;":                          "…",
		"&&amp;":                            "&&",
	}

	for input, want := range cases {
		if got := lidl.DecodeEntities(input); got != want {
			t.Fatalf("DecodeEntities(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestPercentFindsTheFirstPercentage(t *testing.T) {
	t.Parallel()

	cases := map[string]int{"-35%": 35, "save 20 %": 20, "1% and 2%": 1, "100%": 100, "a 7%b": 7}

	for input, want := range cases {
		got, ok := lidl.Percent(input)
		equal(t, ok, true)
		equal(t, got, want)
	}

	for _, input := range []string{"", "no percent", "% 5", "1234%x", "5 %"[:1]} {
		if _, ok := lidl.Percent(input); ok && input != "1234%x" {
			t.Fatalf("expected no percentage in %q", input)
		}
	}

	got, ok := lidl.Percent("1234%x")
	equal(t, ok, true)
	equal(t, got, 234)
}

func TestFormatCoordinate(t *testing.T) {
	t.Parallel()

	cases := map[float64]string{
		52.35791:       "52.35791",
		4.9:            "4.9",
		52:             "52",
		-0.0000001:     "0",
		0:              "0",
		-3.5:           "-3.5",
		52.1234567:     "52.123457",
		1.0000004:      "1",
		-122.419416789: "-122.419417",
	}

	for input, want := range cases {
		if got := lidl.FormatCoordinate(input); got != want {
			t.Fatalf("FormatCoordinate(%v) = %q, want %q", input, got, want)
		}
	}
}

func TestPercentEncodeIsRFC3986(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"abcXYZ019-._~": "abcXYZ019-._~",
		"a b":           "a%20b",
		"52.1,4.9:5":    "52.1%2C4.9%3A5",
		"é":             "%C3%A9",
		"a+b&c=d":       "a%2Bb%26c%3Dd",
		"type:postcode": "type%3Apostcode",
	}

	for input, want := range cases {
		if got := lidl.PercentEncode(input); got != want {
			t.Fatalf("PercentEncode(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestAmsterdamDateFollowsTheEuDaylightSavingRule(t *testing.T) {
	t.Parallel()

	location, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Skipf("no time zone database: %v", err)
	}

	instants := []time.Time{
		time.Date(2026, time.March, 29, 0, 59, 59, 0, time.UTC),
		time.Date(2026, time.March, 29, 1, 0, 0, 0, time.UTC),
		time.Date(2026, time.October, 25, 0, 59, 59, 0, time.UTC),
		time.Date(2026, time.October, 25, 1, 0, 0, 0, time.UTC),
		time.Date(2026, time.March, 28, 22, 30, 0, 0, time.UTC),
		time.Date(2026, time.June, 30, 22, 0, 0, 0, time.UTC),
		time.Date(2026, time.June, 30, 21, 59, 59, 0, time.UTC),
		time.Date(2026, time.December, 31, 23, 0, 0, 0, time.UTC),
		time.Date(2026, time.December, 31, 22, 59, 59, 0, time.UTC),
		time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2024, time.February, 29, 23, 30, 0, 0, time.UTC),
		time.Date(2027, time.March, 28, 0, 59, 0, 0, time.UTC),
		time.Date(2027, time.March, 28, 1, 0, 0, 0, time.UTC),
		time.Date(2027, time.October, 31, 0, 59, 0, 0, time.UTC),
		time.Date(2027, time.October, 31, 1, 0, 0, 0, time.UTC),
		time.Date(2026, time.December, 7, 12, 0, 0, 0, time.FixedZone("x", -8*3600)),
	}

	for instant := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC); instant.Year() < 2031; instant = instant.Add(37 * time.Minute) {
		instants = append(instants, instant)
	}

	for _, instant := range instants {
		got := lidl.AmsterdamDay(instant)
		wantYear, wantMonth, wantDay := instant.In(location).Date()
		want := time.Date(wantYear, wantMonth, wantDay, 0, 0, 0, 0, time.UTC)

		if !got.Equal(want) {
			t.Fatalf("%s: got %s, want %s", instant, got.Format(time.DateOnly), want.Format(time.DateOnly))
		}
	}
}

func TestWeekSlugPadsWeeksBelowTen(t *testing.T) {
	t.Parallel()

	equal(t, lidl.WeekSlug(9, 2027, true), "hah-wk09-2027")
	equal(t, lidl.WeekSlug(9, 2027, false), "hah-wk9-2027")
	equal(t, lidl.WeekSlug(10, 2027, true), "hah-wk10-2027")
	equal(t, lidl.WeekSlug(53, 2026, true), "hah-wk53-2026")
	equal(t, lidl.WeekSlug(1, 2027, false), "hah-wk1-2027")
}
