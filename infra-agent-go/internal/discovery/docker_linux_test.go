package discovery

import (
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDockerInventoryQueries(t *testing.T) {
	tests := []struct {
		name      string
		imageCode int
		body      string
		wantError bool
	}{
		{name: "complete snapshot", imageCode: http.StatusOK},
		{name: "failed image query", imageCode: http.StatusForbidden, wantError: true},
		{name: "null list", imageCode: 200, body: "null", wantError: true},
		{name: "missing ID", imageCode: 200, body: `[{"Id":"x"},{}]`, wantError: true},
		{name: "truncated", imageCode: 200, body: `[{"Id":"x"}`, wantError: true},
		{name: "oversized", imageCode: 200, body: strings.Repeat(" ", maxDockerResponseBytes) + "[]", wantError: true},
		{name: "redirect", imageCode: http.StatusMovedPermanently, wantError: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			socket := filepath.Join(t.TempDir(), "docker.sock")
			listener, err := net.Listen("unix", socket)
			if err != nil {
				t.Fatal(err)
			}
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("unexpected method %s", r.Method)
					w.WriteHeader(http.StatusMethodNotAllowed)
					return
				}
				switch r.URL.RequestURI() {
				case "/version":
					_, _ = fmt.Fprint(w, `{"Version":"29.1","ApiVersion":"1.52","Os":"linux","Arch":"amd64"}`)
				case "/containers/json?all=1":
					_, _ = fmt.Fprint(w, `[{"Id":"container-1","Names":["/fixture"],"Image":"example:latest","ImageID":"sha256:example","State":"exited","Ignored":"unused"}]`)
				case "/images/json?all=1":
					if tc.imageCode == http.StatusMovedPermanently {
						http.Redirect(w, r, "/unexpected", tc.imageCode)
						return
					}
					w.WriteHeader(tc.imageCode)
					if tc.body != "" {
						_, _ = fmt.Fprint(w, tc.body)
						return
					}
					_, _ = fmt.Fprint(w, `[{"Id":"sha256:example","RepoTags":["example:latest"],"RepoDigests":["example@sha256:manifest"],"Size":123}]`)
				default:
					t.Errorf("unexpected request %q", r.URL.RequestURI())
					w.WriteHeader(http.StatusNotFound)
				}
			})}
			t.Cleanup(func() { _ = server.Close() })
			go func() { _ = server.Serve(listener) }()

			result, err := DiscoverDocker(t.Context(), socket)
			if tc.wantError {
				if err == nil || !reflect.DeepEqual(result, DockerInventory{}) {
					t.Fatalf("expected no partial inventory, got %+v (%v)", result, err)
				}
				return
			}
			if err != nil || len(result.Containers) != 1 || len(result.Images) != 1 {
				t.Fatalf("unexpected snapshot: %+v (%v)", result, err)
			}
			if result.Engine.Version != "29.1" || result.Containers[0].State != "exited" ||
				result.Containers[0].ImageID != result.Images[0].ID || len(result.Images[0].RepoDigests) != 1 {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
}
