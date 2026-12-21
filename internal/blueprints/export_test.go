package blueprints

// ResetMountsForTest clears the package-level mounts slice and returns a
// restore callback, since mounts is process-global and otherwise
// accumulates real framework registrations across tests (from every
// framework package's init()) as well as leaking between test functions
// within the same test binary. Callers should invoke the returned func via
// defer or t.Cleanup to restore the prior state.
func ResetMountsForTest() func() {
	previous := mounts
	mounts = nil
	return func() {
		mounts = previous
	}
}
