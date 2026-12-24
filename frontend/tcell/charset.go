package tcell

import (
	"os"
	"strings"

	tc "github.com/gdamore/tcell/v2"
)

// useUTF8 has tcell take the terminal's text as UTF-8 whatever character set
// the locale names. govi knows only UTF-8, and a byte that is not UTF-8 keeps
// its value from the keyboard to the file, as it does in nvi. tcell itself
// reads every other byte as U+FFFD in the C locale, and does not start in one
// whose character set it has not been given.
func useUTF8() {
	tc.RegisterEncoding(localeCharset(), tc.GetEncoding("UTF-8"))
}

// localeCharset is the name tcell looks an encoding up by (its getCharset).
func localeCharset() string {
	locale := ""
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if locale = os.Getenv(k); locale != "" {
			break
		}
	}
	if locale == "C" || locale == "POSIX" {
		return "US-ASCII"
	}
	locale, _, _ = strings.Cut(locale, "@")
	if _, charset, ok := strings.Cut(locale, "."); ok {
		return charset
	}
	return "UTF-8"
}
