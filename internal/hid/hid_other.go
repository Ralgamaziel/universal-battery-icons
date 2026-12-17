//go:build !windows

package hid

import (
	"errors"
	"time"
)

var ErrTimeout = errors.New("hid: timeout")

var errUnsupported = errors.New("hid: only supported on Windows")

type DeviceInfo struct {
	Path         string
	VendorID     uint16
	ProductID    uint16
	UsagePage    uint16
	Usage        uint16
	InterfaceNbr int
}

type Device struct{}

func Enumerate(vendorID, productID uint16) ([]DeviceInfo, error) { return nil, errUnsupported }
func OpenPath(string) (*Device, error)                           { return nil, errUnsupported }
func (*Device) Close() error                                     { return nil }
func (*Device) Write([]byte) (int, error)                        { return 0, errUnsupported }
func (*Device) ReadWithTimeout([]byte, time.Duration) (int, error) {
	return 0, errUnsupported
}
func (*Device) SendFeatureReport([]byte) (int, error) { return 0, errUnsupported }
func (*Device) GetFeatureReport([]byte) (int, error)  { return 0, errUnsupported }
