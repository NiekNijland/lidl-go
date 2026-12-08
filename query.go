package lidl

import (
	"strconv"
	"strings"
)

type queryParam struct {
	key   string
	value string
}

// buildQuery joins parameters in the given order with RFC 3986 percent-encoding.
func buildQuery(params ...queryParam) string {
	parts := make([]string, 0, len(params))

	for _, param := range params {
		parts = append(parts, percentEncode(param.key)+"="+percentEncode(param.value))
	}

	return strings.Join(parts, "&")
}

const unreservedExtra = "-._~"

func percentEncode(value string) string {
	const hexDigits = "0123456789ABCDEF"

	var out strings.Builder

	for index := range len(value) {
		char := value[index]

		if isUnreserved(char) {
			out.WriteByte(char)

			continue
		}

		out.WriteByte('%')
		out.WriteByte(hexDigits[char>>4])
		out.WriteByte(hexDigits[char&0x0F])
	}

	return out.String()
}

func isUnreserved(char byte) bool {
	return char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' ||
		strings.IndexByte(unreservedExtra, char) >= 0
}

func itoa(value int) string {
	return strconv.Itoa(value)
}
