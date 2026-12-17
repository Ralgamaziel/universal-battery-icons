//go:build windows

package bluetooth

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var procGetDeviceProperty = windows.NewLazySystemDLL("setupapi.dll").NewProc("SetupDiGetDevicePropertyW")

var (
	// The battery level Windows shows in its Bluetooth settings.
	keyBattery = windows.DEVPROPKEY{
		FmtID: windows.DEVPROPGUID{Data1: 0x104EA319, Data2: 0x6EE2, Data3: 0x4701, Data4: [8]byte{0xBD, 0x47, 0x8D, 0xDB, 0xF4, 0x25, 0xBB, 0xE5}},
		PID:   2,
	}
	keyConnected = windows.DEVPROPKEY{
		FmtID: windows.DEVPROPGUID{Data1: 0x83DA6326, Data2: 0x97A6, Data3: 0x4088, Data4: [8]byte{0x94, 0x53, 0xA1, 0x92, 0x3F, 0x57, 0x3B, 0x29}},
		PID:   15,
	}
	keyClassOfDevice = windows.DEVPROPKEY{
		FmtID: windows.DEVPROPGUID{Data1: 0x2BD67D8B, Data2: 0x8BEB, Data3: 0x48D5, Data4: [8]byte{0x87, 0xE0, 0x6C, 0xDA, 0x34, 0x28, 0x04, 0x0A}},
		PID:   10,
	}
	keyFriendlyName = windows.DEVPROPKEY{
		FmtID: windows.DEVPROPGUID{Data1: 0xA45C254E, Data2: 0xDF1C, Data3: 0x4EFD, Data4: [8]byte{0x80, 0x20, 0x67, 0xD1, 0x46, 0xA8, 0x50, 0xE0}},
		PID:   14,
	}
)

// enumerators are the device trees Windows puts Bluetooth devices and their
// services in: classic, hands-free audio, and Low Energy.
var enumerators = []string{"BTHENUM", "BTHHFENUM", "BTHLE", "BTHLEDEVICE"}

// List returns the connected Bluetooth devices that report a battery level.
func List() ([]Device, error) {
	var nodes []node
	for _, enumerator := range enumerators {
		set, err := windows.SetupDiGetClassDevsEx(nil, enumerator, 0, windows.DIGCF_ALLCLASSES|windows.DIGCF_PRESENT, 0, "")
		if err != nil {
			// A PC without Bluetooth has no such enumerator.
			continue
		}
		found, err := readNodes(set)
		set.Close()
		if err != nil {
			return nil, fmt.Errorf("list %s devices: %w", enumerator, err)
		}
		nodes = append(nodes, found...)
	}
	devices := group(nodes)
	for _, d := range devices {
		log.Printf("Bluetooth %q (%s): %d %%, category %d", d.Name, d.Address, d.Battery, d.Category)
	}
	return devices, nil
}

func readNodes(set windows.DevInfo) ([]node, error) {
	var nodes []node
	for i := 0; ; i++ {
		data, err := windows.SetupDiEnumDeviceInfo(set, i)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			return nodes, nil
		}
		if err != nil {
			return nil, err
		}
		id, err := set.DeviceInstanceID(data)
		if err != nil {
			continue // removed meanwhile
		}
		n := node{instanceID: id, battery: -1}
		var level [1]byte
		if property(set, data, &keyBattery, level[:]) {
			n.battery = int(level[0])
		}
		var connected [1]byte
		n.connected = property(set, data, &keyConnected, connected[:]) && connected[0] != 0
		if name, err := windows.SetupDiGetDeviceProperty(set, data, &keyFriendlyName); err == nil {
			n.name, _ = name.(string)
		}
		var cod [4]byte
		if property(set, data, &keyClassOfDevice, cod[:]) {
			n.cod = binary.LittleEndian.Uint32(cod[:])
		}
		if isDeviceNode(id) {
			readPairing(&n, address(id))
		}
		nodes = append(nodes, n)
	}
}

// pairings is where Windows records what each paired device declared.
const pairings = `SYSTEM\CurrentControlSet\Services\BTHPORT\Parameters\Devices\`

// readPairing adds what the pairing record says about the device. A Low
// Energy appearance is only found there.
func readPairing(n *node, addr string) {
	if addr == "" {
		return
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, pairings+strings.ToLower(addr), registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer key.Close()
	if v, _, err := key.GetIntegerValue("COD"); err == nil && n.cod == 0 {
		n.cod = uint32(v)
	}
	if v, _, err := key.GetIntegerValue("LEAppearance"); err == nil {
		n.appearance = uint32(v)
	}
}

// property reads a fixed-size device property into buf; x/sys only decodes
// strings.
func property(set windows.DevInfo, data *windows.DevInfoData, key *windows.DEVPROPKEY, buf []byte) bool {
	var kind windows.DEVPROPTYPE
	var size uint32
	ok, _, _ := procGetDeviceProperty.Call(
		uintptr(set), uintptr(unsafe.Pointer(data)), uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
		uintptr(unsafe.Pointer(&size)), 0)
	return ok != 0 && int(size) == len(buf)
}
