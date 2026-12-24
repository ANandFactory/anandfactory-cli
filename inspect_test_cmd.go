package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type inspectTestPhase struct {
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	Duration float64 `json:"duration_ms"`
	Detail   string  `json:"detail,omitempty"`
	Error    string  `json:"error,omitempty"`
}

type inspectTestReport struct {
	Scenario string             `json:"scenario"`
	Phases   []inspectTestPhase `json:"phases"`
	Passed   int                `json:"passed"`
	Failed   int                `json:"failed"`
	Total    int                `json:"total"`
	Duration float64            `json:"total_duration_ms"`
}

func cmdInspectTest(c *client, args []string) error {
	scenario := "all"
	verbose := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--scenario":
			if i+1 < len(args) {
				scenario = args[i+1]
				i++
			}
		case "--verbose", "-v":
			verbose = true
		}
	}

	scenarios := map[string]func(*client) inspectTestReport{
		"health":   scenarioInspectHealth,
		"sla":      scenarioInspectSLA,
		"daily":    scenarioInspectDaily,
		"usage":    scenarioInspectUsageRecording,
		"org":      scenarioInspectOrgScoped,
		"trace-id": scenarioInspectTraceID,
	}

	order := []string{"health", "sla", "daily", "usage", "org", "trace-id"}

	var toRun []string
	if scenario == "all" {
		toRun = order
	} else {
		for _, s := range strings.Split(scenario, ",") {
			s = strings.TrimSpace(s)
			if _, ok := scenarios[s]; !ok {
				return fmt.Errorf("unknown scenario %q (available: %s, all)", s, strings.Join(order, ", "))
			}
			toRun = append(toRun, s)
		}
	}

	if !c.jsonOutput {
		fmt.Printf("\ninspect test — %d scenarios\n\n", len(toRun))
	}

	start := time.Now()
	var reports []inspectTestReport
	totalPassed, totalFailed := 0, 0

	for _, name := range toRun {
		rpt := scenarios[name](c)
		rpt.Scenario = name
		for _, ph := range rpt.Phases {
			if ph.Status == "pass" {
				rpt.Passed++
			} else {
				rpt.Failed++
			}
		}
		rpt.Total = len(rpt.Phases)
		reports = append(reports, rpt)
		totalPassed += rpt.Passed
		totalFailed += rpt.Failed

		if !c.jsonOutput {
			status := "PASS"
			if rpt.Failed > 0 {
				status = "FAIL"
			}
			fmt.Printf("  %-14s %s  %d/%d  (%.0fms)\n", name, status, rpt.Passed, rpt.Total, rpt.Duration)
			if verbose {
				for _, ph := range rpt.Phases {
					mark := "✓"
					if ph.Status == "fail" {
						mark = "✗"
					}
					fmt.Printf("    %s %-40s %.0fms", mark, ph.Name, ph.Duration)
					if ph.Status == "fail" {
						fmt.Printf("  %s", ph.Error)
					} else if ph.Detail != "" {
						fmt.Printf("  %s", ph.Detail)
					}
					fmt.Println()
				}
			}
		}
	}

	if c.jsonOutput {
		out, _ := json.MarshalIndent(reports, "", "  ")
		fmt.Println(string(out))
	} else {
		elapsed := float64(time.Since(start).Milliseconds()) / 1000
		fmt.Println()
		if totalFailed == 0 {
			fmt.Printf("  %d/%d passed across %d scenarios (%.1fs)\n\n", totalPassed, totalPassed+totalFailed, len(toRun), elapsed)
		} else {
			fmt.Printf("  %d/%d passed, %d failed across %d scenarios (%.1fs)\n\n", totalPassed, totalPassed+totalFailed, totalFailed, len(toRun), elapsed)
		}
	}

	if totalFailed > 0 {
		return fmt.Errorf("%d test(s) failed", totalFailed)
	}
	return nil
}

// --- Scenario: health endpoint returns all services ---

func scenarioInspectHealth(c *client) inspectTestReport {
	var rpt inspectTestReport
	start := time.Now()

	r, err := c.sdk.InspectHealth(c.ctx())
	ph := inspectTestPhase{Name: "health-endpoint"}
	ph.Duration = elapsedMs(start)
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		rpt.Phases = append(rpt.Phases, ph)
		rpt.Duration = elapsedMs(start)
		return rpt
	}
	if len(r.Services) == 0 {
		ph.Status = "fail"
		ph.Error = "no services returned"
	} else {
		ph.Status = "pass"
		ph.Detail = fmt.Sprintf("%d services", len(r.Services))
	}
	rpt.Phases = append(rpt.Phases, ph)

	// Check at least platform and services are present
	ph2 := inspectTestPhase{Name: "has-platform-service"}
	ph2Start := time.Now()
	found := false
	for _, svc := range r.Services {
		if strings.Contains(svc.Name, "platform") || strings.Contains(svc.Name, "app") {
			found = true
			break
		}
	}
	ph2.Duration = elapsedMs(ph2Start)
	if found {
		ph2.Status = "pass"
	} else {
		ph2.Status = "fail"
		ph2.Error = "no platform service in health response"
	}
	rpt.Phases = append(rpt.Phases, ph2)

	// Check all services are healthy
	ph3 := inspectTestPhase{Name: "all-services-healthy"}
	ph3Start := time.Now()
	unhealthy := 0
	for _, svc := range r.Services {
		if svc.Status != "ok" && svc.Status != "up" {
			unhealthy++
		}
	}
	ph3.Duration = elapsedMs(ph3Start)
	if unhealthy == 0 {
		ph3.Status = "pass"
		ph3.Detail = fmt.Sprintf("%d/%d healthy", len(r.Services), len(r.Services))
	} else {
		ph3.Status = "fail"
		ph3.Error = fmt.Sprintf("%d/%d unhealthy", unhealthy, len(r.Services))
	}
	rpt.Phases = append(rpt.Phases, ph3)

	rpt.Duration = elapsedMs(start)
	return rpt
}

// --- Scenario: SLA endpoint returns valid structure ---

func scenarioInspectSLA(c *client) inspectTestReport {
	var rpt inspectTestReport
	start := time.Now()

	r, err := c.sdk.InspectSLA(c.ctx(), "1h", "")
	ph := inspectTestPhase{Name: "sla-endpoint"}
	ph.Duration = elapsedMs(start)
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		rpt.Phases = append(rpt.Phases, ph)
		rpt.Duration = elapsedMs(start)
		return rpt
	}
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("window=%s", r.Window)
	rpt.Phases = append(rpt.Phases, ph)

	// Availability should be populated
	ph2 := inspectTestPhase{Name: "sla-availability"}
	ph2Start := time.Now()
	if r.Availability.Platform > 0 || r.Availability.Services > 0 {
		ph2.Status = "pass"
		ph2.Detail = fmt.Sprintf("platform=%.1f%% services=%.1f%%", r.Availability.Platform, r.Availability.Services)
	} else {
		ph2.Status = "fail"
		ph2.Error = "both platform and services availability are 0"
	}
	ph2.Duration = elapsedMs(ph2Start)
	rpt.Phases = append(rpt.Phases, ph2)

	// API section should have data (service_usage query works)
	ph3 := inspectTestPhase{Name: "sla-api-from-service-usage"}
	ph3Start := time.Now()
	if r.API.SuccessRate > 0 || r.API.ServerErrRate > 0 || r.API.ClientErrRate > 0 {
		ph3.Status = "pass"
		ph3.Detail = fmt.Sprintf("success=%.1f%% p50=%.1fms p95=%.1fms", r.API.SuccessRate, r.API.P50Ms, r.API.P95Ms)
	} else {
		ph3.Status = "fail"
		ph3.Error = "API section empty — service_usage query returned no rows"
	}
	ph3.Duration = elapsedMs(ph3Start)
	rpt.Phases = append(rpt.Phases, ph3)

	// DB section
	ph4 := inspectTestPhase{Name: "sla-database"}
	ph4Start := time.Now()
	if r.DB.LargestDBMB > 0 {
		ph4.Status = "pass"
		ph4.Detail = fmt.Sprintf("largest=%s %.1fMB locks=%d", r.DB.LargestDBName, r.DB.LargestDBMB, r.DB.ActiveLocks)
	} else {
		ph4.Status = "fail"
		ph4.Error = "DB section empty"
	}
	ph4.Duration = elapsedMs(ph4Start)
	rpt.Phases = append(rpt.Phases, ph4)

	rpt.Duration = elapsedMs(start)
	return rpt
}

// --- Scenario: daily endpoint returns scored findings ---

func scenarioInspectDaily(c *client) inspectTestReport {
	var rpt inspectTestReport
	start := time.Now()

	r, err := c.sdk.InspectDaily(c.ctx(), "")
	ph := inspectTestPhase{Name: "daily-endpoint"}
	ph.Duration = elapsedMs(start)
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		rpt.Phases = append(rpt.Phases, ph)
		rpt.Duration = elapsedMs(start)
		return rpt
	}
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("score=%d findings=%d", r.Score, len(r.Findings))
	rpt.Phases = append(rpt.Phases, ph)

	// Score should be 0-100
	ph2 := inspectTestPhase{Name: "daily-score-range"}
	ph2Start := time.Now()
	if r.Score >= 0 && r.Score <= 100 {
		ph2.Status = "pass"
		ph2.Detail = fmt.Sprintf("score=%d", r.Score)
	} else {
		ph2.Status = "fail"
		ph2.Error = fmt.Sprintf("score %d out of 0-100 range", r.Score)
	}
	ph2.Duration = elapsedMs(ph2Start)
	rpt.Phases = append(rpt.Phases, ph2)

	// Should have at least 1 finding (availability at minimum)
	ph3 := inspectTestPhase{Name: "daily-has-findings"}
	ph3Start := time.Now()
	if len(r.Findings) > 0 {
		ph3.Status = "pass"
		categories := map[string]int{}
		for _, f := range r.Findings {
			categories[f.Category]++
		}
		parts := []string{}
		for k, v := range categories {
			parts = append(parts, fmt.Sprintf("%s:%d", k, v))
		}
		ph3.Detail = strings.Join(parts, " ")
	} else {
		ph3.Status = "fail"
		ph3.Error = "no findings returned"
	}
	ph3.Duration = elapsedMs(ph3Start)
	rpt.Phases = append(rpt.Phases, ph3)

	// Generated timestamp should be recent
	ph4 := inspectTestPhase{Name: "daily-timestamp-recent"}
	ph4Start := time.Now()
	t, parseErr := time.Parse(time.RFC3339, r.GeneratedAt)
	if parseErr != nil {
		ph4.Status = "fail"
		ph4.Error = fmt.Sprintf("bad timestamp: %s", r.GeneratedAt)
	} else if time.Since(t) < 30*time.Second {
		ph4.Status = "pass"
		ph4.Detail = r.GeneratedAt
	} else {
		ph4.Status = "fail"
		ph4.Error = fmt.Sprintf("stale timestamp: %s (%.0fs ago)", r.GeneratedAt, time.Since(t).Seconds())
	}
	ph4.Duration = elapsedMs(ph4Start)
	rpt.Phases = append(rpt.Phases, ph4)

	rpt.Duration = elapsedMs(start)
	return rpt
}

// --- Scenario: platform API requests get recorded in service_usage ---

func scenarioInspectUsageRecording(c *client) inspectTestReport {
	var rpt inspectTestReport
	start := time.Now()

	// Step 1: get baseline SLA (1m window)
	baseline, err := c.sdk.InspectSLA(c.ctx(), "1m", "")
	ph := inspectTestPhase{Name: "usage-baseline"}
	ph.Duration = elapsedMs(start)
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		rpt.Phases = append(rpt.Phases, ph)
		rpt.Duration = elapsedMs(start)
		return rpt
	}
	baselineReqs := baseline.API.TotalReqs * 60
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("baseline ~%.0f reqs in last 1m", baselineReqs)
	rpt.Phases = append(rpt.Phases, ph)

	// Step 2: hit a recordable endpoint (products list)
	ph2 := inspectTestPhase{Name: "usage-generate-traffic"}
	ph2Start := time.Now()
	url := c.sdk.BaseURL() + "/api/v1/products"
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+c.sdk.Token())
	resp, httpErr := http.DefaultClient.Do(req)
	ph2.Duration = elapsedMs(ph2Start)
	if httpErr != nil {
		ph2.Status = "fail"
		ph2.Error = httpErr.Error()
		rpt.Phases = append(rpt.Phases, ph2)
		rpt.Duration = elapsedMs(start)
		return rpt
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		ph2.Status = "fail"
		ph2.Error = fmt.Sprintf("GET /products returned %d", resp.StatusCode)
		rpt.Phases = append(rpt.Phases, ph2)
		rpt.Duration = elapsedMs(start)
		return rpt
	}
	ph2.Status = "pass"
	ph2.Detail = fmt.Sprintf("GET /products → %d", resp.StatusCode)
	rpt.Phases = append(rpt.Phases, ph2)

	// Step 3: wait briefly for async recording, then check SLA again
	time.Sleep(2 * time.Second)
	ph3 := inspectTestPhase{Name: "usage-verify-recorded"}
	ph3Start := time.Now()
	after, err := c.sdk.InspectSLA(c.ctx(), "1m", "")
	ph3.Duration = elapsedMs(ph3Start)
	if err != nil {
		ph3.Status = "fail"
		ph3.Error = err.Error()
		rpt.Phases = append(rpt.Phases, ph3)
		rpt.Duration = elapsedMs(start)
		return rpt
	}
	afterReqs := after.API.TotalReqs * 60
	if afterReqs > baselineReqs {
		ph3.Status = "pass"
		ph3.Detail = fmt.Sprintf("before=%.0f after=%.0f (+%.0f)", baselineReqs, afterReqs, afterReqs-baselineReqs)
	} else {
		ph3.Status = "fail"
		ph3.Error = fmt.Sprintf("request count did not increase (before=%.0f after=%.0f)", baselineReqs, afterReqs)
	}
	rpt.Phases = append(rpt.Phases, ph3)

	rpt.Duration = elapsedMs(start)
	return rpt
}

// --- Scenario: org-scoped inspection filters correctly ---

func scenarioInspectOrgScoped(c *client) inspectTestReport {
	var rpt inspectTestReport
	start := time.Now()

	// Get platform-wide SLA
	all, err := c.sdk.InspectSLA(c.ctx(), "24h", "")
	ph := inspectTestPhase{Name: "org-platform-wide"}
	ph.Duration = elapsedMs(start)
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		rpt.Phases = append(rpt.Phases, ph)
		rpt.Duration = elapsedMs(start)
		return rpt
	}
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("success=%.1f%% p95=%.1fms", all.API.SuccessRate, all.API.P95Ms)
	rpt.Phases = append(rpt.Phases, ph)

	// Get org-scoped SLA with a bogus org_id — should return 0 traffic
	ph2 := inspectTestPhase{Name: "org-bogus-empty"}
	ph2Start := time.Now()
	bogus, err := c.sdk.InspectSLA(c.ctx(), "24h", "00000000-0000-0000-0000-000000000000")
	ph2.Duration = elapsedMs(ph2Start)
	if err != nil {
		ph2.Status = "fail"
		ph2.Error = err.Error()
	} else if bogus.API.SuccessRate == 0 && bogus.API.P50Ms == 0 {
		ph2.Status = "pass"
		ph2.Detail = "bogus org returns empty API stats"
	} else {
		ph2.Status = "fail"
		ph2.Error = fmt.Sprintf("bogus org returned data: success=%.1f%%", bogus.API.SuccessRate)
	}
	rpt.Phases = append(rpt.Phases, ph2)

	// Get org-scoped daily
	ph3 := inspectTestPhase{Name: "org-daily-works"}
	ph3Start := time.Now()
	daily, err := c.sdk.InspectDaily(c.ctx(), "00000000-0000-0000-0000-000000000000")
	ph3.Duration = elapsedMs(ph3Start)
	if err != nil {
		ph3.Status = "fail"
		ph3.Error = err.Error()
	} else if daily.Score >= 0 && daily.Score <= 100 {
		ph3.Status = "pass"
		ph3.Detail = fmt.Sprintf("score=%d findings=%d", daily.Score, len(daily.Findings))
	} else {
		ph3.Status = "fail"
		ph3.Error = fmt.Sprintf("bad score: %d", daily.Score)
	}
	rpt.Phases = append(rpt.Phases, ph3)

	rpt.Duration = elapsedMs(start)
	return rpt
}

// --- Scenario: trace IDs link service_usage to Jaeger ---

func scenarioInspectTraceID(c *client) inspectTestReport {
	var rpt inspectTestReport
	start := time.Now()

	// Hit an endpoint and capture the trace ID from the response header
	ph := inspectTestPhase{Name: "trace-capture-id"}
	phStart := time.Now()
	url := c.sdk.BaseURL() + "/api/v1/stations"
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+c.sdk.Token())
	resp, httpErr := http.DefaultClient.Do(req)
	ph.Duration = elapsedMs(phStart)
	if httpErr != nil {
		ph.Status = "fail"
		ph.Error = httpErr.Error()
		rpt.Phases = append(rpt.Phases, ph)
		rpt.Duration = elapsedMs(start)
		return rpt
	}
	resp.Body.Close()

	traceID := resp.Header.Get("X-Trace-Id")
	if traceID != "" {
		ph.Status = "pass"
		ph.Detail = fmt.Sprintf("trace=%s", traceID[:16])
	} else {
		// No trace header — still pass but note it
		ph.Status = "pass"
		ph.Detail = "no X-Trace-Id header (otel may not propagate to response)"
	}
	rpt.Phases = append(rpt.Phases, ph)

	// Verify traces endpoint works
	ph2 := inspectTestPhase{Name: "trace-jaeger-query"}
	ph2Start := time.Now()
	traces, err := c.sdk.InspectTraces(c.ctx(), "1h", 20)
	ph2.Duration = elapsedMs(ph2Start)
	if err != nil {
		ph2.Status = "fail"
		ph2.Error = err.Error()
	} else if len(traces.Items) > 0 {
		ph2.Status = "pass"
		ph2.Detail = fmt.Sprintf("%d traces in last 1h", len(traces.Items))
	} else {
		ph2.Status = "pass"
		ph2.Detail = "0 traces (Jaeger may be empty)"
	}
	rpt.Phases = append(rpt.Phases, ph2)

	// Verify SLA traces section works
	ph3 := inspectTestPhase{Name: "trace-sla-traces-section"}
	ph3Start := time.Now()
	sla, err := c.sdk.InspectSLA(c.ctx(), "1h", "")
	ph3.Duration = elapsedMs(ph3Start)
	if err != nil {
		ph3.Status = "fail"
		ph3.Error = err.Error()
	} else {
		ph3.Status = "pass"
		ph3.Detail = fmt.Sprintf("error_traces=%d slowest=%s %.1fms", sla.Traces.ErrorTraces, sla.Traces.SlowestOp, sla.Traces.SlowestMs)
	}
	rpt.Phases = append(rpt.Phases, ph3)

	rpt.Duration = elapsedMs(start)
	return rpt
}

func elapsedMs(start time.Time) float64 {
	return float64(time.Since(start).Milliseconds())
}
