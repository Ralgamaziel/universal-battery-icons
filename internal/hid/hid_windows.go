//go:build windows

// Package hid is a small HID client built directly on the Windows API
// (SetupAPI/cfgmgr32 enumeration, hid.dll, overlapped file I/O). It replaces
// hidapi, so the program builds without cgo or a C compiler.
//
// Report buffers follow hidapi's conventions: the first byte is the report
// ID (0 when the device does not use numbered reports), and writes shorter
// than the device's report length are padded with zeros.
package hid

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrTimeout is returned when a read gets no report in time.
var ErrTimeout = errors.New("hid: timeout")

// writeTimeout matches hidapi's: a receiver that does not take a report
// within a second is not going to.
const writeTimeout = time.Second

// guidHID is GUID_DEVINTERFACE_HID.
var guidHID = windows.GUID{Data1: 0x4D1E55B2, Data2: 0xF16F, Data3: 0x11CF, Data4: [8]byte{0x88, 0xCB, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30}}

var (
	hidDLL               = windows.NewLazySystemDLL("hid.dll")
	procGetAttributes    = hidDLL.NewProc("HidD_GetAttributes")
	procGetPreparsedData = hidDLL.NewProc("HidD_GetPreparsedData")
	procFreePreparsed    = hidDLL.NewProc("HidD_FreePreparsedData")
	procGetCaps          = hidDLL.NewProc("HidP_GetCaps")
	procSetFeature       = hidDLL.NewProc("HidD_SetFeature")
	procGetFeature       = hidDLL.NewProc("HidD_GetFeature")
)

const hidpStatusSuccess = 0x00110000

type attributes struct {
	Size          uint32
	VendorID      uint16
	ProductID     uint16
	VersionNumber uint16
	_             uint16
}

type caps struct {
	Usage                     uint16
	UsagePage                 uint16
	InputReportByteLength     uint16
	OutputReportByteLength    uint16
	FeatureReportByteLength   uint16
	Reserved                  [17]uint16
	NumberLinkCollectionNodes uint16
	NumberInputButtonCaps     uint16
	NumberInputValueCaps      uint16
	NumberInputDataIndices    uint16
	NumberOutputButtonCaps    uint16
	NumberOutputValueCaps     uint16
	NumberOutputDataIndices   uint16
	NumberFeatureButtonCaps   uint16
	NumberFeatureValueCaps    uint16
	NumberFeatureDataIndices  uint16
}

// DeviceInfo describes one HID top-level collection.
type DeviceInfo struct {
	Path         string
	VendorID     uint16
	ProductID    uint16
	UsagePage    uint16
	Usage        uint16
	InterfaceNbr int // -1 when the device has a single interface
}

// Enumerate lists the HID collections of the given vendor (and product, if
// productID is not 0).
func Enumerate(vendorID, productID uint16) ([]DeviceInfo, error) {
	paths, err := interfacePaths()
	if err != nil {
		return nil, err
	}
	var found []DeviceInfo
	for _, path := range paths {
		info, err := describe(path)
		if err != nil {
			continue // removed meanwhile, or not accessible
		}
		if info.VendorID != vendorID || (productID != 0 && info.ProductID != productID) {
			continue
		}
		found = append(found, info)
	}
	return found, nil
}

func interfacePaths() ([]string, error) {
	paths, err := windows.CM_Get_Device_Interface_List("", &guidHID, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		return nil, fmt.Errorf("list HID interfaces: %w", err)
	}
	return paths, nil
}

func describe(path string) (DeviceInfo, error) {
	// Access 0: enough to read attributes, and allowed even for mice and
	// keyboards that Windows opens exclusively.
	h, err := open(path, 0)
	if err != nil {
		return DeviceInfo{}, err
	}
	defer windows.CloseHandle(h)

	attr := attributes{Size: uint32(unsafe.Sizeof(attributes{}))}
	if ok, _, err := procGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attr))); ok == 0 {
		return DeviceInfo{}, fmt.Errorf("HidD_GetAttributes: %w", err)
	}
	c, err := getCaps(h)
	if err != nil {
		return DeviceInfo{}, err
	}
	return DeviceInfo{
		Path:         path,
		VendorID:     attr.VendorID,
		ProductID:    attr.ProductID,
		UsagePage:    c.UsagePage,
		Usage:        c.Usage,
		InterfaceNbr: InterfaceNumber(path),
	}, nil
}

func getCaps(h windows.Handle) (caps, error) {
	var preparsed uintptr
	if ok, _, err := procGetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&preparsed))); ok == 0 {
		return caps{}, fmt.Errorf("HidD_GetPreparsedData: %w", err)
	}
	defer procFreePreparsed.Call(preparsed)
	var c caps
	if status, _, _ := procGetCaps.Call(preparsed, uintptr(unsafe.Pointer(&c))); status != hidpStatusSuccess {
		return caps{}, fmt.Errorf("HidP_GetCaps: status %#x", status)
	}
	return c, nil
}

// InterfaceNumber extracts the USB interface number ("&mi_03") from a device
// path, or returns -1 if there is none.
func InterfaceNumber(path string) int {
	lower := strings.ToLower(path)
	i := strings.Index(lower, "&mi_")
	if i < 0 || len(lower) < i+6 {
		return -1
	}
	var n int
	if _, err := fmt.Sscanf(lower[i+4:i+6], "%x", &n); err != nil {
		return -1
	}
	return n
}

func open(path string, access uint32) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(p, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
}

// Device is an open HID collection. It is not safe for concurrent use.
type Device struct {
	handle    windows.Handle
	event     windows.Handle
	inputLen  int
	outputLen int
	featLen   int
}

// OpenPath opens a collection for reading and writing.
func OpenPath(path string) (*Device, error) {
	h, err := open(path, windows.GENERIC_READ|windows.GENERIC_WRITE)
	if err != nil {
		return nil, err
	}
	c, err := getCaps(h)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return &Device{
		handle:    h,
		event:     ev,
		inputLen:  int(c.InputReportByteLength),
		outputLen: int(c.OutputReportByteLength),
		featLen:   int(c.FeatureReportByteLength),
	}, nil
}

// Close releases the device.
func (d *Device) Close() error {
	windows.CloseHandle(d.event)
	return windows.CloseHandle(d.handle)
}

// pad returns data extended with zeros to length n (or data itself if longer).
func pad(data []byte, n int) []byte {
	if len(data) >= n {
		return data
	}
	buf := make([]byte, n)
	copy(buf, data)
	return buf
}

// Write sends an output report; data[0] is the report ID.
func (d *Device) Write(data []byte) (int, error) {
	if d.outputLen == 0 {
		return 0, errors.New("hid: device has no output report")
	}
	buf := pad(data, d.outputLen)
	n, err := d.overlapped(writeTimeout, func(o *windows.Overlapped) error {
		return windows.WriteFile(d.handle, buf, nil, o)
	})
	if err != nil {
		return 0, fmt.Errorf("hid write: %w", err)
	}
	return min(n, len(data)), nil
}

// ReadWithTimeout reads one input report into p. A leading zero report ID
// is removed, as hidapi does.
func (d *Device) ReadWithTimeout(p []byte, timeout time.Duration) (int, error) {
	if d.inputLen == 0 {
		return 0, errors.New("hid: device has no input report")
	}
	buf := make([]byte, d.inputLen)
	n, err := d.overlapped(timeout, func(o *windows.Overlapped) error {
		return windows.ReadFile(d.handle, buf, nil, o)
	})
	if err != nil {
		return 0, err
	}
	data := buf[:n]
	if len(data) > 0 && data[0] == 0 {
		data = data[1:]
	}
	return copy(p, data), nil
}

// SendFeatureReport sends a feature report; data[0] is the report ID.
func (d *Device) SendFeatureReport(data []byte) (int, error) {
	buf := pad(data, d.featLen)
	if ok, _, err := procSetFeature.Call(uintptr(d.handle), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); ok == 0 {
		return 0, fmt.Errorf("HidD_SetFeature: %w", err)
	}
	return len(data), nil
}

// GetFeatureReport reads the feature report whose ID is in p[0].
func (d *Device) GetFeatureReport(p []byte) (int, error) {
	if len(p) == 0 || d.featLen == 0 {
		return 0, errors.New("hid: no feature report")
	}
	buf := make([]byte, d.featLen)
	buf[0] = p[0]
	if ok, _, err := procGetFeature.Call(uintptr(d.handle), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); ok == 0 {
		return 0, fmt.Errorf("HidD_GetFeature: %w", err)
	}
	return copy(p, buf), nil
}

// overlapped runs one asynchronous ReadFile/WriteFile and waits for it.
// On timeout the request is cancelled before its buffer can be reused.
func (d *Device) overlapped(timeout time.Duration, start func(*windows.Overlapped) error) (int, error) {
	windows.ResetEvent(d.event)
	o := windows.Overlapped{HEvent: d.event}
	err := start(&o)
	if err != nil && err != windows.ERROR_IO_PENDING {
		return 0, err
	}
	if err == windows.ERROR_IO_PENDING {
		ev, werr := windows.WaitForSingleObject(d.event, uint32(timeout.Milliseconds()))
		if werr != nil {
			return 0, werr
		}
		if ev == uint32(windows.WAIT_TIMEOUT) {
			windows.CancelIoEx(d.handle, &o)
			var done uint32
			windows.GetOverlappedResult(d.handle, &o, &done, true)
			return 0, ErrTimeout
		}
	}
	var done uint32
	if err := windows.GetOverlappedResult(d.handle, &o, &done, true); err != nil {
		return 0, err
	}
	return int(done), nil
}
