package lidl_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	lidl "github.com/NiekNijland/lidl-go"
)

func FuzzCleanText(f *testing.F) {
	for _, seed := range []string{"<p>Hi &amp; bye</p>", "&#x41;&#0;&nope;", "a\xffb", "    ", "<", "&", "&#99999999999;"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, markup string) {
		got := lidl.CleanText(markup)
		if got == nil {
			return
		}

		if !utf8.ValidString(*got) {
			t.Fatalf("invalid UTF-8 output for %q", markup)
		}

		if *got == "" || strings.TrimSpace(*got) != *got || strings.Contains(*got, "  ") {
			t.Fatalf("output %q of %q is not normalised", *got, markup)
		}
	})
}

func FuzzDecodeEntities(f *testing.F) {
	for _, seed := range []string{"&amp;", "&#x110000;", "&&&;;;", "&" + strings.Repeat("a", 50) + ";"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		got := lidl.DecodeEntities(text)

		if !strings.Contains(text, "&") && got != text {
			t.Fatalf("text without ampersands changed: %q", text)
		}

		if again := lidl.DecodeEntities(got); len(again) > len(got) {
			t.Fatalf("decoding grew the text: %q", text)
		}
	})
}

func FuzzPagePieces(f *testing.F) {
	f.Add(`<title>x</title><h1>y</h1><div data-grid-data="{&quot;a&quot;:1}"></div><script type="application/ld+json">{"@type":"Product"}</script>`)
	f.Add(`<script>`)
	f.Add(`<SCRIPT >captcha</SCRIPT ><style>x`)

	f.Fuzz(func(_ *testing.T, markup string) {
		_ = lidl.GridData(markup)
		_ = lidl.JSONLDTypes(markup)
		_ = lidl.PageTitle(markup)
		_ = lidl.LooksLikeChallenge(markup)
	})
}

func FuzzUnescapeLineSeparators(f *testing.F) {
	for _, seed := range []string{` `, `\\u2029`, `\`, `abc`} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		got := lidl.UnescapeLineSeparators([]byte(text))

		if len(got) > len(text) {
			t.Fatalf("output longer than the input for %q", text)
		}
	})
}

func FuzzCents(f *testing.F) {
	for _, seed := range []string{"1.99", "0", "-1", "1e3", "99999999999999999999", "0.005"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		value, err := lidl.ParseJSONValue(text)
		if err != nil {
			value = text
		}

		if amount, ok := lidl.Cents(value); ok && amount < 0 {
			t.Fatalf("negative cents for %q", text)
		}
	})
}

func FuzzAmsterdamDate(f *testing.F) {
	f.Add(int64(0))
	f.Add(int64(1_800_000_000))
	f.Add(int64(-62_135_596_800))

	f.Fuzz(func(t *testing.T, seconds int64) {
		if seconds < -62_135_596_800 || seconds > 253_402_300_799 {
			t.Skip()
		}

		day := lidl.AmsterdamDay(timeFromUnix(seconds))

		if day.Hour() != 0 || day.Minute() != 0 || day.Year() < 0 {
			t.Fatalf("impossible date %s", day)
		}
	})
}
