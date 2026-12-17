package meta

import "os"

// defaultAppDomain is the provisional host used only when APP_DOMAIN is unset.
const defaultAppDomain = "convero.example"

// AppDomain returns the host for callback URLs. Handlers receive the value
// and do not read this constant themselves.
func AppDomain() string {
	if value := os.Getenv("APP_DOMAIN"); value != "" {
		return value
	}
	return defaultAppDomain
}

// AccumulatorEnabled is false unless META_ACCUMULATOR_ENABLED=true.
func AccumulatorEnabled() bool {
	return os.Getenv("META_ACCUMULATOR_ENABLED") == "true"
}
