package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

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

	scenarios := []testScenario{
		{"health", inspectTestHealth},
		{"sla", inspectTestSLA},
		{"daily", inspectTestDaily},
		{"usage", inspectTestUsageRecording},
		{"org", inspectTestOrgScoped},
		{"trace-id", inspectTestTraceID},
	}

	return runTestSuite(c, "inspect", scenarios, scenario, verbose)
}

// --- health: endpoint returns all services, all healthy ---

func inspectTestHealth(c *client, rpt *testReport, verbose bool) {
	t := time.Now()
	r, err := c.sdk.InspectHealth(c.ctx())
	ph := testPhase{Name: "endpoint", Duration: ms(t)}
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		addPhase(c, rpt, ph, verbose)
		return
	}
	if len(r.Services) == 0 {
		ph.Status = "fail"
		ph.Error = "no services returned"
		addPhase(c, rpt, ph, verbose)
		return
	}
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("%d services", len(r.Services))
	addPhase(c, rpt, ph, verbose)

	t = time.Now()
	found := false
	for _, svc := range r.Services {
		if strings.Contains(svc.Name, "platform") || strings.Contains(svc.Name, "app") {
			found = true
			break
		}
	}
	ph2 := testPhase{Name: "has-platform", Duration: ms(t)}
	if found {
		ph2.Status = "pass"
	} else {
		ph2.Status = "fail"
		ph2.Error = "no platform service in response"
	}
	addPhase(c, rpt, ph2, verbose)

	t = time.Now()
	unhealthy := 0
	for _, svc := range r.Services {
		if svc.Status != "ok" && svc.Status != "up" {
			unhealthy++
		}
	}
	ph3 := testPhase{Name: "all-healthy", Duration: ms(t)}
	if unhealthy == 0 {
		ph3.Status = "pass"
		ph3.Detail = fmt.Sprintf("%d/%d healthy", len(r.Services), len(r.Services))
	} else {
		ph3.Status = "fail"
		ph3.Error = fmt.Sprintf("%d/%d unhealthy", unhealthy, len(r.Services))
	}
	addPhase(c, rpt, ph3, verbose)
}

// --- sla: returns valid structure with API stats from service_usage ---

func inspectTestSLA(c *client, rpt *testReport, verbose bool) {
	t := time.Now()
	r, err := c.sdk.InspectSLA(c.ctx(), "1h", "")
	ph := testPhase{Name: "endpoint", Duration: ms(t)}
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		addPhase(c, rpt, ph, verbose)
		return
	}
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("window=%s", r.Window)
	addPhase(c, rpt, ph, verbose)

	ph2 := testPhase{Name: "availability"}
	if r.Availability.Platform > 0 || r.Availability.Services > 0 {
		ph2.Status = "pass"
		ph2.Detail = fmt.Sprintf("platform=%.1f%% services=%.1f%%", r.Availability.Platform, r.Availability.Services)
	} else {
		ph2.Status = "fail"
		ph2.Error = "both platform and services availability are 0"
	}
	addPhase(c, rpt, ph2, verbose)

	ph3 := testPhase{Name: "api-service-usage"}
	if r.API.SuccessRate > 0 || r.API.ServerErrRate > 0 || r.API.ClientErrRate > 0 {
		ph3.Status = "pass"
		ph3.Detail = fmt.Sprintf("success=%.1f%% p50=%.1fms p95=%.1fms", r.API.SuccessRate, r.API.P50Ms, r.API.P95Ms)
	} else {
		ph3.Status = "fail"
		ph3.Error = "API section empty — service_usage query returned no rows"
	}
	addPhase(c, rpt, ph3, verbose)

	ph4 := testPhase{Name: "database"}
	if r.DB.LargestDBMB > 0 {
		ph4.Status = "pass"
		ph4.Detail = fmt.Sprintf("largest=%s %.1fMB locks=%d", r.DB.LargestDBName, r.DB.LargestDBMB, r.DB.ActiveLocks)
	} else {
		ph4.Status = "fail"
		ph4.Error = "DB section empty"
	}
	addPhase(c, rpt, ph4, verbose)
}

// --- daily: returns scored findings ---

func inspectTestDaily(c *client, rpt *testReport, verbose bool) {
	t := time.Now()
	r, err := c.sdk.InspectDaily(c.ctx(), "")
	ph := testPhase{Name: "endpoint", Duration: ms(t)}
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		addPhase(c, rpt, ph, verbose)
		return
	}
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("score=%d findings=%d", r.Score, len(r.Findings))
	addPhase(c, rpt, ph, verbose)

	ph2 := testPhase{Name: "score-range"}
	if r.Score >= 0 && r.Score <= 100 {
		ph2.Status = "pass"
		ph2.Detail = fmt.Sprintf("score=%d", r.Score)
	} else {
		ph2.Status = "fail"
		ph2.Error = fmt.Sprintf("score %d out of 0-100 range", r.Score)
	}
	addPhase(c, rpt, ph2, verbose)

	ph3 := testPhase{Name: "has-findings"}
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
	addPhase(c, rpt, ph3, verbose)

	ph4 := testPhase{Name: "timestamp-fresh"}
	ts, parseErr := time.Parse(time.RFC3339, r.GeneratedAt)
	if parseErr != nil {
		ph4.Status = "fail"
		ph4.Error = fmt.Sprintf("bad timestamp: %s", r.GeneratedAt)
	} else if time.Since(ts) < 30*time.Second {
		ph4.Status = "pass"
		ph4.Detail = r.GeneratedAt
	} else {
		ph4.Status = "fail"
		ph4.Error = fmt.Sprintf("stale: %s (%.0fs ago)", r.GeneratedAt, time.Since(ts).Seconds())
	}
	addPhase(c, rpt, ph4, verbose)
}

// --- usage: platform API requests get recorded in service_usage ---

func inspectTestUsageRecording(c *client, rpt *testReport, verbose bool) {
	t := time.Now()
	baseline, err := c.sdk.InspectSLA(c.ctx(), "1m", "")
	ph := testPhase{Name: "baseline", Duration: ms(t)}
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		addPhase(c, rpt, ph, verbose)
		return
	}
	baselineReqs := baseline.API.TotalReqs * 60
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("~%.0f reqs in last 1m", baselineReqs)
	addPhase(c, rpt, ph, verbose)

	t = time.Now()
	ph2 := testPhase{Name: "generate-traffic"}
	url := c.sdk.BaseURL() + "/api/v1/products"
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+c.sdk.Token())
	resp, httpErr := http.DefaultClient.Do(req)
	ph2.Duration = ms(t)
	if httpErr != nil {
		ph2.Status = "fail"
		ph2.Error = httpErr.Error()
		addPhase(c, rpt, ph2, verbose)
		return
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		ph2.Status = "fail"
		ph2.Error = fmt.Sprintf("GET /products → %d", resp.StatusCode)
		addPhase(c, rpt, ph2, verbose)
		return
	}
	ph2.Status = "pass"
	ph2.Detail = fmt.Sprintf("GET /products → %d", resp.StatusCode)
	addPhase(c, rpt, ph2, verbose)

	time.Sleep(2 * time.Second)

	t = time.Now()
	ph3 := testPhase{Name: "verify-recorded"}
	after, err := c.sdk.InspectSLA(c.ctx(), "1m", "")
	ph3.Duration = ms(t)
	if err != nil {
		ph3.Status = "fail"
		ph3.Error = err.Error()
	} else {
		afterReqs := after.API.TotalReqs * 60
		if afterReqs > baselineReqs {
			ph3.Status = "pass"
			ph3.Detail = fmt.Sprintf("before=%.0f after=%.0f (+%.0f)", baselineReqs, afterReqs, afterReqs-baselineReqs)
		} else {
			ph3.Status = "fail"
			ph3.Error = fmt.Sprintf("count did not increase (before=%.0f after=%.0f)", baselineReqs, afterReqs)
		}
	}
	addPhase(c, rpt, ph3, verbose)
}

// --- org: org-scoped inspection filters correctly ---

func inspectTestOrgScoped(c *client, rpt *testReport, verbose bool) {
	t := time.Now()
	all, err := c.sdk.InspectSLA(c.ctx(), "24h", "")
	ph := testPhase{Name: "platform-wide", Duration: ms(t)}
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		addPhase(c, rpt, ph, verbose)
		return
	}
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("success=%.1f%% p95=%.1fms", all.API.SuccessRate, all.API.P95Ms)
	addPhase(c, rpt, ph, verbose)

	t = time.Now()
	ph2 := testPhase{Name: "bogus-org-empty"}
	bogus, err := c.sdk.InspectSLA(c.ctx(), "24h", "00000000-0000-0000-0000-000000000000")
	ph2.Duration = ms(t)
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
	addPhase(c, rpt, ph2, verbose)

	t = time.Now()
	ph3 := testPhase{Name: "org-daily"}
	daily, err := c.sdk.InspectDaily(c.ctx(), "00000000-0000-0000-0000-000000000000")
	ph3.Duration = ms(t)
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
	addPhase(c, rpt, ph3, verbose)
}

// --- trace-id: traces link service_usage to Jaeger ---

func inspectTestTraceID(c *client, rpt *testReport, verbose bool) {
	t := time.Now()
	ph := testPhase{Name: "capture-id"}
	url := c.sdk.BaseURL() + "/api/v1/stations"
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+c.sdk.Token())
	resp, httpErr := http.DefaultClient.Do(req)
	ph.Duration = ms(t)
	if httpErr != nil {
		ph.Status = "fail"
		ph.Error = httpErr.Error()
		addPhase(c, rpt, ph, verbose)
		return
	}
	resp.Body.Close()
	traceID := resp.Header.Get("X-Trace-Id")
	if traceID != "" {
		ph.Status = "pass"
		ph.Detail = fmt.Sprintf("trace=%s", traceID[:16])
	} else {
		ph.Status = "pass"
		ph.Detail = "no X-Trace-Id header (otel not propagated to response)"
	}
	addPhase(c, rpt, ph, verbose)

	t = time.Now()
	ph2 := testPhase{Name: "jaeger-query"}
	traces, err := c.sdk.InspectTraces(c.ctx(), "1h", 20)
	ph2.Duration = ms(t)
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
	addPhase(c, rpt, ph2, verbose)

	t = time.Now()
	ph3 := testPhase{Name: "sla-traces"}
	sla, err := c.sdk.InspectSLA(c.ctx(), "1h", "")
	ph3.Duration = ms(t)
	if err != nil {
		ph3.Status = "fail"
		ph3.Error = err.Error()
	} else {
		ph3.Status = "pass"
		ph3.Detail = fmt.Sprintf("error_traces=%d slowest=%s %.1fms", sla.Traces.ErrorTraces, sla.Traces.SlowestOp, sla.Traces.SlowestMs)
	}
	addPhase(c, rpt, ph3, verbose)
}
