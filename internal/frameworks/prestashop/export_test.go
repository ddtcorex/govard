package prestashop

// DecodePrestaShopEnvironmentPayloadForTest makes the remote payload boundary
// testable without an SSH server.
func DecodePrestaShopEnvironmentPayloadForTest(encoded string) (Environment, error) {
	return decodeEnvironmentPayload(encoded)
}
