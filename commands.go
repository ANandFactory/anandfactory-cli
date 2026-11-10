package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
)

func dispatch(c *client, cmd string, args []string) error {
	args = stripFlags(args)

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
			return cmdPhaseList(c, args[1:])
		case "create":
			return cmdPhaseCreate(c, args[1:])
		case "get":
			return cmdPhaseGet(c, args[1:])
		case "update":
			return cmdPhaseUpdate(c, args[1:])
		case "delete", "rm":
			return cmdPhaseDelete(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: programs %s", args[0])
		}

	case "files":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, upload, update, download, package, delete")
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
			return fmt.Errorf("subcommand required: list, get")
		}
		switch args[0] {
		case "list", "ls":
			return cmdRunList(c, args[1:])
		case "get":
			return cmdRunGet(c, args[1:])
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

	case "patches":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, download")
		}
		switch args[0] {
		case "list", "ls":
			return cmdPatchList(c, args[1:])
		case "create":
			return cmdPatchCreate(c, args[1:])
		case "download", "dl":
			return cmdPatchDownload(c, args[1:])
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
		case "events":
			return cmdDeviceEvents(c, args[1:])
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
			return fmt.Errorf("subcommand required: list, create, get, regen, delete")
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
		case "delete", "rm":
			return cmdOrgDelete(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: orgs %s", args[0])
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
	c.printResult(data,
		"anandfactory products list",
		"anandfactory stations list",
		"anandfactory orgs list",
	)
	return nil
}

// --- Products ---

func cmdProductList(c *client) error {
	data, err := c.get("/products")
	if err != nil {
		return err
	}
	c.printResult(data,
		"anandfactory products get <id>",
		"anandfactory products create <name>",
	)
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
	c.printResult(data)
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
		"anandfactory programs create <product_id> <name> <build_cmd>",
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

// --- Phases ---

func cmdPhaseList(c *client, args []string) error {
	id, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: programs list <product_id>")
	}
	data, err := c.get("/products/" + id + "/programs")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdPhaseCreate(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: programs create <product_id> <name> <build_cmd> [key=value ...]\n  keys: repo_url, repo_ref")
	}
	body := map[string]any{
		"name":      args[1],
		"build_cmd": args[2],
	}
	for _, arg := range args[3:] {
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

func cmdPhaseGet(c *client, args []string) error {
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

func cmdPhaseUpdate(c *client, args []string) error {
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

func cmdPhaseDelete(c *client, args []string) error {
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
	c.printResult(data)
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

// --- Stations ---

func cmdStationList(c *client) error {
	data, err := c.get("/stations")
	if err != nil {
		return err
	}
	c.printResult(data,
		"anandfactory stations get <id>",
		"anandfactory stations build <id> <target>",
	)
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
	destPath := fmt.Sprintf("station-%s-%s.zip", id[:min(8, len(id))], target)
	if len(args) > 2 {
		destPath = args[2]
	}
	path := "/stations/" + id + "/download/" + target
	programID := flagVal(os.Args, "--program")
	if programID != "" {
		path += "?program_id=" + programID
	}

	return c.downloadFile(path, destPath)
}

// --- Program Releases ---

func cmdProgramReleaseList(c *client) error {
	data, err := c.get("/program-releases")
	if err != nil {
		return err
	}
	c.printResult(data)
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
	phaseID, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: releases list <program_id>")
	}
	data, err := c.get("/programs/" + phaseID + "/releases")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdReleaseCreate(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: releases create <program_id> <version> [notes=<text>] [build_ref=<ref>] [status=draft|published]")
	}
	body := map[string]string{
		"version": args[1],
	}
	for _, arg := range args[2:] {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) == 2 {
			switch parts[0] {
			case "notes", "build_ref", "status":
				body[parts[0]] = parts[1]
			}
		}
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
	phaseID, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: releases latest <program_id>")
	}
	data, err := c.get("/programs/" + phaseID + "/releases/latest")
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
	c.printResult(data,
		"anandfactory runs get <station_id> <run_id>",
		"anandfactory runs list --serial <serial>",
		"anandfactory runs list --station <station_id>",
		"anandfactory runs list --verdict PASS",
	)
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

// --- Orgs ---

func cmdOrgList(c *client) error {
	data, err := c.get("/orgs")
	if err != nil {
		return err
	}
	c.printResult(data)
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

// --- Roles ---

func cmdRoleList(c *client) error {
	data, err := c.get("/roles")
	if err != nil {
		return err
	}
	c.printResult(data)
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
	return c.downloadFile(path, destPath)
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
	return c.downloadFile(path, destPath)
}

// --- Patch Sets ---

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
	return c.downloadFile(path, destPath)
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
	return c.downloadFile("/revision-files/"+id+"/download", destPath)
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
	return c.downloadFile(path, destPath)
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
	if len(args) > 0 {
		path += "?product_id=" + args[0]
	}
	data, err := c.get(path)
	if err != nil {
		return err
	}
	c.printResult(data)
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

func cmdDeviceEvents(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: devices events <device_id>")
	}
	data, err := c.get("/devices/" + args[0] + "/events")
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

