//go:build !darwin && !windows

package tunnel

import "context"

func ipv6InterfaceIndex(_ context.Context, index int) (int, error) { return index, nil }

func setSocketInterface(uintptr, int, bool, bool) error { return nil }
