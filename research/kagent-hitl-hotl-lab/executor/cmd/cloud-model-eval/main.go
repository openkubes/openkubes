// Cloud benchmark only: no Kubernetes client, kubeconfig, tools executor or
// operator credential. Deliberately separate from the loopback-only local CLI.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"openkubes.org/research/ok236/executor/modeleval"
)

var sourceDigest = "unversioned"

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", e)
		os.Exit(1)
	}
}

func run() error {
	mode := flag.String("mode", "run", "configure, check (offline), list, run or report; never activates a model")
	models := flag.String("models", "anthropic:claude-sonnet-5-5", "reviewed API profiles")
	output := flag.String("output", "", "private existing output directory")
	credentials := flag.String("credentials", "", "private regular KEY=value file, mode 600")
	ledger := flag.String("budget-ledger", "", "shared private budget ledger across both providers and all runs")
	budget := flag.String("budget-usd", "15", "conservative combined budget, at most 15 USD")
	resume := flag.Bool("resume", false, "resume exact run without retrying completed failures")
	s := modeleval.Settings{GradingVersion: modeleval.ObservedResultsVersion, OutputProfile: modeleval.JSONFenceProfile, Repeats: 3, Seed: 42, Temperature: 0.2, Context: 32768, Predict: 2048, TimeoutSeconds: 120}
	flag.Parse()
	if *mode == "configure" {
		if e := modeleval.InitializeCloud(*credentials, *ledger); e != nil {
			return e
		}
		fmt.Printf("Private credential file: %s\nShared budget ledger: %s\nExisting keys and budget preserved. No API calls made.\n", *credentials, *ledger)
		return nil
	}
	if *mode == "report" {
		data, e := os.ReadFile(*output + "/run.json")
		if e != nil {
			return e
		}
		var r modeleval.Run
		if e = json.Unmarshal(data, &r); e != nil {
			return e
		}
		fmt.Print(modeleval.Report(r))
		return nil
	}
	if *mode != "run" && *mode != "list" && *mode != "check" {
		return fmt.Errorf("invalid cloud mode")
	}
	limit := modeleval.CloudBudgetCeiling
	{
		v, e := strconv.ParseFloat(*budget, 64)
		if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 15 {
			return fmt.Errorf("CLOUD_BUDGET_USD must be greater than zero and at most 15")
		}
		limit = int64(math.Floor(v * 1e6))
	}
	keys, e := modeleval.ReadCloudCredentials(*credentials)
	if e != nil {
		return e
	}
	c, e := modeleval.NewCloudClient(keys, limit, *output, time.Duration(s.TimeoutSeconds)*time.Second, *ledger)
	if e != nil {
		return e
	}
	defer c.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	names := strings.Split(*models, ",")
	if *mode == "check" {
		if e = c.CheckProfiles(names); e != nil {
			return e
		}
		fmt.Printf("PASS: private credentials and shared budget ready for %s; no HTTP requests made.\n", strings.Join(names, ", "))
		return nil
	}
	if *mode == "list" {
		m, e := c.Discover(ctx, names)
		if e != nil {
			return e
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(m)
	}
	r, e := modeleval.RunEvaluation(ctx, c, names, s, sourceDigest, *output, *resume, func(p string) { fmt.Println(p) })
	if e != nil {
		fmt.Fprintln(os.Stderr, "Cloud evaluation incomplete; partial evidence retained. No automatic retry or fallback.")
		return e
	}
	fmt.Print(modeleval.Report(r))
	return nil
}
