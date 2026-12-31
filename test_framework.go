package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type testPhase struct {
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	Duration float64 `json:"duration_ms"`
	Detail   string  `json:"detail,omitempty"`
	Error    string  `json:"error,omitempty"`
}

type testReport struct {
	DeviceID       string            `json:"device_id,omitempty"`
	Scenario       string            `json:"scenario"`
	Endpoint       string            `json:"endpoint,omitempty"`
	Phases         []testPhase       `json:"phases"`
	Passed         int               `json:"passed"`
	Failed         int               `json:"failed"`
	Total          int               `json:"total"`
	Duration       float64           `json:"total_duration_ms"`
	Links          map[string]string `json:"links,omitempty"`
	suppressFinish bool
}

type testScenario struct {
	Name string
	Run  func(c *client, rpt *testReport, verbose bool)
}

func runTestSuite(c *client, suiteName string, scenarios []testScenario, selectedScenario string, verbose bool) error {
	valid := map[string]bool{}
	for _, s := range scenarios {
		valid[s.Name] = true
	}

	var toRun []testScenario
	if selectedScenario == "" || selectedScenario == "all" {
		toRun = scenarios
	} else {
		for _, name := range strings.Split(selectedScenario, ",") {
			name = strings.TrimSpace(name)
			if !valid[name] {
				names := make([]string, len(scenarios))
				for i, s := range scenarios {
					names[i] = s.Name
				}
				return fmt.Errorf("unknown scenario %q (available: %s, all)", name, strings.Join(names, ", "))
			}
			for _, s := range scenarios {
				if s.Name == name {
					toRun = append(toRun, s)
					break
				}
			}
		}
	}

	if !c.jsonOutput {
		fmt.Printf("\n%s test — %d scenarios\n\n", suiteName, len(toRun))
	}

	start := time.Now()
	var allResults []testReport
	totalPassed, totalFailed := 0, 0

	for _, sc := range toRun {
		rpt := runOneScenario(c, sc, verbose)
		allResults = append(allResults, rpt)
		totalPassed += rpt.Passed
		totalFailed += rpt.Failed
	}

	if c.jsonOutput {
		out, _ := json.MarshalIndent(allResults, "", "  ")
		fmt.Println(string(out))
	} else {
		elapsed := float64(time.Since(start).Milliseconds()) / 1000
		fmt.Println()
		total := totalPassed + totalFailed
		if totalFailed == 0 {
			fmt.Printf("  %d/%d passed across %d scenarios (%.1fs)\n\n", totalPassed, total, len(toRun), elapsed)
		} else {
			fmt.Printf("  %d/%d passed, %d failed across %d scenarios (%.1fs)\n\n", totalPassed, total, totalFailed, len(toRun), elapsed)
		}
	}

	if totalFailed > 0 {
		return fmt.Errorf("%d test(s) failed", totalFailed)
	}
	return nil
}

func runOneScenario(c *client, sc testScenario, verbose bool) testReport {
	start := time.Now()
	rpt := testReport{Scenario: sc.Name}

	sc.Run(c, &rpt, verbose)

	rpt.Duration = ms(start)
	for _, ph := range rpt.Phases {
		rpt.Total++
		if ph.Status == "pass" {
			rpt.Passed++
		} else if ph.Status == "fail" {
			rpt.Failed++
		}
	}

	if !c.jsonOutput {
		status := "PASS"
		if rpt.Failed > 0 {
			status = "FAIL"
		}
		fmt.Printf("  %-14s %s  %d/%d  (%.0fms)\n", sc.Name, status, rpt.Passed, rpt.Total, rpt.Duration)
	}

	return rpt
}

func addPhase(c *client, rpt *testReport, ph testPhase, verbose bool) {
	rpt.Phases = append(rpt.Phases, ph)
	printPhase(c, ph, verbose)
}

func printPhase(c *client, ph testPhase, verbose bool) {
	if c == nil || c.jsonOutput {
		return
	}
	status := "PASS"
	if ph.Status == "fail" {
		status = "FAIL"
	} else if ph.Status == "skip" {
		status = "SKIP"
	}
	line := fmt.Sprintf("  %-12s %s  (%.0fms)", ph.Name, status, ph.Duration)
	if ph.Status == "fail" && ph.Error != "" {
		line += "  " + ph.Error
	} else if ph.Detail != "" && verbose {
		line += "  " + ph.Detail
	}
	fmt.Println(line)
}

func ms(t time.Time) float64 {
	return float64(time.Since(t).Milliseconds())
}

func finishTest(c *client, result *testReport, start time.Time) error {
	result.Duration = float64(time.Since(start).Milliseconds())
	for _, ph := range result.Phases {
		result.Total++
		if ph.Status == "pass" {
			result.Passed++
		} else if ph.Status == "fail" {
			result.Failed++
		}
	}

	if result.suppressFinish {
		return nil
	}

	if result.Endpoint != "" && result.DeviceID != "" {
		platformURL := result.Endpoint
		if c != nil {
			platformURL = c.sdk.BaseURL()
		}
		if strings.Contains(platformURL, "media.") {
			platformURL = strings.Replace(platformURL, "media.", "platform.", 1)
		}
		result.Links = map[string]string{
			"portal":   fmt.Sprintf("%s/#services/media/%s", platformURL, result.DeviceID),
			"status":   fmt.Sprintf("%s/v1/vault/status/%s", result.Endpoint, result.DeviceID),
			"entries":  fmt.Sprintf("%s/v1/vault/%s/entries?limit=100", result.Endpoint, result.DeviceID),
			"segments": fmt.Sprintf("%s/v1/vault/%s/segments", result.Endpoint, result.DeviceID),
			"hls":      fmt.Sprintf("%s/v1/media/%s/hls/playlist.m3u8", result.Endpoint, result.DeviceID),
		}
	}

	if c == nil {
		return nil
	}

	if c.jsonOutput {
		out, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(out))
	} else {
		fmt.Println()
		if result.Failed == 0 {
			fmt.Printf("  %d/%d passed (%.1fs) — device: %s\n", result.Passed, result.Total, result.Duration/1000, result.DeviceID)
		} else {
			fmt.Printf("  %d/%d passed, %d failed (%.1fs)\n", result.Passed, result.Total, result.Failed, result.Duration/1000)
		}
		if result.Links != nil {
			fmt.Println()
			fmt.Printf("  portal:   %s\n", result.Links["portal"])
			fmt.Printf("  entries:  %s\n", result.Links["entries"])
			fmt.Printf("  hls:      %s\n", result.Links["hls"])
		}
		fmt.Println()
	}

	if result.Failed > 0 {
		return fmt.Errorf("%d test(s) failed", result.Failed)
	}
	return nil
}
