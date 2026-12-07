package grpc

import (
	"strings"
	"unicode/utf8"

	pb "github.com/ai-devops/control-plane/api/proto"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const maxVMwareObjects = 4096
const maxVMwareSnapshotBytes = 1 << 20

func validateVMwareInventory(snapshot *pb.VMwareInventory) error {
	if snapshot == nil {
		return nil
	}
	if len(snapshot.Hosts)+len(snapshot.VirtualMachines) > maxVMwareObjects || proto.Size(snapshot) > maxVMwareSnapshotBytes {
		return status.Error(codes.InvalidArgument, "VMware inventory exceeds the size limit")
	}
	instanceID, err := uuid.Parse(snapshot.InstanceId)
	if err != nil || instanceID == uuid.Nil || instanceID.String() != snapshot.InstanceId ||
		!validInventoryLabel(snapshot.Name) || strings.TrimSpace(snapshot.Name) == "" ||
		!validInventoryLabel(snapshot.Version) || !validInventoryLabel(snapshot.Build) {
		return status.Error(codes.InvalidArgument, "VMware inventory has invalid vCenter metadata")
	}
	hostIDs := make(map[string]struct{}, len(snapshot.Hosts))
	for _, host := range snapshot.Hosts {
		if !validVMwareObject(host.GetId(), host.GetName(), hostIDs) || !validInventoryLabel(host.GetConnectionState()) ||
			!validInventoryLabel(host.GetVersion()) || host.GetCpuThreads() < 0 || host.GetMemoryBytes() < 0 {
			return status.Error(codes.InvalidArgument, "VMware inventory contains an invalid or repeated host")
		}
	}
	vmIDs := make(map[string]struct{}, len(snapshot.VirtualMachines))
	for _, vm := range snapshot.VirtualMachines {
		if !validVMwareObject(vm.GetId(), vm.GetName(), vmIDs) || !validInventoryLabel(vm.GetPowerState()) ||
			(vm.GetHostId() != "" && !validVMwareID(vm.GetHostId())) || vm.GetCpuCount() < 0 || vm.GetMemoryMib() < 0 {
			return status.Error(codes.InvalidArgument, "VMware inventory contains an invalid or repeated virtual machine")
		}
	}
	return nil
}

func validVMwareObject(id, name string, seen map[string]struct{}) bool {
	if !validVMwareID(id) || !validInventoryLabel(name) || strings.TrimSpace(name) == "" {
		return false
	}
	if _, found := seen[id]; found {
		return false
	}
	seen[id] = struct{}{}
	return true
}

func validVMwareID(value string) bool {
	return value != "" && len(value) <= 128 && strings.TrimSpace(value) == value && validInventoryLabel(value)
}

func validInventoryLabel(value string) bool {
	return len(value) <= 512 && utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}
