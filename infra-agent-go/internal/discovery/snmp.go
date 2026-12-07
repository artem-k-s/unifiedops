package discovery

import (
	"context"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gosnmp/gosnmp"
)

const maxSNMPInterfaces = 4096
const maxSNMPTextBytes = 512
const snmpBatchInterfaces = 6

const snmpSystemDescription = ".1.3.6.1.2.1.1.1.0"
const snmpSystemObject = ".1.3.6.1.2.1.1.2.0"
const snmpSystemName = ".1.3.6.1.2.1.1.5.0"
const snmpInterfaceCount = ".1.3.6.1.2.1.2.1.0"
const snmpInterfaceIndex = ".1.3.6.1.2.1.2.2.1.1"

var snmpInterfaceColumns = []string{
	".1.3.6.1.2.1.2.2.1.2",    // ifDescr
	".1.3.6.1.2.1.2.2.1.3",    // ifType
	".1.3.6.1.2.1.2.2.1.4",    // ifMtu
	".1.3.6.1.2.1.2.2.1.6",    // ifPhysAddress
	".1.3.6.1.2.1.2.2.1.7",    // ifAdminStatus
	".1.3.6.1.2.1.2.2.1.8",    // ifOperStatus
	".1.3.6.1.2.1.31.1.1.1.1", // ifName
}

type SNMPCollector struct {
	host             string
	port             uint16
	username         string
	authPasswordFile string
	privPasswordFile string
}

type SNMPSnapshot struct {
	EngineID    string
	Name        string
	Description string
	SystemOID   string
	Interfaces  []SNMPInterface
}

type SNMPInterface struct {
	Index           int32
	Name            string
	Description     string
	Type            int32
	MTU             int32
	HardwareAddress string
	AdminStatus     string
	OperStatus      string
}

func NewSNMPCollector(target, username, authPasswordFile, privPasswordFile string) (*SNMPCollector, error) {
	host, port, err := parseSNMPTarget(target)
	if err != nil {
		return nil, err
	}
	if len(username) > 32 || strings.TrimSpace(username) == "" || strings.ContainsFunc(username, unicode.IsControl) ||
		authPasswordFile == "" || privPasswordFile == "" {
		return nil, errors.New("SNMPv3 username and both password files are required")
	}
	return &SNMPCollector{
		host: host, port: port, username: username, authPasswordFile: authPasswordFile, privPasswordFile: privPasswordFile,
	}, nil
}

func parseSNMPTarget(target string) (string, uint16, error) {
	host := target
	port := uint64(161)
	invalid := errors.New("SNMP target must be one host or IP address with an optional UDP port")
	if parsedHost, rawPort, err := net.SplitHostPort(target); err == nil {
		var portErr error
		port, portErr = strconv.ParseUint(rawPort, 10, 16)
		if portErr != nil || port == 0 {
			return "", 0, invalid
		}
		host = parsedHost
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return host, uint16(port), nil
	}
	dns := strings.TrimSuffix(host, ".")
	if dns == "" || len(dns) > 253 {
		return "", 0, invalid
	}
	for label := range strings.SplitSeq(dns, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' ||
			strings.ContainsFunc(label, func(r rune) bool {
				return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-')
			}) {
			return "", 0, invalid
		}
	}
	return host, uint16(port), nil
}

func (collector *SNMPCollector) Discover(ctx context.Context) (SNMPSnapshot, error) {
	authPassword, err := readProviderPassword(collector.authPasswordFile)
	if err != nil || len(authPassword) < 8 {
		return SNMPSnapshot{}, errors.New("SNMP authentication password file must contain at least eight bytes")
	}
	privPassword, err := readProviderPassword(collector.privPasswordFile)
	if err != nil || len(privPassword) < 8 {
		return SNMPSnapshot{}, errors.New("SNMP privacy password file must contain at least eight bytes")
	}
	client := &gosnmp.GoSNMP{
		Target: collector.host, Port: collector.port, Transport: "udp", Context: ctx, Timeout: 2 * time.Second,
		Version: gosnmp.Version3, MsgFlags: gosnmp.AuthPriv, SecurityModel: gosnmp.UserSecurityModel,
		SecurityParameters: &gosnmp.UsmSecurityParameters{
			UserName: collector.username, AuthenticationProtocol: gosnmp.SHA256, PrivacyProtocol: gosnmp.AES,
			AuthenticationPassphrase: authPassword, PrivacyPassphrase: privPassword,
		},
	}
	if err := client.Connect(); err != nil {
		return SNMPSnapshot{}, errors.New("cannot connect to the configured SNMP device")
	}
	defer client.Conn.Close()

	systemOIDs := []string{snmpSystemName, snmpSystemDescription, snmpSystemObject, snmpInterfaceCount}
	response, err := client.Get(systemOIDs)
	if err != nil {
		return SNMPSnapshot{}, errors.New("cannot read authenticated SNMPv3 system information")
	}
	engineID, ok := verifiedSNMPEngine(response)
	if !ok || !matchSNMPVariables(response.Variables, systemOIDs) {
		return SNMPSnapshot{}, errors.New("SNMP device did not return authenticated system information")
	}

	count := snmpInteger(response.Variables[3])
	if count < 0 || count > maxSNMPInterfaces {
		return SNMPSnapshot{}, errors.New("SNMP device did not return a supported interface count")
	}
	snapshot := SNMPSnapshot{
		EngineID: hex.EncodeToString([]byte(engineID)),
		Name:     snmpText(response.Variables[0]), Description: snmpText(response.Variables[1]),
	}
	if variable := response.Variables[2]; variable.Type == gosnmp.ObjectIdentifier {
		if oid, ok := variable.Value.(string); ok && len(oid) <= maxSNMPTextBytes {
			snapshot.SystemOID = oid
		}
	}
	if snapshot.Name == "" {
		snapshot.Name = "SNMP device " + snapshot.EngineID
	}
	indices, err := readSNMPIndices(client, engineID, int(count))
	if err != nil {
		return SNMPSnapshot{}, err
	}
	for offset := 0; offset < len(indices); offset += snmpBatchInterfaces {
		batch, err := readSNMPInterfaceBatch(client, engineID, indices[offset:min(offset+snmpBatchInterfaces, len(indices))])
		if err != nil {
			return SNMPSnapshot{}, err
		}
		snapshot.Interfaces = append(snapshot.Interfaces, batch...)
	}
	return snapshot, nil
}

type snmpRequests interface {
	Get([]string) (*gosnmp.SnmpPacket, error)
	GetBulk([]string, uint8, uint32) (*gosnmp.SnmpPacket, error)
}

func verifiedSNMPEngine(packet *gosnmp.SnmpPacket) (string, bool) {
	if packet == nil || packet.Version != gosnmp.Version3 || packet.SecurityModel != gosnmp.UserSecurityModel ||
		packet.MsgFlags&gosnmp.AuthPriv != gosnmp.AuthPriv || packet.PDUType != gosnmp.GetResponse || packet.Error != gosnmp.NoError {
		return "", false
	}
	parameters, ok := packet.SecurityParameters.(*gosnmp.UsmSecurityParameters)
	if !ok || len(parameters.AuthoritativeEngineID) < 5 || len(parameters.AuthoritativeEngineID) > 32 {
		return "", false
	}
	return parameters.AuthoritativeEngineID, true
}

func matchSNMPVariables(variables []gosnmp.SnmpPDU, names []string) bool {
	if len(variables) != len(names) {
		return false
	}
	for i, variable := range variables {
		if variable.Name != names[i] {
			return false
		}
	}
	return true
}

func readSNMPIndices(client snmpRequests, engine string, expected int) ([]int32, error) {
	indices := make([]int32, 0, expected)
	if expected == 0 {
		return indices, nil
	}
	cursor := snmpInterfaceIndex
	var last int32
	for {
		packet, err := client.GetBulk([]string{cursor}, 0, 24)
		if err != nil {
			return nil, errors.New("cannot read the SNMP interface index table")
		}
		actual, ok := verifiedSNMPEngine(packet)
		if !ok || actual != engine || len(packet.Variables) == 0 {
			return nil, errors.New("SNMP device did not return an authenticated interface index table")
		}
		for _, entry := range packet.Variables {
			suffix, inTable := strings.CutPrefix(entry.Name, snmpInterfaceIndex+".")
			if !inTable || entry.Type == gosnmp.EndOfMibView {
				if len(indices) != expected {
					return nil, errors.New("SNMP interface count does not match the readable interface table")
				}
				return indices, nil
			}
			index, err := strconv.ParseInt(suffix, 10, 32)
			if err != nil || int32(index) <= last || snmpInteger(entry) != int32(index) || len(indices) == expected {
				return nil, errors.New("SNMP interface indices are inconsistent")
			}
			last, cursor = int32(index), entry.Name
			indices = append(indices, last)
		}
	}
}

func readSNMPInterfaceBatch(client snmpRequests, engine string, indices []int32) ([]SNMPInterface, error) {
	oids := make([]string, 0, len(indices)*len(snmpInterfaceColumns))
	for _, index := range indices {
		suffix := "." + strconv.FormatInt(int64(index), 10)
		for _, column := range snmpInterfaceColumns {
			oids = append(oids, column+suffix)
		}
	}
	packet, err := client.Get(oids)
	if err != nil {
		return nil, errors.New("cannot read SNMP interface attributes")
	}
	actual, ok := verifiedSNMPEngine(packet)
	if !ok || actual != engine || !matchSNMPVariables(packet.Variables, oids) {
		return nil, errors.New("SNMP device did not return authenticated interface attributes")
	}
	interfaces := make([]SNMPInterface, 0, len(indices))
	for i, index := range indices {
		values := packet.Variables[i*len(snmpInterfaceColumns):]
		entry := SNMPInterface{
			Index: index, Description: snmpText(values[0]), Type: max(0, snmpInteger(values[1])),
			MTU: max(0, snmpInteger(values[2])), AdminStatus: snmpAdminStatus(snmpInteger(values[4])),
			OperStatus: snmpOperStatus(snmpInteger(values[5])), Name: snmpText(values[6]),
		}
		if entry.Name == "" {
			entry.Name = entry.Description
		}
		if entry.Name == "" {
			return nil, errors.New("SNMP interface did not return a name or description")
		}
		if value, ok := values[3].Value.([]byte); values[3].Type == gosnmp.OctetString && ok && len(value) <= 32 {
			entry.HardwareAddress = net.HardwareAddr(value).String()
		}
		interfaces = append(interfaces, entry)
	}
	return interfaces, nil
}

func snmpInteger(value gosnmp.SnmpPDU) int32 {
	if value.Type != gosnmp.Integer {
		return -1
	}
	number, ok := value.Value.(int)
	if !ok || number < 0 || int64(number) > 2147483647 {
		return -1
	}
	return int32(number)
}

func snmpText(value gosnmp.SnmpPDU) string {
	data, ok := value.Value.([]byte)
	if value.Type != gosnmp.OctetString || !ok {
		return ""
	}
	text := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(string(data), "\uFFFD"))
	if len(text) > maxSNMPTextBytes {
		text = text[:maxSNMPTextBytes]
		for !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
	}
	return strings.TrimSpace(text)
}

func snmpAdminStatus(value int32) string {
	switch value {
	case 1:
		return "up"
	case 2:
		return "down"
	case 3:
		return "testing"
	default:
		return ""
	}
}

func snmpOperStatus(value int32) string {
	switch value {
	case 4:
		return "unknown"
	case 5:
		return "dormant"
	case 6:
		return "not_present"
	case 7:
		return "lower_layer_down"
	default:
		return snmpAdminStatus(value)
	}
}
