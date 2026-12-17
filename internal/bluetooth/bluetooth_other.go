//go:build !windows

package bluetooth

// List returns nothing outside Windows.
func List() ([]Device, error) { return nil, nil }
