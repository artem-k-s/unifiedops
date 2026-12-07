# ADR-0006. Authenticated network-device inventory

- Status: Accepted
- Date: 2026-12-07

## Context

Network devices need scoped inventory without an endpoint agent installed on each device. The existing gateway pattern authenticates the collector and binds recorded observations to its organization.

## Decision

- An enrolled gateway reads one explicitly configured endpoint through SNMPv3 authPriv with SHA-256 and AES-128. It uses a read-only principal and local password files. Requests use fixed system identity and IF-MIB object identifiers.
- A complete collection requires the readable interface indices to match the device's reported interface count. Errors omit the section and preserve earlier observations. Device credentials and the configured destination stay on the gateway.
- The model identifies the device by engine ID inside the gateway scope. Each interface is keyed by the device identity and `ifIndex`. This preserves identity on rename. Reassigned indices may represent different ports after a device changes its IF-MIB implementation or reboots.

## Consequences

The graph exposes network devices and their interfaces through existing organization checks. An authenticated read is restricted to what the configured SNMPv3 principal can see. Live device compatibility depends on its supported SNMPv3 algorithms and IF-MIB implementation.
