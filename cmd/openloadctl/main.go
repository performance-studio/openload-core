package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	infraexec "openload-backend/adapters/execution"
	"openload-backend/adapters/execution/autoscale"
	compositerunner "openload-backend/adapters/execution/composite"
	grpcrunner "openload-backend/adapters/execution/grpc"
	httprunner "openload-backend/adapters/execution/http"
	websocketrunner "openload-backend/adapters/execution/websocket"
	domanalytics "openload-backend/core/analytics"
	domexec "openload-backend/core/execution"
)

var version = "dev"

func main() {
	os.Exit(runCLI(os.Args[1:]))
}

func runCLI(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "help", "--help", "-h":
		usage()
		return 0
	case "version":
		fmt.Println(version)
		return 0
	case "validate":
		flags := flag.NewFlagSet("validate", flag.ContinueOnError)
		config := flags.String("config", "", "run configuration file")
		if err := flags.Parse(args[1:]); err != nil || *config == "" || flags.NArg() != 0 {
			return 2
		}
		_, _, err := loadRunFile(*config)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		fmt.Println("configuration is valid")
		return 0
	case "run":
		return executeCommand(args[1:])
	default:
		usage()
		return 2
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: openloadctl version | validate --config FILE | run --config FILE [--thresholds FILE] [--output-dir DIR] [--timeout DURATION]")
}

func executeCommand(args []string) int {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	configPath := flags.String("config", "", "run configuration file")
	thresholdPath := flags.String("thresholds", "", "threshold configuration file")
	outputDir := flags.String("output-dir", "artifacts", "report directory")
	timeout := flags.Duration("timeout", 0, "overall execution timeout")
	if err := flags.Parse(args); err != nil || *configPath == "" || flags.NArg() != 0 {
		usage()
		return 2
	}
	_, plan, err := loadRunFile(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	thresholdConfig, err := loadThresholds(*thresholdPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	runID := fmt.Sprintf("cli-%d", time.Now().UnixNano())
	plan.RunID = runID
	progress := infraexec.NewProgressRegistry()
	runners := infraexec.NewRegistry()
	runners.Register(domexec.ProtocolHTTP, httprunner.New(progress))
	runners.Register(domexec.ProtocolGRPC, grpcrunner.New(progress))
	runners.Register(domexec.KindWebSocket, websocketrunner.New(progress))
	runners.Register(domexec.KindComposite, compositerunner.New(runners, progress))
	runner, ok := runners.Get(plan.Kind)
	if !ok {
		fmt.Fprintf(os.Stderr, "unsupported protocol %q\n", plan.Kind)
		return 2
	}
	if *timeout <= 0 {
		duration := planDuration(plan)
		*timeout = time.Duration(duration+60) * time.Second
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	ctx, timeoutCancel := context.WithTimeout(ctx, *timeout)
	defer timeoutCancel()

	started := time.Now()
	sampler := autoscale.NewResourceSampler()
	maxPressure := 0.0
	var pressureMu sync.Mutex
	progressDone := make(chan struct{})
	progressStopped := make(chan struct{})
	go func() {
		defer close(progressStopped)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-progressDone:
				return
			case <-ticker.C:
				pressure := sampler.Pressure()
				pressureMu.Lock()
				if pressure > maxPressure {
					maxPressure = pressure
				}
				pressureMu.Unlock()
				if snapshot, exists := progress.GetSnapshot(runID); exists {
					fmt.Fprintf(os.Stderr, "progress: %ds elapsed, %d requests, %d failures\n",
						snapshot.ElapsedSec, snapshot.TotalRequests, snapshot.TotalFailures)
				}
			}
		}
	}()
	result, executionErr := runner.Execute(ctx, plan)
	close(progressDone)
	<-progressStopped
	progress.Deregister(runID)
	pressureMu.Lock()
	pressure := maxPressure
	pressureMu.Unlock()
	ended := time.Now()
	resultReport := buildReport(runID, plan, result, started, ended, thresholdConfig, pressure, executionErr)
	if err := writeReports(*outputDir, resultReport); err != nil {
		fmt.Fprintln(os.Stderr, "write reports:", err)
		return 3
	}
	data, _ := json.Marshal(resultReport.Summary)
	fmt.Println(string(data))
	fmt.Fprintf(os.Stderr, "run %s finished with status %s; reports: %s\n", runID, resultReport.Status, *outputDir)
	if ctx.Err() != nil {
		return 4
	}
	if executionErr != nil || len(resultReport.Thresholds) > 0 || result.SLAFailed > 0 ||
		(resultReport.Status != domanalytics.RunStatusCompleted) {
		return 1
	}
	return 0
}

func planDuration(plan domexec.Plan) int {
	if plan.Kind != domexec.KindComposite {
		return plan.DurationSeconds
	}
	maximum := 0
	for _, subRun := range plan.SubRuns {
		if duration := subRun.StartAfterSeconds + subRun.DurationSeconds; duration > maximum {
			maximum = duration
		}
	}
	return maximum
}
