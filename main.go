package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const cliVersion = "0.3.0"

type client struct {
	baseURL    string
	token      string
	httpClient *http.Client
	jsonOutput bool
	dryRun     bool
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	cmd := os.Args[1]
	if cmd == "help" || cmd == "--help" || cmd == "-h" {
		printUsage()
		return
	}
	if cmd == "version" || cmd == "--version" {
		fmt.Printf("anandfactory-cli v%s\n", cliVersion)
		return
	}
	if cmd == "configure" {
		cmdConfigure(os.Args[2:])
		return
	}
	if cmd == "schema" {
		cmdSchema(os.Args[2:])
		return
	}

	c, err := newClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		fmt.Fprintf(os.Stderr, "Run 'anandfactory-cli configure' to set server URL and token.\n")
		os.Exit(1)
	}

	if err := dispatch(c, cmd, os.Args[2:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Printf(`anandfactory-cli v%s — AnandFactory platform CLI

Usage: anandfactory <command> [subcommand] [flags]

Commands:
  configure              Set server URL and auth token
  stats                  Show dashboard stats

  products list          List products
  products create        Create a product
  products get <id>      Get product detail
  products update <id>   Update a product
  products delete <id>   Delete a product
  products logo <id> <f> Upload product logo

  access list <pid>           List product access grants
  access grant <pid> <oid>    Grant org access to product
  access revoke <pid> <oid>   Revoke org access

  revisions list <pid>        List revisions for a product
  revisions create <pid> <n>  Create a revision
  revisions get <id>          Get revision detail
  revisions update <id>       Update a revision
  revisions delete <id>       Delete a revision

  phases list <rid>           List phases for a revision
  phases create <rid> ...     Create a phase
  phases get <id>             Get phase detail
  phases update <id> ...      Update a phase
  phases delete <id>          Delete a phase

  releases list <pid>         List releases for a phase
  releases create <pid> ...   Create a release (draft)
  releases get <id>           Get release detail
  releases update <id> ...    Update a release (publish, etc.)
  releases delete <id>        Delete a release
  releases latest <pid>       Get latest published release

  files list <rid>            List revision files
  files upload <rid> ...      Upload a file to a revision
  files delete <id>           Delete a revision file

  stations list               List stations
  stations create ...         Create a station
  stations get <id>           Get station detail
  stations update <id> ...    Update a station
  stations delete <id>        Delete a station
  stations build <id> <t>     Build firmware (target or "all")
  stations download <id> <t>  Download built binary
  stations build-config <id>  Get build config (for CLI builds)

  station-access list <sid>         List station access grants
  station-access grant <sid> <oid>  Grant org access to station
  station-access revoke <sid> <oid> Revoke station access

  runs list [--station <id>]  List test runs
  runs get <sid> <rid>        Get test run detail

  firmware list               List firmware
  firmware get <id>           Get firmware detail
  firmware runs <id>          List test runs for firmware

  orgs list                   List organizations
  orgs create <name>          Create an organization
  orgs get <id>               Get organization detail
  orgs regen <id>             Regenerate org token
  orgs delete <id>            Delete an organization

  schema [command]             Show API schema (agent self-discovery)
  version                     Show CLI version

Build targets:
  linux-amd64, linux-arm64, windows-386, windows-amd64,
  windows-arm64, darwin-amd64, darwin-arm64, all

Global flags:
  --url <url>     Server URL override
  --token <tok>   Auth token override
  --json          Machine-readable JSON output
  --dry-run       Validate without executing (mutations only)

Environment:
  OMI_FCT_URL     Server URL (e.g. https://platform.anandfactory.com)
  OMI_FCT_TOKEN   Auth token

Config file: ~/.config/anandfactory/config.json (set via 'configure')
`, cliVersion)
}

func newClient() (*client, error) {
	url := os.Getenv("OMI_FCT_URL")
	token := os.Getenv("OMI_FCT_TOKEN")

	cfg := loadClientConfig()
	if cfg != nil {
		if url == "" {
			url = cfg.URL
		}
		if token == "" {
			token = cfg.Token
		}
	}

	// Check for --url and --token flags anywhere in args
	for i, a := range os.Args {
		if a == "--url" && i+1 < len(os.Args) {
			url = os.Args[i+1]
		}
		if a == "--token" && i+1 < len(os.Args) {
			token = os.Args[i+1]
		}
		if a == "--json" {
			// handled below
		}
	}

	if url == "" {
		return nil, fmt.Errorf("server URL not set")
	}
	if token == "" {
		return nil, fmt.Errorf("auth token not set")
	}

	url = strings.TrimRight(url, "/")

	jsonOutput := false
	dryRun := false
	for _, a := range os.Args {
		if a == "--json" {
			jsonOutput = true
		}
		if a == "--dry-run" {
			dryRun = true
		}
	}

	return &client{
		baseURL:    url,
		token:      token,
		jsonOutput: jsonOutput,
		dryRun:     dryRun,
		httpClient: &http.Client{Timeout: 10 * time.Minute},
	}, nil
}

type clientConfig struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

func configPath() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "anandfactory", "config.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "anandfactory", "config.json")
}

func loadClientConfig() *clientConfig {
	data, err := os.ReadFile(configPath())
	if err != nil {
		return nil
	}
	var cfg clientConfig
	if json.Unmarshal(data, &cfg) != nil {
		return nil
	}
	return &cfg
}

func saveClientConfig(cfg *clientConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	path := configPath()
	os.MkdirAll(filepath.Dir(path), 0700)
	return os.WriteFile(path, data, 0600)
}

func cmdConfigure(args []string) {
	cfg := loadClientConfig()
	if cfg == nil {
		cfg = &clientConfig{}
	}

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--url":
			if i+1 < len(args) {
				cfg.URL = args[i+1]
				i++
			}
		case "--token":
			if i+1 < len(args) {
				cfg.Token = args[i+1]
				i++
			}
		}
	}

	if cfg.URL == "" || cfg.Token == "" {
		fmt.Fprintf(os.Stderr, "Usage: anandfactory-cli configure --url <server_url> --token <auth_token>\n")
		os.Exit(2)
	}

	if err := saveClientConfig(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "error saving config: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Config saved to %s\n", configPath())
	fmt.Printf("  URL:   %s\n", cfg.URL)
	fmt.Printf("  Token: %s...%s\n", cfg.Token[:8], cfg.Token[len(cfg.Token)-4:])
}

// --- HTTP helpers ---

func (c *client) get(path string) ([]byte, error) {
	return c.do("GET", path, nil)
}

func (c *client) post(path string, body any) ([]byte, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	if c.dryRun {
		return c.dryRunResult("POST", path, data)
	}
	return c.do("POST", path, bytes.NewReader(data))
}

func (c *client) put(path string, body any) ([]byte, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	if c.dryRun {
		return c.dryRunResult("PUT", path, data)
	}
	return c.do("PUT", path, bytes.NewReader(data))
}

func (c *client) patch(path string, body any) ([]byte, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	if c.dryRun {
		return c.dryRunResult("PATCH", path, data)
	}
	return c.do("PATCH", path, bytes.NewReader(data))
}

func (c *client) del(path string) ([]byte, error) {
	if c.dryRun {
		return c.dryRunResult("DELETE", path, nil)
	}
	return c.do("DELETE", path, nil)
}

func (c *client) dryRunResult(method, path string, body []byte) ([]byte, error) {
	result := map[string]any{
		"dry_run": true,
		"method":  method,
		"url":     c.baseURL + "/api/v1" + path,
	}
	if body != nil {
		var parsed any
		if json.Unmarshal(body, &parsed) == nil {
			result["body"] = parsed
		}
	}
	return json.Marshal(result)
}

func (c *client) do(method, path string, body io.Reader) ([]byte, error) {
	url := c.baseURL + "/api/v1" + path
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode >= 400 {
		var errResp struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &errResp) == nil && errResp.Error != "" {
			return nil, fmt.Errorf("%s (%d)", errResp.Error, resp.StatusCode)
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(data))
	}

	return data, nil
}

func (c *client) uploadFile(path, fieldName, filePath, category string) ([]byte, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	defer file.Close()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)

	if category != "" {
		w.WriteField("category", category)
	}

	part, err := w.CreateFormFile(fieldName, filepath.Base(filePath))
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(part, file); err != nil {
		return nil, err
	}
	w.Close()

	url := c.baseURL + "/api/v1" + path
	req, err := http.NewRequest("POST", url, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("upload failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode >= 400 {
		var errResp struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &errResp) == nil && errResp.Error != "" {
			return nil, fmt.Errorf("%s (%d)", errResp.Error, resp.StatusCode)
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(data))
	}

	return data, nil
}

func (c *client) downloadFile(path, destPath string) error {
	url := c.baseURL + "/api/v1" + path
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(data))
	}

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	written, err := io.Copy(out, resp.Body)
	if err != nil {
		return err
	}
	fmt.Printf("Downloaded %s (%.1f MB)\n", destPath, float64(written)/(1024*1024))
	return nil
}

// --- Output helpers ---

func (c *client) printJSON(data []byte) {
	var buf bytes.Buffer
	json.Indent(&buf, data, "", "  ")
	fmt.Println(buf.String())
}

func (c *client) printResult(data []byte, breadcrumbs ...string) {
	if c.jsonOutput {
		c.printJSON(data)
		return
	}
	c.printJSON(data)
	if len(breadcrumbs) > 0 {
		fmt.Fprintf(os.Stderr, "\n--- next steps ---\n")
		for _, b := range breadcrumbs {
			fmt.Fprintf(os.Stderr, "  %s\n", b)
		}
	}
}

// --- Schema (agent self-discovery) ---

type paramSchema struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	Desc     string `json:"description"`
}

type cmdDef struct {
	Command    string        `json:"command"`
	Method     string        `json:"method"`
	Path       string        `json:"path"`
	Desc       string        `json:"description"`
	Params     []paramSchema `json:"params,omitempty"`
	Flags      []paramSchema `json:"flags,omitempty"`
	Breadcrumb []string      `json:"breadcrumbs,omitempty"`
}

var commandRegistry = []cmdDef{
	{"stats", "GET", "/stats", "Dashboard stats", nil, nil, nil},
	{"products list", "GET", "/products", "List all products", nil, nil, []string{"products get <id>"}},
	{"products create", "POST", "/products", "Create a product", []paramSchema{{"name", "string", true, "Product name"}}, nil, []string{"revisions create <product_id> <name>", "access grant <product_id> <org_id>"}},
	{"products get", "GET", "/products/:id", "Get product detail", []paramSchema{{"id", "uuid", true, "Product ID"}}, nil, []string{"revisions list <product_id>", "access list <product_id>"}},
	{"products update", "PUT", "/products/:id", "Update product", []paramSchema{{"id", "uuid", true, "Product ID"}, {"name", "string", true, "New name"}}, nil, nil},
	{"products delete", "DELETE", "/products/:id", "Delete product", []paramSchema{{"id", "uuid", true, "Product ID"}}, nil, nil},
	{"revisions list", "GET", "/products/:pid/revisions", "List revisions for product", []paramSchema{{"product_id", "uuid", true, "Product ID"}}, nil, []string{"revisions get <id>"}},
	{"revisions create", "POST", "/products/:pid/revisions", "Create revision", []paramSchema{{"product_id", "uuid", true, "Product ID"}, {"name", "string", true, "Revision name"}}, nil, []string{"phases create <revision_id> <name> <build_cmd>"}},
	{"revisions get", "GET", "/revisions/:id", "Get revision detail", []paramSchema{{"id", "uuid", true, "Revision ID"}}, nil, []string{"phases list <revision_id>", "files list <revision_id>"}},
	{"phases list", "GET", "/revisions/:rid/phases", "List phases for revision", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}}, nil, []string{"phases get <id>", "releases list <phase_id>"}},
	{"phases create", "POST", "/revisions/:rid/phases", "Create phase", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}, {"name", "string", true, "Phase name"}, {"build_cmd", "string", true, "Build command template"}}, nil, []string{"releases create <phase_id> <version>", "stations create ..."}},
	{"phases get", "GET", "/phases/:id", "Get phase detail", []paramSchema{{"id", "uuid", true, "Phase ID"}}, nil, []string{"releases list <phase_id>", "releases latest <phase_id>"}},
	{"releases list", "GET", "/phases/:pid/releases", "List releases for phase", []paramSchema{{"phase_id", "uuid", true, "Phase ID"}}, nil, []string{"releases create <phase_id> <version>", "releases latest <phase_id>"}},
	{"releases create", "POST", "/phases/:pid/releases", "Create release (draft)", []paramSchema{{"phase_id", "uuid", true, "Phase ID"}, {"version", "string", true, "Semver version (e.g. v1.0.0)"}}, nil, []string{"releases update <id> status=published", "stations build <station_id> <target>"}},
	{"releases get", "GET", "/releases/:id", "Get release detail", []paramSchema{{"id", "uuid", true, "Release ID"}}, nil, []string{"releases update <id> status=published"}},
	{"releases update", "PATCH", "/releases/:id", "Update release", []paramSchema{{"id", "uuid", true, "Release ID"}}, nil, []string{"stations build <station_id> <target>"}},
	{"releases delete", "DELETE", "/releases/:id", "Delete release", []paramSchema{{"id", "uuid", true, "Release ID"}}, nil, nil},
	{"releases latest", "GET", "/phases/:pid/releases/latest", "Get latest published release", []paramSchema{{"phase_id", "uuid", true, "Phase ID"}}, nil, []string{"stations build <station_id> <target>"}},
	{"stations list", "GET", "/stations", "List all stations", nil, nil, []string{"stations get <id>"}},
	{"stations create", "POST", "/stations", "Create station", []paramSchema{{"product_id", "uuid", true, "Product ID"}, {"revision_id", "uuid", true, "Revision ID"}, {"phase_id", "uuid", true, "Phase ID"}, {"location", "string", true, "Physical location"}, {"operator", "string", true, "Operator name"}}, nil, []string{"stations build <id> <target>", "station-access grant <id> <org_id>"}},
	{"stations get", "GET", "/stations/:id", "Get station detail", []paramSchema{{"id", "uuid", true, "Station ID"}}, nil, []string{"stations build <id> <target>", "stations download <id> <target>", "station-access list <id>", "runs list --station <id>"}},
	{"stations build", "POST", "/stations/:id/build/:target", "Build firmware", []paramSchema{{"id", "uuid", true, "Station ID"}, {"target", "string", false, "Build target (default: linux-amd64, or 'all')"}}, nil, []string{"stations download <id> <target>"}},
	{"stations download", "GET", "/stations/:id/download/:target", "Download built binary (zip)", []paramSchema{{"id", "uuid", true, "Station ID"}, {"target", "string", false, "Build target (default: auto-detect from OS)"}}, nil, nil},
	{"stations build-config", "GET", "/stations/:id/build-config", "Get build config for CLI-side builds", []paramSchema{{"id", "uuid", true, "Station ID"}}, nil, nil},
	{"runs list", "GET", "/runs", "List test runs", nil, []paramSchema{{"--station", "uuid", false, "Filter by station ID"}}, []string{"runs get <station_id> <run_id>"}},
	{"firmware list", "GET", "/firmware", "List firmware", nil, nil, []string{"firmware get <id>", "firmware runs <id>"}},
	{"firmware get", "GET", "/firmware/:id", "Get firmware detail", []paramSchema{{"id", "uuid", true, "Firmware ID"}}, nil, []string{"firmware runs <id>"}},
	{"firmware runs", "GET", "/firmware/:id/runs", "List test runs for firmware", []paramSchema{{"id", "uuid", true, "Firmware ID"}}, []paramSchema{{"--verdict", "string", false, "Filter: PASS or FAIL"}}, nil},
	{"orgs list", "GET", "/orgs", "List organizations", nil, nil, []string{"orgs get <id>"}},
	{"orgs create", "POST", "/orgs", "Create organization", []paramSchema{{"name", "string", true, "Org name"}}, nil, []string{"access grant <product_id> <org_id>", "stations create ..."}},
	{"orgs get", "GET", "/orgs/:id", "Get org detail", []paramSchema{{"id", "uuid", true, "Org ID"}}, nil, nil},
	{"orgs regen", "POST", "/orgs/:id/regen", "Regenerate org token", []paramSchema{{"id", "uuid", true, "Org ID"}}, nil, nil},
}

func cmdSchema(args []string) {
	if len(args) == 0 {
		data, _ := json.MarshalIndent(commandRegistry, "", "  ")
		fmt.Println(string(data))
		return
	}
	query := strings.Join(args, " ")
	for _, cmd := range commandRegistry {
		if cmd.Command == query {
			data, _ := json.MarshalIndent(cmd, "", "  ")
			fmt.Println(string(data))
			return
		}
	}
	var matches []cmdDef
	for _, cmd := range commandRegistry {
		if strings.HasPrefix(cmd.Command, args[0]) {
			matches = append(matches, cmd)
		}
	}
	if len(matches) > 0 {
		data, _ := json.MarshalIndent(matches, "", "  ")
		fmt.Println(string(data))
		return
	}
	fmt.Fprintf(os.Stderr, "no matching command: %s\n", query)
	os.Exit(1)
}

func needArg(args []string, index int, name string) (string, error) {
	if index >= len(args) {
		return "", fmt.Errorf("%s is required", name)
	}
	return args[index], nil
}

func flagVal(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func stripFlags(args []string) []string {
	var result []string
	skip := false
	for _, a := range args {
		if skip {
			skip = false
			continue
		}
		if a == "--url" || a == "--token" || a == "--station" || a == "--verdict" {
			skip = true
			continue
		}
		if a == "--json" || a == "--dry-run" {
			continue
		}
		if strings.HasPrefix(a, "--") {
			continue
		}
		result = append(result, a)
	}
	return result
}
