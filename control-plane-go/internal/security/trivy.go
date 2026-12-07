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

type ImageIdentity struct {
	ImageID         string
	ManifestDigests []string
}

type TrivyImageScan struct {
	ImageIdentity
	ScannedAt *time.Time
	Findings  []Finding
}

type trivyReport struct {
	SchemaVersion int
	ArtifactType  string
	ArtifactName  string
	CreatedAt     *time.Time
	Metadata      struct {
		ImageID     string
		RepoDigests []string
		OS          struct{ Family, Name string }
	}
	Results []trivyResult
}

type trivyResult struct {
	Class, Type     string
	Packages        []trivyOSPackage
	Vulnerabilities []struct {
		VulnerabilityID  string
		PkgName          string
		InstalledVersion string
		FixedVersion     string
		Severity         string
	}
}

type trivyOSPackage struct {
	Name    string
	Version string
	Release string
	Epoch   int
	Arch    string
}

// ReadTrivyImageScan keeps only package vulnerability data and immutable image identities.
func ReadTrivyImageScan(reader io.Reader) (TrivyImageScan, error) {
	var report trivyReport
	if err := decodeReport(reader, &report); err != nil {
		return TrivyImageScan{}, err
	}
	if report.SchemaVersion != 2 || report.ArtifactType != "container_image" {
		return TrivyImageScan{}, errors.New("expected a Trivy v2 container image report")
	}

	references := append(report.Metadata.RepoDigests, report.ArtifactName)
	references = slices.DeleteFunc(references, func(ref string) bool { return !strings.Contains(ref, "@") })
	identity, err := trivyImageIdentity(report.Metadata.ImageID, references)
	if err != nil {
		return TrivyImageScan{}, err
	}
	findings, err := normalizeTrivyPackageFindings(report.Results)
	if err != nil {
		return TrivyImageScan{}, err
	}
	return TrivyImageScan{ImageIdentity: identity, ScannedAt: optionalReportTime(report.CreatedAt), Findings: findings}, nil
}

func normalizeTrivyPackageFindings(results []trivyResult) ([]Finding, error) {
	findings := make([]Finding, 0)
	seen := make(map[Finding]struct{})
	hasPackageResults := false
	for _, result := range results {
		if result.Class != "os-pkgs" && result.Class != "lang-pkgs" {
			continue
		}
		hasPackageResults = true
		for _, vuln := range result.Vulnerabilities {
			if vuln.VulnerabilityID == "" || vuln.PkgName == "" || vuln.InstalledVersion == "" {
				return nil, errors.New("report contains an incomplete package finding")
			}
			finding := Finding{
				VulnerabilityID: vuln.VulnerabilityID, Package: vuln.PkgName,
				InstalledVersion: vuln.InstalledVersion, FixedVersion: vuln.FixedVersion,
				Severity: normalizeSeverity(vuln.Severity), Class: result.Class, Ecosystem: result.Type,
			}
			if _, duplicate := seen[finding]; !duplicate {
				seen[finding] = struct{}{}
				findings = append(findings, finding)
			}
		}
	}
	if !hasPackageResults {
		return nil, errors.New("report does not contain package scan results")
	}
	return findings, nil
}

func decodeReport(reader io.Reader, report any) error {
	decoder := json.NewDecoder(reader)
	if err := decoder.Decode(report); err != nil {
		return err
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return err
		}
		return errors.New("expected a single JSON report")
	}
	return nil
}

func trivyImageIdentity(imageID string, references []string) (ImageIdentity, error) {
	identity := ImageIdentity{ImageID: imageID, ManifestDigests: make([]string, 0)}
	if imageID != "" && !isSHA256Digest(imageID) {
		return ImageIdentity{}, errors.New("invalid image configuration digest")
	}
	for _, ref := range references {
		digest := ref
		if _, value, found := strings.Cut(ref, "@"); found {
			digest = value
		}
		if isSHA256Digest(digest) {
			identity.ManifestDigests = append(identity.ManifestDigests, digest)
		}
	}
	slices.Sort(identity.ManifestDigests)
	identity.ManifestDigests = slices.Compact(identity.ManifestDigests)
	if imageID == "" && len(identity.ManifestDigests) == 0 {
		return ImageIdentity{}, errors.New("report does not identify an immutable image")
	}
	return identity, nil
}

func optionalReportTime(value *time.Time) *time.Time {
	if value == nil || value.IsZero() {
		return nil
	}
	return value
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
