package app

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestStarterConfigSuggestsRealOptions sets every option the starter
// config's comment suggests, as :set would, so the suggestions work.
func TestStarterConfigSuggestsRealOptions(t *testing.T) {
	src, err := os.ReadFile("../config/init.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	i := strings.Index(s, "Some to try:")
	if i < 0 {
		t.Fatal("the starter config suggests no options")
	}
	j := strings.Index(s[i:], "\n\t\thang.Options(")
	if j < 0 {
		t.Fatal("no hang.Options after the suggestions")
	}
	comment := strings.NewReplacer("\n\t\t// ", " ", "\n", " ").Replace(s[i : i+j])
	pair := regexp.MustCompile(`"([a-z.-]+)": ("[^"]*"|true|false|[0-9]+|\[[^\]]*\])`)
	found := pair.FindAllStringSubmatch(comment, -1)
	if len(found) < 5 {
		t.Fatalf("found only %d suggestions in %q", len(found), comment)
	}
	m := New("a.txt", "x\n", Options{})
	for _, f := range found {
		value := strings.NewReplacer(`"`, "", "[", "", "]", "", " ", "").Replace(f[2])
		if err := m.setOption(f[1], value); err != nil {
			t.Errorf("suggested %s %s: %v", f[1], f[2], err)
		}
	}
}
