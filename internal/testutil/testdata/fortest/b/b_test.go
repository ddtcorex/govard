//go:build integration

package b_test

import "example/a"

func use() {
	a.CrossForTest()
}
