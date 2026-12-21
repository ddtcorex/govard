package try

// Test wrappers, per the repository test convention: behaviour that lives
// unexported in a package but must be exercised from tests/ is exposed through a
// small ForTest function next to the code it wraps, never by moving the test
// into the package.
