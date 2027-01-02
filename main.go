package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	anandfactory "anandfactory/sdk"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

const cliVersion = "0.8.0"

type client struct {
	sdk        *anandfactory.Client
	raw        *anandfactory.RawClient
	jsonOutput bool
	dryRun     bool
	tp         *sdktrace.TracerProvider
	tracer     trace.Tracer
	cmdCtx     context.Context
	cmdSpan    trace.Span
}

func (c *client) withToken(token string) *client {
	sdk := anandfactory.New(c.sdk.BaseURL(), token)
	return &client{sdk: sdk, raw: sdk.Raw(), jsonOutput: c.jsonOutput}
}

// stripGlobalFlags removes --org/--url/--token/--json/--dry-run (and their values)
// from the argument list so the first positional arg is the command name.
func stripGlobalFlags(args []string) []string {
	var out []string
	skip := false
	for _, a := range args {
		if skip {
			skip = false
			continue
		}
		switch a {
		case "--org", "--url", "--token":
			skip = true // consume the next arg (the value)
		case "--json", "--output-json", "--dry-run":
			// no value to consume
		default:
			out = append(out, a)
		}
	}
	return out
}

func main() {
	// Strip global flags to find the actual command
	args := stripGlobalFlags(os.Args[1:])
	if len(args) < 1 {
		printUsage()
		os.Exit(2)
	}

	cmd := args[0]
	if cmd == "help" || cmd == "--help" || cmd == "-h" {
		printUsage()
		return
	}
	if cmd == "version" || cmd == "--version" {
		for _, a := range os.Args {
			if a == "--json" || a == "--output-json" {
				fmt.Printf(`{"version":"%s"}`+"\n", cliVersion)
				return
			}
		}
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
	if cmd == "reports" && len(os.Args) > 2 && os.Args[2] == "render" {
		cmdReportsRender(os.Args[3:])
		return
	}

	c, err := newClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		fmt.Fprintf(os.Stderr, "Run 'anandfactory-cli configure' to set server URL and token.\n")
		os.Exit(1)
	}

	if err := dispatch(c, cmd, args[1:]); err != nil {
		c.shutdown()
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	c.shutdown()
}

func printUsage() {
	fmt.Printf(`anandfactory-cli v%s — AnandFactory platform CLI

Usage: anandfactory <command> [subcommand] [flags]

Commands:
  configure              Set server URL and auth token
  auth login <email>     Sign in via email verification
  auth verify <email>    Set email and get verification instructions
  whoami                 Show your identity (access token, email, verified status)
  verify storage <oid>   Verify storage pipeline (config → vault → bucket)
  verify media [serial]  Verify media pipeline (ingest → segments → HLS)
  verify platform        Verify platform health (API, vault, DB)
  verify all <oid>       Verify everything
  stats                  Show dashboard stats

  products list          List products
  products create        Create a product
  products get <id>      Get product detail
  products update <id>   Update a product (name=, serial_prefix=, activation_mode=, hardware_id_schema=)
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

  programs list <rid>          List programs for a revision
  programs create <pid> <rid> <name> <build_cmd>  Create a program
  programs get <id>            Get program detail
  programs update <id> ...     Update a program
  programs delete <id>         Delete a program

  releases list <pid>               List releases for a program
  releases create <pid> ...         Create a release (draft)
  releases get <id>                 Get release detail
  releases update <id> ...          Update a release (publish, etc.)
  releases delete <id>              Delete a release
  releases latest <pid>             Get latest published release
  releases upload-source <id> <f>   Upload source archive to a release
  releases upload-binary <id> <f>   Upload binary to a release
  releases download-source <pid>    Download release source
  releases download-binary <pid>    Download release binary

  files list <rid>            List revision files
  files upload <rid> ...      Upload a file to a revision
  files update <id> ...       Update file metadata (part, phase, description)
  files download <id> [path]  Download a revision file
  files package <rid> [zip]   Download filtered files as ZIP (part=/phase=/category=)
  files downloads <rid>       List file download logs for a revision
  files delete <id>           Delete a revision file

  revision-programs list <rid>          List programs for a revision
  revision-programs assign <rid> <pid>  Assign program to revision
  revision-programs unassign <rid> <pid> Unassign program from revision

  patches list <rev_id>              List revision patches
  patches create <rev_id> <subject> Create a revision patch
  patches show <patch_id>           Show patch detail
  patches upload <patch_id> <file>  Upload file to patch
  patches note <patch_id> <msg>     Add note to patch
  patches link-run <patch_id> <rid> Link test run to patch
  patches submit <patch_id>         Submit patch for review
  patches apply <patch_id>          Apply patch (product owner)
  patches reject <patch_id> <reason> Reject patch with reason
  patches resubmit <patch_id>       Resubmit as new version
  patches program-list <pid>        List program patch sets (legacy)
  patches program-create <pid> <f>  Create program patch set (legacy)
  patches download <pid> [path]     Download program patch set

  stations list               List stations
  stations create ...         Create a station
  stations get <id>           Get station detail
  stations update <id> ...    Update a station
  stations delete <id>        Delete a station
  stations build <id> <t>     Build program (target or "all")
  stations download <id> <t>  Download built binary
  stations build-config <id>  Get build config (for CLI builds)
  stations upload-build ...   Upload pre-built binary
  stations upload-run ...     Upload test run (manifest + results)

  station-access list <sid>         List station access grants
  station-access grant <sid> <oid>  Grant org access to station
  station-access revoke <sid> <oid> Revoke station access

  runs list [--station <id>]  List test runs
  runs get <sid> <rid>        Get test run detail
  runs lint <manifest.json>   Lint manifest against schema v2.0
  runs template [stage]       Show manifest template with migration notes

  program-releases list       List program releases
  program-releases get <id>   Get program release detail
  program-releases runs <id>  List test runs for a release

  orgs list                   List organizations
  orgs create <name>          Create an organization
  orgs get <id>               Get organization detail
  orgs update <id> [name=X]               Update org
  orgs regen <id>             Regenerate org token
  orgs logo <id> <file>       Upload org logo
  orgs delete <id>            Delete an organization
  orgs manufacturers list <id>              List manufacturer relationships
  orgs manufacturers add <id> <other> <role> <code>  Add relationship
  orgs manufacturers remove <id> <other>    Remove relationship

  devices list [--product <id>]                 List devices
  devices provision <pid> <persistent_id> <station_id> ...  Provision a device
  devices get <id>                             Get device detail
  devices lookup <persistent_id> <product_id>  Lookup by persistent ID
  devices lookup serial=<serial>               Lookup by serial
  devices lookup code=<activation_code>        Lookup by activation code
  devices update <id> <status>                 Update device status
  devices activate <serial>                    Activate device (connect mode)
  devices hardware-schema <product_id>         Get hardware ID schema

  roles list                  List RBAC roles
  roles get <id>              Get role detail

  people list                           List people (invited access tokens)
  people get <id>                       Get person detail + bindings
  people update <id> [name=<val>]       Update a person
  people revoke <id>                    Revoke person's access

  bindings list <pid>                     List person's access bindings
  bindings create <pid> <role> <type> <id>  Grant access binding
  bindings remove <pid> <type> <id>       Remove access binding
  bindings resource <type> <id>           List who has access to a resource

  invites list                         List invite links
  invites create <name> <bindings> [max_uses] [ttl_hours]  Create invite link
  invites delete <id>                  Delete invite link

  access-audit [member=<id>] [action=<a>]  View access audit log
  capabilities                         List system capabilities and roles

  services invoke <provider> <model> <prompt>  Invoke model via device services
  services transcribe <provider> <program> <file>  Transcribe audio via ASR provider
  services transcribe-raw <provider> <program> <file>  Transcribe raw audio frames
  services calibrate <provider> <program> <file>  Calibrate via vision provider
  services providers [list|create|get|update|delete]  Manage service providers (admin)
  services providers health <id>         Check provider health status
  services providers scale <id> <up|down>  Scale provider up/down (offload)
  services sessions [list|create|get|revoke]  Manage service sessions
  services usage [summary]               View service usage logs
  services budgets [set <org_id> <limit>]  View/set service budgets

  tasks get <id>               Check task status and result
  tasks wait <id>              Wait for task to complete (blocking)

  traces <trace_id>            Get trace detail by trace ID
  traces services              List services reporting traces
  traces search [--service X]  Search recent traces

  reports render <dir>         Render WATS report locally from manifest + results

  schema [command]             Show API schema (agent self-discovery)
  version                     Show CLI version

Build targets:
  linux-amd64, linux-arm64, windows-386, windows-amd64,
  windows-arm64, darwin-amd64, darwin-arm64, all

Global flags:
  --url <url>       Server URL override
  --token <tok>     Auth token override
  --org <name>      Use org profile (token + URL from config)
  --json            Machine-readable JSON output (alias: --output-json)
  --output-json     Same as --json
  --dry-run         Validate without executing (mutations only)

Multi-org setup:
  configure --org <name> --token <tok> [--url <url>] [--default]
  configure --list          List configured org profiles

  Example:
    anandfactory configure --org based --token pa_... --default
    anandfactory configure --org gettop --token org_...
    anandfactory --org gettop stations list
    anandfactory releases create ...     (uses default org: based)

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

	// --org selects an org profile (token + optional URL override)
	orgName := ""
	for i, a := range os.Args {
		if a == "--org" && i+1 < len(os.Args) {
			orgName = os.Args[i+1]
		}
	}
	if orgName == "" && cfg != nil && cfg.DefaultOrg != "" {
		orgName = cfg.DefaultOrg
	}
	if orgName != "" && cfg != nil && cfg.Orgs != nil {
		prof, ok := cfg.Orgs[orgName]
		if !ok {
			var names []string
			for k := range cfg.Orgs {
				names = append(names, k)
			}
			return nil, fmt.Errorf("org %q not found in config (available: %s)", orgName, strings.Join(names, ", "))
		}
		token = prof.Token
		if prof.URL != "" {
			url = prof.URL
		}
	}

	for i, a := range os.Args {
		if a == "--url" && i+1 < len(os.Args) {
			url = os.Args[i+1]
		}
		if a == "--token" && i+1 < len(os.Args) {
			token = os.Args[i+1]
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
		if a == "--json" || a == "--output-json" {
			jsonOutput = true
		}
		if a == "--dry-run" {
			dryRun = true
		}
	}

	poll := anandfactory.DefaultPollPolicy()
	poll.OnPoll = func(task *anandfactory.Task, attempt int, elapsed time.Duration) {
		if !jsonOutput {
			fmt.Fprintf(os.Stderr, "\r\033[K  %s (%.0fs)", task.Status, elapsed.Seconds())
		}
	}

	sdk := anandfactory.New(url, token).
		WithUserAgent("anandfactory-cli/" + cliVersion).
		WithPollPolicy(poll)

	c := &client{
		sdk:        sdk,
		raw:        sdk.Raw(),
		jsonOutput: jsonOutput,
		dryRun:     dryRun,
	}

	otlpEndpoint := strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://")
	exp, err := otlptracehttp.New(context.Background(),
		otlptracehttp.WithEndpoint(otlpEndpoint),
		otlptracehttp.WithURLPath("/api/v1/traces/ingest"),
		otlptracehttp.WithInsecure(),
		otlptracehttp.WithHeaders(map[string]string{"Authorization": "Bearer " + token}),
	)
	if err == nil {
		res, _ := resource.New(context.Background(),
			resource.WithAttributes(
				semconv.ServiceNameKey.String("anandfactory-cli"),
				semconv.ServiceVersionKey.String(cliVersion),
			),
		)
		c.tp = sdktrace.NewTracerProvider(
			sdktrace.WithBatcher(exp),
			sdktrace.WithResource(res),
		)
		otel.SetTracerProvider(c.tp)
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
			propagation.TraceContext{},
			propagation.Baggage{},
		))
		c.tracer = c.tp.Tracer("anandfactory-cli")
	}

	return c, nil
}

type orgProfile struct {
	Token string `json:"token"`
	URL   string `json:"url,omitempty"`
}

type clientConfig struct {
	URL        string                `json:"url"`
	Token      string                `json:"token"`
	DefaultOrg string                `json:"default_org,omitempty"`
	Orgs       map[string]orgProfile `json:"orgs,omitempty"`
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

	var orgName, urlVal, tokenVal string
	setDefault := false
	listOrgs := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--org":
			if i+1 < len(args) {
				orgName = args[i+1]
				i++
			}
		case "--url":
			if i+1 < len(args) {
				urlVal = args[i+1]
				i++
			}
		case "--token":
			if i+1 < len(args) {
				tokenVal = args[i+1]
				i++
			}
		case "--default":
			setDefault = true
		case "--list":
			listOrgs = true
		}
	}

	if listOrgs {
		fmt.Printf("Config: %s\n", configPath())
		if cfg.URL != "" {
			fmt.Printf("  Global URL:   %s\n", cfg.URL)
		}
		if cfg.Token != "" {
			fmt.Printf("  Global Token: %s...%s\n", cfg.Token[:min(8, len(cfg.Token))], cfg.Token[max(0, len(cfg.Token)-4):])
		}
		if cfg.DefaultOrg != "" {
			fmt.Printf("  Default org:  %s\n", cfg.DefaultOrg)
		}
		if len(cfg.Orgs) > 0 {
			fmt.Printf("\nOrg profiles:\n")
			for name, prof := range cfg.Orgs {
				marker := ""
				if name == cfg.DefaultOrg {
					marker = " (default)"
				}
				urlInfo := "(global URL)"
				if prof.URL != "" {
					urlInfo = prof.URL
				}
				fmt.Printf("  %-12s  %s...%s  %s%s\n", name, prof.Token[:min(8, len(prof.Token))], prof.Token[max(0, len(prof.Token)-4):], urlInfo, marker)
			}
		} else {
			fmt.Printf("\nNo org profiles configured.\n")
		}
		return
	}

	if orgName != "" {
		if cfg.Orgs == nil {
			cfg.Orgs = make(map[string]orgProfile)
		}
		prof := cfg.Orgs[orgName]
		if tokenVal != "" {
			prof.Token = tokenVal
		}
		if urlVal != "" {
			prof.URL = urlVal
		}
		if prof.Token == "" {
			fmt.Fprintf(os.Stderr, "Usage: anandfactory configure --org <name> --token <token> [--url <url>] [--default]\n")
			os.Exit(2)
		}
		cfg.Orgs[orgName] = prof
		if setDefault {
			cfg.DefaultOrg = orgName
		}
		if err := saveClientConfig(cfg); err != nil {
			fmt.Fprintf(os.Stderr, "error saving config: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Config saved to %s\n", configPath())
		fmt.Printf("  Org:   %s\n", orgName)
		fmt.Printf("  Token: %s...%s\n", prof.Token[:min(8, len(prof.Token))], prof.Token[max(0, len(prof.Token)-4):])
		if prof.URL != "" {
			fmt.Printf("  URL:   %s\n", prof.URL)
		}
		if setDefault {
			fmt.Printf("  (set as default org)\n")
		}
		return
	}

	if urlVal != "" {
		cfg.URL = urlVal
	}
	if tokenVal != "" {
		cfg.Token = tokenVal
	}
	if setDefault && cfg.DefaultOrg != "" {
		cfg.DefaultOrg = ""
		fmt.Printf("Cleared default org\n")
	}

	if cfg.URL == "" || cfg.Token == "" {
		fmt.Fprintf(os.Stderr, "Usage: anandfactory configure --url <server_url> --token <auth_token>\n")
		fmt.Fprintf(os.Stderr, "       anandfactory configure --org <name> --token <token> [--url <url>] [--default]\n")
		fmt.Fprintf(os.Stderr, "       anandfactory configure --list\n")
		os.Exit(2)
	}

	if err := saveClientConfig(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "error saving config: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Config saved to %s\n", configPath())
	fmt.Printf("  URL:   %s\n", cfg.URL)
	fmt.Printf("  Token: %s...%s\n", cfg.Token[:min(8, len(cfg.Token))], cfg.Token[max(0, len(cfg.Token)-4):])
}

// --- HTTP helpers (delegated to SDK transport) ---

func (c *client) startCommand(name string) {
	if c.tracer != nil {
		ctx, span := c.tracer.Start(context.Background(), "cli."+name)
		c.cmdCtx = ctx
		c.cmdSpan = span
	}
}

func (c *client) ctx() context.Context {
	if c.cmdCtx != nil {
		return c.cmdCtx
	}
	return context.Background()
}

func (c *client) shutdown() {
	if c.cmdSpan != nil {
		c.cmdSpan.End()
	}
	if c.tp != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		c.tp.Shutdown(ctx)
	}
}

func (c *client) get(path string) ([]byte, error) {
	return c.raw.Get(c.ctx(), path)
}

func (c *client) post(path string, body any) ([]byte, error) {
	if c.dryRun {
		return c.dryRunResult("POST", path, body)
	}
	return c.raw.Post(c.ctx(), path, body)
}

func (c *client) put(path string, body any) ([]byte, error) {
	if c.dryRun {
		return c.dryRunResult("PUT", path, body)
	}
	return c.raw.Put(c.ctx(), path, body)
}

func (c *client) patch(path string, body any) ([]byte, error) {
	if c.dryRun {
		return c.dryRunResult("PATCH", path, body)
	}
	return c.raw.Patch(c.ctx(), path, body)
}

func (c *client) postMultipart(path, contentType string, body io.Reader) ([]byte, error) {
	if c.dryRun {
		return c.dryRunResult("POST (multipart)", path, nil)
	}
	return c.raw.PostMultipart(c.ctx(), path, body, contentType)
}

func (c *client) del(path string) ([]byte, error) {
	if c.dryRun {
		return c.dryRunResult("DELETE", path, nil)
	}
	return c.raw.Delete(c.ctx(), path)
}

func (c *client) streamSSE(path string) error {
	url := c.sdk.BaseURL() + "/api/v1" + path
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.sdk.Token())
	req.Header.Set("Accept", "text/event-stream")
	resp, err := (&http.Client{Timeout: 0}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("SSE stream failed (%d): %s", resp.StatusCode, string(body))
	}
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			os.Stdout.Write(buf[:n])
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func (c *client) dryRunResult(method, path string, body any) ([]byte, error) {
	result := map[string]any{
		"dry_run": true,
		"method":  method,
		"url":     c.sdk.BaseURL() + "/api/v1" + path,
	}
	if body != nil {
		data, err := json.Marshal(body)
		if err == nil {
			var parsed any
			if json.Unmarshal(data, &parsed) == nil {
				result["body"] = parsed
			}
		}
	}
	return json.Marshal(result)
}

func (c *client) uploadFile(path, fieldName, filePath, category string, extraFields ...string) ([]byte, error) {
	return c.raw.UploadFile(c.ctx(), path, fieldName, filePath, category, extraFields...)
}

func (c *client) uploadPatches(path string, files []string, message, author, stationID string) ([]byte, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)

	if message != "" {
		w.WriteField("message", message)
	}
	if author != "" {
		w.WriteField("author", author)
	}
	if stationID != "" {
		w.WriteField("station_id", stationID)
	}

	for _, fp := range files {
		if strings.HasPrefix(fp, "--") {
			continue
		}
		file, err := os.Open(fp)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", fp, err)
		}
		part, err := w.CreateFormFile("patches", filepath.Base(fp))
		if err != nil {
			file.Close()
			return nil, err
		}
		io.Copy(part, file)
		file.Close()
	}
	w.Close()

	return c.raw.PostMultipart(c.ctx(), path, &buf, w.FormDataContentType())
}

func (c *client) uploadBuild(path, filePath, target string) ([]byte, error) {
	return c.raw.UploadFile(c.ctx(), path, "binary", filePath, "", "target", target)
}

func (c *client) uploadRun(path, manifestPath, resultsPath, reportPath string) ([]byte, error) {
	files := map[string]string{"manifest": manifestPath}
	if resultsPath != "" {
		if _, err := os.Stat(resultsPath); err == nil {
			files["results"] = resultsPath
		}
	}
	if reportPath != "" {
		if _, err := os.Stat(reportPath); err == nil {
			files["report"] = reportPath
		}
	}
	return c.raw.UploadMultiFiles(c.ctx(), path, files, nil)
}

func (c *client) downloadFile(path, destPath string, useServerName bool) error {
	return c.raw.DownloadToFile(c.ctx(), path, destPath, useServerName)
}

// --- Output helpers ---

func (c *client) printJSON(data []byte) {
	var buf bytes.Buffer
	json.Indent(&buf, data, "", "  ")
	fmt.Println(buf.String())
}

func (c *client) printResult(data []byte, breadcrumbs ...string) {
	c.printJSON(data)
	if !c.jsonOutput && len(breadcrumbs) > 0 {
		fmt.Fprintf(os.Stderr, "\n--- next steps ---\n")
		for _, b := range breadcrumbs {
			fmt.Fprintf(os.Stderr, "  %s\n", b)
		}
	}
}

func (c *client) printTable(headers []string, rows [][]string) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(headers, "\t"))
	for _, row := range rows {
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	w.Flush()
}

func truncID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func truncStr(s string, max int) string {
	if len(s) > max {
		return s[:max-1] + "…"
	}
	return s
}

func parseTime(s string) string {
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano, "2006-01-02T15:04:05Z"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02 15:04")
		}
	}
	return s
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
	{"products update", "PUT", "/products/:id", "Update product (key=value pairs: name, serial_prefix, activation_mode, hardware_id_schema)", []paramSchema{{"id", "uuid", true, "Product ID"}, {"name", "string", false, "New name"}, {"serial_prefix", "string", false, "Serial prefix"}, {"activation_mode", "string", false, "Activation mode: code or connect"}, {"hardware_id_schema", "json", false, "Hardware ID schema JSON"}}, nil, nil},
	{"products delete", "DELETE", "/products/:id", "Delete product", []paramSchema{{"id", "uuid", true, "Product ID"}}, nil, nil},
	{"revisions list", "GET", "/products/:pid/revisions", "List revisions for product", []paramSchema{{"product_id", "uuid", true, "Product ID"}}, nil, []string{"revisions get <id>"}},
	{"revisions create", "POST", "/products/:pid/revisions", "Create revision", []paramSchema{{"product_id", "uuid", true, "Product ID"}, {"name", "string", true, "Revision name"}}, nil, []string{"programs create <product_id> <revision_id> <name> <build_cmd>"}},
	{"revisions get", "GET", "/revisions/:id", "Get revision detail", []paramSchema{{"id", "uuid", true, "Revision ID"}}, nil, []string{"programs list <revision_id>", "files list <revision_id>"}},
	{"programs list", "GET", "/revisions/:rid/programs", "List programs for revision", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}}, nil, []string{"programs get <id>", "releases list <program_id>"}},
	{"programs create", "POST", "/products/:pid/programs", "Create program", []paramSchema{{"product_id", "uuid", true, "Product ID"}, {"revision_id", "uuid", true, "Revision ID"}, {"name", "string", true, "Program name"}, {"build_cmd", "string", true, "Build command template"}}, nil, []string{"releases create <program_id> <version>", "stations create ..."}},
	{"programs get", "GET", "/programs/:id", "Get program detail", []paramSchema{{"id", "uuid", true, "Program ID"}}, nil, []string{"releases list <program_id>", "releases latest <program_id>"}},
	{"releases list", "GET", "/programs/:pid/releases", "List releases for program", []paramSchema{{"program_id", "uuid", true, "Program ID"}}, nil, []string{"releases create <program_id> <version>", "releases latest <program_id>"}},
	{"releases create", "POST", "/programs/:pid/releases", "Create release (draft)", []paramSchema{{"program_id", "uuid", true, "Program ID"}, {"version", "string", true, "Semver version (e.g. v1.0.0)"}}, nil, []string{"releases publish <id>", "stations build <station_id> <target>"}},
	{"releases get", "GET", "/releases/:id", "Get release detail", []paramSchema{{"id", "uuid", true, "Release ID"}}, nil, []string{"releases publish <id>"}},
	{"releases update", "PATCH", "/releases/:id", "Update release", []paramSchema{{"id", "uuid", true, "Release ID"}}, nil, []string{"stations build <station_id> <target>"}},
	{"releases publish", "POST", "/releases/:id/publish", "Publish release (make available to manufacturers)", []paramSchema{{"id", "uuid", true, "Release ID"}}, nil, []string{"releases list <program_id>", "stations build <station_id> <target>"}},
	{"releases delete", "DELETE", "/releases/:id", "Delete release", []paramSchema{{"id", "uuid", true, "Release ID"}}, nil, nil},
	{"releases latest", "GET", "/programs/:pid/releases/latest", "Get latest published release", []paramSchema{{"program_id", "uuid", true, "Program ID"}}, nil, []string{"stations build <station_id> <target>"}},
	{"stations list", "GET", "/stations", "List all stations", nil, nil, []string{"stations get <id>"}},
	{"stations create", "POST", "/stations", "Create station", []paramSchema{{"product_id", "uuid", true, "Product ID"}, {"revision_id", "uuid", true, "Revision ID"}, {"program_id", "uuid", true, "Program ID"}, {"location", "string", true, "Physical location"}, {"operator", "string", true, "Operator name"}}, nil, []string{"stations build <id> <target>", "station-access grant <id> <org_id>"}},
	{"stations get", "GET", "/stations/:id", "Get station detail", []paramSchema{{"id", "uuid", true, "Station ID"}}, nil, []string{"stations build <id> <target>", "stations download <id> <target>", "station-access list <id>", "runs list --station <id>"}},
	{"stations build", "POST", "/stations/:id/build/:target", "Build program", []paramSchema{{"id", "uuid", true, "Station ID"}, {"target", "string", false, "Build target (default: linux-amd64, or 'all')"}}, nil, []string{"stations download <id> <target>"}},
	{"stations download", "GET", "/stations/:id/download/:target", "Download built binary (zip)", []paramSchema{{"id", "uuid", true, "Station ID"}, {"target", "string", false, "Build target (default: auto-detect from OS)"}}, nil, nil},
	{"stations build-config", "GET", "/stations/:id/build-config", "Get build config for CLI-side builds", []paramSchema{{"id", "uuid", true, "Station ID"}}, nil, nil},
	{"runs list", "GET", "/runs", "List test runs", nil, []paramSchema{{"--station", "uuid", false, "Filter by station ID"}}, []string{"runs get <station_id> <run_id>"}},
	{"runs lint", "", "", "Lint manifest.json against schema v2.0 (offline)", []paramSchema{{"manifest", "path", true, "Path to manifest.json"}, {"results", "path", false, "Path to results.json"}}, nil, nil},
	{"runs template", "", "", "Show manifest template with v1→v2 migration notes", []paramSchema{{"stage", "string", false, "Stage name (fct, provision, system, acoustic, slt, rf)"}}, nil, nil},
	{"program-releases list", "GET", "/program-releases", "List program releases", nil, nil, []string{"program-releases get <id>", "program-releases runs <id>"}},
	{"program-releases get", "GET", "/program-releases/:id", "Get program release detail", []paramSchema{{"id", "uuid", true, "Release ID"}}, nil, []string{"program-releases runs <id>"}},
	{"program-releases runs", "GET", "/program-releases/:id/runs", "List test runs for a release", []paramSchema{{"id", "uuid", true, "Release ID"}}, []paramSchema{{"--verdict", "string", false, "Filter: PASS or FAIL"}}, nil},
	{"orgs list", "GET", "/orgs", "List organizations", nil, nil, []string{"orgs get <id>"}},
	{"orgs create", "POST", "/orgs", "Create organization", []paramSchema{{"name", "string", true, "Org name"}}, nil, []string{"access grant <product_id> <org_id>", "stations create ..."}},
	{"orgs get", "GET", "/orgs/:id", "Get org detail", []paramSchema{{"id", "uuid", true, "Org ID"}}, nil, nil},
	{"orgs regen", "POST", "/orgs/:id/regen", "Regenerate org token", []paramSchema{{"id", "uuid", true, "Org ID"}}, nil, nil},
	{"orgs logo", "POST", "/orgs/:id/logo", "Upload org logo", []paramSchema{{"id", "uuid", true, "Org ID"}, {"file", "path", true, "Logo image file"}}, nil, nil},
	{"orgs delete", "DELETE", "/orgs/:id", "Delete organization", []paramSchema{{"id", "uuid", true, "Org ID"}}, nil, nil},
	{"orgs update", "PATCH", "/orgs/:id", "Update org (name)", []paramSchema{{"id", "uuid", true, "Org ID"}, {"name", "string", false, "New org name"}}, nil, nil},
	{"orgs manufacturers list", "GET", "/orgs/:id/manufacturers", "List manufacturer relationships for org", []paramSchema{{"id", "uuid", true, "Org ID"}}, nil, nil},
	{"orgs manufacturers add", "POST", "/orgs/:id/manufacturers", "Add manufacturer relationship", []paramSchema{{"id", "uuid", true, "Org ID"}, {"other_org_id", "uuid", true, "Other Org ID"}, {"role", "string", true, "Role of other org: manufacturer or brand"}, {"mfg_code", "string", true, "Manufacturing code"}}, nil, nil},
	{"orgs manufacturers remove", "DELETE", "/orgs/:id/manufacturers/:other_id", "Remove manufacturer relationship", []paramSchema{{"id", "uuid", true, "Org ID"}, {"other_id", "uuid", true, "Other Org ID"}}, nil, nil},
	{"roles list", "GET", "/roles", "List RBAC roles", nil, nil, []string{"roles get <id>"}},
	{"roles get", "GET", "/roles/:id", "Get role detail", []paramSchema{{"id", "uuid", true, "Role ID"}}, nil, nil},
	{"files list", "GET", "/revisions/:rid/files", "List revision files", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}}, nil, []string{"files upload <revision_id> <category> <file>", "files download <id>"}},
	{"files upload", "POST", "/revisions/:rid/files", "Upload file to revision (upserts on same name+category)", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}, {"category", "string", true, "File category"}, {"file", "path", true, "Local file path"}, {"part", "string", false, "Part name (e.g. mainboard, charger, fpc)"}, {"phase", "string", false, "Phase (e.g. PCB Fab, SMT Assembly)"}, {"description", "string", false, "File description"}}, nil, nil},
	{"files update", "PATCH", "/revision-files/:id", "Update file metadata", []paramSchema{{"id", "uint", true, "File ID"}, {"part", "string", false, "Part name"}, {"phase", "string", false, "Phase"}, {"description", "string", false, "Description"}, {"category", "string", false, "Category"}}, nil, nil},
	{"files download", "GET", "/revision-files/:id/download", "Download revision file", []paramSchema{{"id", "uuid", true, "File ID"}, {"path", "path", false, "Destination path"}}, nil, nil},
	{"files package", "GET", "/revisions/:rid/files/download", "Download filtered files as ZIP", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}, {"output", "path", false, "Output ZIP path"}, {"part", "string", false, "Filter by part"}, {"phase", "string", false, "Filter by phase"}, {"category", "string", false, "Filter by category"}}, nil, nil},
	{"files downloads", "GET", "/revisions/:rid/files/downloads", "List file download logs", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}}, nil, nil},
	{"files delete", "DELETE", "/revision-files/:id", "Delete revision file", []paramSchema{{"id", "uuid", true, "File ID"}}, nil, nil},
	{"revision-programs list", "GET", "/revisions/:rid/programs", "List programs assigned to revision", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}}, nil, nil},
	{"revision-programs assign", "POST", "/revisions/:rid/programs/:pid", "Assign program to revision", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}, {"program_id", "uuid", true, "Program ID"}}, nil, nil},
	{"revision-programs unassign", "DELETE", "/revisions/:rid/programs/:pid", "Unassign program from revision", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}, {"program_id", "uuid", true, "Program ID"}}, nil, nil},
	{"patches list", "GET", "/revisions/:rid/patches", "List revision patches", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}}, nil, []string{"patches create <revision_id> <subject>", "patches show <patch_id>"}},
	{"patches create", "POST", "/revisions/:rid/patches", "Create revision patch", []paramSchema{{"revision_id", "uuid", true, "Revision ID"}, {"subject", "string", true, "Patch subject"}, {"body", "string", false, "Patch body"}}, nil, []string{"patches upload <patch_id> <file>", "patches note <patch_id> <msg>", "patches submit <patch_id>"}},
	{"patches show", "GET", "/patches/:id", "Show patch detail", []paramSchema{{"patch_id", "uuid", true, "Patch ID"}}, nil, nil},
	{"patches upload", "POST", "/patches/:id/files", "Upload file to patch", []paramSchema{{"patch_id", "uuid", true, "Patch ID"}, {"file", "path", true, "File to upload"}, {"replaces_file_id", "uuid", false, "ID of revision file this replaces"}}, nil, nil},
	{"patches note", "POST", "/patches/:id/notes", "Add note to patch", []paramSchema{{"patch_id", "uuid", true, "Patch ID"}, {"body", "string", true, "Note message"}}, nil, nil},
	{"patches link-run", "POST", "/patches/:id/runs", "Link test run to patch", []paramSchema{{"patch_id", "uuid", true, "Patch ID"}, {"test_run_id", "uuid", true, "Test run ID"}}, nil, nil},
	{"patches submit", "POST", "/patches/:id/submit", "Submit patch for review", []paramSchema{{"patch_id", "uuid", true, "Patch ID"}}, nil, nil},
	{"patches apply", "POST", "/patches/:id/apply", "Apply patch (merges files into revision)", []paramSchema{{"patch_id", "uuid", true, "Patch ID"}}, nil, nil},
	{"patches reject", "POST", "/patches/:id/reject", "Reject patch with reason", []paramSchema{{"patch_id", "uuid", true, "Patch ID"}, {"reason", "string", true, "Rejection reason"}}, nil, nil},
	{"patches resubmit", "POST", "/patches/:id/resubmit", "Resubmit as new version", []paramSchema{{"patch_id", "uuid", true, "Patch ID"}}, nil, nil},
	{"whoami", "GET", "/me", "Show identity: access token, email, verification status", nil, nil, []string{"auth verify <email>"}},
	{"auth login", "POST+GET", "/auth/login + /auth/login/check/:code", "Sign in via email — request code, poll for completion, save token", []paramSchema{{"email", "string", true, "Email address to sign in with"}}, nil, nil},
	{"auth verify", "GET+PATCH", "/auth/verify + /auth/email", "Set email and get verification instructions (mailto link)", []paramSchema{{"email", "string", false, "Email address to verify"}}, nil, nil},
	{"patches program-list", "GET", "/programs/:pid/patches", "List program patch sets (legacy)", []paramSchema{{"program_id", "uuid", true, "Program ID"}}, nil, nil},
	{"patches program-create", "POST", "/programs/:pid/patches", "Create program patch set (legacy)", []paramSchema{{"program_id", "uuid", true, "Program ID"}, {"files", "path[]", true, "Patch files"}}, nil, nil},
	{"patches download", "GET", "/programs/:pid/patches/download", "Download program patch set", []paramSchema{{"program_id", "uuid", true, "Program ID"}, {"path", "path", false, "Destination path"}}, nil, nil},
	{"station-access list", "GET", "/stations/:sid/access", "List station access grants", []paramSchema{{"station_id", "uuid", true, "Station ID"}}, nil, nil},
	{"station-access grant", "POST", "/stations/:sid/access", "Grant org access to station", []paramSchema{{"station_id", "uuid", true, "Station ID"}, {"org_id", "uuid", true, "Org ID"}}, nil, nil},
	{"station-access revoke", "DELETE", "/stations/:sid/access/:oid", "Revoke station access", []paramSchema{{"station_id", "uuid", true, "Station ID"}, {"org_id", "uuid", true, "Org ID"}}, nil, nil},
	{"devices list", "GET", "/devices", "List devices", nil, []paramSchema{{"--product", "uuid", false, "Filter by product ID"}}, []string{"devices get <id>", "devices provision <product_id> <persistent_id>"}},
	{"devices provision", "POST", "/devices/provision", "Provision a device (returns activation code on first create)", []paramSchema{{"product_id", "uuid", true, "Product ID"}, {"persistent_id", "string", true, "Persistent ID (e.g. chip UID)"}, {"station_id", "uuid", true, "Station ID"}, {"revision_id", "uuid", false, "Revision ID"}}, nil, []string{"devices get <id>", "devices hardware-schema <product_id>"}},
	{"devices get", "GET", "/devices/:id", "Get device detail", []paramSchema{{"id", "uuid", true, "Device ID"}}, nil, []string{"devices update <id> <status>"}},
	{"devices lookup", "GET", "/devices/lookup", "Lookup device by persistent ID, serial, or activation code", nil, []paramSchema{{"persistent_id", "string", false, "Persistent ID"}, {"product_id", "uuid", false, "Product ID (with persistent_id)"}, {"serial", "string", false, "Serial number"}, {"activation_code", "string", false, "Activation code"}}, nil},
	{"devices update", "PATCH", "/devices/:id", "Update device status", []paramSchema{{"id", "uuid", true, "Device ID"}, {"status", "string", true, "New status (provisioned|qc_passed|qc_failed|shipped|activated|retired)"}}, nil, nil},
	{"devices activate", "POST", "/devices/activate", "Activate a connect-mode device by serial (app sends serial via BLE)", []paramSchema{{"serial", "string", true, "Device serial number"}}, nil, []string{"devices lookup serial=<serial>"}},
	{"devices hardware-schema", "GET", "/products/:id/hardware-id-schema", "Get required/optional hardware ID fields for a product", []paramSchema{{"product_id", "uuid", true, "Product ID"}}, nil, []string{"devices provision <product_id> <persistent_id> ..."}},
	{"services invoke", "POST", "/services/invoke", "Invoke model via device services", []paramSchema{{"provider_id", "uuid", true, "Service provider ID"}, {"model", "string", true, "Model name"}, {"messages", "json", true, "Chat messages array"}}, []paramSchema{{"--station", "uuid", false, "Station ID for tracking"}, {"--program", "uuid", false, "Program ID for tracking"}, {"--max-tokens", "int", false, "Max output tokens (default 4096)"}}, []string{"services providers list", "services usage"}},
	{"services providers list", "GET", "/services/providers", "List service providers", nil, nil, []string{"services providers create ...", "services invoke <provider_id> <model> <prompt>"}},
	{"services providers create", "POST", "/services/providers", "Create service provider (admin only)", []paramSchema{{"name", "string", true, "Provider display name"}, {"provider", "string", true, "Provider type (openai|anthropic|custom|asr)"}, {"api_key", "string", true, "API key (for asr: user:password)"}}, []paramSchema{{"--org", "uuid", false, "Org ID (empty = global)"}, {"--base-url", "string", false, "Custom base URL"}, {"--models", "string", false, "Comma-separated model list"}}, nil},
	{"services providers get", "GET", "/services/providers/:id", "Get service provider detail", []paramSchema{{"id", "uuid", true, "Provider ID"}}, nil, nil},
	{"services providers update", "PATCH", "/services/providers/:id", "Update service provider (admin only)", []paramSchema{{"id", "uuid", true, "Provider ID"}}, []paramSchema{{"--name", "string", false, "Display name"}, {"--api-key", "string", false, "API key"}, {"--enabled", "bool", false, "Enable/disable"}, {"--models", "string", false, "Comma-separated model list"}}, nil},
	{"services providers delete", "DELETE", "/services/providers/:id", "Delete service provider (admin only)", []paramSchema{{"id", "uuid", true, "Provider ID"}}, nil, nil},
	{"services providers health", "GET", "/services/providers/:id/health", "Check provider health status", []paramSchema{{"id", "uuid", true, "Provider ID"}}, nil, nil},
	{"services providers scale", "POST", "/services/providers/:id/scale", "Scale provider up or down (offload)", []paramSchema{{"id", "uuid", true, "Provider ID"}, {"action", "string", true, "Scale action (up|down)"}}, nil, nil},
	{"services transcribe-raw", "POST", "/services/transcribe-raw", "Transcribe raw audio frames via ASR provider", []paramSchema{{"provider_id", "uuid", true, "ASR provider ID"}, {"program_id", "uuid", true, "Program ID"}, {"file", "file", true, "Raw audio file"}}, []paramSchema{{"--codec", "string", false, "Audio codec (opus, pcm16, pcm_s16le)"}, {"--sample-rate", "string", false, "Sample rate (16000)"}, {"--channels", "string", false, "Number of channels (1)"}}, nil},
	{"services usage", "GET", "/services/usage", "List service usage logs", nil, nil, []string{"services usage summary"}},
	{"services usage summary", "GET", "/services/usage/summary", "Service usage summary with budget info", nil, nil, nil},
	{"services budgets", "GET", "/services/budgets", "Get service budget for org", nil, []paramSchema{{"--org", "uuid", false, "Org ID (admin)"}}, []string{"services budgets set <org_id> <limit>"}},
	{"services budgets set", "PUT", "/services/budgets", "Set service budget for org (admin only)", []paramSchema{{"org_id", "uuid", true, "Org ID"}, {"monthly_limit_cents", "int", true, "Monthly limit in cents"}}, nil, nil},
	{"services transcribe", "POST", "/services/transcribe", "Transcribe audio via ASR provider", []paramSchema{{"provider_id", "uuid", true, "ASR provider ID"}, {"program_id", "uuid", true, "Program ID"}, {"file", "file", true, "Audio file (WAV, FLAC, MP3)"}}, []paramSchema{{"--station", "uuid", false, "Station ID"}}, nil},
	{"services sessions list", "GET", "/services/sessions", "List active service sessions", nil, nil, nil},
	{"services sessions create", "POST", "/services/sessions", "Create a service session (returns token + endpoint)", nil, []paramSchema{{"--service", "string", true, "Service type (e.g. asr, vision)"}, {"--device", "string", false, "Device serial number"}, {"--program", "uuid", false, "Program ID"}, {"--station", "uuid", false, "Station ID"}}, nil},
	{"services sessions get", "GET", "/services/sessions/:id", "Get session details", []paramSchema{{"id", "uuid", true, "Session ID"}}, nil, nil},
	{"services sessions revoke", "DELETE", "/services/sessions/:id", "Revoke an active session", []paramSchema{{"id", "uuid", true, "Session ID"}}, nil, nil},
	{"services bundles list", "GET", "/services/bundles", "List service limit bundles for the org", nil, nil, nil},
	{"services bundles create", "POST", "/services/bundles", "Create a service limit bundle (add rules after)", nil, []paramSchema{{"--name", "string", true, "Bundle name (e.g. Consumer Premium)"}}, []string{"services bundles add-rule <bundle_id> --provider <id> --metric requests --limit 1000 --window per_day"}},
	{"services bundles get", "GET", "/services/bundles/:id", "Get bundle with all rules", []paramSchema{{"id", "uuid", true, "Bundle ID"}}, nil, nil},
	{"services bundles update", "PATCH", "/services/bundles/:id", "Update bundle name", []paramSchema{{"id", "uuid", true, "Bundle ID"}}, []paramSchema{{"--name", "string", false, "Bundle name"}}, nil},
	{"services bundles delete", "DELETE", "/services/bundles/:id", "Delete bundle and all its rules (unlinks devices)", []paramSchema{{"id", "uuid", true, "Bundle ID"}}, nil, nil},
	{"services bundles add-rule", "POST", "/services/bundles/:id/rules", "Add a quota rule to a bundle (upserts by provider+metric)", []paramSchema{{"id", "uuid", true, "Bundle ID"}}, []paramSchema{{"--provider", "string", true, "Provider ID"}, {"--metric", "string", true, "Metric (requests, audio_seconds, tokens, images, concurrent_sessions, cost_cents, storage_bytes)"}, {"--limit", "int", true, "Limit value (0 = unlimited)"}, {"--window", "string", false, "Time window (per_minute, per_hour, per_day, per_month) — omit for allocation"}}, nil},
	{"services bundles remove-rule", "DELETE", "/services/bundles/:id/rules/:rule_id", "Remove a rule from a bundle", []paramSchema{{"id", "uuid", true, "Bundle ID"}, {"rule_id", "uuid", true, "Rule ID"}}, nil, nil},
	{"services bundles assign-device", "POST", "/services/devices/:device_id/bundle", "Assign a limit bundle to a device", []paramSchema{{"device_id", "uuid", true, "Device ID"}, {"bundle_id", "uuid", true, "Bundle ID"}}, nil, nil},
	{"services bundles unassign-device", "DELETE", "/services/devices/:device_id/bundle", "Remove bundle from a device", []paramSchema{{"device_id", "uuid", true, "Device ID"}}, nil, nil},
	{"services bundles assign-product", "POST", "/services/products/:product_id/bundle", "Assign a limit bundle to a product", []paramSchema{{"product_id", "uuid", true, "Product ID"}, {"bundle_id", "uuid", true, "Bundle ID"}}, nil, nil},
	{"services bundles unassign-product", "DELETE", "/services/products/:product_id/bundle", "Remove bundle from a product", []paramSchema{{"product_id", "uuid", true, "Product ID"}}, nil, nil},
	{"services bundles assign-org", "POST", "/services/orgs/:org_id/bundle", "Assign a limit bundle to an org (admin)", []paramSchema{{"org_id", "uuid", true, "Org ID"}, {"bundle_id", "uuid", true, "Bundle ID"}}, nil, nil},
	{"services bundles unassign-org", "DELETE", "/services/orgs/:org_id/bundle", "Remove bundle from an org (admin)", []paramSchema{{"org_id", "uuid", true, "Org ID"}}, nil, nil},
	{"services device-usage", "GET", "/services/devices/:device_id/usage", "Show device per-service usage and limits", []paramSchema{{"device_id", "uuid", true, "Device ID"}}, nil, nil},
	{"services calibrate", "POST", "/services/calibrate", "Calibrate via vision service provider", []paramSchema{{"provider_id", "uuid", true, "Vision provider ID"}, {"program_id", "uuid", true, "Program ID"}, {"file", "file", true, "Image file (PNG, JPG)"}}, []paramSchema{{"--station", "uuid", false, "Station ID"}}, nil},
	{"tasks get", "GET", "/tasks/:id", "Get task status and result (for async task polling)", []paramSchema{{"id", "int", true, "Task ID"}}, nil, nil},
	{"tasks wait", "GET", "/tasks/:id", "Wait for task to complete (polls until terminal state)", []paramSchema{{"id", "int", true, "Task ID"}}, nil, nil},
	{"traces get", "GET", "/traces/:traceID", "Get trace detail by trace ID", []paramSchema{{"traceID", "string", true, "Trace ID (hex)"}}, nil, nil},
	{"traces services", "GET", "/traces/services", "List services reporting traces to Jaeger", nil, nil, nil},
	{"traces search", "GET", "/traces", "Search recent traces", nil, []paramSchema{{"--service", "string", false, "Service name filter"}, {"--limit", "int", false, "Max traces (default 20)"}, {"--lookback", "duration", false, "Time window (default 1h)"}, {"--operation", "string", false, "Operation name filter"}}, nil},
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
		if a == "--url" || a == "--token" || a == "--org" || a == "--station" || a == "--verdict" || a == "--product" || a == "--revision" || a == "--program" {
			skip = true
			continue
		}
		if a == "--json" || a == "--output-json" || a == "--dry-run" {
			continue
		}
		if strings.HasPrefix(a, "--") {
			continue
		}
		result = append(result, a)
	}
	return result
}

func jsonStr(data map[string]any, key string) string {
	if v, ok := data[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
