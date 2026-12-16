package main

import (
	"anandfactory/pkg/report"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed embed/template.html
var reportTemplate []byte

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
	var manifest report.Manifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}

	fctData, err := os.ReadFile(resultsPath)
	if err != nil {
		return fmt.Errorf("read results: %w", err)
	}
	fctData = report.NormalizeResultsJSON(fctData)
	var fct report.FCTResults
	if err := json.Unmarshal(fctData, &fct); err != nil {
		return fmt.Errorf("parse results: %w", err)
	}

	ctx := &report.Context{
		Version: cliVersion,
	}
	rpt := report.BuildReport(&manifest, &fct, ctx)
	return report.RenderHTML(rpt, outputPath, report.RenderOptions{
		Template: reportTemplate,
		LogoPath: logoPath,
	})
}
