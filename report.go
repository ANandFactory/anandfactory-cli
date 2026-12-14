package main

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed embed/template.html
var reportTemplate []byte

type afReport struct {
	Header       afHeader          `json:"header"`
	StationData  map[string]string `json:"stationData"`
	Subunits     []afSubunit       `json:"subunits"`
	MiscInfo     map[string]string `json:"miscInfo"`
	SequenceFile afSequenceFile    `json:"sequenceFile"`
	StepGroups   []afStepGroup     `json:"stepGroups"`
	Links        *afLinks          `json:"links,omitempty"`
}

type afLinks struct {
	Platform string `json:"platform,omitempty"`
}

type afHeader struct {
	Result           string `json:"result"`
	SerialNumber     string `json:"serialNumber"`
	PartNumber       string `json:"partNumber"`
	Revision         string `json:"revision"`
	ProductName      string `json:"productName"`
	StartDateTime    string `json:"startDateTime"`
	UTCStartDateTime string `json:"utcStartDateTime"`
	Operator         string `json:"operator"`
	ExecutionTime    string `json:"executionTime"`
	TestOperation    string `json:"testOperation"`
	ErrorCode        string `json:"errorCode"`
}

type afSubunit struct {
	Type         string `json:"type"`
	PartNumber   string `json:"partNumber"`
	SerialNumber string `json:"serialNumber"`
	Revision     string `json:"revision"`
}

type afSequenceFile struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

type afStepGroup struct {
	Name  string   `json:"name"`
	Steps []afStep `json:"steps"`
}

type afStep struct {
	Name          string          `json:"name"`
	Type          string          `json:"type"`
	StepTime      string          `json:"stepTime,omitempty"`
	Status        string          `json:"status"`
	StartDateTime string          `json:"startDateTime,omitempty"`
	Detail        string          `json:"detail,omitempty"`
	Children      []afStep        `json:"children,omitempty"`
	Measurements  []afMeasurement `json:"measurements,omitempty"`
	StringValues  []afStringValue `json:"stringValues,omitempty"`
	Attachments   []attachment    `json:"attachments,omitempty"`
}

type afMeasurement struct {
	Value     string `json:"value"`
	LowLimit  string `json:"lowLimit,omitempty"`
	HighLimit string `json:"highLimit,omitempty"`
	Units     string `json:"units,omitempty"`
	CompType  string `json:"compType,omitempty"`
	Status    string `json:"status,omitempty"`
}

type afStringValue struct {
	Name     string `json:"name,omitempty"`
	Value    string `json:"value"`
	Expected string `json:"expected,omitempty"`
	Limit    string `json:"limit,omitempty"`
	CompType string `json:"compType,omitempty"`
	Status   string `json:"status,omitempty"`
}

type runManifest struct {
	RunID          string            `json:"run_id"`
	Timestamp      string            `json:"timestamp"`
	Stage          string            `json:"stage"`
	Purpose        string            `json:"purpose"`
	DeviceID       string            `json:"device_id"`
	SerialNumber   string            `json:"serial_number"`
	Board          string            `json:"board"`
	Firmware       string            `json:"firmware"`
	GitCommit      string            `json:"git_commit"`
	Host           string            `json:"host"`
	Operator       string            `json:"operator"`
	Location       string            `json:"location"`
	PartNumber     string            `json:"part_number"`
	ProductName    string            `json:"product_name"`
	Overall        string            `json:"overall"`
	Verdict        string            `json:"verdict"`
	Passed         int               `json:"passed"`
	Failed         int               `json:"failed"`
	Skipped        int               `json:"skipped"`
	Total          int               `json:"total"`
	ElapsedS       float64           `json:"elapsed_s"`
	Gates          map[string]gate   `json:"gates"`
	FirmwareHashes map[string]string `json:"firmware_hashes"`
	Meta           map[string]string `json:"meta"`
}

type gate struct {
	Pass    int    `json:"pass"`
	Fail    int    `json:"fail"`
	Skip    int    `json:"skip"`
	Total   int    `json:"total"`
	Verdict string `json:"verdict"`
}

type phaseOrderEntry struct {
	Name   string   `json:"name"`
	Groups []string `json:"groups"`
}

type fctResults struct {
	Timestamp  string            `json:"timestamp"`
	Results    []testResult      `json:"results"`
	Summary    fctSummary        `json:"summary"`
	GroupOrder []string          `json:"group_order,omitempty"`
	PhaseOrder []phaseOrderEntry `json:"phase_order,omitempty"`
}

type testResult struct {
	TestID      string            `json:"test_id"`
	Verdict     string            `json:"verdict"`
	Measured    any               `json:"measured"`
	LowerLimit  any               `json:"lower_limit"`
	UpperLimit  any               `json:"upper_limit"`
	Units       string            `json:"units"`
	Comparator  string            `json:"comparator,omitempty"`
	DurationMs  int               `json:"duration_ms"`
	Detail      string            `json:"detail"`
	Phase       string            `json:"phase,omitempty"`
	Group       string            `json:"group"`
	Transcript  *transcriptResult `json:"transcript,omitempty"`
	Attachments []attachment       `json:"attachments,omitempty"`
}

type attachment struct {
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
	Data string `json:"data"`
}

type transcriptResult struct {
	Reference string         `json:"reference"`
	Captured  string         `json:"captured"`
	Keywords  []keywordMatch `json:"keywords,omitempty"`
}

type keywordMatch struct {
	Keyword string `json:"keyword"`
	Found   bool   `json:"found"`
	Context string `json:"context,omitempty"`
}

type fctSummary struct {
	Pass    int    `json:"pass"`
	Fail    int    `json:"fail"`
	Skip    int    `json:"skip"`
	Total   int    `json:"total"`
	Verdict string `json:"verdict"`
}

var rptGroupMap = map[string]string{
	"flash_golden": "Firmware Flash",
	"flash": "SPI NOR Flash", "sd": "SD Card", "imu": "IMU Sensor",
	"mic": "Microphone", "battery": "Battery", "ble": "BLE Radio",
	"rfsw": "BLE Radio", "wifi": "WiFi Radio",
	"led": "Peripherals", "motor": "Peripherals", "button": "Peripherals",
	"ota": "OTA Firmware Update", "boot": "Boot & UART",
	"golden": "Firmware Flash", "uicr": "Firmware Flash",
	"setup": "Setup", "shipping": "Verify",
	"disable_approtect": "Debug Access",
	"read_chip":         "Device Identity",
	"read_ficr":         "Device Identity",
	"provision_api":     "Device Identity",
	"write_serial":      "UICR Write",
	"verify_serial":     "UICR Write",
	"write_board":       "UICR Write",
}

var rptTestIDGroupMap = map[string]string{
	"flash_golden_base":    "Firmware Flash",
	"flash_golden_setup":   "Firmware Flash",
	"flash_golden_verify":  "Firmware Flash",
	"flash_golden_program": "Firmware Flash",
	"flash_golden_check":   "Firmware Flash",
	"flash_target":         "Firmware Flash",
	"flash_app_core":       "Firmware Flash",
	"flash_net_core":       "Firmware Flash",
	"golden_manifest":      "Firmware Flash",
	"uicr_preserved":       "Firmware Flash",
	"uicr_write":           "Firmware Flash",
	"uicr_board_rev":       "Firmware Flash",
	"setup_preflight":      "Setup",
	"shipping_gate":        "Verify",
	"recover":              "Debug Access",
	"disable_approtect":    "Debug Access",
	"read_chip_uid":        "Device Identity",
	"read_ficr_info":       "Device Identity",
	"provision_api":        "Device Identity",
	"write_serial":         "UICR Write",
	"verify_serial":        "UICR Write",
	"write_board_rev":      "UICR Write",
	"ble_audio_stream":     "Audio Pipeline",
	"ble_time_sync":        "Time Sync",
	"ble_battery":          "Battery",
}

func cmdReportsRender(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "Usage: anandfactory reports render <dir>")
		fmt.Fprintln(os.Stderr, "  <dir> must contain manifest.json and a *_results.json file")
		os.Exit(1)
	}
	dir := args[0]
	manifestPath := filepath.Join(dir, "manifest.json")
	outputPath := filepath.Join(dir, "report.html")

	if _, err := os.Stat(manifestPath); err != nil {
		fmt.Fprintf(os.Stderr, "manifest.json not found in %s\n", dir)
		os.Exit(1)
	}
	resultsPath := detectLocalResultsFile(dir, manifestPath)
	if resultsPath == "" {
		fmt.Fprintf(os.Stderr, "no results file found in %s\n", dir)
		os.Exit(1)
	}

	logoPath := filepath.Join(dir, "logo.png")
	if _, err := os.Stat(logoPath); err != nil {
		logoPath = filepath.Join(dir, "logo.svg")
		if _, err := os.Stat(logoPath); err != nil {
			logoPath = ""
		}
	}

	if err := renderLocalReport(manifestPath, resultsPath, outputPath, logoPath); err != nil {
		fmt.Fprintf(os.Stderr, "render failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Report written to %s\n", outputPath)
}

func detectLocalResultsFile(dir, manifestPath string) string {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return ""
	}
	var m struct {
		ResultsFile string `json:"results_file"`
		Stage       string `json:"stage"`
	}
	if json.Unmarshal(data, &m) != nil {
		return ""
	}
	if m.ResultsFile != "" {
		p := filepath.Join(dir, m.ResultsFile)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if m.Stage != "" {
		p := filepath.Join(dir, m.Stage+"_results.json")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if strings.HasSuffix(n, "_results.json") || n == "manufacturing_results.json" {
			if info, err := e.Info(); err == nil && info.Size() > 20 {
				return filepath.Join(dir, n)
			}
		}
	}
	return ""
}

func renderLocalReport(manifestPath, resultsPath, outputPath, logoPath string) error {
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	var manifest runManifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}

	fctData, err := os.ReadFile(resultsPath)
	if err != nil {
		return fmt.Errorf("read results: %w", err)
	}
	fctData = rptNormalizeResultsJSON(fctData)
	var fct fctResults
	if err := json.Unmarshal(fctData, &fct); err != nil {
		return fmt.Errorf("parse results: %w", err)
	}

	report := rptBuildReport(&manifest, &fct)
	return rptRenderHTML(report, outputPath, logoPath)
}

func rptBuildReport(manifest *runManifest, fct *fctResults) *afReport {
	ts, _ := time.Parse(time.RFC3339, manifest.Timestamp)
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	verdict := manifest.Overall
	if verdict == "" {
		verdict = manifest.Verdict
	}
	if verdict == "" {
		verdict = fct.Summary.Verdict
	}

	result := "Passed"
	if verdict == "FAIL" || verdict == "NO-GO" {
		result = "Failed"
	}

	passed := manifest.Passed
	failed := manifest.Failed
	skipped := manifest.Skipped
	total := manifest.Total
	if total == 0 {
		passed = fct.Summary.Pass
		failed = fct.Summary.Fail
		skipped = fct.Summary.Skip
		total = fct.Summary.Total
	}
	if total == 0 {
		for _, g := range manifest.Gates {
			passed += g.Pass
			failed += g.Fail
			skipped += g.Skip
			total += g.Total
		}
	}

	elapsed := manifest.ElapsedS
	if elapsed == 0 && len(fct.Results) > 0 {
		for _, r := range fct.Results {
			elapsed += float64(r.DurationMs) / 1000.0
		}
	}
	mins := int(elapsed) / 60
	secs := elapsed - float64(mins*60)
	execTime := fmt.Sprintf("%.3f seconds (%02d m %02.0f s)", elapsed, mins, secs)

	phaseName := manifest.Stage
	if phaseName == "" {
		phaseName = "FCT"
	}

	fw := manifest.Firmware
	if fw == "" || fw == "unknown" {
		if manifest.GitCommit != "" {
			fw = manifest.GitCommit
		} else {
			fw = "MFG-" + strings.ToUpper(phaseName)
		}
	}

	verdictStr := fmt.Sprintf("%s (%dP / %dF / %dS)", verdict, passed, failed, skipped)

	serialNumber := manifest.SerialNumber
	if serialNumber == "" {
		serialNumber = manifest.DeviceID
	}

	stageOps := map[string]string{
		"acoustic":      "ACOUSTIC (code:1000)",
		"fct":           "FCT (code:1000)",
		"provision":     "PROVISION (code:2000)",
		"rf":            "RF (code:3000)",
		"slt":           "SLT (code:4000)",
		"system":        "SYSTEM (code:5000)",
		"flash-golden":  "FLASH-GOLDEN (code:6000)",
		"flash golden":  "FLASH-GOLDEN (code:6000)",
		"flash_golden":  "FLASH-GOLDEN (code:6000)",
	}
	testOp := stageOps[strings.ToLower(phaseName)]
	if testOp == "" {
		testOp = strings.ToUpper(phaseName) + " (code:1000)"
	}

	report := &afReport{
		Header: afHeader{
			Result:           result,
			SerialNumber:     serialNumber,
			PartNumber:       manifest.PartNumber,
			Revision:         fw,
			ProductName:      manifest.ProductName,
			StartDateTime:    ts.Local().Format("2006-Jan-02 15:04:05"),
			UTCStartDateTime: ts.UTC().Format("2006-Jan-02 15:04:05"),
			Operator:         rptFirstNonEmpty(manifest.Operator, "omi-fct"),
			ExecutionTime:    execTime,
			TestOperation:    testOp,
			ErrorCode:        "0",
		},
		StationData: map[string]string{
			"Station Name": manifest.Host,
			"Location":     manifest.Location,
			"Purpose":      manifest.Purpose,
		},
		Subunits: []afSubunit{
			{
				Type:         "nRF5340",
				PartNumber:   manifest.PartNumber,
				SerialNumber: serialNumber,
				Revision:     fw,
			},
		},
		MiscInfo: map[string]string{
			"Board":    manifest.Board,
			"Firmware": fw,
			"Run ID":   manifest.RunID,
			strings.ToUpper(phaseName) + " Verdict": verdictStr,
		},
		SequenceFile: afSequenceFile{
			Path:    "anandfactory",
			Version: cliVersion,
		},
		Links: &afLinks{Platform: "https://platform.anandfactory.com"},
	}

	if manifest.DeviceID != "" && manifest.DeviceID != serialNumber {
		report.MiscInfo["Device ID"] = manifest.DeviceID
	}
	if len(manifest.FirmwareHashes) > 0 {
		for name, hash := range manifest.FirmwareHashes {
			report.MiscInfo["SHA-256 "+name] = hash
		}
	}
	for k, v := range manifest.Meta {
		if _, exists := report.MiscInfo[k]; !exists {
			report.MiscInfo[k] = v
		}
	}

	steps := rptBuildSteps(fct, ts)
	groupLabel := strings.ToUpper(phaseName) + " — " + manifest.Purpose
	if manifest.Purpose == "" {
		groupLabel = strings.ToUpper(phaseName) + " — Functional Component Tests"
	}
	report.StepGroups = []afStepGroup{
		{Name: groupLabel, Steps: steps},
	}

	if len(manifest.FirmwareHashes) > 0 {
		var fwSteps []afStep
		for name, hash := range manifest.FirmwareHashes {
			fwSteps = append(fwSteps, afStep{
				Name:   name,
				Type:   "ET_PFT",
				Status: "Passed",
				StringValues: []afStringValue{
					{Name: "SHA-256", Value: hash, Status: "Done"},
				},
			})
		}
		report.StepGroups = append(report.StepGroups, afStepGroup{
			Name:  "Firmware Integrity — SHA-256 checksums of tested binaries",
			Steps: fwSteps,
		})
	}

	return report
}

func rptBuildSteps(fct *fctResults, baseTime time.Time) []afStep {
	type grp struct {
		name     string
		children []afStep
		order    int
	}
	var groupOrder []string
	if len(fct.PhaseOrder) > 0 {
		for _, p := range fct.PhaseOrder {
			groupOrder = append(groupOrder, p.Name)
		}
	} else if len(fct.GroupOrder) > 0 {
		groupOrder = fct.GroupOrder
	} else {
		groupOrder = []string{
			"Setup", "Debug Access", "Device Identity", "UICR Write",
			"Firmware Flash", "Boot & UART", "SPI NOR Flash", "SD Card", "IMU Sensor", "Microphone",
			"Battery", "BLE Radio", "Audio Pipeline", "Time Sync",
			"WiFi Radio", "Peripherals", "OTA Firmware Update", "Verify", "Teardown", "Other",
		}
	}
	groups := map[string]*grp{}
	currentTime := baseTime

	for _, test := range fct.Results {
		testIDLower := strings.ToLower(test.TestID)
		gName := test.Phase
		if gName == "" {
			gName = test.Group
			if strings.Contains(gName, ">") {
				gName = strings.TrimSpace(strings.Split(gName, ">")[0])
			}
		}
		if gName == "" {
			gName = rptTestIDGroupMap[testIDLower]
		}
		if gName == "" {
			parts := strings.Split(testIDLower, "_")
			if len(parts) >= 2 {
				gName = rptGroupMap[parts[0]+"_"+parts[1]]
			}
			if gName == "" {
				gName = rptGroupMap[parts[0]]
			}
		}
		if gName == "" {
			gName = "Other"
		}

		if groups[gName] == nil {
			order := len(groupOrder)
			for i, n := range groupOrder {
				if n == gName {
					order = i
					break
				}
			}
			groups[gName] = &grp{name: gName, order: order}
		}

		status := rptVerdictToStatus(test.Verdict)
		stepTime := float64(test.DurationMs) / 1000.0
		tsStr := currentTime.Format("2006-01-02T15:04:05.000") + "Z"
		detail := rptSanitizeText(test.Detail)

		step := afStep{
			Name:          test.TestID,
			StartDateTime: tsStr,
			StepTime:      fmt.Sprintf("%.1f", stepTime),
			Status:        status,
		}

		measured := rptFormatMeasured(test.Measured)
		units := test.Units

		if units == "bool" && (measured == "0" || measured == "1") {
			step.Type = "ET_PFT"
			if detail != "" {
				step.Detail = detail
			}
		} else if measured != "" && units != "" && units != "bool" {
			step.Type = "ET_NLT"
			meas := afMeasurement{Value: measured, Units: units, Status: status}
			low := rptFormatMeasured(test.LowerLimit)
			high := rptFormatMeasured(test.UpperLimit)
			if low != "" && low != "<nil>" {
				meas.LowLimit = low
			}
			if high != "" && high != "<nil>" {
				meas.HighLimit = high
			}
			if test.Comparator != "" {
				meas.CompType = test.Comparator
			} else if meas.LowLimit != "" && meas.HighLimit != "" && meas.LowLimit == meas.HighLimit {
				meas.CompType = "EQ"
			} else if meas.LowLimit != "" && meas.HighLimit == "" {
				meas.CompType = "GE"
			} else if meas.LowLimit == "" && meas.HighLimit != "" {
				meas.CompType = "LE"
			} else if meas.LowLimit == "" && meas.HighLimit == "" {
				meas.CompType = "LOG"
			} else {
				meas.CompType = "GELE"
			}
			step.Measurements = []afMeasurement{meas}
		} else {
			step.Type = "ET_PFT"
		}

		if detail != "" && step.Detail == "" {
			step.Detail = detail
		}
		if status == "Skipped" && strings.Contains(strings.ToLower(test.TestID), "button") {
			step.Detail = "NOT_EXERCISED — automated test, no operator present"
		}

		if test.Transcript != nil {
			step.StringValues = append(step.StringValues, afStringValue{
				Name:  "Reference Transcript",
				Value: test.Transcript.Reference,
			})
			step.StringValues = append(step.StringValues, afStringValue{
				Name:     "Captured Transcript",
				Value:    test.Transcript.Captured,
				Expected: test.Transcript.Reference,
			})
			for _, kw := range test.Transcript.Keywords {
				kwStatus := "Passed"
				if !kw.Found {
					kwStatus = "Failed"
				}
				val := "not found"
				if kw.Found && kw.Context != "" {
					val = kw.Context
				} else if kw.Found {
					val = "found"
				}
				step.StringValues = append(step.StringValues, afStringValue{
					Name:     "Keyword: " + kw.Keyword,
					Value:    val,
					Expected: kw.Keyword,
					CompType: "EQ",
					Status:   kwStatus,
				})
			}
		}

		if len(test.Attachments) > 0 {
			step.Attachments = test.Attachments
		}

		g := groups[gName]
		g.children = append(g.children, step)
		currentTime = currentTime.Add(time.Duration(test.DurationMs) * time.Millisecond)
	}

	var sorted []*grp
	for _, g := range groups {
		sorted = append(sorted, g)
	}
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j].order < sorted[i].order {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}

	var steps []afStep
	for _, g := range sorted {
		hasFailure := false
		allSkipped := true
		totalTime := 0.0
		for _, c := range g.children {
			if c.Status == "Failed" {
				hasFailure = true
			}
			if c.Status != "Skipped" && c.Status != "Done" {
				allSkipped = false
			}
			if t, err := rptParseFloat(c.StepTime); err == nil {
				totalTime += t
			}
		}
		status := "Passed"
		if hasFailure {
			status = "Failed"
		} else if allSkipped {
			status = "Skipped"
		}
		steps = append(steps, afStep{
			Name:          g.name,
			Type:          "SequenceCall",
			Status:        status,
			StartDateTime: g.children[0].StartDateTime,
			StepTime:      fmt.Sprintf("%.1f", totalTime),
			Children:      g.children,
		})
	}
	return steps
}

type rptSchema struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Compat  string `json:"compat"`
}

type rptEnvelope struct {
	Schema      rptSchema `json:"schema"`
	CompanyLogo string    `json:"companyLogo,omitempty"`
	afReport
}

func rptRenderHTML(report *afReport, outputPath, logoPath string) error {
	var logoB64 string
	if logoPath != "" {
		if data, err := os.ReadFile(logoPath); err == nil {
			logoMime := "image/jpeg"
			ext := strings.ToLower(logoPath)
			switch {
			case strings.HasSuffix(ext, ".svg"):
				logoMime = "image/svg+xml"
			case strings.HasSuffix(ext, ".png"):
				logoMime = "image/png"
			}
			logoB64 = "data:" + logoMime + ";base64," + base64.StdEncoding.EncodeToString(data)
		}
	}

	delete(report.MiscInfo, "_logo_base64")

	env := rptEnvelope{
		Schema: rptSchema{
			Name:    "AN & Factory Report Schema",
			Version: "1.0.0",
			Compat:  "WSXF",
		},
		CompanyLogo: logoB64,
		afReport:    *report,
	}

	reportJSON, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("marshal report: %w", err)
	}

	tmpl := string(reportTemplate)
	markerStart := "var SAMPLE_DATA = "
	markerEnd := "\nrenderReport(SAMPLE_DATA);"

	idxStart := strings.Index(tmpl, markerStart)
	idxEnd := strings.Index(tmpl, markerEnd)
	if idxStart < 0 || idxEnd < 0 {
		return fmt.Errorf("template markers not found — invalid template")
	}

	newJS := fmt.Sprintf("var SAMPLE_DATA = %s;\n\nrenderReport(SAMPLE_DATA);", string(reportJSON))
	outputHTML := tmpl[:idxStart] + newJS + tmpl[idxEnd+len(markerEnd):]

	return os.WriteFile(outputPath, []byte(outputHTML), 0644)
}

func rptVerdictToStatus(v string) string {
	switch v {
	case "PASS":
		return "Passed"
	case "FAIL":
		return "Failed"
	case "SKIP":
		return "Skipped"
	default:
		return "Done"
	}
}

func rptParseFloat(s string) (float64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	var f float64
	_, err := fmt.Sscanf(s, "%f", &f)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("invalid float: %s", s)
	}
	return f, nil
}

func rptFormatMeasured(v any) string {
	if v == nil {
		return ""
	}
	switch n := v.(type) {
	case float64:
		if n == math.Trunc(n) && !math.IsInf(n, 0) && !math.IsNaN(n) {
			return fmt.Sprintf("%d", int64(n))
		}
		return fmt.Sprintf("%g", n)
	case int:
		return fmt.Sprintf("%d", n)
	case int64:
		return fmt.Sprintf("%d", n)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func rptSanitizeText(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size <= 1 {
			fmt.Fprintf(&b, "[0x%02X]", s[i])
			i++
			continue
		}
		if r == '�' {
			b.WriteString("[?]")
			i += size
			continue
		}
		if !unicode.IsPrint(r) && r != '\n' && r != '\t' && r != ' ' {
			fmt.Fprintf(&b, "[0x%02X]", r)
			i += size
			continue
		}
		b.WriteRune(r)
		i += size
	}
	return b.String()
}

func rptFirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func rptNormalizeResultsJSON(data []byte) []byte {
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil {
		return data
	}
	changed := false

	if _, ok := raw["results"]; !ok {
		if tests, ok := raw["tests"]; ok {
			raw["results"] = tests
			delete(raw, "tests")
			changed = true
		}
	}

	if resultsRaw, ok := raw["results"]; ok {
		var items []map[string]any
		if json.Unmarshal(resultsRaw, &items) == nil && len(items) > 0 {
			for i, item := range items {
				if _, ok := item["test_id"]; !ok {
					if v, ok := item["test"]; ok {
						item["test_id"] = v
						delete(item, "test")
						changed = true
					} else if v, ok := item["name"]; ok {
						item["test_id"] = v
						delete(item, "name")
						changed = true
					}
				}
				if _, ok := item["verdict"]; !ok {
					if v, ok := item["status"]; ok {
						item["verdict"] = v
						delete(item, "status")
						changed = true
					}
				}
				items[i] = item
			}
			if changed {
				if b, err := json.Marshal(items); err == nil {
					raw["results"] = b
				}
			}
		}
	}

	if !changed {
		return data
	}
	if out, err := json.Marshal(raw); err == nil {
		return out
	}
	return data
}
