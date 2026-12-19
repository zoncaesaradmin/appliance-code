// api-smoke is the external read-only client. Product binary adapters may call
// apiverify directly instead of shipping this standalone development command.
package main

import (
	"appliance-code/e2etests/apiverify"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	origin := flag.String("base-url", "", "public API origin")
	providerOrigin := flag.String("provider-origin", "", "provider origin; empty discovers installed workspace host metadata")
	operatorOrigin := flag.String("operator-origin", "", "operator origin; empty discovers installed workspace host metadata")
	input := flag.String("checks-file", "", "protected JSON file containing checks and existing session headers")
	product := flag.Bool("product-smoke", false, "run mandatory installed product checks")
	contract := flag.String("contract-file", "", "tested public contract JSON file")
	profile := flag.String("expected-profile", "", "expected installed profile")
	revision := flag.String("expected-revision", "", "tested full source commit")
	miniApps := flag.String("mini-apps", "", "comma-separated smoke app IDs from verified install evidence")
	connectIP := flag.String("connect-ip", "", "dial this IP while preserving the public hostname")
	insecure := flag.Bool("insecure", false, "allow the configured appliance self-signed certificate")
	flag.Parse()
	if *product {
		c, err := apiverify.New(*origin)
		if err == nil {
			err = c.ConfigureConnection(*connectIP, *insecure)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		c.ReadOnly = true
		data, err := os.ReadFile(*contract)
		if err != nil {
			fmt.Fprintln(os.Stderr, "read tested public contract")
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		report, err := c.ProductSmoke(ctx, data, *profile, *revision, os.Getenv("APPLIANCE_ACCESS_TOKEN"), os.Getenv("APPLIANCE_OPERATOR_TOKEN"), apiverify.AudienceOrigins{ProviderOrigin: *providerOrigin, OperatorOrigin: *operatorOrigin})
		if err == nil && *miniApps != "" {
			err = c.MiniAppSmoke(ctx, &report, strings.Split(*miniApps, ","), os.Getenv("APPLIANCE_MINI_APP_SESSIONS_FILE"))
		}
		if writeErr := json.NewEncoder(os.Stdout).Encode(report); writeErr != nil {
			fmt.Fprintln(os.Stderr, "write product report")
			os.Exit(1)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(*origin, *input); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(origin, path string) error {
	c, err := apiverify.New(origin)
	if err != nil {
		return err
	}
	c.ReadOnly = true
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open checks file")
	}
	defer file.Close()
	var checks []struct {
		Name    string              `json:"name"`
		Path    string              `json:"path"`
		Status  int                 `json:"status"`
		Headers map[string][]string `json:"headers"`
	}
	dec := json.NewDecoder(file)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&checks); err != nil {
		return fmt.Errorf("invalid checks file")
	}
	requests := make([]apiverify.Check, 0, len(checks))
	for _, c := range checks {
		requests = append(requests, apiverify.Check{Name: c.Name, Path: c.Path, Status: c.Status, Headers: c.Headers})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	results, err := c.Smoke(ctx, requests)
	if e := json.NewEncoder(os.Stdout).Encode(results); e != nil {
		return e
	}
	return err
}
