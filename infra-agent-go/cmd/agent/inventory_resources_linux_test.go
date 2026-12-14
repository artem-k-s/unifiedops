package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
)

// Run without -race. Generate input in the parent and measure one complete
// snapshot per fresh test process, including CPU spent by its child commands.
func TestInventoryResources(t *testing.T) {
	if os.Getenv("UO_INVENTORY_RESOURCES") != "1" {
		t.Skip("opt-in resource measurement")
	}
	if profile := os.Getenv("UO_INVENTORY_PROFILE"); profile != "" {
		measureInventory(t, profile)
		return
	}
	for _, profile := range []string{"typical", "limit", "overflow"} {
		t.Run(profile, func(t *testing.T) {
			dir := t.TempDir()
			count := 1000
			if profile != "typical" {
				count = 32768
			}
			for _, name := range []string{"list-units", "list-unit-files", "packages"} {
				f, err := os.Create(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				w := bufio.NewWriter(f)
				filler := strings.Repeat("x", 156)
				for i := 0; i < count; i++ {
					switch name {
					case "list-units":
						fmt.Fprintf(w, "unit%d.service loaded active running %s\n", i, filler)
					case "list-unit-files":
						fmt.Fprintf(w, "unit%d.service enabled\n", i)
					case "packages":
						fmt.Fprintf(w, "installed\tpkg%d%s\t1\tamd64\n", i, filler)
					}
				}
				if profile == "overflow" && name != "list-unit-files" {
					fmt.Fprint(w, strings.Repeat("x", 4<<20))
				}
				if err := w.Flush(); err != nil {
					t.Fatal(err)
				}
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
			}
			for name, input := range map[string]string{"systemctl": "$1", "dpkg-query": "packages"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexec /bin/cat \"$UO_FIXTURES/"+input+"\"\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			socket := filepath.Join(dir, "docker.sock")
			listener, err := net.Listen("unix", socket)
			if err != nil {
				t.Fatal(err)
			}
			server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/version":
					fmt.Fprint(w, `{"Version":"test"}`)
				case "/containers/json", "/images/json":
					fmt.Fprint(w, "[")
					for i := 0; i < count; i++ {
						if i != 0 {
							fmt.Fprint(w, ",")
						}
						fmt.Fprintf(w, `{"Id":"id-%d","padding":"012345678901234567890123456789"}`, i)
					}
					fmt.Fprint(w, "]")
				default:
					http.NotFound(w, r)
				}
			})}
			defer server.Close()
			go func() { _ = server.Serve(listener) }()
			t.Setenv("UO_INVENTORY_PROFILE", profile)
			t.Setenv("UO_FIXTURES", dir)
			t.Setenv("PATH", dir)
			cmd := exec.Command(os.Args[0], "-test.run=^TestInventoryResources$", "-test.v")
			out, err := cmd.CombinedOutput()
			t.Log(string(out))
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func measureInventory(t *testing.T, profile string) {
	usage := func() time.Duration {
		var self, children syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &self); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Getrusage(syscall.RUSAGE_CHILDREN, &children); err != nil {
			t.Fatal(err)
		}
		return time.Duration(self.Utime.Nano() + self.Stime.Nano() + children.Utime.Nano() + children.Stime.Nano())
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	s := inventorySources{omissions: map[string]uint64{}, dockerSocket: filepath.Join(os.Getenv("UO_FIXTURES"), "docker.sock")}
	// ru_maxrss may include a high-water mark inherited from the fixture generator.
	// Read the current address space's baseline and peak directly from procfs.
	readKiB := func(field string) int64 {
		data, err := os.ReadFile("/proc/self/status")
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			if strings.HasPrefix(line, field) {
				var value int64
				if _, err := fmt.Sscanf(strings.TrimPrefix(line, field), "%d", &value); err != nil {
					t.Fatal(err)
				}
				return value
			}
		}
		t.Fatal("missing RSS counter")
		return 0
	}
	rss := readKiB("VmRSS:")
	cpu := usage()
	r, err := inventorySnapshot(ctx, "test", s)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := proto.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	end := usage()
	peak := readKiB("VmHWM:")
	t.Logf("profile=%s agent_RSS_base=%dKiB peak=%dKiB delta=%dKiB cpu=%s wire=%d", profile, rss, peak, peak-rss, end-cpu, len(payload))
	if r.DockerInventory == nil {
		t.Fatal("missing Docker fixture")
	}
	if ctx.Err() != nil || len(payload) > maxInventoryBytes {
		t.Fatal("cycle exceeded budget")
	}
	switch profile {
	case "typical":
		if len(r.GetServiceInventory().GetServices()) != 1000 || len(r.GetPackageInventory().GetPackages()) != 1000 {
			t.Fatal("incomplete typical snapshot")
		}
	case "limit", "overflow":
		if r.ServiceInventory != nil || r.PackageInventory != nil || s.omissions["services"] != 1 || s.omissions["packages"] != 1 {
			t.Fatal("unsafe partial snapshot")
		}
	default:
		t.Fatal("unknown fixture")
	}
}
