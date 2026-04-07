// Package profile implements profile resolution consistent with docs/PROFILES.md §2.
//
// Resolution order (highest precedence first):
//  1. LAIDBACK_PROFILE environment variable (must be "dev" if set)
//  2. Default: dev
//
// Only the "dev" profile is active. Additional profiles (e.g. "ci", "oci") are
// reserved for future extension via mise config files and will be validated here
// when introduced.
package profile

import (
	"fmt"
	"os"
)

// Dev is the only active profile. It is the default when LAIDBACK_PROFILE is unset.
const Dev = "dev"

// Resolve returns the active profile. It never returns an empty string.
// If LAIDBACK_PROFILE is set to an unrecognised value, an error is returned.
func Resolve() (string, error) {
	if p := os.Getenv("LAIDBACK_PROFILE"); p != "" {
		if p == Dev {
			return p, nil
		}
		return "", fmt.Errorf("invalid LAIDBACK_PROFILE %q: must be \"dev\" (other profiles are reserved for future use)", p)
	}
	return Dev, nil
}
