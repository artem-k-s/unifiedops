package security

import (
	"fmt"
	"strings"
	"testing"
)

func TestReadTrivyImageScan(t *testing.T) {
	digest := strings.Repeat("a", 64)
	valid := fmt.Sprintf(`{
		"SchemaVersion":2,"ArtifactType":"container_image","ArtifactName":"example@sha256:%s",
		"Results":[
			{"Class":"os-pkgs","Type":"debian","Vulnerabilities":[
				{"VulnerabilityID":"CVE-TEST","PkgName":"example","InstalledVersion":"1","FixedVersion":"2","Severity":"high","Description":"unused"},
				{"VulnerabilityID":"CVE-TEST","PkgName":"example","InstalledVersion":"1","FixedVersion":"2","Severity":"high"}
			]},
			{"Class":"secret","Secrets":[{"Match":"ignored"}]}
		]
	}`, digest)
	report, err := ReadTrivyImageScan(strings.NewReader(valid))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.ManifestDigests) != 1 || report.ManifestDigests[0] != "sha256:"+digest ||
		len(report.Findings) != 1 || report.Findings[0].Severity != "HIGH" ||
		report.Findings[0].Ecosystem != "debian" || report.Findings[0].FixedVersion != "2" {
		t.Fatalf("unexpected normalized report: %+v", report)
	}
	for name, input := range map[string]string{
		"mutable tag":     strings.Replace(valid, "example@sha256:"+digest, "example:latest", 1),
		"wrong schema":    strings.Replace(valid, `"SchemaVersion":2`, `"SchemaVersion":1`, 1),
		"missing version": strings.Replace(valid, `"InstalledVersion":"1"`, `"InstalledVersion":""`, 1),
		"non-image":       strings.Replace(valid, "container_image", "filesystem", 1),
		"trailing value":  valid + "{}",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadTrivyImageScan(strings.NewReader(input)); err == nil {
				t.Fatal("accepted invalid report")
			}
		})
	}
}
