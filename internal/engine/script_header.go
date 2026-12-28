package engine

import (
	"bufio"
	"io"
	"regexp"
	"strings"
)

const scriptHeaderLines = 20

var scriptHeaderLine = regexp.MustCompile(`^## ([A-Za-z]+):(.*)$`)

// scriptHeader is the `## Key: value` lines among the first lines of a hook file
// or a custom command. The first value of a key wins.
func scriptHeader(script io.Reader) map[string]string {
	header := map[string]string{}
	lines := bufio.NewScanner(script)
	for i := 0; i < scriptHeaderLines && lines.Scan(); i++ {
		match := scriptHeaderLine.FindStringSubmatch(lines.Text())
		if match == nil {
			continue
		}
		if _, taken := header[match[1]]; !taken {
			header[match[1]] = strings.TrimSpace(match[2])
		}
	}
	return header
}
