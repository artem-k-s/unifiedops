package main

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/ai-devops/infra-agent/internal/discovery"
	agentv1 "github.com/ai-devops/infra-agent/pkg/proto"
	"google.golang.org/protobuf/proto"
)

const maxDockerSnapshotBytes = 1 << 20

func collectDockerInventory(ctx context.Context, socket string) *agentv1.DockerInventory {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	snapshot, err := discovery.DiscoverDocker(ctx, socket)
	if err != nil {
		log.Print("Docker inventory unavailable")
		return nil
	}
	inventory := &agentv1.DockerInventory{
		Engine: &agentv1.DockerEngine{
			Version: snapshot.Engine.Version, ApiVersion: snapshot.Engine.APIVersion,
			OperatingSystem: snapshot.Engine.OS, Architecture: snapshot.Engine.Arch,
		},
		Containers: make([]*agentv1.DockerContainer, 0, len(snapshot.Containers)),
		Images:     make([]*agentv1.DockerImage, 0, len(snapshot.Images)),
	}
	for _, container := range snapshot.Containers {
		names := make([]string, 0, len(container.Names))
		for _, name := range container.Names {
			names = append(names, strings.TrimPrefix(name, "/"))
		}
		inventory.Containers = append(inventory.Containers, &agentv1.DockerContainer{
			Id: container.ID, Names: names, ImageId: container.ImageID,
			ImageReference: container.ImageReference, State: container.State,
		})
	}
	for _, image := range snapshot.Images {
		inventory.Images = append(inventory.Images, &agentv1.DockerImage{
			Id: image.ID, RepoTags: dockerReferences(image.RepoTags), RepoDigests: dockerReferences(image.RepoDigests),
			SizeBytes: image.Size,
		})
	}
	if proto.Size(inventory) > maxDockerSnapshotBytes {
		log.Print("Docker inventory unavailable: snapshot exceeds the size limit")
		return nil
	}
	if ctx.Err() != nil {
		return nil
	}
	return inventory
}

func dockerReferences(references []string) []string {
	var valid []string
	for _, ref := range references {
		if ref != "" && ref != "<none>:<none>" && ref != "<none>@<none>" {
			valid = append(valid, ref)
		}
	}
	return valid
}
