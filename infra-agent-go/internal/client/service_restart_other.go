//go:build !linux

package client

import "context"

func (c *GRPCClient) StartServiceRestarts(context.Context, string) error { return nil }
