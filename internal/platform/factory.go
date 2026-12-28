package platform

// New returns an adapter for the target operating system selected at build time.
func New() Adapter { return &system{} }
