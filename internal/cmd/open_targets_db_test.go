package cmd_test

import (
	"strings"
	"testing"

	"govard/internal/cmd"
	"govard/internal/conventions"
)

func TestLocalAdminDBQueryDetectsTheDatabaseClient(t *testing.T) {
	t.Parallel()
	args := cmd.LocalAdminDBQueryArgsForTest("sample-project-db-1", "app-user", "appdb", "SELECT 'a'", true)

	if len(args) < 3 || args[len(args)-3] != "sh" || args[len(args)-2] != "-c" {
		t.Fatalf("argv = %q, want it to end in sh -c <script>", args)
	}
	script := args[len(args)-1]
	if !strings.Contains(script, conventions.MySQLClientBinDetect) {
		t.Errorf("script must detect the client, got %q", script)
	}
	if !strings.Contains(script, conventions.ShellQuote("SELECT 'a'")) {
		t.Errorf("script must quote the query as one shell word, got %q", script)
	}
	// The password travels by name: the value comes from docker's environment.
	for i, arg := range args {
		if strings.HasPrefix(arg, "MYSQL_PWD=") {
			t.Errorf("argument %d carries the password: %q", i, arg)
		}
	}
}
