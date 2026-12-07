package grpc

import (
	"encoding/hex"
	"strings"

	pb "github.com/ai-devops/control-plane/api/proto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const maxSNMPInterfaces = 4096
const maxSNMPSnapshotBytes = 1 << 20

func validateSNMPInventory(snapshot *pb.SNMPInventory) error {
	if snapshot == nil {
		return nil
	}
	if len(snapshot.Interfaces) > maxSNMPInterfaces || proto.Size(snapshot) > maxSNMPSnapshotBytes {
		return status.Error(codes.InvalidArgument, "SNMP inventory exceeds the size limit")
	}
	if len(snapshot.EngineId) < 10 || len(snapshot.EngineId) > 64 || strings.ToLower(snapshot.EngineId) != snapshot.EngineId ||
		!validInventoryLabel(snapshot.Name) || strings.TrimSpace(snapshot.Name) == "" ||
		!validInventoryLabel(snapshot.Description) || !validInventoryLabel(snapshot.SystemOid) {
		return status.Error(codes.InvalidArgument, "SNMP inventory has invalid device metadata")
	}
	if _, err := hex.DecodeString(snapshot.EngineId); err != nil {
		return status.Error(codes.InvalidArgument, "SNMP inventory has an invalid engine ID")
	}
	seen := make(map[int32]struct{}, len(snapshot.Interfaces))
	for _, adapter := range snapshot.Interfaces {
		if adapter.GetIndex() <= 0 || !validInventoryLabel(adapter.GetName()) || strings.TrimSpace(adapter.GetName()) == "" ||
			!validInventoryLabel(adapter.GetDescription()) || !validInventoryLabel(adapter.GetHardwareAddress()) ||
			!validInventoryLabel(adapter.GetAdminStatus()) || !validInventoryLabel(adapter.GetOperStatus()) ||
			adapter.GetMtu() < 0 || adapter.GetType() < 0 {
			return status.Error(codes.InvalidArgument, "SNMP inventory contains an invalid interface")
		}
		if _, ok := seen[adapter.GetIndex()]; ok {
			return status.Error(codes.InvalidArgument, "SNMP inventory contains a repeated interface index")
		}
		seen[adapter.GetIndex()] = struct{}{}
	}
	return nil
}
