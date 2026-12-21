package wordpress

// DBProbePHPForTest exposes the remote probe script for contract tests.
func DBProbePHPForTest() string { return dbProbePHP }

// DecodeEnvironmentPayloadForTest makes the remote payload boundary testable
// without an SSH server.
func DecodeEnvironmentPayloadForTest(encoded string) (Environment, error) {
	return decodeEnvironmentPayload(encoded)
}

// ParseWPCliVersionForTest exposes parseWPCliVersion to the external /tests package.
func ParseWPCliVersionForTest(raw string) string {
	return parseWPCliVersion(raw)
}

// RecommendedWPCliVersionForTest exposes recommendedWPCliVersion to the external /tests package.
func RecommendedWPCliVersionForTest(wpMajor int) string {
	return recommendedWPCliVersion(wpMajor)
}

// ResolveWPCliURLForTest exposes resolveWPCliURL to the external /tests package.
func ResolveWPCliURLForTest(wpMajor int) string {
	return resolveWPCliURL(wpMajor)
}

// WPCliVersionMatchesForTest exposes wpVersionMatches to the external /tests package.
func WPCliVersionMatchesForTest(raw, want string) bool {
	return wpVersionMatches(raw, want)
}
