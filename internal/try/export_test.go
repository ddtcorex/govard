package try

// NearestExistingDirForTest exposes the ancestor walk used by the disk
// preflight.
func NearestExistingDirForTest(path string) (string, error) {
	return nearestExistingDir(path)
}

// TryETALineForTest exposes the wait estimate printed before a trial starts.
func TryETALineForTest(sample bool) string {
	return tryETALine(sample)
}

// TryHostsHintForTest exposes the hosts-file command printed when the trial
// domain does not resolve.
func TryHostsHintForTest(domain string) string {
	return tryHostsHint(domain)
}
