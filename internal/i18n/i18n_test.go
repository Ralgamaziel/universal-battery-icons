package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

func TestResolve(t *testing.T) {
	for _, tt := range []struct {
		setting   string
		preferred []string
		want      string
	}{
		{Auto, []string{"fr-FR", "en-US"}, French},
		{Auto, []string{"de-DE"}, English},
		{Auto, nil, French},
		{English, []string{"fr-FR"}, English},
		{French, []string{"en-US"}, French},
	} {
		if got := resolve(tt.setting, tt.preferred); got != tt.want {
			t.Errorf("resolve(%q, %v) = %q, want %q", tt.setting, tt.preferred, got, tt.want)
		}
	}
}

// Every text passed to T in the code has its English version.
func TestEveryTextIsTranslated(t *testing.T) {
	call := regexp.MustCompile(`i18n\.T\(("(?:[^"\\]|\\.)*")\)`)
	count := 0
	err := filepath.WalkDir("../..", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".go" {
			return err
		}
		source, err := os.ReadFile(path)
		for _, m := range call.FindAllStringSubmatch(string(source), -1) {
			text, err := strconv.Unquote(m[1])
			if err != nil {
				return err
			}
			count++
			if _, ok := english[text]; !ok {
				t.Errorf("%s: no English for %q", path, text)
			}
		}
		return err
	})
	if err != nil || count < 50 {
		t.Fatalf("found %d texts, %v", count, err)
	}
}

// A translation takes the same arguments as the French text.
func TestSameVerbs(t *testing.T) {
	verb := regexp.MustCompile(`%[%sdv]`)
	args := func(s string) []string {
		return slices.DeleteFunc(verb.FindAllString(s, -1), func(v string) bool { return v == "%%" })
	}
	for french, text := range english {
		// "100 %." is shown as it is, not formatted.
		if !slices.Equal(args(french), args(text)) {
			t.Errorf("%q and %q take different arguments", french, text)
		}
	}
}
