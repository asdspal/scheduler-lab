package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/asdspal/scheduler-lab/internal/scheduler"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	projectAShare := flag.Int("project-a-share", 50, "Aster's GPU-time budget share (10-90 percent)")
	minimumRuntime := flag.Int("minimum-runtime", 2, "protected runtime in minutes (1-10)")
	jsonOutput := flag.Bool("json", false, "print the full comparison as JSON")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flag.Args())
	}

	scenario, err := scheduler.PriorityInflationScenario(scheduler.Controls{
		ProjectASharePercent:  *projectAShare,
		MinimumRuntimeMinutes: *minimumRuntime,
	})
	if err != nil {
		return err
	}
	comparison, err := scheduler.Compare(scenario)
	if err != nil {
		return err
	}

	if *jsonOutput {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(comparison)
	}

	fmt.Printf("%s · %d GPUs · %d-minute lookback\n", scenario.Name, scenario.CapacityGPUs, scenario.LookbackMinutes)
	fmt.Printf("Aster budget: %d%% · protected runtime: %d min · all jobs: HIGH priority\n\n", *projectAShare, *minimumRuntime)
	printResult("Priority first", comparison.PriorityFirst)
	fmt.Println()
	printResult("Budget fair-share", comparison.BudgetFairShare)
	return nil
}

func printResult(title string, simulation scheduler.Simulation) {
	m := simulation.Metrics
	fmt.Printf("%s\n", title)
	fmt.Printf("  Completed %d jobs in %d min; utilization %.1f%%\n", m.CompletedJobs, m.MakespanMinutes, m.UtilizationPercent)
	fmt.Printf("  Queue wait: mean %.1f min, p95 %d min, max %d min; preemptions %d\n",
		m.MeanQueueWaitMinutes, m.P95QueueWaitMinutes, m.MaxQueueWaitMinutes, m.Preemptions)
	for _, project := range m.ProjectUsage {
		fmt.Printf("  %-8s first access %d min · %d GPU-min workload · %4.1f%% budget\n",
			project.ProjectName, project.FirstAccessMinute, project.GPUMinutes, project.BudgetShare*100)
	}
}
