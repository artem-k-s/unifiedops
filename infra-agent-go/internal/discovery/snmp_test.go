package discovery

import (
	"slices"
	"strconv"
	"testing"

	"github.com/gosnmp/gosnmp"
)

const fixtureSNMPEngine = "\x80\x00\x00\x01\x05fixture"

type fixtureSNMPClient struct {
	get  func([]string) (*gosnmp.SnmpPacket, error)
	bulk func([]string, uint8, uint32) (*gosnmp.SnmpPacket, error)
}

func (client fixtureSNMPClient) Get(oids []string) (*gosnmp.SnmpPacket, error) {
	return client.get(oids)
}

func (client fixtureSNMPClient) GetBulk(oids []string, nonRepeaters uint8, repetitions uint32) (*gosnmp.SnmpPacket, error) {
	return client.bulk(oids, nonRepeaters, repetitions)
}

func snmpFixturePacket(variables ...gosnmp.SnmpPDU) *gosnmp.SnmpPacket {
	return &gosnmp.SnmpPacket{
		Version: gosnmp.Version3, MsgFlags: gosnmp.AuthPriv, PDUType: gosnmp.GetResponse,
		SecurityModel: gosnmp.UserSecurityModel, SecurityParameters: &gosnmp.UsmSecurityParameters{AuthoritativeEngineID: fixtureSNMPEngine},
		Variables: variables,
	}
}

func TestSNMPTargetRequiresOneEndpoint(t *testing.T) {
	for target, expectedPort := range map[string]uint16{
		"switch.example.test": 161, "192.0.2.12": 161, "2001:db8::1": 161, "[2001:db8::1]:1161": 1161,
	} {
		host, port, err := parseSNMPTarget(target)
		if err != nil || host == "" || port != expectedPort {
			t.Fatalf("parse target %q: %q:%d (%v)", target, host, port, err)
		}
	}
	for _, target := range []string{
		"", "192.0.2.0/24", "192.0.2.1,192.0.2.2", "https://switch.example.test",
		"switch.example.test:0", "switch.example.test:70000", "@example.test", "switch..example",
	} {
		if host, _, err := parseSNMPTarget(target); err == nil || host != "" {
			t.Fatalf("accepted non-endpoint target %q", target)
		}
	}
	if _, err := NewSNMPCollector("switch.example.test", "inventory", "auth-file", ""); err == nil {
		t.Fatal("collector accepted missing privacy credentials")
	}
}

func TestSNMPMatchesAuthenticatedInterfaceTable(t *testing.T) {
	var previous []string
	client := fixtureSNMPClient{
		bulk: func(oids []string, nonRepeaters uint8, repetitions uint32) (*gosnmp.SnmpPacket, error) {
			if nonRepeaters != 0 || repetitions != 24 {
				t.Fatal("unexpected interface batch options")
			}
			previous = append(previous, oids...)
			if len(previous) == 1 {
				return snmpFixturePacket(
					gosnmp.SnmpPDU{Name: snmpInterfaceIndex + ".3", Type: gosnmp.Integer, Value: 3},
					gosnmp.SnmpPDU{Name: snmpInterfaceIndex + ".24", Type: gosnmp.Integer, Value: 24},
				), nil
			}
			return snmpFixturePacket(gosnmp.SnmpPDU{Name: snmpInterfaceColumns[0] + ".3", Type: gosnmp.OctetString}), nil
		},
		get: func(oids []string) (*gosnmp.SnmpPacket, error) {
			values := []struct {
				kind  gosnmp.Asn1BER
				value any
			}{
				{gosnmp.OctetString, []byte("uplink\nfixture")},
				{gosnmp.Integer, 6}, {gosnmp.Integer, 9000},
				{gosnmp.OctetString, []byte{2, 0, 0x5e, 0x10, 0, 3}},
				{gosnmp.Integer, 1}, {gosnmp.Integer, 7}, {gosnmp.NoSuchInstance, nil},
			}
			if len(oids) != 2*len(values) {
				t.Fatalf("unexpected fixed fields: %v", oids)
			}
			result := make([]gosnmp.SnmpPDU, 0, len(oids))
			for _, index := range []int{3, 24} {
				for i, value := range values {
					if got := oids[len(result)]; got != snmpInterfaceColumns[i]+"."+strconv.Itoa(index) {
						t.Fatalf("unexpected object identifier: %s", got)
					}
					result = append(result, gosnmp.SnmpPDU{Name: oids[len(result)], Type: value.kind, Value: value.value})
				}
			}
			return snmpFixturePacket(result...), nil
		},
	}
	indices, err := readSNMPIndices(client, fixtureSNMPEngine, 2)
	if err != nil || !slices.Equal(indices, []int32{3, 24}) ||
		!slices.Equal(previous, []string{snmpInterfaceIndex, snmpInterfaceIndex + ".24"}) {
		t.Fatalf("unexpected interface indices: %v, %v (%v)", indices, previous, err)
	}
	interfaces, err := readSNMPInterfaceBatch(client, fixtureSNMPEngine, indices)
	if err != nil || len(interfaces) != 2 {
		t.Fatalf("unexpected interface details: %v (%v)", interfaces, err)
	}
	first := interfaces[0]
	if first.Name != "uplink fixture" || first.MTU != 9000 || first.Type != 6 ||
		first.AdminStatus != "up" || first.OperStatus != "lower_layer_down" || first.HardwareAddress != "02:00:5e:10:00:03" {
		t.Fatalf("unsupported interface normalization: %+v", first)
	}
}

func TestSNMPRejectsIncompleteOrUnverifiedTable(t *testing.T) {
	validIndex := gosnmp.SnmpPDU{Name: snmpInterfaceIndex + ".1", Type: gosnmp.Integer, Value: 1}
	ended := gosnmp.SnmpPDU{Name: snmpInterfaceColumns[0] + ".1", Type: gosnmp.OctetString}
	for name, tweak := range map[string]func(*gosnmp.SnmpPacket){
		"incomplete": func(packet *gosnmp.SnmpPacket) {},
		"duplicate":  func(packet *gosnmp.SnmpPacket) { packet.Variables[1] = validIndex },
		"plaintext":  func(packet *gosnmp.SnmpPacket) { packet.MsgFlags = gosnmp.AuthNoPriv },
		"wrong engine": func(packet *gosnmp.SnmpPacket) {
			packet.SecurityParameters = &gosnmp.UsmSecurityParameters{AuthoritativeEngineID: "different"}
		},
		"permission error": func(packet *gosnmp.SnmpPacket) { packet.Error = gosnmp.AuthorizationError },
	} {
		t.Run(name, func(t *testing.T) {
			client := fixtureSNMPClient{bulk: func([]string, uint8, uint32) (*gosnmp.SnmpPacket, error) {
				packet := snmpFixturePacket(validIndex, ended)
				tweak(packet)
				return packet, nil
			}}
			if rows, err := readSNMPIndices(client, fixtureSNMPEngine, 2); err == nil || len(rows) != 0 {
				t.Fatalf("trusted an incomplete interface collection: %v (%v)", rows, err)
			}
		})
	}
}
