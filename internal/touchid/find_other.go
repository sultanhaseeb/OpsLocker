//go:build !darwin

package touchid

// Find returns a helper that offers nothing: only Macs are supported so far.
func Find() Helper { return Helper{} }
