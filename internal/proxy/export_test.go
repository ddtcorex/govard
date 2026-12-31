package proxy

// EnsureTLSConfigForTest exposes TLS config normalization for tests.
func EnsureTLSConfigForTest(config map[string]interface{}) bool {
	return ensureTLSConfig(config)
}

// PolicyIncludesSubjectForTest exposes policy lookup for tests.
func PolicyIncludesSubjectForTest(policies []interface{}, subject string) bool {
	return policyIncludesSubject(policies, subject)
}

// StringSliceContainsForTest exposes string slice lookup for tests.
func StringSliceContainsForTest(values []interface{}, target string) bool {
	return stringSliceContains(values, target)
}

// RemoveDomainRouteForTest exposes domain route removal behavior for tests.
func RemoveDomainRouteForTest(config map[string]interface{}, domain string) bool {
	return removeDomainRoute(config, domain)
}

// RemoveFrontendRegistrationForTest exposes project-scoped route cleanup.
func RemoveFrontendRegistrationForTest(config map[string]interface{}, projectName string) bool {
	return removeFrontendRegistration(config, projectName)
}

// EnsureSearchServerConfigForTest exposes search server config normalization for tests.
func EnsureSearchServerConfigForTest(config map[string]interface{}) bool {
	return ensureSearchServerConfig(config)
}

// UpsertSearchRouteForTest exposes search route upsert behavior for tests.
func UpsertSearchRouteForTest(config map[string]interface{}, domain string, targetContainer string) bool {
	return upsertSearchRoute(config, domain, targetContainer)
}

// RemoveSearchRouteForTest exposes search route removal behavior for tests.
func RemoveSearchRouteForTest(config map[string]interface{}, domain string) bool {
	return removeSearchRoute(config, domain)
}

// EnsureRabbitMQServerConfigForTest exposes rabbitmq server config normalization for tests.
func EnsureRabbitMQServerConfigForTest(config map[string]interface{}) bool {
	return ensureRabbitMQServerConfig(config)
}

// UpsertRabbitMQRouteForTest exposes rabbitmq route upsert behavior for tests.
func UpsertRabbitMQRouteForTest(config map[string]interface{}, domain string, targetContainer string) bool {
	return upsertRabbitMQRoute(config, domain, targetContainer)
}

// RemoveRabbitMQRouteForTest exposes rabbitmq route removal behavior for tests.
func RemoveRabbitMQRouteForTest(config map[string]interface{}, domain string) bool {
	return removeRabbitMQRoute(config, domain)
}

// IsDefaultFileServerRouteForTest exposes default route detection for this package's external tests.
func IsDefaultFileServerRouteForTest(route interface{}) bool {
	return isDefaultFileServerRoute(route)
}

// InitCaddyForTest exposes initCaddy for this package's external tests.
func InitCaddyForTest(container string) error {
	return initCaddy(container)
}

// SetInitCaddyCommandRunnerForTest overrides init caddy command execution for tests.
func SetInitCaddyCommandRunnerForTest(fn func(container string, initJSON string) error) func() {
	previous := initCaddyCommandRunner
	if fn != nil {
		initCaddyCommandRunner = fn
	}
	return func() {
		initCaddyCommandRunner = previous
	}
}

// ForgetDomainForTest exposes route and policy removal for tests.
func ForgetDomainForTest(config map[string]interface{}, domain string) bool {
	return forgetDomain(config, domain)
}

// EnsureDomainPolicyForTest adds the TLS policy a registered domain gets.
func EnsureDomainPolicyForTest(config map[string]interface{}, domain string) {
	automation := config["apps"].(map[string]interface{})["tls"].(map[string]interface{})["automation"].(map[string]interface{})
	automation["policies"], _ = ensurePolicySubject(automation["policies"].([]interface{}), domain, false)
}
