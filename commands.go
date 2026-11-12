package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
)

func toFloat(v any) float64 {
	if f, ok := v.(float64); ok {
		return f
	}
	return 0
}

func mapStr(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		return fmt.Sprint(v)
	}
	return ""
}

func dispatch(c *client, cmd string, args []string) error {
	if cmd != "ai" {
		args = stripFlags(args)
	}

	switch cmd {
	case "stats":
		return cmdStats(c)

	case "products":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, get, update, delete")
		}
		switch args[0] {
		case "list", "ls":
			return cmdProductList(c)
		case "create":
			return cmdProductCreate(c, args[1:])
		case "get":
			return cmdProductGet(c, args[1:])
		case "update":
			return cmdProductUpdate(c, args[1:])
		case "delete", "rm":
			return cmdProductDelete(c, args[1:])
		case "logo":
			return cmdProductLogoUpload(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: products %s", args[0])
		}

	case "access":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, grant, revoke")
		}
		switch args[0] {
		case "list", "ls":
			return cmdAccessList(c, args[1:])
		case "grant":
			return cmdAccessGrant(c, args[1:])
		case "revoke":
			return cmdAccessRevoke(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: access %s", args[0])
		}

	case "revisions", "rev":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, get, update, delete")
		}
		switch args[0] {
		case "list", "ls":
			return cmdRevisionList(c, args[1:])
		case "create":
			return cmdRevisionCreate(c, args[1:])
		case "get":
			return cmdRevisionGet(c, args[1:])
		case "update":
			return cmdRevisionUpdate(c, args[1:])
		case "delete", "rm":
			return cmdRevisionDelete(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: revisions %s", args[0])
		}

	case "programs", "phases", "ph":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, get, update, delete")
		}
		switch args[0] {
		case "list", "ls":
			return cmdProgramList(c, args[1:])
		case "create":
			return cmdProgramCreate(c, args[1:])
		case "get":
			return cmdProgramGet(c, args[1:])
		case "update":
			return cmdProgramUpdate(c, args[1:])
		case "delete", "rm":
			return cmdProgramDelete(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: programs %s", args[0])
		}

	case "files":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, upload, update, download, package, downloads, delete")
		}
		switch args[0] {
		case "list", "ls":
			return cmdFileList(c, args[1:])
		case "upload":
			return cmdFileUpload(c, args[1:])
		case "update":
			return cmdFileUpdate(c, args[1:])
		case "download", "dl":
			return cmdFileDownload(c, args[1:])
		case "package", "pkg":
			return cmdFilePackage(c, args[1:])
		case "downloads":
			return cmdFileDownloadLogs(c, args[1:])
		case "delete", "rm":
			return cmdFileDelete(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: files %s", args[0])
		}

	case "revision-programs", "rp":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, assign, unassign")
		}
		switch args[0] {
		case "list", "ls":
			return cmdRevisionProgramList(c, args[1:])
		case "assign":
			return cmdRevisionProgramAssign(c, args[1:])
		case "unassign":
			return cmdRevisionProgramUnassign(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: revision-programs %s", args[0])
		}

	case "releases", "rel":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, get, update, delete, latest, upload-source, upload-binary, download-source, download-binary")
		}
		switch args[0] {
		case "list", "ls":
			return cmdReleaseList(c, args[1:])
		case "create":
			return cmdReleaseCreate(c, args[1:])
		case "get":
			return cmdReleaseGet(c, args[1:])
		case "update":
			return cmdReleaseUpdate(c, args[1:])
		case "delete", "rm":
			return cmdReleaseDelete(c, args[1:])
		case "latest":
			return cmdReleaseLatest(c, args[1:])
		case "upload-source":
			return cmdReleaseUploadSource(c, args[1:])
		case "upload-binary":
			return cmdReleaseUploadBinary(c, args[1:])
		case "download-source":
			return cmdReleaseDownloadSource(c, args[1:])
		case "download-binary":
			return cmdReleaseDownloadBinary(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: releases %s", args[0])
		}

	case "stations", "st":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, get, update, delete, assign, unassign, build, download, build-config, upload-build, upload-run")
		}
		switch args[0] {
		case "list", "ls":
			return cmdStationList(c)
		case "create":
			return cmdStationCreate(c, args[1:])
		case "get":
			return cmdStationGet(c, args[1:])
		case "update":
			return cmdStationUpdate(c, args[1:])
		case "delete", "rm":
			return cmdStationDelete(c, args[1:])
		case "assign":
			return cmdStationAssign(c, args[1:])
		case "unassign":
			return cmdStationUnassign(c, args[1:])
		case "build":
			return cmdStationBuild(c, args[1:])
		case "download", "dl":
			return cmdStationDownload(c, args[1:])
		case "build-config", "bc":
			return cmdStationBuildConfig(c, args[1:])
		case "upload-build":
			return cmdStationUploadBuild(c, args[1:])
		case "upload-run":
			return cmdStationUploadRun(c, args[1:])
		case "provision":
			return cmdStationProvision(c, args[1:])
		case "runs":
			return cmdStationRuns(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: stations %s", args[0])
		}

	case "station-access", "sa":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, grant, revoke")
		}
		switch args[0] {
		case "list", "ls":
			return cmdStationAccessList(c, args[1:])
		case "grant":
			return cmdStationAccessGrant(c, args[1:])
		case "revoke":
			return cmdStationAccessRevoke(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: station-access %s", args[0])
		}

	case "runs":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, get, lint, template")
		}
		switch args[0] {
		case "list", "ls":
			return cmdRunList(c, args[1:])
		case "get":
			return cmdRunGet(c, args[1:])
		case "lint":
			return cmdRunLint(args[1:])
		case "template":
			return cmdRunTemplate(args[1:])
		default:
			return fmt.Errorf("unknown subcommand: runs %s", args[0])
		}

	case "program-releases", "pr":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, get, runs")
		}
		switch args[0] {
		case "list", "ls":
			return cmdProgramReleaseList(c)
		case "get":
			return cmdProgramReleaseGet(c, args[1:])
		case "runs":
			return cmdProgramReleaseRuns(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: program-releases %s", args[0])
		}

	case "roles":
		if len(args) == 0 {
			return cmdRoleList(c)
		}
		switch args[0] {
		case "list", "ls":
			return cmdRoleList(c)
		case "get":
			return cmdRoleGet(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: roles %s", args[0])
		}

	case "whoami":
		return cmdWhoami(c)
	case "verify":
		return cmdVerify(c, args)

	case "patches":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, show, upload, comment, link-run, submit, apply, reject, resubmit")
		}
		switch args[0] {
		case "list", "ls":
			return cmdRevPatchList(c, args[1:])
		case "create":
			return cmdRevPatchCreate(c, args[1:])
		case "show":
			return cmdRevPatchShow(c, args[1:])
		case "upload":
			return cmdRevPatchUpload(c, args[1:])
		case "comment":
			return cmdRevPatchComment(c, args[1:])
		case "link-run":
			return cmdRevPatchLinkRun(c, args[1:])
		case "submit":
			return cmdRevPatchSubmit(c, args[1:])
		case "apply":
			return cmdRevPatchApply(c, args[1:])
		case "reject":
			return cmdRevPatchReject(c, args[1:])
		case "resubmit":
			return cmdRevPatchResubmit(c, args[1:])
		case "download", "dl":
			return cmdPatchDownload(c, args[1:])
		case "program-list":
			return cmdPatchList(c, args[1:])
		case "program-create":
			return cmdPatchCreate(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: patches %s", args[0])
		}

	case "devices":
		if len(args) == 0 {
			return cmdDeviceList(c, nil)
		}
		switch args[0] {
		case "list", "ls":
			return cmdDeviceList(c, args[1:])
		case "provision":
			return cmdDeviceProvision(c, args[1:])
		case "get":
			return cmdDeviceGet(c, args[1:])
		case "lookup":
			return cmdDeviceLookup(c, args[1:])
		case "update":
			return cmdDeviceUpdate(c, args[1:])
		case "activate":
			return cmdDeviceActivate(c, args[1:])
		case "hardware-schema", "hw-schema":
			return cmdDeviceHardwareSchema(c, args[1:])
		case "templates", "tpl":
			return cmdDeviceTemplates(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: devices %s", args[0])
		}

	case "orgs":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, get, regen, logo, delete")
		}
		switch args[0] {
		case "list", "ls":
			return cmdOrgList(c)
		case "create":
			return cmdOrgCreate(c, args[1:])
		case "get":
			return cmdOrgGet(c, args[1:])
		case "regen":
			return cmdOrgRegen(c, args[1:])
		case "logo":
			return cmdOrgLogoUpload(c, args[1:])
		case "delete", "rm":
			return cmdOrgDelete(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: orgs %s", args[0])
		}

	case "ai":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: invoke, providers, usage, budgets")
		}
		switch args[0] {
		case "invoke":
			return cmdAIInvoke(c, args[1:])
		case "providers":
			if len(args) < 2 {
				return cmdAIProviderList(c)
			}
			switch args[1] {
			case "list", "ls":
				return cmdAIProviderList(c)
			case "create":
				return cmdAIProviderCreate(c, args[2:])
			case "get":
				return cmdAIProviderGet(c, args[2:])
			case "update":
				return cmdAIProviderUpdate(c, args[2:])
			case "delete", "rm":
				return cmdAIProviderDelete(c, args[2:])
			default:
				return fmt.Errorf("unknown subcommand: ai providers %s", args[1])
			}
		case "programs":
			if len(args) < 2 {
				return fmt.Errorf("usage: ai programs <program_id> [providers|enable|disable]")
			}
			programID := args[1]
			if len(args) < 3 || args[2] == "providers" {
				return cmdAIProgramProviderList(c, programID)
			}
			switch args[2] {
			case "enable":
				if len(args) < 4 {
					return fmt.Errorf("usage: ai programs <program_id> enable <provider_id>")
				}
				return cmdAIProgramProviderEnable(c, programID, args[3])
			case "disable":
				if len(args) < 4 {
					return fmt.Errorf("usage: ai programs <program_id> disable <provider_id>")
				}
				return cmdAIProgramProviderDisable(c, programID, args[3])
			default:
				return fmt.Errorf("unknown subcommand: ai programs %s %s", programID, args[2])
			}
		case "transcribe":
			return cmdAITranscribe(c, args[1:])
		case "usage":
			if len(args) > 1 && args[1] == "summary" {
				return cmdAIUsageSummary(c)
			}
			return cmdAIUsageList(c)
		case "budgets":
			if len(args) > 1 && args[1] == "set" {
				return cmdAIBudgetSet(c, args[2:])
			}
			return cmdAIBudgetGet(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: ai %s", args[0])
		}

	default:
		return fmt.Errorf("unknown command: %s (run 'omi-fct-cli help')", cmd)
	}
}

// --- Stats ---

func cmdStats(c *client) error {
	data, err := c.get("/stats")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data, "anandfactory products list", "anandfactory stations list", "anandfactory orgs list")
		return nil
	}
	var stats map[string]any
	json.Unmarshal(data, &stats)
	fmt.Printf("Dashboard\n")
	fmt.Printf("  Products:  %.0f\n", toFloat(stats["products"]))
	fmt.Printf("  Stations:  %.0f\n", toFloat(stats["stations"]))
	fmt.Printf("  Orgs:      %.0f\n", toFloat(stats["orgs"]))
	fmt.Printf("  Runs:      %.0f\n", toFloat(stats["runs"]))
	fmt.Printf("  Devices:   %.0f\n", toFloat(stats["devices"]))
	fmt.Fprintf(os.Stderr, "\n--- next steps ---\n  anandfactory products list\n  anandfactory stations list\n  anandfactory orgs list\n")
	return nil
}

// --- Products ---

func cmdProductList(c *client) error {
	data, err := c.get("/products")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data, "anandfactory products get <id>", "anandfactory products create <name>")
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No products found.")
		return nil
	}
	var rows [][]string
	for _, p := range items {
		rows = append(rows, []string{truncID(jsonStr(p, "id")), jsonStr(p, "name"), jsonStr(p, "serial_prefix"), jsonStr(p, "activation_mode")})
	}
	c.printTable([]string{"ID", "NAME", "PREFIX", "ACTIVATION"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d product(s). Use --json for full detail.\n", len(items))
	return nil
}

func cmdProductCreate(c *client, args []string) error {
	name, err := needArg(args, 0, "--name or product name")
	if err != nil {
		name = flagVal(os.Args, "--name")
		if name == "" {
			return fmt.Errorf("usage: products create <name>")
		}
	}
	data, err := c.post("/products", map[string]string{"name": name})
	if err != nil {
		return err
	}
	c.printResult(data,
		"anandfactory revisions create <product_id> <name>",
		"anandfactory access grant <product_id> <org_id>",
		"anandfactory products logo <product_id> <file>",
	)
	return nil
}

func cmdProductGet(c *client, args []string) error {
	id, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: products get <product_id>")
	}
	data, err := c.get("/products/" + id)
	if err != nil {
		return err
	}
	c.printResult(data,
		fmt.Sprintf("anandfactory revisions list %s", id),
		fmt.Sprintf("anandfactory access list %s", id),
	)
	return nil
}

func cmdProductUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: products update <product_id> [name=<val>] [serial_prefix=<val>] [activation_mode=code|connect] [hardware_id_schema=<json>]")
	}
	updates := map[string]any{}
	for _, arg := range args[1:] {
		k, v, ok := strings.Cut(arg, "=")
		if !ok {
			updates["name"] = arg
			continue
		}
		switch k {
		case "name", "serial_prefix":
			updates[k] = v
		case "activation_mode":
			if v != "code" && v != "connect" {
				return fmt.Errorf("activation_mode must be 'code' or 'connect'")
			}
			updates[k] = v
		case "hardware_id_schema":
			var schema json.RawMessage
			if err := json.Unmarshal([]byte(v), &schema); err != nil {
				return fmt.Errorf("hardware_id_schema must be valid JSON: %w", err)
			}
			updates[k] = schema
		}
	}
	if len(updates) == 0 {
		return fmt.Errorf("no fields to update")
	}
	data, err := c.put("/products/"+id, updates)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdProductDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: products delete <product_id>")
	}
	data, err := c.del("/products/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdProductLogoUpload(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: products logo <product_id> <logo_file>")
	}
	productID := args[0]
	logoFile := args[1]
	data, err := c.uploadFile("/products/"+productID+"/logo", "logo", logoFile, "")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Access ---

func cmdAccessList(c *client, args []string) error {
	productID, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: access list <product_id>")
	}
	data, err := c.get("/products/" + productID + "/access")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdAccessGrant(c *client, args []string) error {
	productID, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: access grant <product_id> <org_id>")
	}
	orgID, err := needArg(args, 1, "org ID")
	if err != nil {
		return fmt.Errorf("usage: access grant <product_id> <org_id>")
	}
	data, err := c.post("/products/"+productID+"/access", map[string]string{"org_id": orgID})
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdAccessRevoke(c *client, args []string) error {
	productID, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: access revoke <product_id> <org_id>")
	}
	orgID, err := needArg(args, 1, "org ID")
	if err != nil {
		return fmt.Errorf("usage: access revoke <product_id> <org_id>")
	}
	data, err := c.del("/products/" + productID + "/access/" + orgID)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Revisions ---

func cmdRevisionList(c *client, args []string) error {
	productID, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: revisions list <product_id>")
	}
	data, err := c.get("/products/" + productID + "/revisions")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No revisions found.")
		return nil
	}
	var rows [][]string
	for _, r := range items {
		rows = append(rows, []string{truncID(jsonStr(r, "id")), jsonStr(r, "name"), parseTime(jsonStr(r, "created_at"))})
	}
	c.printTable([]string{"ID", "NAME", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d revision(s). Use --json for full detail.\n", len(items))
	return nil
}

func cmdRevisionCreate(c *client, args []string) error {
	productID, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: revisions create <product_id> <name>")
	}
	name, err := needArg(args, 1, "name")
	if err != nil {
		return fmt.Errorf("usage: revisions create <product_id> <name>")
	}

	data, err := c.post("/products/"+productID+"/revisions", map[string]string{
		"name": name,
	})
	if err != nil {
		return err
	}
	c.printResult(data,
		"anandfactory programs create <product_id> <revision_id> <name> <build_cmd>",
		"anandfactory files upload <revision_id> <category> <file>",
	)
	return nil
}

func cmdRevisionGet(c *client, args []string) error {
	id, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: revisions get <revision_id>")
	}
	data, err := c.get("/revisions/" + id)
	if err != nil {
		return err
	}
	c.printResult(data,
		fmt.Sprintf("anandfactory files list %s", id),
	)
	return nil
}

func cmdRevisionUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: revisions update <revision_id> [field=value ...]")
	}

	updates := map[string]string{}
	for _, a := range args[1:] {
		parts := strings.SplitN(a, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid field: %s (use field=value)", a)
		}
		switch parts[0] {
		case "name", "build_cmd":
			updates[parts[0]] = parts[1]
		default:
			return fmt.Errorf("unknown field: %s (valid: name, build_cmd)", parts[0])
		}
	}
	if len(updates) == 0 {
		return fmt.Errorf("usage: revisions update <revision_id> name=<val> build_cmd=<val>")
	}

	data, err := c.put("/revisions/"+id, updates)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdRevisionDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: revisions delete <revision_id>")
	}
	data, err := c.del("/revisions/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Programs ---

func cmdProgramList(c *client, args []string) error {
	id, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: programs list <product_id>")
	}
	data, err := c.get("/products/" + id + "/programs")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No programs found.")
		return nil
	}
	var rows [][]string
	for _, p := range items {
		rows = append(rows, []string{truncID(jsonStr(p, "id")), jsonStr(p, "name"), truncStr(jsonStr(p, "build_cmd"), 40), parseTime(jsonStr(p, "created_at"))})
	}
	c.printTable([]string{"ID", "NAME", "BUILD_CMD", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d program(s). Use --json for full detail.\n", len(items))
	return nil
}

func cmdProgramCreate(c *client, args []string) error {
	if len(args) < 4 {
		return fmt.Errorf("usage: programs create <product_id> <revision_id> <name> <build_cmd> [key=value ...]\n  keys: repo_url, repo_ref")
	}
	body := map[string]any{
		"revision_id": args[1],
		"name":        args[2],
		"build_cmd":   args[3],
	}
	for _, arg := range args[4:] {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) != 2 {
			continue
		}
		switch parts[0] {
		case "repo_url", "repo_ref":
			body[parts[0]] = parts[1]
		}
	}
	data, err := c.post("/products/"+args[0]+"/programs", body)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdProgramGet(c *client, args []string) error {
	id, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: programs get <program_id>")
	}
	data, err := c.get("/programs/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdProgramUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: programs update <program_id> [name=<val>] [build_cmd=<val>] [repo_url=<val>] [repo_ref=<val>]")
	}
	updates := map[string]any{}
	for _, arg := range args[1:] {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, val := parts[0], parts[1]
		switch key {
		case "name", "build_cmd", "repo_url", "repo_ref":
			updates[key] = val
		}
	}
	if len(updates) == 0 {
		return fmt.Errorf("no fields to update")
	}
	data, err := c.put("/programs/"+id, updates)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdProgramDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: programs delete <program_id>")
	}
	data, err := c.del("/programs/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Files ---

func cmdFileList(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: files list <revision_id>")
	}
	data, err := c.get("/revisions/" + revID + "/files")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No files found.")
		return nil
	}
	var rows [][]string
	for _, f := range items {
		rows = append(rows, []string{jsonStr(f, "id"), jsonStr(f, "filename"), jsonStr(f, "category"), jsonStr(f, "part"), jsonStr(f, "phase")})
	}
	c.printTable([]string{"ID", "FILENAME", "CATEGORY", "PART", "PHASE"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d file(s). Use --json for full detail.\n", len(items))
	return nil
}

func cmdFileUpload(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: files upload <revision_id> <category> <file_path> [part=X] [phase=X] [description=X]")
	}
	category, err := needArg(args, 1, "category (design|manufacturing|bom|mechanical|tooling|assembly|firmware|testing|packaging|compliance)")
	if err != nil {
		return fmt.Errorf("usage: files upload <revision_id> <category> <file_path> [part=X] [phase=X] [description=X]\n  categories: design, manufacturing, bom, mechanical, tooling, assembly, firmware, testing, packaging, compliance")
	}
	filePath, err := needArg(args, 2, "file path")
	if err != nil {
		return fmt.Errorf("usage: files upload <revision_id> <category> <file_path> [part=X] [phase=X] [description=X]")
	}

	var extraFields []string
	for _, a := range args[3:] {
		if k, v, ok := strings.Cut(a, "="); ok {
			switch k {
			case "part", "phase", "description":
				extraFields = append(extraFields, k, v)
			}
		}
	}

	data, err := c.uploadFile("/revisions/"+revID+"/files", "file", filePath, category, extraFields...)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdFileUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "file ID")
	if err != nil {
		return fmt.Errorf("usage: files update <file_id> [part=X] [phase=X] [description=X] [category=X]")
	}
	body := map[string]any{}
	for _, a := range args[1:] {
		if k, v, ok := strings.Cut(a, "="); ok {
			switch k {
			case "part", "phase", "description", "category":
				body[k] = v
			}
		}
	}
	if len(body) == 0 {
		return fmt.Errorf("usage: files update <file_id> [part=X] [phase=X] [description=X] [category=X]")
	}
	data, err := c.patch("/revision-files/"+id, body)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdFileDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "file ID")
	if err != nil {
		return fmt.Errorf("usage: files delete <file_id>")
	}
	data, err := c.del("/revision-files/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdFileDownloadLogs(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: files downloads <revision_id>")
	}
	data, err := c.get("/revisions/" + revID + "/files/downloads")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Stations ---

func cmdStationList(c *client) error {
	data, err := c.get("/stations")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data, "anandfactory stations get <id>", "anandfactory stations build <id> <target>")
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No stations found.")
		return nil
	}
	var rows [][]string
	for _, s := range items {
		rows = append(rows, []string{truncID(jsonStr(s, "id")), jsonStr(s, "location"), jsonStr(s, "operator"), parseTime(jsonStr(s, "created_at"))})
	}
	c.printTable([]string{"ID", "LOCATION", "OPERATOR", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d station(s). Use --json for full detail.\n", len(items))
	return nil
}

func cmdStationCreate(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: stations create <location> <operator> [--product <id>] [--revision <id>] [--program <id>]")
	}
	data, err := c.post("/stations", map[string]string{
		"location": args[0],
		"operator": args[1],
	})
	if err != nil {
		return err
	}

	var resp map[string]any
	_ = json.Unmarshal(data, &resp)
	stationID := jsonStr(resp, "id")
	productID := flagVal(os.Args, "--product")
	revisionID := flagVal(os.Args, "--revision")
	programID := flagVal(os.Args, "--program")
	if stationID != "" {
		if productID != "" {
			if _, err := c.post("/stations/"+stationID+"/products/"+productID, nil); err != nil {
				fmt.Fprintf(os.Stderr, "warning: assign product failed: %v\n", err)
			}
		}
		if revisionID != "" {
			if _, err := c.post("/stations/"+stationID+"/revisions/"+revisionID, nil); err != nil {
				fmt.Fprintf(os.Stderr, "warning: assign revision failed: %v\n", err)
			}
		}
		if programID != "" {
			if _, err := c.post("/stations/"+stationID+"/programs/"+programID, nil); err != nil {
				fmt.Fprintf(os.Stderr, "warning: assign program failed: %v\n", err)
			}
		}
	}

	c.printResult(data,
		"anandfactory stations assign <station_id> product <product_id>",
		"anandfactory stations build <station_id> <target>",
		"anandfactory station-access grant <station_id> <org_id>",
	)
	return nil
}

func cmdStationGet(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations get <station_id>")
	}
	data, err := c.get("/stations/" + id)
	if err != nil {
		return err
	}
	c.printResult(data,
		fmt.Sprintf("anandfactory stations build %s <target>", id),
		fmt.Sprintf("anandfactory stations download %s <target>", id),
		fmt.Sprintf("anandfactory stations build-config %s", id),
		fmt.Sprintf("anandfactory station-access list %s", id),
		fmt.Sprintf("anandfactory runs list --station %s", id),
	)
	return nil
}

func cmdStationUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations update <station_id> [location=<val>] [operator=<val>]")
	}

	updates := map[string]string{}
	for _, a := range args[1:] {
		parts := strings.SplitN(a, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid field: %s (use field=value)", a)
		}
		switch parts[0] {
		case "location", "operator":
			updates[parts[0]] = parts[1]
		default:
			return fmt.Errorf("unknown field: %s (valid: location, operator)", parts[0])
		}
	}
	if len(updates) == 0 {
		return fmt.Errorf("no fields to update")
	}

	data, err := c.put("/stations/"+id, updates)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdStationDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations delete <station_id>")
	}
	data, err := c.del("/stations/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdStationAssign(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: stations assign <station_id> <product|revision|program> <id>")
	}
	stationID, kind, targetID := args[0], args[1], args[2]
	switch kind {
	case "product":
		data, err := c.post("/stations/"+stationID+"/products/"+targetID, nil)
		if err != nil {
			return err
		}
		c.printResult(data)
	case "revision":
		data, err := c.post("/stations/"+stationID+"/revisions/"+targetID, nil)
		if err != nil {
			return err
		}
		c.printResult(data)
	case "program":
		data, err := c.post("/stations/"+stationID+"/programs/"+targetID, nil)
		if err != nil {
			return err
		}
		c.printResult(data)
	default:
		return fmt.Errorf("unknown type: %s (valid: product, revision, program)", kind)
	}
	return nil
}

func cmdStationUnassign(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: stations unassign <station_id> <product|revision|program> <id>")
	}
	stationID, kind, targetID := args[0], args[1], args[2]
	switch kind {
	case "product":
		data, err := c.del("/stations/" + stationID + "/products/" + targetID)
		if err != nil {
			return err
		}
		c.printResult(data)
	case "revision":
		data, err := c.del("/stations/" + stationID + "/revisions/" + targetID)
		if err != nil {
			return err
		}
		c.printResult(data)
	case "program":
		data, err := c.del("/stations/" + stationID + "/programs/" + targetID)
		if err != nil {
			return err
		}
		c.printResult(data)
	default:
		return fmt.Errorf("unknown type: %s (valid: product, revision, program)", kind)
	}
	return nil
}

func cmdStationBuild(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations build <station_id> <target> [--program <id>]\n  targets: linux-amd64, linux-arm64, windows-386, windows-amd64, windows-arm64, darwin-amd64, darwin-arm64, all")
	}
	target := "linux-amd64"
	if len(args) > 1 {
		target = args[1]
	}
	programID := flagVal(os.Args, "--program")
	qs := ""
	if programID != "" {
		qs = "?program_id=" + programID
	}
	bc := []string{fmt.Sprintf("anandfactory stations download %s %s", id, target)}
	if target == "all" {
		data, err := c.post("/stations/"+id+"/build?target=all"+strings.TrimPrefix(qs, "?"), nil)
		if err != nil {
			return err
		}
		c.printResult(data,
			fmt.Sprintf("anandfactory stations download %s linux-amd64", id),
			fmt.Sprintf("anandfactory stations download %s darwin-arm64", id),
		)
		return nil
	}
	data, err := c.post("/stations/"+id+"/build/"+target+qs, nil)
	if err != nil {
		return err
	}
	c.printResult(data, bc...)
	return nil
}

func cmdStationDownload(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations download <station_id> [target] [output_path] [--program <id>]")
	}
	target := "linux-amd64"
	if len(args) > 1 {
		target = args[1]
	}
	userDest := ""
	if len(args) > 2 {
		userDest = args[2]
	}
	path := "/stations/" + id + "/download/" + target
	programID := flagVal(os.Args, "--program")
	if programID != "" {
		path += "?program_id=" + programID
	}

	destPath := userDest
	if destPath == "" {
		destPath = fmt.Sprintf("station-%s-%s.zip", id[:min(8, len(id))], target)
	}
	return c.downloadFile(path, destPath, userDest == "")
}

// --- Program Releases ---

func cmdProgramReleaseList(c *client) error {
	data, err := c.get("/program-releases")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No program releases found.")
		return nil
	}
	var rows [][]string
	for _, r := range items {
		rows = append(rows, []string{truncID(jsonStr(r, "id")), jsonStr(r, "version"), jsonStr(r, "status"), parseTime(jsonStr(r, "created_at"))})
	}
	c.printTable([]string{"ID", "VERSION", "STATUS", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d release(s). Use --json for full detail.\n", len(items))
	return nil
}

func cmdProgramReleaseGet(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: program-releases get <id>")
	}
	data, err := c.get("/program-releases/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdProgramReleaseRuns(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: program-releases runs <id> [--verdict PASS|FAIL]")
	}
	path := "/program-releases/" + id + "/runs"
	verdict := flagVal(os.Args, "--verdict")
	if verdict != "" {
		path += "?verdict=" + verdict
	}
	data, err := c.get(path)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Releases ---

func cmdReleaseList(c *client, args []string) error {
	programID, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: releases list <program_id>")
	}
	data, err := c.get("/programs/" + programID + "/releases")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No releases found.")
		return nil
	}
	var rows [][]string
	for _, r := range items {
		rows = append(rows, []string{truncID(jsonStr(r, "id")), jsonStr(r, "version"), jsonStr(r, "status"), jsonStr(r, "build_ref"), parseTime(jsonStr(r, "created_at"))})
	}
	c.printTable([]string{"ID", "VERSION", "STATUS", "REF", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d release(s). Use --json for full detail.\n", len(items))
	return nil
}

func cmdReleaseCreate(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: releases create <program_id> <version> [notes=<text>] [build_ref=<ref>] [status=draft|published]\n       releases create <program_id> version=<ver> [notes=<text>] [build_ref=<ref>] [status=draft|published]")
	}
	body := map[string]string{}
	// Accept version as positional arg[1] or as version=<val> named param
	if strings.Contains(args[1], "=") {
		// All remaining args are named params
		for _, arg := range args[1:] {
			parts := strings.SplitN(arg, "=", 2)
			if len(parts) == 2 {
				switch parts[0] {
				case "version", "notes", "build_ref", "status":
					body[parts[0]] = parts[1]
				default:
					return fmt.Errorf("unknown parameter %q (valid: version, notes, build_ref, status)", parts[0])
				}
			}
		}
	} else {
		body["version"] = args[1]
		for _, arg := range args[2:] {
			parts := strings.SplitN(arg, "=", 2)
			if len(parts) == 2 {
				switch parts[0] {
				case "notes", "build_ref", "status":
					body[parts[0]] = parts[1]
				default:
					return fmt.Errorf("unknown parameter %q (valid: notes, build_ref, status)", parts[0])
				}
			}
		}
	}
	if body["version"] == "" {
		return fmt.Errorf("version is required: releases create <program_id> version=<ver>")
	}
	data, err := c.post("/programs/"+args[0]+"/releases", body)
	if err != nil {
		return err
	}
	c.printResult(data,
		"anandfactory releases update <id> status=published",
		"anandfactory stations build <station_id> <target>",
	)
	return nil
}

func cmdReleaseGet(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: releases get <release_id>")
	}
	data, err := c.get("/releases/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdReleaseUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: releases update <release_id> [version=<v>] [notes=<text>] [build_ref=<ref>] [status=draft|published]")
	}
	updates := map[string]string{}
	for _, arg := range args[1:] {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) == 2 {
			switch parts[0] {
			case "version", "notes", "build_ref", "status":
				updates[parts[0]] = parts[1]
			}
		}
	}
	if len(updates) == 0 {
		return fmt.Errorf("no fields to update")
	}
	data, err := c.patch("/releases/"+id, updates)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdReleaseDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: releases delete <release_id>")
	}
	data, err := c.del("/releases/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdReleaseLatest(c *client, args []string) error {
	programID, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: releases latest <program_id>")
	}
	data, err := c.get("/programs/" + programID + "/releases/latest")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Station Access ---

func cmdStationAccessList(c *client, args []string) error {
	stationID, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: station-access list <station_id>")
	}
	data, err := c.get("/stations/" + stationID + "/access")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdStationAccessGrant(c *client, args []string) error {
	stationID, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: station-access grant <station_id> <org_id> [role]")
	}
	orgID, err := needArg(args, 1, "org ID")
	if err != nil {
		return fmt.Errorf("usage: station-access grant <station_id> <org_id> [role]")
	}
	role := "role_manufacturer"
	if len(args) > 2 {
		role = args[2]
	}
	data, err := c.post("/stations/"+stationID+"/access", map[string]string{
		"org_id": orgID,
		"role":   role,
	})
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdStationAccessRevoke(c *client, args []string) error {
	stationID, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: station-access revoke <station_id> <org_id>")
	}
	orgID, err := needArg(args, 1, "org ID")
	if err != nil {
		return fmt.Errorf("usage: station-access revoke <station_id> <org_id>")
	}
	data, err := c.del("/stations/" + stationID + "/access/" + orgID)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Build Config ---

func cmdStationBuildConfig(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations build-config <station_id>")
	}
	data, err := c.get("/stations/" + id + "/build-config")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Runs ---

func cmdRunList(c *client, args []string) error {
	path := "/runs"
	params := url.Values{}
	if v := flagVal(os.Args, "--station"); v != "" {
		params.Set("station_id", v)
	}
	if v := flagVal(os.Args, "--serial"); v != "" {
		params.Set("serial", v)
	}
	if v := flagVal(os.Args, "--verdict"); v != "" {
		params.Set("verdict", v)
	}
	if v := flagVal(os.Args, "--limit"); v != "" {
		params.Set("limit", v)
	}
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	data, err := c.get(path)
	if err != nil {
		return err
	}
	bc := []string{
		"anandfactory runs get <station_id> <run_id>",
		"anandfactory runs list --serial <serial>",
		"anandfactory runs list --station <station_id>",
		"anandfactory runs list --verdict PASS",
	}
	if c.jsonOutput {
		c.printResult(data, bc...)
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No test runs found.")
		return nil
	}
	var rows [][]string
	for _, r := range items {
		verdict := jsonStr(r, "verdict")
		serial := jsonStr(r, "serial")
		stage := jsonStr(r, "stage")
		p := fmt.Sprintf("%.0f", toFloat(r["passed"]))
		f := fmt.Sprintf("%.0f", toFloat(r["failed"]))
		rows = append(rows, []string{truncID(jsonStr(r, "id")), stage, serial, verdict, p + "/" + f, parseTime(jsonStr(r, "created_at"))})
	}
	c.printTable([]string{"ID", "STAGE", "SERIAL", "VERDICT", "P/F", "DATE"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d run(s). Use --json for full detail.\n", len(items))
	return nil
}

func cmdRunGet(c *client, args []string) error {
	stationID, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: runs get <station_id> <run_id>")
	}
	runID, err := needArg(args, 1, "run ID")
	if err != nil {
		return fmt.Errorf("usage: runs get <station_id> <run_id>")
	}
	data, err := c.get("/stations/" + stationID + "/runs/" + runID)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdRunLint(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: runs lint <manifest.json> [<results.json>]")
	}

	const schemaVersion = "2.0"
	fmt.Fprintf(os.Stderr, "Schema version: %s\n\n", schemaVersion)

	data, err := os.ReadFile(args[0])
	if err != nil {
		return fmt.Errorf("read %s: %w", args[0], err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		fmt.Fprintf(os.Stderr, "FAIL  %s is not valid JSON: %v\n", args[0], err)
		os.Exit(1)
	}

	var errors, warnings, migrations []string
	stage, _ := m["stage"].(string)

	// Required fields for all stages
	if _, ok := m["run_id"]; !ok {
		warnings = append(warnings, "missing run_id — server will auto-generate one, but explicit IDs are easier to trace")
	}
	if stage == "" {
		errors = append(errors, "missing \"stage\" — required to auto-detect program (provision, fct, system, acoustic, slt, rf)")
	}

	// Device identification
	deviceID, _ := m["device_id"].(string)
	serial, _ := m["serial"].(string)
	serialNum, _ := m["serial_number"].(string)
	if serial == "" {
		serial = serialNum
	}
	isProvision := strings.EqualFold(stage, "provision")

	if isProvision {
		if deviceID == "" {
			errors = append(errors, "provision stage requires \"device_id\" (chip UID / persistent hardware identifier)")
		}
		if _, ok := m["hardware_ids"]; !ok {
			warnings = append(warnings, "missing \"hardware_ids\" — provision should include chip registers (chip_uid, ficr_part, etc.)")
		}
	} else {
		if serial == "" && deviceID == "" {
			errors = append(errors, "non-provision stage requires \"serial\" (from provisioning) or \"device_id\" (legacy)")
		}
		if serial == "" && deviceID != "" {
			warnings = append(warnings, "using legacy \"device_id\" — prefer \"serial\" from provisioning for simpler lookups")
		}
	}

	// Verdict / counts
	overall, _ := m["overall"].(string)
	verdict, _ := m["verdict"].(string)
	if overall == "" && verdict == "" {
		warnings = append(warnings, "missing \"overall\" or \"verdict\" — run will have empty verdict in the portal")
	}
	passed, _ := m["passed"].(float64)
	failed, _ := m["failed"].(float64)
	total, _ := m["total"].(float64)
	if passed == 0 && failed == 0 && total == 0 {
		warnings = append(warnings, "passed/failed/total are all 0 — portal P/F/S column will show 0/0/0")
	}

	// Release linking
	appHash, _ := m["app_hash"].(string)
	fwHashCompat, _ := m["fw_hash"].(string)
	releaseID, _ := m["program_release_id"].(string)
	releaseVer, _ := m["release_version"].(string)
	if fwHashCompat != "" {
		migrations = append(migrations, "MIGRATE  \"fw_hash\" is deprecated since schema v2.0 — rename to \"app_hash\" (server still accepts fw_hash as fallback)")
	}
	if appHash == "" && fwHashCompat == "" && releaseID == "" && releaseVer == "" {
		warnings = append(warnings, "no \"program_release_id\", \"app_hash\", or \"release_version\" — Release column will be empty. Preferred: add \"program_release_id\" from the download response.")
	}
	if releaseID == "" && (appHash != "" || fwHashCompat != "" || releaseVer != "") {
		warnings = append(warnings, "prefer \"program_release_id\" over app_hash/release_version for unambiguous release linking")
	}

	// Hardware IDs type check
	if hwRaw, ok := m["hardware_ids"]; ok {
		if hwMap, ok := hwRaw.(map[string]any); ok {
			for k, v := range hwMap {
				switch v.(type) {
				case string:
				case float64:
					warnings = append(warnings, fmt.Sprintf("hardware_ids.%s is a number (%v) — platform accepts this but strings are canonical", k, v))
				default:
					errors = append(errors, fmt.Sprintf("hardware_ids.%s has unsupported type %T — must be string or number", k, v))
				}
			}
		}
	}

	// Program ID
	if _, ok := m["program_id"]; !ok && !isProvision {
		warnings = append(warnings, "missing \"program_id\" — server auto-detects from stage name, but explicit is more reliable")
	}

	// Detect other deprecated v1.x field names
	if _, ok := m["artifact_id"]; ok {
		migrations = append(migrations, "MIGRATE  \"artifact_id\" was removed in schema v2.0 — use \"program_release_id\" instead")
	}
	if _, ok := m["phase"]; ok {
		migrations = append(migrations, "MIGRATE  \"phase\" was renamed in schema v2.0 — use \"stage\" instead")
	}
	if _, ok := m["phase_id"]; ok {
		migrations = append(migrations, "MIGRATE  \"phase_id\" was renamed in schema v2.0 — use \"program_id\" instead")
	}

	// Lint results file if provided
	if len(args) > 1 {
		rData, rErr := os.ReadFile(args[1])
		if rErr != nil {
			errors = append(errors, fmt.Sprintf("cannot read results file %s: %v", args[1], rErr))
		} else {
			var rMap map[string]any
			if json.Unmarshal(rData, &rMap) != nil {
				errors = append(errors, fmt.Sprintf("%s is not valid JSON", args[1]))
			} else {
				results, hasResults := rMap["results"]
				tests, hasTests := rMap["tests"]
				if !hasResults && !hasTests {
					errors = append(errors, fmt.Sprintf("%s has no \"results\" or \"tests\" array — report will show 0 steps", args[1]))
				}
				var items []any
				if hasResults {
					items, _ = results.([]any)
				} else if hasTests {
					items, _ = tests.([]any)
					warnings = append(warnings, fmt.Sprintf("%s uses \"tests\" key — platform accepts this but \"results\" is canonical", args[1]))
				}
				for i, item := range items {
					if row, ok := item.(map[string]any); ok {
						hasID := row["test_id"] != nil || row["test"] != nil || row["name"] != nil
						hasVerdict := row["verdict"] != nil || row["status"] != nil
						if !hasID {
							errors = append(errors, fmt.Sprintf("%s[%d]: missing test identifier (test_id, test, or name)", args[1], i))
							break
						}
						if !hasVerdict {
							errors = append(errors, fmt.Sprintf("%s[%d]: missing verdict (verdict or status)", args[1], i))
							break
						}
					}
				}
			}
		}
	}

	if len(errors) == 0 && len(warnings) == 0 && len(migrations) == 0 {
		fmt.Fprintf(os.Stderr, "OK  manifest is valid (schema v%s)\n", schemaVersion)
		return nil
	}
	for _, e := range errors {
		fmt.Fprintf(os.Stderr, "ERROR  %s\n", e)
	}
	for _, w := range warnings {
		fmt.Fprintf(os.Stderr, "WARN   %s\n", w)
	}
	for _, mg := range migrations {
		fmt.Fprintf(os.Stderr, "%s\n", mg)
	}
	if len(errors) > 0 {
		fmt.Fprintf(os.Stderr, "\n%d error(s), %d warning(s), %d migration(s)\n", len(errors), len(warnings), len(migrations))
		os.Exit(1)
	}
	if len(migrations) > 0 {
		fmt.Fprintf(os.Stderr, "\n%d migration(s), %d warning(s) — upload will succeed but update your manifest to schema v%s\n", len(migrations), len(warnings), schemaVersion)
		os.Exit(0)
	}
	fmt.Fprintf(os.Stderr, "\n%d warning(s), 0 errors — upload will succeed but some portal columns may be empty\n", len(warnings))
	return nil
}

func cmdRunTemplate(args []string) error {
	stage := "fct"
	if len(args) > 0 {
		stage = strings.ToLower(args[0])
	}

	const schemaVersion = "2.0"
	fmt.Fprintln(os.Stderr, "# Manifest Schema v"+schemaVersion)
	fmt.Fprintln(os.Stderr, "#")
	fmt.Fprintln(os.Stderr, "# Migration notes (v1.x → v2.0):")
	fmt.Fprintln(os.Stderr, "#   fw_hash          → app_hash           (server still accepts fw_hash as fallback)")
	fmt.Fprintln(os.Stderr, "#   artifact_id      → program_release_id (artifacts merged into releases)")
	fmt.Fprintln(os.Stderr, "#   phase / phase_id → stage / program_id (phases renamed to programs)")
	fmt.Fprintln(os.Stderr, "#")
	fmt.Fprintln(os.Stderr, "# Preferred release linking (best → fallback):")
	fmt.Fprintln(os.Stderr, "#   1. program_release_id  — exact, from download response")
	fmt.Fprintln(os.Stderr, "#   2. release_version     — resolved by server, must be unique per program")
	fmt.Fprintln(os.Stderr, "#   3. app_hash            — resolved by server, must match a known release")
	fmt.Fprintln(os.Stderr, "#")
	fmt.Fprintln(os.Stderr, "# Run 'runs lint <manifest.json>' to validate before uploading.")
	fmt.Fprintln(os.Stderr)

	templates := map[string]string{
		"provision": `{
  "run_id": "PROVISION_<chip_uid>_<timestamp>",
  "stage": "provision",
  "program_id": "<uuid of Provision program>",
  "program_release_id": "<uuid from download response>",
  "device_id": "<chip_uid hex, e.g. 41048dd61ca19404>",
  "serial_number": "<returned by platform after provisioning>",
  "hardware_ids": {
    "chip_uid": "<chip_uid hex>",
    "ficr_part": "0x5340",
    "ficr_variant": "CLAA",
    "ficr_package": "0x2000",
    "ram_kb": "512",
    "flash_kb": "1024"
  },
  "overall": "PASS",
  "passed": 6,
  "failed": 0,
  "skipped": 0,
  "total": 6,
  "elapsed_s": 23.1,
  "timestamp": "2026-01-01T00:00:00Z"
}

Results file (provision_results.json):
{
  "results": [
    {"test_id": "recover", "verdict": "PASS", "detail": "OK"},
    {"test_id": "read_chip_uid", "verdict": "PASS", "detail": "<chip_uid>"},
    {"test_id": "read_ficr_info", "verdict": "PASS", "detail": "5 fields"},
    {"test_id": "provision_api", "verdict": "PASS", "detail": "serial=OMI-XXXX"},
    {"test_id": "write_serial", "verdict": "PASS", "detail": "OMI-XXXX -> UICR"},
    {"test_id": "verify_serial", "verdict": "PASS", "detail": "readback OK"}
  ],
  "summary": {"total": 6, "pass": 6, "fail": 0, "skip": 0}
}`,
		"fct": `{
  "run_id": "FCT_<serial>_<timestamp>",
  "stage": "fct",
  "serial": "<device serial from provisioning, e.g. OMI-QM2LQQ8Z6BRS>",
  "program_release_id": "<uuid from download response>",
  "overall": "PASS",
  "verdict": "PASS",
  "passed": 27,
  "failed": 0,
  "skipped": 1,
  "total": 28,
  "elapsed_s": 17.5,
  "timestamp": "2026-01-01T00:00:00Z"
}

Results file (fct_results.json):
{
  "results": [
    {"test_id": "power_on", "verdict": "PASS", "measured": 3.3, "lower_limit": 3.0, "upper_limit": 3.6, "units": "V"},
    {"test_id": "ble_rssi", "verdict": "PASS", "measured": -45, "lower_limit": -70, "upper_limit": -20, "units": "dBm"},
    {"test_id": "mic_snr", "verdict": "PASS", "measured": 62, "lower_limit": 55, "upper_limit": null, "units": "dB"}
  ],
  "summary": {"total": 3, "pass": 3, "fail": 0, "skip": 0}
}`,
		"system": `{
  "run_id": "SYSTEM_<serial>_<timestamp>",
  "stage": "system",
  "serial": "<device serial from provisioning>",
  "program_release_id": "<uuid from download response>",
  "overall": "PASS",
  "passed": 8,
  "failed": 0,
  "skipped": 0,
  "total": 8,
  "elapsed_s": 114.6,
  "firmware": "3.0.22",
  "timestamp": "2026-01-01T00:00:00Z"
}

Results file (system_results.json):
{
  "results": [
    {"test_id": "ota_v3.0.18_to_v3.0.21", "verdict": "PASS", "detail": "134.9s", "group": "ota"},
    {"test_id": "ota_v3.0.21_to_v3.0.22", "verdict": "PASS", "detail": "90.9s", "group": "ota"},
    {"test_id": "ble_reconnect", "verdict": "PASS", "detail": "connected in 2.3s", "group": "connectivity"}
  ],
  "summary": {"total": 3, "pass": 3, "fail": 0, "skip": 0}
}`,
	}

	// Also support acoustic, slt, rf with the same fct-like template
	for _, s := range []string{"acoustic", "slt", "rf"} {
		if _, ok := templates[s]; !ok {
			templates[s] = strings.ReplaceAll(
				strings.ReplaceAll(templates["fct"], "\"fct\"", "\""+s+"\""),
				"fct_results.json", s+"_results.json",
			)
		}
	}

	tmpl, ok := templates[stage]
	if !ok {
		stages := make([]string, 0, len(templates))
		for k := range templates {
			stages = append(stages, k)
		}
		sort.Strings(stages)
		return fmt.Errorf("unknown stage %q — available: %s", stage, strings.Join(stages, ", "))
	}
	fmt.Println(tmpl)
	return nil
}

// --- Orgs ---

func cmdOrgList(c *client) error {
	data, err := c.get("/orgs")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No organizations found.")
		return nil
	}
	var rows [][]string
	for _, o := range items {
		rows = append(rows, []string{truncID(jsonStr(o, "id")), jsonStr(o, "name"), parseTime(jsonStr(o, "created_at"))})
	}
	c.printTable([]string{"ID", "NAME", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d org(s). Use --json for full detail.\n", len(items))
	return nil
}

func cmdOrgCreate(c *client, args []string) error {
	name, err := needArg(args, 0, "name")
	if err != nil {
		return fmt.Errorf("usage: orgs create <name>")
	}
	data, err := c.post("/orgs", map[string]string{"name": name})
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdOrgGet(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs get <org_id>")
	}
	data, err := c.get("/orgs/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdOrgRegen(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs regen <org_id>")
	}
	data, err := c.post("/orgs/"+id+"/regen", nil)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdOrgDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs delete <org_id>")
	}
	data, err := c.del("/orgs/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdOrgLogoUpload(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: orgs logo <org_id> <logo_file>")
	}
	orgID := args[0]
	logoFile := args[1]
	data, err := c.uploadFile("/orgs/"+orgID+"/logo", "logo", logoFile, "")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Roles ---

func cmdRoleList(c *client) error {
	data, err := c.get("/roles")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No roles found.")
		return nil
	}
	var rows [][]string
	for _, r := range items {
		rows = append(rows, []string{jsonStr(r, "id"), jsonStr(r, "name")})
	}
	c.printTable([]string{"ID", "NAME"}, rows)
	return nil
}

func cmdRoleGet(c *client, args []string) error {
	id, err := needArg(args, 0, "role ID")
	if err != nil {
		return fmt.Errorf("usage: roles get <role_id>")
	}
	data, err := c.get("/roles/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Revision-Program management ---

func cmdRevisionProgramList(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: revision-programs list <revision_id>")
	}
	data, err := c.get("/revisions/" + revID + "/programs")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdRevisionProgramAssign(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: revision-programs assign <revision_id> <program_id>")
	}
	progID, err := needArg(args, 1, "program ID")
	if err != nil {
		return fmt.Errorf("usage: revision-programs assign <revision_id> <program_id>")
	}
	data, err := c.post("/revisions/"+revID+"/programs/"+progID, nil)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdRevisionProgramUnassign(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: revision-programs unassign <revision_id> <program_id>")
	}
	progID, err := needArg(args, 1, "program ID")
	if err != nil {
		return fmt.Errorf("usage: revision-programs unassign <revision_id> <program_id>")
	}
	data, err := c.del("/revisions/" + revID + "/programs/" + progID)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Release Artifacts ---

func cmdReleaseUploadSource(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: releases upload-source <release_id> <file_path>")
	}
	filePath, err := needArg(args, 1, "file path")
	if err != nil {
		return fmt.Errorf("usage: releases upload-source <release_id> <file_path>")
	}
	data, err := c.uploadFile("/releases/"+id+"/source", "source", filePath, "")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdReleaseUploadBinary(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: releases upload-binary <release_id> <file_path>")
	}
	filePath, err := needArg(args, 1, "file path")
	if err != nil {
		return fmt.Errorf("usage: releases upload-binary <release_id> <file_path>")
	}
	data, err := c.uploadFile("/releases/"+id+"/binary", "binary", filePath, "")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdReleaseDownloadSource(c *client, args []string) error {
	progID, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: releases download-source <program_id> [version] [output_path]")
	}
	path := "/programs/" + progID + "/source"
	version := flagVal(os.Args, "--version")
	if len(args) > 1 && !strings.HasPrefix(args[1], "--") {
		version = args[1]
	}
	if version != "" {
		path += "?version=" + version
	}
	destPath := "source.tar.gz"
	if len(args) > 2 {
		destPath = args[2]
	}
	return c.downloadFile(path, destPath, false)
}

func cmdReleaseDownloadBinary(c *client, args []string) error {
	progID, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: releases download-binary <program_id> [version] [output_path]")
	}
	path := "/programs/" + progID + "/binary"
	version := flagVal(os.Args, "--version")
	if len(args) > 1 && !strings.HasPrefix(args[1], "--") {
		version = args[1]
	}
	if version != "" {
		path += "?version=" + version
	}
	destPath := "binary"
	if len(args) > 2 {
		destPath = args[2]
	}
	return c.downloadFile(path, destPath, false)
}

// --- Patch Sets ---

// --- Revision Patches ---

func cmdRevPatchList(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: patches list <revision_id>")
	}
	data, err := c.get("/revisions/" + revID + "/patches")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No patches found.")
		return nil
	}
	var rows [][]string
	for _, p := range items {
		rows = append(rows, []string{truncID(jsonStr(p, "id")), jsonStr(p, "subject"), jsonStr(p, "status"), parseTime(jsonStr(p, "created_at"))})
	}
	c.printTable([]string{"ID", "SUBJECT", "STATUS", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d patch(es). Use --json for full detail.\n", len(items))
	return nil
}

func cmdRevPatchCreate(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: patches create <revision_id> <subject> [--body <text>]")
	}
	subject, err := needArg(args, 1, "subject")
	if err != nil {
		return fmt.Errorf("usage: patches create <revision_id> <subject> [--body <text>]")
	}
	body := flagVal(os.Args, "--body")
	data, err := c.post("/revisions/"+revID+"/patches", map[string]string{
		"subject": subject,
		"body":    body,
	})
	if err != nil {
		return err
	}
	c.printResult(data, "patches upload <patch_id> <file>", "patches comment <patch_id> <message>", "patches submit <patch_id>")
	return nil
}

func cmdRevPatchShow(c *client, args []string) error {
	id, err := needArg(args, 0, "patch ID")
	if err != nil {
		return fmt.Errorf("usage: patches show <patch_id>")
	}
	data, err := c.get("/patches/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdRevPatchUpload(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: patches upload <patch_id> <file> [--replaces <file_id>]")
	}
	patchID := args[0]
	filePath := args[1]
	replacesID := flagVal(os.Args, "--replaces")
	extraFields := []string{}
	if replacesID != "" {
		extraFields = append(extraFields, "replaces_file_id", replacesID)
	}
	data, err := c.uploadFile("/patches/"+patchID+"/files", "file", filePath, "", extraFields...)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdRevPatchComment(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: patches comment <patch_id> <message>")
	}
	patchID := args[0]
	message := strings.Join(args[1:], " ")
	data, err := c.post("/patches/"+patchID+"/comments", map[string]string{
		"body": message,
	})
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdRevPatchLinkRun(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: patches link-run <patch_id> <run_id>")
	}
	patchID := args[0]
	runID := args[1]
	data, err := c.post("/patches/"+patchID+"/runs", map[string]string{
		"test_run_id": runID,
	})
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdRevPatchSubmit(c *client, args []string) error {
	id, err := needArg(args, 0, "patch ID")
	if err != nil {
		return fmt.Errorf("usage: patches submit <patch_id>")
	}
	data, err := c.post("/patches/"+id+"/submit", nil)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdRevPatchApply(c *client, args []string) error {
	id, err := needArg(args, 0, "patch ID")
	if err != nil {
		return fmt.Errorf("usage: patches apply <patch_id>")
	}
	data, err := c.post("/patches/"+id+"/apply", nil)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdRevPatchReject(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: patches reject <patch_id> <reason>")
	}
	patchID := args[0]
	reason := strings.Join(args[1:], " ")
	data, err := c.post("/patches/"+patchID+"/reject", map[string]string{
		"reason": reason,
	})
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdRevPatchResubmit(c *client, args []string) error {
	id, err := needArg(args, 0, "patch ID")
	if err != nil {
		return fmt.Errorf("usage: patches resubmit <patch_id>")
	}
	data, err := c.post("/patches/"+id+"/resubmit", nil)
	if err != nil {
		return err
	}
	c.printResult(data, "patches upload <new_patch_id> <file>", "patches submit <new_patch_id>")
	return nil
}

// --- Identity ---

func cmdWhoami(c *client) error {
	data, err := c.get("/me")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printJSON(data)
		return nil
	}
	var me map[string]any
	json.Unmarshal(data, &me)

	id := jsonStr(me, "access_token_id")
	email := jsonStr(me, "email")
	verified, _ := me["verified"].(bool)

	if orgRaw, ok := me["org"].(map[string]any); ok {
		fmt.Printf("Org:          %s\n", jsonStr(orgRaw, "name"))
	}
	if adminRaw, ok := me["admin"].(map[string]any); ok {
		fmt.Printf("Admin:        %s\n", jsonStr(adminRaw, "name"))
	}
	if id != "" {
		fmt.Printf("Access Token: %s\n", id)
		if email != "" {
			status := "not verified"
			if verified {
				status = "verified"
			}
			fmt.Printf("Email:        %s (%s)\n", email, status)
		} else {
			fmt.Printf("Email:        (not set)\n")
		}
		if !verified {
			fmt.Printf("\nTo verify (optional): anandfactory verify <your-email>\n")
		}
	}
	return nil
}

func cmdVerify(c *client, args []string) error {
	if len(args) > 0 {
		email := args[0]
		data, err := c.patch("/me/email", map[string]string{"email": email})
		if err != nil {
			return err
		}
		if c.jsonOutput {
			c.printJSON(data)
		} else {
			fmt.Printf("Email set to %s\n", email)
		}
	}

	data, err := c.get("/me/verify")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printJSON(data)
		return nil
	}
	var resp map[string]any
	json.Unmarshal(data, &resp)

	if v, _ := resp["verified"].(bool); v {
		fmt.Printf("Already verified as %s\n", jsonStr(resp, "email"))
		return nil
	}

	email := jsonStr(resp, "email")
	if email == "" {
		return fmt.Errorf("no email set — run: anandfactory verify <your-email>")
	}

	code := jsonStr(resp, "verify_code")
	mailto := jsonStr(resp, "mailto")
	fmt.Printf("Verification pending for %s\n\n", email)
	fmt.Printf("Send an email to hello@anandfactory.com with this exact subject:\n\n")
	fmt.Printf("  %s\n\n", code)
	if mailto != "" {
		fmt.Printf("Or open this link:\n  %s\n\n", mailto)
	}
	fmt.Printf("Once sent, verification happens automatically (or ask a platform admin).\n")
	return nil
}

// --- Program Patches (legacy) ---

func cmdPatchList(c *client, args []string) error {
	progID, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: patches list <program_id>")
	}
	data, err := c.get("/programs/" + progID + "/patches")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdPatchCreate(c *client, args []string) error {
	progID, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: patches create <program_id> <file1> [file2 ...] [--message <msg>] [--author <name>] [--station <id>]")
	}
	if len(args) < 2 {
		return fmt.Errorf("usage: patches create <program_id> <file1> [file2 ...]")
	}
	message := flagVal(os.Args, "--message")
	author := flagVal(os.Args, "--author")
	stationID := flagVal(os.Args, "--station")

	data, err := c.uploadPatches("/programs/"+progID+"/patches", args[1:], message, author, stationID)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdPatchDownload(c *client, args []string) error {
	progID, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: patches download <program_id> [--id <patch_set_id>] [output_path]")
	}
	path := "/programs/" + progID + "/patches/download"
	psID := flagVal(os.Args, "--id")
	if psID != "" {
		path += "?id=" + psID
	}
	destPath := "patches.tar.gz"
	if len(args) > 1 && !strings.HasPrefix(args[1], "--") {
		destPath = args[1]
	}
	return c.downloadFile(path, destPath, false)
}

// --- File Download ---

func cmdFileDownload(c *client, args []string) error {
	id, err := needArg(args, 0, "file ID")
	if err != nil {
		return fmt.Errorf("usage: files download <file_id> [output_path]")
	}
	destPath := "downloaded-file"
	if len(args) > 1 {
		destPath = args[1]
	}
	return c.downloadFile("/revision-files/"+id+"/download", destPath, false)
}

func cmdFilePackage(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: files package <revision_id> [output.zip] [part=X] [phase=X] [category=X]")
	}
	destPath := ""
	q := url.Values{}
	for _, a := range args[1:] {
		if k, v, ok := strings.Cut(a, "="); ok {
			switch k {
			case "part", "phase", "category":
				q.Set(k, v)
			}
		} else if destPath == "" {
			destPath = a
		}
	}
	if destPath == "" {
		destPath = "package.zip"
	}

	path := "/revisions/" + revID + "/files/download"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return c.downloadFile(path, destPath, false)
}

// --- Station Upload Build ---

func cmdStationUploadBuild(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations upload-build <station_id> <target> <binary_path>")
	}
	target, err := needArg(args, 1, "target (e.g. linux-amd64)")
	if err != nil {
		return fmt.Errorf("usage: stations upload-build <station_id> <target> <binary_path>")
	}
	filePath, err := needArg(args, 2, "binary file path")
	if err != nil {
		return fmt.Errorf("usage: stations upload-build <station_id> <target> <binary_path>")
	}
	data, err := c.uploadBuild("/stations/"+id+"/builds", filePath, target)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Station Upload Run ---

func cmdStationUploadRun(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations upload-run <station_id> <manifest_path> [results_path] [report_path]")
	}
	manifestPath, err := needArg(args, 1, "manifest file path")
	if err != nil {
		return fmt.Errorf("usage: stations upload-run <station_id> <manifest_path> [results_path] [report_path]")
	}
	resultsPath := ""
	if len(args) > 2 {
		resultsPath = args[2]
	}
	reportPath := ""
	if len(args) > 3 {
		reportPath = args[3]
	}
	data, err := c.uploadRun("/stations/"+id+"/runs", manifestPath, resultsPath, reportPath)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdStationProvision(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf(`usage: stations provision <station_id> <persistent_id> [--program <program_id>] [--run <run_id>] [hw_key=hw_val ...]

Provisions a device on the station. Requires the station's st_ upload token.
The persistent_id should be the chip's unique identifier (e.g. FICR.INFO.DEVICEID).

Example:
  anandfactory stations provision abc123 01e88bce7987be9d --program f7dc... chip_uid=01e88bce7987be9d ficr_part=0x53`)
	}
	body := map[string]any{
		"persistent_id": args[1],
	}
	if v := flagVal(os.Args, "--program"); v != "" {
		body["program_id"] = v
	}
	if v := flagVal(os.Args, "--run"); v != "" {
		body["run_id"] = v
	}
	hwIDs := map[string]string{}
	for _, a := range args[2:] {
		if strings.HasPrefix(a, "--") {
			continue
		}
		if k, v, ok := strings.Cut(a, "="); ok {
			hwIDs[k] = v
		}
	}
	if len(hwIDs) > 0 {
		body["hardware_ids"] = hwIDs
	}
	data, err := c.post("/stations/"+args[0]+"/provision", body)
	if err != nil {
		return err
	}
	c.printResult(data,
		"anandfactory devices get <device_id>",
		"anandfactory devices lookup serial=<serial>",
	)
	return nil
}

func cmdStationRuns(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations runs <station_id>")
	}
	data, err := c.get("/stations/" + id + "/runs")
	if err != nil {
		return err
	}
	c.printResult(data,
		"anandfactory runs get <station_id> <run_id>",
	)
	return nil
}

// --- Devices ---

func cmdDeviceList(c *client, args []string) error {
	path := "/devices"
	if v := flagVal(os.Args, "--product"); v != "" {
		path += "?product_id=" + v
	} else if len(args) > 0 {
		path += "?product_id=" + args[0]
	}
	data, err := c.get(path)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var items []map[string]any
	json.Unmarshal(data, &items)
	if len(items) == 0 {
		fmt.Println("No devices found.")
		return nil
	}
	var rows [][]string
	for _, d := range items {
		rows = append(rows, []string{truncID(jsonStr(d, "id")), jsonStr(d, "serial"), jsonStr(d, "status"), parseTime(jsonStr(d, "created_at"))})
	}
	c.printTable([]string{"ID", "SERIAL", "STATUS", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d device(s). Use --json for full detail.\n", len(items))
	return nil
}

func cmdDeviceProvision(c *client, args []string) error {
	return fmt.Errorf(`POST /devices/provision is deprecated (410 Gone).

Devices must be provisioned through the program workflow:

  1. Build the Provision program on the platform
  2. Create a release for the Provision program
  3. Download the release binary to the station
  4. Run the Provision binary on the station with the device connected
  5. Upload the results with stage "Provision" and a device block:
     anandfactory stations upload-run <station_id> manifest.json

  The manifest.json for provisioning should contain:
    {
      "stage": "Provision",
      "device": {
        "persistent_id": "<chip_uid>",
        "persistent_id_type": "chip_uid",
        "hardware_ids": {"chip_uid": "...", "ficr_deviceaddr": "...", ...}
      }
    }

  The upload response returns the device serial. Use that serial
  for all subsequent test run uploads:
    {"serial": "OMI-CV1-ABCD1234", "stage": "FCT", ...}

  Or use the station provision API directly (requires st_ upload token):
    anandfactory stations provision <station_id> <persistent_id> [--program <id>] [hw_key=hw_val ...]`)
}

func cmdDeviceGet(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: devices get <device_id>")
	}
	data, err := c.get("/devices/" + args[0])
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdDeviceLookup(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: devices lookup <persistent_id> <product_id> | devices lookup serial=<serial> | devices lookup code=<activation_code>")
	}
	if strings.HasPrefix(args[0], "serial=") {
		data, err := c.get("/devices/lookup?serial=" + strings.TrimPrefix(args[0], "serial="))
		if err != nil {
			return err
		}
		c.printResult(data)
		return nil
	}
	if strings.HasPrefix(args[0], "code=") {
		data, err := c.get("/devices/lookup?activation_code=" + strings.TrimPrefix(args[0], "code="))
		if err != nil {
			return err
		}
		c.printResult(data)
		return nil
	}
	if len(args) < 2 {
		return fmt.Errorf("usage: devices lookup <persistent_id> <product_id>")
	}
	data, err := c.get("/devices/lookup?persistent_id=" + args[0] + "&product_id=" + args[1])
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdDeviceUpdate(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: devices update <device_id> <status> [station_id] [program_id]")
	}
	body := map[string]any{
		"status": args[1],
	}
	if len(args) > 2 {
		body["station_id"] = args[2]
	}
	if len(args) > 3 {
		body["program_id"] = args[3]
	}
	data, err := c.patch("/devices/"+args[0], body)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdDeviceActivate(c *client, args []string) error {
	serial, err := needArg(args, 0, "serial")
	if err != nil {
		return fmt.Errorf("usage: devices activate <serial>")
	}
	data, err := c.post("/devices/activate", map[string]any{"serial": serial})
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdDeviceHardwareSchema(c *client, args []string) error {
	id, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: devices hardware-schema <product_id>")
	}
	data, err := c.get("/products/" + id + "/hardware-id-schema")
	if err != nil {
		return err
	}
	c.printResult(data,
		"anandfactory devices templates",
		"anandfactory devices templates --family nRF",
	)
	return nil
}

func cmdDeviceTemplates(c *client, args []string) error {
	path := "/hardware-id-templates"
	if v := flagVal(os.Args, "--family"); v != "" {
		path += "?family=" + url.QueryEscape(v)
	}
	data, err := c.get(path)
	if err != nil {
		return err
	}
	c.printResult(data,
		"anandfactory devices templates --family nRF",
		"anandfactory devices templates --family ESP32",
		"anandfactory devices templates --family STM32",
		"anandfactory devices hardware-schema <product_id>",
	)
	return nil
}

// --- AI ---

func cmdAIInvoke(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: ai invoke <provider_id> <model> <prompt> [--station <id>] [--program <id>] [--max-tokens <n>]")
	}
	providerID := args[0]
	model := args[1]
	prompt := args[2]
	stationID, programID := "", ""
	maxTokens := 4096
	for i := 3; i < len(args); i++ {
		switch args[i] {
		case "--station":
			if i+1 < len(args) {
				stationID = args[i+1]
				i++
			}
		case "--program":
			if i+1 < len(args) {
				programID = args[i+1]
				i++
			}
		case "--max-tokens":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &maxTokens)
				i++
			}
		}
	}

	body := map[string]any{
		"provider_id": providerID,
		"model":       model,
		"messages":    []map[string]string{{"role": "user", "content": prompt}},
		"max_tokens":  maxTokens,
	}
	if stationID != "" {
		body["station_id"] = stationID
	}
	if programID != "" {
		body["program_id"] = programID
	}
	data, err := c.post("/ai/invoke", body)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdAIProviderList(c *client) error {
	data, err := c.get("/ai/providers")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data, "anandfactory ai providers create ...", "anandfactory ai providers get <id>")
		return nil
	}
	var providers []map[string]any
	json.Unmarshal(data, &providers)
	if len(providers) == 0 {
		fmt.Println("No AI providers configured.")
		return nil
	}
	headers := []string{"ID", "NAME", "PROVIDER", "ENABLED", "MODELS"}
	var rows [][]string
	for _, p := range providers {
		id := mapStr(p, "id")
		if len(id) > 8 {
			id = id[:8]
		}
		enabled := "yes"
		if e, ok := p["enabled"].(bool); ok && !e {
			enabled = "no"
		}
		models := mapStr(p, "models")
		if len(models) > 40 {
			models = models[:40] + "..."
		}
		rows = append(rows, []string{id, mapStr(p, "name"), mapStr(p, "provider"), enabled, models})
	}
	c.printTable(headers, rows)
	return nil
}

func cmdAIProviderCreate(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: ai providers create <name> <provider> <api_key> [--org <id>] [--base-url <url>] [--models <m1,m2>]")
	}
	body := map[string]any{
		"name":     args[0],
		"provider": args[1],
		"api_key":  args[2],
	}
	for i := 3; i < len(args); i++ {
		switch args[i] {
		case "--org":
			if i+1 < len(args) {
				body["org_id"] = args[i+1]
				i++
			}
		case "--base-url":
			if i+1 < len(args) {
				body["base_url"] = args[i+1]
				i++
			}
		case "--models":
			if i+1 < len(args) {
				body["models"] = strings.Split(args[i+1], ",")
				i++
			}
		}
	}
	data, err := c.post("/ai/providers", body)
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory ai providers list", "anandfactory ai invoke <provider_id> <model> <prompt>")
	return nil
}

func cmdAIProviderGet(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ai providers get <id>")
	}
	data, err := c.get("/ai/providers/" + args[0])
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory ai providers update <id> ...", "anandfactory ai invoke <provider_id> <model> <prompt>")
	return nil
}

func cmdAIProviderUpdate(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ai providers update <id> [--name <n>] [--api-key <k>] [--enabled true|false] [--models <m1,m2>]")
	}
	body := make(map[string]any)
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--name":
			if i+1 < len(args) {
				body["name"] = args[i+1]
				i++
			}
		case "--api-key":
			if i+1 < len(args) {
				body["api_key"] = args[i+1]
				i++
			}
		case "--enabled":
			if i+1 < len(args) {
				body["enabled"] = args[i+1] == "true"
				i++
			}
		case "--base-url":
			if i+1 < len(args) {
				body["base_url"] = args[i+1]
				i++
			}
		case "--models":
			if i+1 < len(args) {
				body["models"] = strings.Split(args[i+1], ",")
				i++
			}
		}
	}
	if len(body) == 0 {
		return fmt.Errorf("no fields to update")
	}
	data, err := c.patch("/ai/providers/"+args[0], body)
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory ai providers get "+args[0])
	return nil
}

func cmdAIProviderDelete(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ai providers delete <id>")
	}
	data, err := c.del("/ai/providers/" + args[0])
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory ai providers list")
	return nil
}

func cmdAIUsageList(c *client) error {
	data, err := c.get("/ai/usage")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data, "anandfactory ai usage summary")
		return nil
	}
	var usage []map[string]any
	json.Unmarshal(data, &usage)
	if len(usage) == 0 {
		fmt.Println("No AI usage recorded.")
		return nil
	}
	headers := []string{"DATE", "MODEL", "TOKENS", "LATENCY", "STATUS"}
	var rows [][]string
	for _, u := range usage {
		created := mapStr(u, "created_at")
		if len(created) > 19 {
			created = created[:19]
		}
		tokens := fmt.Sprintf("%.0f", toFloat(u["total_tokens"]))
		latency := fmt.Sprintf("%.0fms", toFloat(u["latency_ms"]))
		rows = append(rows, []string{created, mapStr(u, "model"), tokens, latency, mapStr(u, "status")})
	}
	c.printTable(headers, rows)
	return nil
}

func cmdAIUsageSummary(c *client) error {
	data, err := c.get("/ai/usage/summary")
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory ai usage")
	return nil
}

func cmdAIBudgetGet(c *client, args []string) error {
	path := "/ai/budgets"
	if len(args) > 0 {
		path += "?org_id=" + args[0]
	}
	data, err := c.get(path)
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory ai budgets set <org_id> <limit_cents>")
	return nil
}

func cmdAIBudgetSet(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: ai budgets set <org_id> <monthly_limit_cents>")
	}
	var limitCents int
	fmt.Sscanf(args[1], "%d", &limitCents)
	data, err := c.put("/ai/budgets", map[string]any{
		"org_id":              args[0],
		"monthly_limit_cents": limitCents,
	})
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory ai budgets")
	return nil
}

func cmdAIProgramProviderList(c *client, programID string) error {
	data, err := c.get("/ai/programs/" + programID + "/providers")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data, "anandfactory ai programs "+programID+" enable <provider_id>")
		return nil
	}
	var providers []map[string]any
	json.Unmarshal(data, &providers)
	if len(providers) == 0 {
		fmt.Println("No AI services enabled for this program.")
		fmt.Fprintf(os.Stderr, "\n--- next steps ---\n  anandfactory ai providers list\n  anandfactory ai programs %s enable <provider_id>\n", programID)
		return nil
	}
	headers := []string{"ID", "NAME", "TYPE", "PROVIDER", "ENABLED"}
	var rows [][]string
	for _, p := range providers {
		id := mapStr(p, "id")
		if len(id) > 8 {
			id = id[:8]
		}
		rows = append(rows, []string{id, mapStr(p, "name"), mapStr(p, "provider_type"), mapStr(p, "provider"), "yes"})
	}
	c.printTable(headers, rows)
	return nil
}

func cmdAIProgramProviderEnable(c *client, programID, providerID string) error {
	data, err := c.put("/ai/programs/"+programID+"/providers/"+providerID, nil)
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory ai programs "+programID+" providers")
	return nil
}

func cmdAIProgramProviderDisable(c *client, programID, providerID string) error {
	data, err := c.del("/ai/programs/" + programID + "/providers/" + providerID)
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory ai programs "+programID+" providers")
	return nil
}

func cmdAITranscribe(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: ai transcribe <provider_id> <program_id> <audio_file> [--station <id>]")
	}
	providerID := args[0]
	programID := args[1]
	filePath := args[2]
	stationID := ""
	for i := 3; i < len(args); i++ {
		if args[i] == "--station" && i+1 < len(args) {
			stationID = args[i+1]
			i++
		}
	}
	extraFields := []string{"provider_id", providerID, "program_id", programID}
	if stationID != "" {
		extraFields = append(extraFields, "station_id", stationID)
	}
	data, err := c.uploadFile("/ai/transcribe", "file", filePath, "", extraFields...)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

