package security

import (
	"slices"
	"strings"
	"testing"
)

func TestReadTrivyHostScanMatchesVersionedOperatingSystemPackages(t *testing.T) {
	input := `{
	  "SchemaVersion":2, "ArtifactType":"filesystem", "ArtifactName":"/isolated/private-fixture-host-path",
	  "Metadata":{"OS":{"Family":"debian","Name":"13.7"}},
	  "Results":[
	    {"Target":"/isolated/private-target","Class":"os-pkgs","Type":"debian",
	     "Packages":[
	       {"Name":"pkg","Version":"1.0","Release":"3","Epoch":2,"Arch":"amd64"},
	       {"Name":"pkg","Version":"1.0","Release":"3","Epoch":2,"Arch":"amd64"},
	       {"Name":"other","Version":"4.2","Release":"1","Arch":"all"}
	     ],
	     "Vulnerabilities":[
	       {"VulnerabilityID":"CVE-FIXTURE","PkgName":"pkg","InstalledVersion":"2:1.0-3","FixedVersion":"2:1.0-4","Severity":"high"}
	     ]},
	    {"Class":"lang-pkgs","Type":"npm","Vulnerabilities":[{"VulnerabilityID":"ignored","PkgName":"unrelated"}]},
	    {"Class":"secret","Secrets":[{"Match":"private-fixture"}]}
	  ]
	}`
	result, err := ReadTrivyHostScan(strings.NewReader(input))
	want := [][3]string{{"pkg", "2:1.0-3", "amd64"}, {"other", "4.2-1", "all"}}
	if err != nil || result.PackageSource != "dpkg" || result.OSVersion != "13.7" || !slices.Equal(result.PackageIDs, want) ||
		len(result.Findings) != 1 || result.Findings[0].VulnerabilityID != "CVE-FIXTURE" || result.Findings[0].Severity != "HIGH" {
		t.Fatalf("unexpected host report: %+v (%v)", result, err)
	}

	for name, invalid := range map[string]string{
		"wrong artifact":    strings.Replace(input, `"filesystem"`, `"container_image"`, 1),
		"mismatched distro": strings.Replace(input, `"Family":"debian"`, `"Family":"alpine"`, 1),
		"unknown package":   strings.Replace(input, `"InstalledVersion":"2:1.0-3"`, `"InstalledVersion":"2:1.0-4"`, 1),
		"missing version":   strings.Replace(input, `"Version":"1.0"`, `"Version":""`, 1),
		"invalid report":    input + ` {}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadTrivyHostScan(strings.NewReader(invalid)); err == nil {
				t.Fatal("accepted invalid report evidence")
			}
		})
	}
}
