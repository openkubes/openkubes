package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"openkubes.org/research/ok236/executor/modeleval"
)

var sourceDigest = "unversioned"

func main() {
	mode := flag.String("mode", "run", "list, explicit pull, run, report or offline regrade")
	input := flag.String("input", "", "immutable original run.json for offline regrade")
	models := flag.String("models", "gpt-oss:20b,mistral:7b", "exact installed model names, comma-separated")
	output := flag.String("output", "", "private existing empty directory; existing run with resume")
	resume := flag.Bool("resume", false, "resume identical manifest without retrying finished failures")
	s := modeleval.Settings{}
	flag.StringVar(&s.GradingVersion, "grading-version", modeleval.ObservedResultsVersion, "observed-results-v2 (default) or explicit expected-fields-v1 reference")
	flag.StringVar(&s.OutputProfile, "output-profile", "", "empty: strict native JSON; json-fence-v1: lossless final envelope adapter with raw grades")
	flag.IntVar(&s.Repeats, "repeats", 3, "independent seeds/repetitions")
	flag.IntVar(&s.Seed, "seed", 42, "initial seed")
	flag.IntVar(&s.Context, "context", 32768, "context size shared by candidates")
	flag.IntVar(&s.Predict, "predict", 2048, "maximum generated tokens per response")
	flag.IntVar(&s.TimeoutSeconds, "timeout", 120, "seconds per HTTP request")
	flag.Float64Var(&s.Temperature, "temperature", 0.2, "temperature shared by candidates")
	flag.Parse()
	if *mode == "regrade" {
		r, err := modeleval.RegradeFileWithGrading(*input, *output, *models, s.OutputProfile, sourceDigest, s.GradingVersion)
		fatal(err)
		fmt.Printf("Offline regrade: %s all=%d/%d; no new inference\n", r.Model.Name, r.AdaptedScore.All, r.AdaptedScore.Planned)
		return
	}
	if *mode == "report" {
		b, e := os.ReadFile(*output + "/run.json")
		fatal(e)
		var r modeleval.Run
		fatal(json.Unmarshal(b, &r))
		fmt.Print(modeleval.Report(r))
		return
	}
	fatal(modeleval.ValidateSettings(s))
	timeout := time.Duration(s.TimeoutSeconds) * time.Second
	if *mode == "pull" {
		timeout = 30 * time.Minute
	}
	c, e := modeleval.NewClient(os.Getenv("MODEL_HOST_URL"), timeout)
	fatal(e)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	names := strings.Split(*models, ",")
	if *mode == "pull" {
		m, e := c.PullModels(ctx, names, func(v string) { fmt.Fprintln(os.Stderr, v) })
		fatal(e)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		fatal(enc.Encode(m))
		return
	}
	if *mode == "list" {
		m, e := c.Discover(ctx, names)
		fatal(e)
		for i := range m {
			if e = c.Show(ctx, &m[i]); e != nil {
				fmt.Fprintf(os.Stderr, "%s: %v\n", m[i].Name, e)
			}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		fatal(enc.Encode(m))
		return
	}
	if *mode != "run" {
		fatal(fmt.Errorf("invalid mode"))
	}
	r, e := modeleval.RunEvaluation(ctx, c, names, s, sourceDigest, *output, *resume, func(v string) { fmt.Println(v) })
	if e != nil {
		fmt.Fprintln(os.Stderr, "Partial evidence retained; evaluation incomplete.")
		fatal(e)
	}
	fmt.Print(modeleval.Report(r))
}
func fatal(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
}
