package clitests

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"govard/internal/engine"
)

var documentedHookName = regexp.MustCompile("`((?:pre|post)[-_][a-z_]+)`")

func TestDocumentedHookEventsExist(t *testing.T) {
	root := filepath.Join("..", "..", "docs")
	for page, heading := range map[string]string{
		"reference/configuration.md":    "**Lifecycle hook events:**",
		"vi/reference/configuration.md": "**Các sự kiện lifecycle hook:**",
	} {
		data, err := os.ReadFile(filepath.Join(root, page))
		if err != nil {
			t.Fatal(err)
		}
		_, section, found := strings.Cut(string(data), heading)
		if !found {
			t.Fatalf("%s lacks %q", page, heading)
		}
		section, _, _ = strings.Cut(section, "\n:::")
		// Command events have their own section, with names beyond the built-in ones.
		section, _, _ = strings.Cut(section, "\n#### ")
		var documented []string
		for _, match := range documentedHookName.FindAllStringSubmatch(section, -1) {
			documented = append(documented, match[1])
		}
		slices.Sort(documented)
		documented = slices.Compact(documented)
		if want := engine.HookEventNames(); !reflect.DeepEqual(documented, want) {
			t.Errorf("%s documents %v, the code has %v", page, documented, want)
		}
	}

	// The loader rejects a hyphenated name, so no page may show one.
	for _, page := range []string{"reference/cli-commands.md", "vi/reference/cli-commands.md"} {
		data, err := os.ReadFile(filepath.Join(root, page))
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range documentedHookName.FindAllStringSubmatch(string(data), -1) {
			if !slices.Contains(engine.HookEventNames(), match[1]) {
				t.Errorf("%s names the unknown hook event %q", page, match[1])
			}
		}
	}
}
