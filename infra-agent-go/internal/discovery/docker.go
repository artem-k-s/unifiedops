package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

const maxDockerResponseBytes = 2 << 20

type DockerInventory struct {
	Engine     DockerEngine
	Containers []DockerContainer
	Images     []DockerImage
}

type DockerEngine struct {
	Version    string `json:"Version"`
	APIVersion string `json:"ApiVersion"`
	OS         string `json:"Os"`
	Arch       string `json:"Arch"`
}

type DockerContainer struct {
	ID             string   `json:"Id"`
	Names          []string `json:"Names"`
	ImageID        string   `json:"ImageID"`
	ImageReference string   `json:"Image"`
	State          string   `json:"State"`
}

type DockerImage struct {
	ID          string   `json:"Id"`
	RepoTags    []string `json:"RepoTags"`
	RepoDigests []string `json:"RepoDigests"`
	Size        int64    `json:"Size"`
}

func DiscoverDocker(ctx context.Context, socket string) (DockerInventory, error) {
	var inventory DockerInventory
	if runtime.GOOS != "linux" || !filepath.IsAbs(socket) {
		return inventory, fmt.Errorf("Docker inventory requires an absolute Unix socket path on Linux")
	}
	dialer := &net.Dialer{}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	for _, request := range []struct {
		path string
		dest any
	}{
		{"/version", &inventory.Engine},
		{"/containers/json?all=1", &inventory.Containers},
		{"/images/json?all=1", &inventory.Images},
	} {
		if err := readDockerJSON(ctx, client, request.path, request.dest); err != nil {
			return DockerInventory{}, err
		}
	}
	engine := inventory.Engine
	if !validFields(engine.Version, engine.APIVersion, engine.OS, engine.Arch) {
		return DockerInventory{}, errIncomplete
	}
	for _, c := range inventory.Containers {
		if strings.TrimSpace(c.ID) == "" ||
			!validFields(c.ID, c.ImageID, c.ImageReference, c.State) ||
			len(c.Names) > maxItems || !validFields(c.Names...) {
			return DockerInventory{}, errIncomplete
		}
	}
	for _, image := range inventory.Images {
		if strings.TrimSpace(image.ID) == "" || image.Size < 0 || !validFields(image.ID) ||
			len(image.RepoTags)+len(image.RepoDigests) > maxItems ||
			!validFields(image.RepoTags...) || !validFields(image.RepoDigests...) {
			return DockerInventory{}, errIncomplete
		}
	}
	if strings.TrimSpace(engine.Version) == "" {
		return DockerInventory{}, fmt.Errorf("Docker engine did not report a version")
	}
	return inventory, nil
}

func readDockerJSON(ctx context.Context, client *http.Client, path string, destination any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker"+path, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("read Docker endpoint %s: %w", path, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Docker endpoint %s returned HTTP %d", path, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxDockerResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read Docker endpoint %s: %w", path, err)
	}
	if len(body) > maxDockerResponseBytes {
		return fmt.Errorf("Docker endpoint %s exceeded the inventory response limit", path)
	}
	if !utf8.Valid(body) {
		return errIncomplete
	}
	switch out := destination.(type) {
	case *[]DockerContainer:
		*out, err = decodeList[DockerContainer](ctx, body)
	case *[]DockerImage:
		*out, err = decodeList[DockerImage](ctx, body)
	default:
		err = json.Unmarshal(body, destination)
	}
	if err != nil {
		return errIncomplete
	}
	return ctx.Err()
}
