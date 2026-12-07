package security

import (
	"cmp"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"

	packageurl "github.com/package-url/packageurl-go"
)

const MaxTrivySBOMBytes = 8 << 20
const maxSBOMComponents = 20000
const maxComponentLicenses = 32

type TrivyImageSBOM struct {
	ImageIdentity
	SpecVersion string
	GeneratedAt *time.Time
	Components  []SBOMComponent
}

type SBOMComponent struct {
	Type      string   `json:"type"`
	Name      string   `json:"name"`
	Version   string   `json:"version"`
	Group     string   `json:"group,omitempty"`
	PURL      string   `json:"purl,omitempty"`
	Ecosystem string   `json:"ecosystem,omitempty"`
	Licenses  []string `json:"licenses,omitempty"`
}

type cyclonedxProperty struct{ Name, Value string }

type cyclonedxComponent struct {
	Type, Name, Version, Group, PURL string
	Properties                       []cyclonedxProperty
	Components                       []cyclonedxComponent
	Licenses                         []struct {
		License    struct{ ID, Name string }
		Expression string
	}
}

type cyclonedxSBOM struct {
	BOMFormat, SpecVersion string
	Metadata               struct {
		Timestamp *time.Time
		Component cyclonedxComponent
	}
	Components []cyclonedxComponent
}

// ReadTrivyImageSBOM keeps the immutable image identity and normalized software metadata.
func ReadTrivyImageSBOM(reader io.Reader) (TrivyImageSBOM, error) {
	var document cyclonedxSBOM
	if err := decodeReport(reader, &document); err != nil {
		return TrivyImageSBOM{}, err
	}
	if document.BOMFormat != "CycloneDX" || document.Metadata.Component.Type != "container" ||
		!slices.Contains([]string{"1.4", "1.5", "1.6", "1.7"}, document.SpecVersion) {
		return TrivyImageSBOM{}, errors.New("expected a CycloneDX container image document")
	}
	identity, err := sbomImageIdentity(document.Metadata.Component)
	if err != nil {
		return TrivyImageSBOM{}, err
	}

	type componentKey struct{ kind, name, version, group, purl, ecosystem string }
	packages := make(map[componentKey]SBOMComponent)
	pending := append(document.Components, document.Metadata.Component.Components...)
	if len(pending) > maxSBOMComponents {
		return TrivyImageSBOM{}, errors.New("too many SBOM components")
	}
	for i := 0; i < len(pending); i++ {
		component := pending[i]
		if len(component.Components) > maxSBOMComponents-len(pending) {
			return TrivyImageSBOM{}, errors.New("too many SBOM components")
		}
		pending = append(pending, component.Components...)
		if !isSoftwareComponent(component) {
			continue
		}
		item := normalizeSBOMComponent(component)
		key := componentKey{item.Type, item.Name, item.Version, item.Group, item.PURL, item.Ecosystem}
		if previous, found := packages[key]; found {
			item.Licenses = normalizedLicenses(append(previous.Licenses, item.Licenses...))
		}
		packages[key] = item
	}

	items := make([]SBOMComponent, 0, len(packages))
	for _, item := range packages {
		items = append(items, item)
	}
	slices.SortFunc(items, func(a, b SBOMComponent) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version),
			cmp.Compare(a.Group, b.Group), cmp.Compare(a.PURL, b.PURL), cmp.Compare(a.Ecosystem, b.Ecosystem))
	})
	return TrivyImageSBOM{
		ImageIdentity: identity, SpecVersion: document.SpecVersion,
		GeneratedAt: optionalReportTime(document.Metadata.Timestamp), Components: items,
	}, nil
}

func sbomImageIdentity(root cyclonedxComponent) (ImageIdentity, error) {
	var imageID string
	var references []string
	for _, property := range root.Properties {
		switch property.Name {
		case "aquasecurity:trivy:ImageID":
			if !isSHA256Digest(property.Value) || (imageID != "" && imageID != property.Value) {
				return ImageIdentity{}, errors.New("conflicting or invalid SBOM image configuration digests")
			}
			imageID = property.Value
		case "aquasecurity:trivy:RepoDigest":
			references = append(references, property.Value)
		}
	}
	if len(root.PURL) <= 2048 {
		if purl, err := packageurl.FromString(root.PURL); err == nil && purl.Type == packageurl.TypeOCI {
			references = append(references, purl.Version)
		}
	}
	return trivyImageIdentity(imageID, references)
}

func isSoftwareComponent(component cyclonedxComponent) bool {
	switch component.Type {
	case "application", "framework", "library", "operating-system":
		return validSBOMText(component.Name, 512) && validSBOMText(component.Version, 256)
	default:
		return false
	}
}

func normalizeSBOMComponent(component cyclonedxComponent) SBOMComponent {
	item := SBOMComponent{
		Type: component.Type, Name: strings.TrimSpace(component.Name), Version: strings.TrimSpace(component.Version),
	}
	if validSBOMText(component.Group, 256) {
		item.Group = strings.TrimSpace(component.Group)
	}
	for _, property := range component.Properties {
		if property.Name == "aquasecurity:trivy:PkgType" && validSBOMToken(property.Value) {
			item.Ecosystem = property.Value
			break
		}
	}
	if validSBOMText(component.PURL, 2048) {
		if purl, err := packageurl.FromString(component.PURL); err == nil {
			purl.Subpath = ""
			purl.Qualifiers = slices.DeleteFunc(purl.Qualifiers, func(q packageurl.Qualifier) bool {
				return (q.Key != "arch" && q.Key != "distro") || !validSBOMToken(q.Value)
			})
			if validSBOMText(purl.Name, 512) && validSBOMText(purl.Version, 256) {
				item.PURL = purl.String()
				if item.Ecosystem == "" && validSBOMToken(purl.Type) {
					item.Ecosystem = purl.Type
				}
			}
		}
	}
	for _, entry := range component.Licenses {
		value := cmp.Or(entry.Expression, entry.License.ID, entry.License.Name)
		if validSBOMText(value, 256) {
			item.Licenses = append(item.Licenses, strings.TrimSpace(value))
		}
	}
	item.Licenses = normalizedLicenses(item.Licenses)
	return item
}

func normalizedLicenses(licenses []string) []string {
	slices.Sort(licenses)
	licenses = slices.Compact(licenses)
	return licenses[:min(len(licenses), maxComponentLicenses)]
}

func validSBOMText(value string, maxBytes int) bool {
	return len(value) <= maxBytes && strings.TrimSpace(value) != "" &&
		!strings.ContainsFunc(value, unicode.IsControl)
}

func validSBOMToken(value string) bool {
	return value != "" && len(value) <= 128 && !strings.ContainsFunc(value, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._+-", r))
	})
}
