// B-02 contract probe: performs real operations through the client generated from the
// NetBox OpenAPI document. Method names are discovered by suffix so that the probe is
// robust to operationId naming details of the schema.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"sort"
	"strings"

	client "e0b02/generated"
)

type listPayload struct {
	Count   int `json:"count"`
	Results []struct {
		Name   string `json:"name"`
		Prefix string `json:"prefix"`
		Vid    int    `json:"vid"`
	} `json:"results"`
}

func findMethod(c *client.Client, suffix string) (reflect.Value, reflect.Type, error) {
	value := reflect.ValueOf(c)
	typ := value.Type()
	var names []string
	for i := 0; i < typ.NumMethod(); i++ {
		names = append(names, typ.Method(i).Name)
		if strings.HasSuffix(typ.Method(i).Name, suffix) {
			return value.Method(i), typ.Method(i).Type, nil
		}
	}
	sort.Strings(names)
	return reflect.Value{}, nil, fmt.Errorf("generated client has no %q method; methods: %v", suffix, names)
}

func callList(ctx context.Context, c *client.Client, suffix string) (int, []string, string, error) {
	methodValue, methodType, err := findMethod(c, suffix)
	if err != nil {
		return 0, nil, "", err
	}
	// Signature: func(ctx context.Context, params *XxxParams, reqEditors ...RequestEditorFn) (*http.Response, error)
	if methodType.NumIn() < 3 {
		return 0, nil, "", fmt.Errorf("%s has an unexpected signature %s", suffix, methodType)
	}
	args := []reflect.Value{reflect.ValueOf(ctx)}
	if methodType.NumIn() >= 4 {
		args = append(args, reflect.Zero(methodType.In(2)))
	}
	out := methodValue.Call(args)
	if len(out) != 2 {
		return 0, nil, "", fmt.Errorf("%s returned %d values", suffix, len(out))
	}
	if !out[1].IsNil() {
		return 0, nil, "", fmt.Errorf("%s transport error: %v", suffix, out[1].Interface())
	}
	resp, ok := out[0].Interface().(*http.Response)
	if !ok {
		return 0, nil, "", fmt.Errorf("%s did not return *http.Response", suffix)
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(resp.Body)
	if readErr != nil {
		return 0, nil, "", readErr
	}
	if resp.StatusCode != http.StatusOK {
		return 0, nil, "", fmt.Errorf("%s: HTTP %d: %s", suffix, resp.StatusCode, truncate(string(body), 300))
	}
	var payload listPayload
	if unmarshalErr := json.Unmarshal(body, &payload); unmarshalErr != nil {
		return 0, nil, "", fmt.Errorf("%s: response violates the generated list contract: %v", suffix, unmarshalErr)
	}
	items := make([]string, 0, len(payload.Results))
	for _, item := range payload.Results {
		switch {
		case item.Name != "":
			items = append(items, item.Name)
		case item.Prefix != "":
			items = append(items, item.Prefix)
		default:
			items = append(items, fmt.Sprintf("vid:%d", item.Vid))
		}
	}
	return payload.Count, items, resp.Header.Get("API-Version"), nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func main() {
	base := os.Getenv("NETBOX_BASE")
	token := os.Getenv("NETBOX_TOKEN")
	if base == "" || token == "" {
		fmt.Fprintln(os.Stderr, "NETBOX_BASE and NETBOX_TOKEN are required")
		os.Exit(2)
	}
	c, err := client.NewClient(base, client.WithRequestEditorFn(func(ctx context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Token "+token)
		req.Header.Set("Accept", "application/json")
		return nil
	}))
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot build the generated client: %v\n", err)
		os.Exit(1)
	}
	ctx := context.Background()
	checks := []struct {
		suffix   string
		minCount int
	}{
		{"DcimDevicesList", 1},
		{"IpamPrefixesList", 1},
		{"IpamVlansList", 1},
	}
	for _, check := range checks {
		count, items, apiVersion, callErr := callList(ctx, c, check.suffix)
		if callErr != nil {
			fmt.Fprintf(os.Stderr, "FAIL %s: %v\n", check.suffix, callErr)
			os.Exit(1)
		}
		if count < check.minCount {
			fmt.Fprintf(os.Stderr, "FAIL %s: count=%d, expected >= %d\n", check.suffix, count, check.minCount)
			os.Exit(1)
		}
		fmt.Printf("OK %s: count=%d items=%v api-version=%s\n", check.suffix, count, items, apiVersion)
	}
	fmt.Println("GENERATED_CLIENT_CONTRACT_OK")
}
