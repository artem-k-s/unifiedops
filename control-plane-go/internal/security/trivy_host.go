package security

import (
	"errors"
	"io"
	"strconv"
	"strings"
	"time"
)

const MaxTrivyHostReportBytes = 16 << 20
const maxTrivyHostPackages = 20000

type TrivyHostScan struct {
	OSFamily      string
	OSVersion     string
	PackageSource string
	PackageIDs    [][3]string // name, installed version, architecture
	ScannedAt     *time.Time
	Findings      []Finding
}

func ReadTrivyHostScan(input io.Reader) (TrivyHostScan, error) {
	var report trivyReport
	if err := decodeReport(input, &report); err != nil {
		return TrivyHostScan{}, err
	}
	if report.SchemaVersion != 2 || report.ArtifactType != "filesystem" {
		return TrivyHostScan{}, errors.New("expected a Trivy v2 filesystem report")
	}
	var section *trivyResult
	for i, result := range report.Results {
		if result.Class != "os-pkgs" {
			continue
		}
		if section != nil {
			return TrivyHostScan{}, errors.New("expected a single operating system package list")
		}
		section = &report.Results[i]
	}
	if section == nil || section.Type != report.Metadata.OS.Family || !validSBOMText(report.Metadata.OS.Name, 128) {
		return TrivyHostScan{}, errors.New("report does not contain matching operating system metadata and package results")
	}
	source := hostPackageSource(section.Type)
	if source == "" {
		return TrivyHostScan{}, errors.New("unsupported operating system package source")
	}
	if len(section.Packages) == 0 || len(section.Packages) > maxTrivyHostPackages {
		return TrivyHostScan{}, errors.New("report must include the complete supported package list")
	}

	ids := make([][3]string, 0, len(section.Packages))
	seen := make(map[[3]string]struct{}, len(section.Packages))
	versions := make(map[[2]string]struct{}, len(section.Packages))
	for _, pkg := range section.Packages {
		version := trivyHostPackageVersion(pkg)
		if !validSBOMText(pkg.Name, 512) || !validSBOMText(version, 256) || pkg.Epoch < 0 ||
			(pkg.Arch != "" && !validSBOMText(pkg.Arch, 128)) {
			return TrivyHostScan{}, errors.New("report includes an invalid package identity")
		}
		id := [3]string{pkg.Name, version, pkg.Arch}
		if _, exists := seen[id]; !exists {
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
		versions[[2]string{pkg.Name, version}] = struct{}{}
	}
	findings, err := normalizeTrivyPackageFindings([]trivyResult{*section})
	if err != nil {
		return TrivyHostScan{}, err
	}
	for _, finding := range findings {
		if _, ok := versions[[2]string{finding.Package, finding.InstalledVersion}]; !ok {
			return TrivyHostScan{}, errors.New("a finding refers to a package version missing from the report")
		}
	}
	return TrivyHostScan{
		OSFamily: section.Type, OSVersion: report.Metadata.OS.Name, PackageSource: source, PackageIDs: ids,
		ScannedAt: optionalReportTime(report.CreatedAt), Findings: findings,
	}, nil
}

func hostPackageSource(family string) string {
	switch family {
	case "alpine":
		return "apk"
	case "debian", "ubuntu":
		return "dpkg"
	case "almalinux", "amazon", "centos", "fedora", "oracle", "redhat", "rocky", "sles", "opensuse", "opensuse-leap":
		return "rpm"
	default:
		return ""
	}
}

func trivyHostPackageVersion(pkg trivyOSPackage) string {
	if pkg.Version == "" {
		return ""
	}
	version := pkg.Version
	if pkg.Release != "" {
		version += "-" + pkg.Release
	}
	if pkg.Epoch > 0 && !strings.Contains(version, ":") {
		version = strconv.Itoa(pkg.Epoch) + ":" + version
	}
	return version
}
