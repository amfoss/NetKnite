package tracker

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

// ActiveSocket represents one live remote connection owned by a tracked process.
type ActiveSocket struct {
	Protocol string // "udp", "udp6", "tcp", "tcp6"
	PID      int
	Inode    string
	RemoteIP string
	Port     uint16
}

// GetActiveSockets matches socketInodes against /proc/net/{udp,udp6,tcp,tcp6}
// and returns all active (state 01) non-loopback remote connections.
func GetActiveSockets(socketInodes map[string]int) []ActiveSocket {
	tables := []struct {
		protocol string
		path     string
	}{
		{"udp", "/proc/net/udp"},
		{"udp6", "/proc/net/udp6"},
		{"tcp", "/proc/net/tcp"},
		{"tcp6", "/proc/net/tcp6"},
	}

	var results []ActiveSocket
	for _, table := range tables {
		sockets := parseProcNetTable(table.path, table.protocol, socketInodes)
		results = append(results, sockets...)
	}
	return results
}

func parseProcNetTable(path string, protocol string, socketInodes map[string]int) []ActiveSocket {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()

	var matched []ActiveSocket
	scanner := bufio.NewScanner(file)

	// Skip the header row (sl local_address rem_address ...)
	if !scanner.Scan() {
		return nil
	}

	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 {
			continue
		}

		// Column 9 is the socket inode
		inode := fields[9]
		pid, owned := socketInodes[inode]
		if !owned {
			continue
		}

		// Column 3 is the hex state ("01" = ESTABLISHED / active)
		if fields[3] != "01" {
			continue
		}

		// Column 2 is rem_address (hexIP:hexPort)
		remoteIP, port, err := decodeHexAddr(fields[2])
		if err != nil {
			continue
		}

		// Ignore empty, local loopback, or multicast addresses
		parsedIP := net.ParseIP(remoteIP)
		if parsedIP == nil || parsedIP.IsUnspecified() || parsedIP.IsLoopback() || parsedIP.IsMulticast() {
			continue
		}

		matched = append(matched, ActiveSocket{
			Protocol: protocol,
			PID:      pid,
			Inode:    inode,
			RemoteIP: remoteIP,
			Port:     port,
		})
	}
	return matched
}

// decodeHexAddr converts /proc/net hex "IP:PORT" into a readable IP string and port.
func decodeHexAddr(hexAddr string) (string, uint16, error) {
	parts := strings.Split(hexAddr, ":")
	if len(parts) != 2 {
		return "", 0, fmt.Errorf("invalid address format: %s", hexAddr)
	}

	portVal, err := strconv.ParseUint(parts[1], 16, 16)
	if err != nil {
		return "", 0, err
	}

	ipBytes, err := hex.DecodeString(parts[0])
	if err != nil {
		return "", 0, err
	}

	switch len(ipBytes) {
	case 4:
		// IPv4: reverse all 4 bytes (little-endian -> network order)
		reversed := []byte{ipBytes[3], ipBytes[2], ipBytes[1], ipBytes[0]}
		return net.IP(reversed).String(), uint16(portVal), nil

	case 16:
		// IPv6: reverse each 4-byte chunk individually
		reversed := make([]byte, 16)
		for i := 0; i < 16; i += 4 {
			reversed[i] = ipBytes[i+3]
			reversed[i+1] = ipBytes[i+2]
			reversed[i+2] = ipBytes[i+1]
			reversed[i+3] = ipBytes[i]
		}
		return net.IP(reversed).String(), uint16(portVal), nil

	default:
		return "", 0, fmt.Errorf("unexpected IP byte length: %d", len(ipBytes))
	}
}

// PickPrimaryTarget returns the best remote IP to ping, preferring active UDP over TCP.
func PickPrimaryTarget(sockets []ActiveSocket) (ActiveSocket, bool) {
	for _, s := range sockets {
		if s.Protocol == "udp" || s.Protocol == "udp6" {
			return s, true
		}
	}
	if len(sockets) > 0 {
		return sockets[0], true
	}
	return ActiveSocket{}, false
}
