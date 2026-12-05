package security

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
)

const MaxTrivyReportBytes = 8 << 20

type Finding struct {
	VulnerabilityID  string `json:"vulnerability_id"`
	Package          string `json:"package"`
	InstalledVersion string `json:"installed_version"`
	FixedVersion     string `json:"fixed_version,omitempty"`
	Severity         string `json:"severity"`
	Class            string `json:"class"`
	Ecosystem        string `json:"ecosystem,omitempty"`
}

type TrivyImageScan struct {
	ImageID         string
	ManifestDigests []string
	ScannedAt       *time.Time
	Findings        []Finding
}

type trivyReport struct {
	SchemaVersion int
	ArtifactType  string
	ArtifactName  string
	CreatedAt     *time.Time
	Metadata      struct {
		ImageID     string
		RepoDigests []string
	}
	Results []struct {
		Class           string
		Type            string
		Vulnerabilities []struct {
			VulnerabilityID  string
			PkgName          string
			InstalledVersion string
			FixedVersion     string
			Severity         string
		}
	}
}

// ReadTrivyImageScan keeps only package vulnerability data and immutable image identities.
func ReadTrivyImageScan(reader io.Reader) (TrivyImageScan, error) {
	var report trivyReport
	decoder := json.NewDecoder(reader)
	if err := decoder.Decode(&report); err != nil {
		return TrivyImageScan{}, err
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return TrivyImageScan{}, err
		}
		return TrivyImageScan{}, errors.New("expected a single Trivy report")
	}
	if report.SchemaVersion != 2 || report.ArtifactType != "container_image" {
		return TrivyImageScan{}, errors.New("expected a Trivy v2 container image report")
	}

	scan := TrivyImageScan{
		ImageID: report.Metadata.ImageID, ScannedAt: report.CreatedAt,
		Findings: make([]Finding, 0), ManifestDigests: make([]string, 0),
	}
	if scan.ImageID != "" && !isSHA256Digest(scan.ImageID) {
		return TrivyImageScan{}, errors.New("invalid image configuration digest")
	}
	for _, ref := range append(report.Metadata.RepoDigests, report.ArtifactName) {
		if _, digest, found := strings.Cut(ref, "@"); found && isSHA256Digest(digest) {
			scan.ManifestDigests = append(scan.ManifestDigests, digest)
		}
	}
	slices.Sort(scan.ManifestDigests)
	scan.ManifestDigests = slices.Compact(scan.ManifestDigests)
	if scan.ImageID == "" && len(scan.ManifestDigests) == 0 {
		return TrivyImageScan{}, errors.New("report does not identify an immutable image")
	}
	if scan.ScannedAt != nil && scan.ScannedAt.IsZero() {
		scan.ScannedAt = nil
	}

	seen := make(map[Finding]struct{})
	hasPackageResults := false
	for _, result := range report.Results {
		if result.Class != "os-pkgs" && result.Class != "lang-pkgs" {
			continue
		}
		hasPackageResults = true
		for _, vuln := range result.Vulnerabilities {
			if vuln.VulnerabilityID == "" || vuln.PkgName == "" || vuln.InstalledVersion == "" {
				return TrivyImageScan{}, errors.New("report contains an incomplete package finding")
			}
			finding := Finding{
				VulnerabilityID: vuln.VulnerabilityID, Package: vuln.PkgName,
				InstalledVersion: vuln.InstalledVersion, FixedVersion: vuln.FixedVersion,
				Severity: normalizeSeverity(vuln.Severity), Class: result.Class, Ecosystem: result.Type,
			}
			if _, duplicate := seen[finding]; !duplicate {
				seen[finding] = struct{}{}
				scan.Findings = append(scan.Findings, finding)
			}
		}
	}
	if !hasPackageResults {
		return TrivyImageScan{}, errors.New("report does not contain package scan results")
	}
	return scan, nil
}

func isSHA256Digest(value string) bool {
	hexValue, ok := strings.CutPrefix(value, "sha256:")
	if !ok || len(hexValue) != 64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(hexValue)
	return err == nil
}

func normalizeSeverity(value string) string {
	switch value = strings.ToUpper(value); value {
	case "CRITICAL", "HIGH", "MEDIUM", "LOW":
		return value
	default:
		return "UNKNOWN"
	}
}
