# ADR-0005. VMware inventory through an enrolled gateway

- Status: Accepted
- Date: 2026-12-07

## Context

vCenter credentials and network access belong on the infrastructure side of the deployment. The existing agent channel already authenticates the collector and binds reports to an organization. VMware inventory needs stable object identities and current placement of a VM independently of changes to its name.

## Decision

- An enrolled agent can read one explicitly configured vCenter. The gateway uses a read-only vSphere account, HTTPS with certificate and hostname verification, and a local password file. The adapter uses govmomi and requests a fixed set of inventory properties.
- The gateway sends only normalized metadata. Its VMware section is a successful observation of the objects visible to that vSphere account.
- Asset identity includes the gateway scope, vCenter instance UUID, object kind, and Managed Object ID for ESXi hosts and VMs. The control plane retains agent and organization ownership through the existing graph. Deploy one gateway per vCenter and organization.
- A missing VMware section retains the previous observation. A successful section reconciles VMware objects and removes stale VM placement links. Relationships resolve only within the observed inventory and the gateway's current scope.

## Consequences

The catalog can show vCenter, ESXi hosts, and VMs with the same authorization rules as local inventory. Moving a VM within a vCenter updates placement when its Managed Object ID persists. Discovery from a different gateway or vCenter creates distinct asset records. The simulator verifies SOAP transport and object mapping. vSphere permissions and compatibility with customer vCenter versions require validation in deployment.
