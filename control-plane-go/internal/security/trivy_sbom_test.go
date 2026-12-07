package security

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestReadTrivyImageSBOM(t *testing.T) {
	configDigest := "sha256:" + strings.Repeat("a", 64)
	manifestDigest := "sha256:" + strings.Repeat("b", 64)
	input := strings.NewReplacer("CONFIG_DIGEST", configDigest, "MANIFEST_DIGEST", manifestDigest).Replace(`{
		"bomFormat":"CycloneDX","specVersion":"1.6","metadata":{
			"timestamp":"2026-12-01T10:00:00Z",
			"component":{"type":"container","name":"example:latest","properties":[
				{"name":"aquasecurity:trivy:ImageID","value":"CONFIG_DIGEST"},
				{"name":"aquasecurity:trivy:RepoDigest","value":"example@MANIFEST_DIGEST"}
			]}
		},
		"components":[
			{"type":"library","name":"libexample","version":"1","group":"system",
			 "purl":"pkg:apk/alpine/libexample@1?arch=x86_64&distro=3.24.4&repository_url=private-fixture-index#private-fixture-path",
			 "properties":[{"name":"aquasecurity:trivy:PkgType","value":"alpine"},{"name":"credentials","value":"private-fixture-data"}],
			 "licenses":[{"license":{"id":"MIT","url":"https://private-fixture-license.test"}}],
			 "description":"private-fixture-description"},
			{"type":"library","name":"libexample","version":"1","group":"system",
			 "purl":"pkg:apk/alpine/libexample@1?arch=x86_64&distro=3.24.4",
			 "properties":[{"name":"aquasecurity:trivy:PkgType","value":"alpine"}],
			 "licenses":[{"expression":"Apache-2.0 OR MIT"}]},
			{"type":"application","name":"bin/application","components":[
				{"type":"operating-system","name":"Alpine Linux","version":"3.24"}
			]},
			{"type":"file","name":"/private-fixture-file","version":"1"}
		],
		"vulnerabilities":[{"id":"private-fixture-vulnerability"}]
	}`)
	document, err := ReadTrivyImageSBOM(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if document.ImageID != configDigest || !slices.Equal(document.ManifestDigests, []string{manifestDigest}) ||
		document.SpecVersion != "1.6" || document.GeneratedAt == nil || len(document.Components) != 2 {
		t.Fatalf("unexpected normalized SBOM: %+v", document)
	}
	pkg := document.Components[0]
	if pkg.Name != "libexample" || pkg.Version != "1" || pkg.Ecosystem != "alpine" ||
		pkg.PURL != "pkg:apk/alpine/libexample@1?arch=x86_64&distro=3.24.4" ||
		!slices.Equal(pkg.Licenses, []string{"Apache-2.0 OR MIT", "MIT"}) {
		t.Fatalf("unexpected package data: %+v", pkg)
	}
	output, err := json.Marshal(document.Components)
	if err != nil || strings.Contains(string(output), "private-fixture") {
		t.Fatalf("unexpected raw metadata in normalized SBOM: %s (%v)", output, err)
	}

	for name, invalid := range map[string]string{
		"trailing JSON":  input + " {}",
		"unsupported":    strings.Replace(input, `"specVersion":"1.6"`, `"specVersion":"2.0"`, 1),
		"non-image":      strings.Replace(input, `"type":"container"`, `"type":"application"`, 1),
		"invalid config": strings.Replace(input, configDigest, "latest", 1),
		"conflict": strings.Replace(input, `"name":"aquasecurity:trivy:RepoDigest","value":"example@`+manifestDigest+`"`,
			`"name":"aquasecurity:trivy:ImageID","value":"`+manifestDigest+`"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadTrivyImageSBOM(strings.NewReader(invalid)); err == nil {
				t.Fatal("accepted invalid CycloneDX document")
			}
		})
	}
}

func TestReadTrivyImageSBOMAllowsManifestPURLAndEmptyPackages(t *testing.T) {
	digest := strings.Repeat("c", 64)
	input := fmt.Sprintf(`{"bomFormat":"CycloneDX","specVersion":"1.6","metadata":{"component":{
		"type":"container","purl":"pkg:oci/example@sha256%%3A%s"
	}}}`, digest)
	report, err := ReadTrivyImageSBOM(strings.NewReader(input))
	if err != nil || report.ImageID != "" || !slices.Equal(report.ManifestDigests, []string{"sha256:" + digest}) ||
		report.Components == nil || len(report.Components) != 0 {
		t.Fatalf("unexpected empty SBOM: %+v (%v)", report, err)
	}
	if _, err := ReadTrivyImageSBOM(strings.NewReader(strings.Replace(input, "sha256%3A"+digest, "latest", 1))); err == nil {
		t.Fatal("accepted a mutable container reference")
	}
}
