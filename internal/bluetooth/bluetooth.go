// Package bluetooth lists the connected Bluetooth devices for which Windows
// knows a battery level: the one shown in Settings → Bluetooth.
package bluetooth

import (
	"regexp"
	"sort"
	"strings"

	"universal-battery-icons/internal/i18n"
)

// Device is a connected Bluetooth device and its battery level.
type Device struct {
	Address string // 12 hex digits
	Name    string
	Battery int // percent
	// Category is what the device declares to be, when it does.
	Category Category
}

// node is one Windows device node belonging to a Bluetooth device. A device
// has several: the battery level usually sits on a service node, the name and
// the connection state on the device node.
type node struct {
	instanceID string
	name       string
	battery    int // -1 = not on this node
	connected  bool
	cod        uint32 // class of device (classic), 0 = not on this node
	appearance uint32 // appearance (Low Energy), 0 = unknown
}

var (
	guidPattern    = regexp.MustCompile(`\{[^}]*\}`)
	addressPattern = regexp.MustCompile(`[0-9A-F]{12}`)
)

// address extracts the Bluetooth address from a device instance ID, or "".
func address(instanceID string) string {
	// Service UUIDs end in 12 hex digits too: drop them first.
	id := guidPattern.ReplaceAllString(strings.ToUpper(instanceID), "")
	found := addressPattern.FindAllString(id, -1)
	for i := len(found) - 1; i >= 0; i-- {
		if found[i] != "000000000000" {
			return found[i]
		}
	}
	return ""
}

// isDeviceNode reports whether the node stands for the device itself.
func isDeviceNode(instanceID string) bool {
	id := strings.ToUpper(instanceID)
	return strings.HasPrefix(id, `BTHENUM\DEV_`) || strings.HasPrefix(id, `BTHLE\DEV_`)
}

// group joins the nodes of each device and keeps the connected devices that
// report a battery level, ordered by address.
func group(nodes []node) []Device {
	type state struct {
		Device
		connected bool
	}
	found := make(map[string]*state)
	cods, appearances := map[string]uint32{}, map[string]uint32{}
	for _, n := range nodes {
		addr := address(n.instanceID)
		if addr == "" {
			continue
		}
		s := found[addr]
		if s == nil {
			s = &state{Device: Device{Address: addr, Battery: -1}}
			found[addr] = s
		}
		if isDeviceNode(n.instanceID) {
			s.connected = s.connected || n.connected
			if n.name != "" {
				s.Name = n.name
			}
		}
		if n.battery >= 0 && n.battery <= 100 {
			s.Battery = n.battery
		}
		if n.cod != 0 {
			cods[addr] = n.cod
		}
		if n.appearance != 0 {
			appearances[addr] = n.appearance
		}
	}

	var out []Device
	for _, s := range found {
		if !s.connected || s.Battery < 0 {
			continue
		}
		if s.Name == "" {
			s.Name = i18n.T("Appareil Bluetooth")
		}
		s.Category = categoryOf(cods[s.Address], appearances[s.Address])
		out = append(out, s.Device)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Address < out[j].Address })
	return out
}
