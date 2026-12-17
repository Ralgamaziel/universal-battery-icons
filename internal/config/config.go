// Package config holds the application's fixed constants.
package config

import "time"

const (
	AppName = "Universal Battery Icons"

	// PollInterval is how often devices are rescanned and queried.
	PollInterval = 60 * time.Second

	// DeviceSettleDelay is how long to wait after a device is plugged in or
	// removed before rescanning, so the receiver has finished starting.
	DeviceSettleDelay = 1500 * time.Millisecond

	// ResumeDelay is how long to wait after the PC wakes up before reading
	// the batteries, so the USB receivers are back.
	ResumeDelay = 5 * time.Second

	// DefaultAlertThreshold is the low-battery alert level, in percent.
	DefaultAlertThreshold = 15
)
