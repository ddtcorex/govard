package engine

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"govard/internal/conventions"
)

var (
	validWebServers = map[string]struct{}{
		"none":   {},
		"nginx":  {},
		"apache": {},
		"hybrid": {},
	}
	validSearchServices = map[string]struct{}{
		"none":          {},
		"opensearch":    {},
		"elasticsearch": {},
	}
	validCacheServices = map[string]struct{}{
		"none":   {},
		"redis":  {},
		"valkey": {},
	}
	validQueueServices = map[string]struct{}{
		"none":     {},
		"rabbitmq": {},
	}
)

func unsupportedHookEvent(event string) error {
	return fmt.Errorf("unsupported hook event: %s (valid: %s, or pre_/post_ plus a command name, for example pre_snapshot_restore)", event, strings.Join(HookEventNames(), ", "))
}

func validateHooks(hooks map[string][]HookStep) error {
	for event, steps := range hooks {
		if !ValidHookEvent(event) {
			return unsupportedHookEvent(event)
		}
		for idx, step := range steps {
			if strings.TrimSpace(step.Run) == "" && !step.Disabled {
				return fmt.Errorf("hook %s has empty run command at index %d", event, idx)
			}
			if strings.TrimSpace(step.Service) != "" && slices.Contains(hookEventsWithoutContainers, event) {
				return fmt.Errorf("hook %s cannot use service: no container exists at that point (index %d)", event, idx)
			}
		}
	}

	return nil
}

func ValidateConfig(cfg Config) error {
	if strings.TrimSpace(cfg.ProjectName) == "" {
		return fmt.Errorf("project_name is required")
	}
	if strings.TrimSpace(cfg.Domain) == "" {
		return fmt.Errorf("domain is required")
	}
	if strings.ContainsAny(cfg.Domain, " \t\r\n") {
		return fmt.Errorf("domain cannot contain whitespace")
	}
	if strings.TrimSpace(cfg.FrameworkVersion) != "" && !isValidFrameworkVersion(cfg.FrameworkVersion) {
		return fmt.Errorf("framework_version %q is invalid (must not contain whitespace)", cfg.FrameworkVersion)
	}
	if strings.TrimSpace(cfg.Stack.PHPVersion) != "" && !isValidStackVersion(cfg.Stack.PHPVersion) {
		return fmt.Errorf("stack.php_version %q is invalid", cfg.Stack.PHPVersion)
	}
	if strings.TrimSpace(cfg.Stack.NodeVersion) != "" && !isValidStackVersion(cfg.Stack.NodeVersion) {
		return fmt.Errorf("stack.node_version %q is invalid", cfg.Stack.NodeVersion)
	}
	if strings.TrimSpace(cfg.Stack.DBVersion) != "" && !isValidStackVersion(cfg.Stack.DBVersion) {
		return fmt.Errorf("stack.db_version %q is invalid", cfg.Stack.DBVersion)
	}
	if strings.TrimSpace(cfg.Stack.SearchVersion) != "" && !isValidStackVersion(cfg.Stack.SearchVersion) {
		return fmt.Errorf("stack.search_version %q is invalid", cfg.Stack.SearchVersion)
	}
	if !ValidateTablePrefix(cfg.TablePrefix) {
		return fmt.Errorf("table_prefix %q is invalid (allowed: letters, numbers, and underscore)", cfg.TablePrefix)
	}
	if cfg.MediaPath != "" && (!filepath.IsLocal(cfg.MediaPath) || filepath.Clean(cfg.MediaPath) == ".") {
		return fmt.Errorf("media_path %q is invalid (use a directory inside the project, e.g. public/media)", cfg.MediaPath)
	}
	if err := validateBlueprintRegistryConfig(cfg.BlueprintRegistry); err != nil {
		return err
	}
	// Audit lint is framework-owned. Frameworks without a lint profile may
	// have an empty audit section; do not default it to govard or require
	// validation in that case. If they explicitly configure a provider,
	// still validate it.
	if FrameworkSupportsAuditLint(cfg.Framework) || strings.TrimSpace(cfg.Audit.Lint.Provider) != "" || len(cfg.Audit.Lint.ExternalProviders) > 0 {
		if err := validateAuditConfig(cfg.Audit); err != nil {
			return err
		}
	}
	if cfg.Stack.XdebugVersion != "" && !ValidateXdebugVersion(cfg.Stack.XdebugVersion) {
		return fmt.Errorf("stack.xdebug_version %q is invalid (use a PECL Xdebug version, e.g. 3.5.3)", cfg.Stack.XdebugVersion)
	}
	if cfg.Stack.Features.FrontendSync && !FrameworkSupportsFrontendSync(cfg.Framework) {
		return fmt.Errorf("stack.features.frontend_sync is not supported for framework %q", cfg.Framework)
	}
	if err := validateFrontendConfig(cfg.Frontend); err != nil {
		return err
	}

	if err := validateStoreDomains(cfg.StoreDomains); err != nil {
		return err
	}

	if err := validateService("stack.services.web_server", cfg.Stack.Services.WebServer, validWebServers); err != nil {
		return err
	}
	if err := validateService("stack.services.search", cfg.Stack.Services.Search, validSearchServices); err != nil {
		return err
	}
	if err := validateService("stack.services.cache", cfg.Stack.Services.Cache, validCacheServices); err != nil {
		return err
	}
	if err := validateService("stack.services.queue", cfg.Stack.Services.Queue, validQueueServices); err != nil {
		return err
	}

	for name, remote := range cfg.Remotes {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("remote name cannot be empty")
		}
		if !IsValidRemoteName(name) {
			return fmt.Errorf("remote name '%s' is not a valid identifier (use lowercase letters, digits, hyphens, underscores)", name)
		}
		if strings.EqualFold(strings.TrimSpace(name), conventions.SandboxRemoteName) {
			// The synthetic sandbox's identity is container-derived: govard
			// resolves host, user, port, path and auth from the container
			// `sandbox up` created, so a `remotes.sandbox` block legitimately
			// carries only capabilities, protection and deploy settings.
			// Demanding the identity fields here is what made a shape-only
			// block unloadable — the one configuration an operator could
			// actually write. Every other remote is unaffected and still has to
			// name its own target.
			//
			// The exemption is that *requirement* and nothing wider. A value
			// the block does choose to write is still checked, because "never
			// read" is not the same as "any value goes": an out-of-range port or
			// an auth method govard does not support is a claim about a
			// machine, and a reader that has not been taught to ignore the
			// identity (the desktop was one) would act on it. Omitting the
			// port and the method entirely stays legal — that is the
			// shape-only case this exemption exists for.
			if err := validateOptionalRemoteFields(name, remote); err != nil {
				return err
			}
			continue
		}
		// The flag switches on behaviour that is only safe on a throwaway
		// container (reused static content, composer credentials in the
		// environment). It belongs to the synthetic sandbox and to nothing else.
		if remote.Sandbox {
			return fmt.Errorf("remote '%s' sets sandbox: true, which only the synthetic %q remote may", name, conventions.SandboxRemoteName)
		}
		if strings.TrimSpace(remote.Host) == "" {
			return fmt.Errorf("remote '%s' is missing host", name)
		}
		if strings.TrimSpace(remote.User) == "" {
			return fmt.Errorf("remote '%s' is missing user", name)
		}
		if strings.TrimSpace(remote.Path) == "" {
			return fmt.Errorf("remote '%s' is missing path", name)
		}
		if remote.Port < 1 || remote.Port > 65535 {
			return fmt.Errorf("remote '%s' has invalid port %d", name, remote.Port)
		}
		if !IsSupportedRemoteAuthMethod(remote.Auth.Method) {
			return fmt.Errorf("remote '%s' has unsupported auth method '%s' (allowed: ssh-agent, keychain, keyfile)", name, remote.Auth.Method)
		}
	}

	if err := validateHooks(cfg.Hooks); err != nil {
		return err
	}

	return nil
}

// validateOptionalRemoteFields checks the fields a `remotes.sandbox` block
// inherits from the container. It may leave them unset — that is the whole point
// of the block — but a value it does write has to be one govard could have used,
// so a nonsense port or auth method is rejected at load time rather than
// travelling to a reader as if it meant something.
func validateOptionalRemoteFields(name string, remote RemoteConfig) error {
	if remote.Port != 0 && (remote.Port < 1 || remote.Port > 65535) {
		return fmt.Errorf("remote '%s' has invalid port %d", name, remote.Port)
	}
	if method := strings.TrimSpace(remote.Auth.Method); method != "" && !IsSupportedRemoteAuthMethod(method) {
		return fmt.Errorf("remote '%s' has unsupported auth method '%s' (allowed: ssh-agent, keychain, keyfile)", name, method)
	}
	return nil
}

func validateAuditConfig(config AuditConfig) error {
	if config.Lint.externalProviderKeyCollision != "" {
		return fmt.Errorf("audit.lint.external_providers keys collide after normalization as %q", config.Lint.externalProviderKeyCollision)
	}
	providerID := config.Lint.Provider
	if providerID == "" {
		providerID = "govard"
	}
	if !providerNamePattern.MatchString(providerID) {
		return fmt.Errorf("audit.lint.provider %q is invalid (allowed: lowercase letters, numbers, hyphen, underscore)", providerID)
	}
	for id, provider := range config.Lint.ExternalProviders {
		if !providerNamePattern.MatchString(id) {
			return fmt.Errorf("audit.lint.external_providers key %q is invalid (allowed: lowercase letters, numbers, hyphen, underscore)", id)
		}
		if provider.Type != "docker" {
			return fmt.Errorf("audit.lint.external_providers.%s has unsupported type %q (allowed: docker)", id, provider.Type)
		}
		if strings.TrimSpace(provider.Image) == "" {
			return fmt.Errorf("audit.lint.external_providers.%s is missing Docker image", id)
		}
		if len(provider.Command) == 0 {
			return fmt.Errorf("audit.lint.external_providers.%s has an empty command", id)
		}
		for index, argument := range provider.Command {
			if strings.TrimSpace(argument) == "" {
				return fmt.Errorf("audit.lint.external_providers.%s command argument %d is empty", id, index)
			}
		}
	}
	if providerID != "govard" {
		if _, ok := config.Lint.ExternalProviders[providerID]; !ok {
			return fmt.Errorf("audit.lint.provider %q is not a configured external provider", providerID)
		}
	}
	return nil
}

func validateFrontendConfig(frontend FrontendConfig) error {
	mode := strings.ToLower(strings.TrimSpace(frontend.Mode))
	if mode != "" && mode != "hyva" && mode != "luma" {
		return fmt.Errorf("frontend.mode %q is invalid (allowed: hyva, luma)", frontend.Mode)
	}
	for _, dir := range frontend.ThemeDirs {
		trimmed := strings.TrimSpace(dir)
		if trimmed == "" {
			return fmt.Errorf("frontend.theme_dirs contains an empty path")
		}
		cleaned := filepath.Clean(filepath.FromSlash(trimmed))
		if filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) || cleaned == "." {
			return fmt.Errorf("frontend.theme_dirs entry %q must be a project-relative directory inside the project", dir)
		}
	}
	return nil
}

func validateService(field, value string, allowed map[string]struct{}) error {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return fmt.Errorf("%s is required", field)
	}
	if _, ok := allowed[value]; !ok {
		return fmt.Errorf("unsupported value for %s: %s", field, value)
	}
	return nil
}

// isValidFrameworkVersion reports whether v is a plausible framework_version (no whitespace, non-empty).
func isValidFrameworkVersion(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	return !strings.ContainsAny(v, " \t\r\n")
}

// isValidStackVersion reports whether v looks like a version string (digits/dots/dashes, no whitespace).
func isValidStackVersion(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	if strings.ContainsAny(v, " \t\r\n") {
		return false
	}
	// Allow digits, letters, dots, dashes, plus, underscores
	for _, r := range v {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '.' || r == '-' || r == '_' || r == '+' {
			continue
		}
		return false
	}
	return true
}

// storeDomainHostPattern is the host allowlist for store_domains. The value is
// interpolated into generated nginx and Apache map blocks, so anything that
// could end a directive (';'), open a block ('{', '}') or expand a variable ('$')
// has to be rejected here rather than produce broken or misleading routing.
var storeDomainHostPattern = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)

// storeDomainCodePattern is Magento's store code rule: a leading letter, then
// letters, digits and underscores.
var storeDomainCodePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

func validateStoreDomains(mappings StoreDomainMappings) error {
	for host, mapping := range mappings {
		trimmedHost := strings.TrimSpace(host)
		if trimmedHost == "" {
			return fmt.Errorf("store_domains host cannot be empty")
		}
		if strings.ContainsAny(trimmedHost, " \t\r\n") {
			return fmt.Errorf("store_domains host '%s' cannot contain whitespace", host)
		}
		if !storeDomainHostPattern.MatchString(trimmedHost) {
			return fmt.Errorf("store_domains host '%s' may only contain letters, digits, dots and hyphens", host)
		}

		code := strings.TrimSpace(mapping.Code)
		if code == "" {
			return fmt.Errorf("store_domains host '%s' is missing code", host)
		}
		if !storeDomainCodePattern.MatchString(code) {
			return fmt.Errorf("store_domains code '%s' for host '%s' must start with a letter and contain only letters, digits and underscores", mapping.Code, host)
		}

		switch mapping.ScopeType() {
		case "", "store", "website":
		default:
			return fmt.Errorf("store_domains host '%s' has unsupported type '%s' (allowed: store, website)", host, mapping.Type)
		}
	}
	return nil
}
