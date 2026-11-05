package main

import (
	"fmt"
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

	case "phases", "ph":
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
			return fmt.Errorf("unknown subcommand: phases %s", args[0])
		}

	case "files":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, upload, delete")
		}
		switch args[0] {
		case "list", "ls":
			return cmdFileList(c, args[1:])
		case "upload":
			return cmdFileUpload(c, args[1:])
		case "delete", "rm":
			return cmdFileDelete(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: files %s", args[0])
		}

	case "stations", "st":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, get, update, delete, build, download")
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
		case "build":
			return cmdStationBuild(c, args[1:])
		case "download", "dl":
			return cmdStationDownload(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: stations %s", args[0])
		}

	case "firmware", "fw":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, get, runs")
		}
		switch args[0] {
		case "list", "ls":
			return cmdFirmwareList(c)
		case "get":
			return cmdFirmwareGet(c, args[1:])
		case "runs":
			return cmdFirmwareRuns(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: firmware %s", args[0])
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
	c.printResult(data)
	return nil
}

// --- Products ---

func cmdProductList(c *client) error {
	data, err := c.get("/products")
	if err != nil {
		return err
	}
	c.printResult(data)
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
	c.printResult(data)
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
	c.printResult(data)
	return nil
}

func cmdProductUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: products update <product_id> <name>")
	}
	name, err := needArg(args, 1, "new name")
	if err != nil {
		return fmt.Errorf("usage: products update <product_id> <name>")
	}
	data, err := c.put("/products/"+id, map[string]string{"name": name})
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
	c.printResult(data)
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
	c.printResult(data)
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
		case "name", "source_dir", "build_cmd":
			updates[parts[0]] = parts[1]
		default:
			return fmt.Errorf("unknown field: %s (valid: name, source_dir, build_cmd)", parts[0])
		}
	}
	if len(updates) == 0 {
		return fmt.Errorf("usage: revisions update <revision_id> name=<val> source_dir=<val> build_cmd=<val>")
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
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: phases list <revision_id>")
	}
	data, err := c.get("/revisions/" + revID + "/phases")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdPhaseCreate(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: phases create <revision_id> <name> <build_cmd> [key=value ...]\n  keys: source_dir, repo_url, repo_ref, sort_order")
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
		case "source_dir", "repo_url", "repo_ref":
			body[parts[0]] = parts[1]
		case "sort_order":
			order := 0
			fmt.Sscanf(parts[1], "%d", &order)
			body["sort_order"] = order
		}
	}
	data, err := c.post("/revisions/"+args[0]+"/phases", body)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdPhaseGet(c *client, args []string) error {
	id, err := needArg(args, 0, "phase ID")
	if err != nil {
		return fmt.Errorf("usage: phases get <phase_id>")
	}
	data, err := c.get("/phases/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdPhaseUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "phase ID")
	if err != nil {
		return fmt.Errorf("usage: phases update <phase_id> [name=<val>] [source_dir=<val>] [build_cmd=<val>] [repo_url=<val>] [repo_ref=<val>] [sort_order=<val>]")
	}
	updates := map[string]any{}
	for _, arg := range args[1:] {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, val := parts[0], parts[1]
		switch key {
		case "name", "source_dir", "build_cmd", "repo_url", "repo_ref":
			updates[key] = val
		case "sort_order":
			order := 0
			fmt.Sscanf(val, "%d", &order)
			updates[key] = order
		}
	}
	if len(updates) == 0 {
		return fmt.Errorf("no fields to update")
	}
	data, err := c.put("/phases/"+id, updates)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdPhaseDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "phase ID")
	if err != nil {
		return fmt.Errorf("usage: phases delete <phase_id>")
	}
	data, err := c.del("/phases/" + id)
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
		return fmt.Errorf("usage: files upload <revision_id> <category> <file_path>")
	}
	category, err := needArg(args, 1, "category (design|manufacturing)")
	if err != nil {
		return fmt.Errorf("usage: files upload <revision_id> <category> <file_path>")
	}
	filePath, err := needArg(args, 2, "file path")
	if err != nil {
		return fmt.Errorf("usage: files upload <revision_id> <category> <file_path>")
	}

	data, err := c.uploadFile("/revisions/"+revID+"/files", "file", filePath, category)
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
	c.printResult(data)
	return nil
}

func cmdStationCreate(c *client, args []string) error {
	if len(args) < 5 {
		return fmt.Errorf("usage: stations create <product_id> <revision_id> <phase_id> <location> <operator>")
	}
	data, err := c.post("/stations", map[string]string{
		"product_id":  args[0],
		"revision_id": args[1],
		"phase_id":    args[2],
		"location":    args[3],
		"operator":    args[4],
	})
	if err != nil {
		return err
	}
	c.printResult(data)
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
	c.printResult(data)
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

func cmdStationBuild(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations build <station_id> <target>\n  targets: linux-amd64, windows-386, darwin-arm64")
	}
	target, err := needArg(args, 1, "target")
	if err != nil {
		return fmt.Errorf("usage: stations build <station_id> <target>\n  targets: linux-amd64, windows-386, darwin-arm64")
	}
	data, err := c.post("/stations/"+id+"/build/"+target, nil)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdStationDownload(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations download <station_id> <target> [output_path]")
	}
	target, err := needArg(args, 1, "target")
	if err != nil {
		return fmt.Errorf("usage: stations download <station_id> <target> [output_path]")
	}
	destPath := fmt.Sprintf("fct-%s-%s", id[:min(8, len(id))], target)
	if len(args) > 2 {
		destPath = args[2]
	}

	return c.downloadFile("/stations/"+id+"/download/"+target, destPath)
}

// --- Firmware ---

func cmdFirmwareList(c *client) error {
	data, err := c.get("/firmware")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdFirmwareGet(c *client, args []string) error {
	id, err := needArg(args, 0, "firmware ID")
	if err != nil {
		return fmt.Errorf("usage: firmware get <firmware_id>")
	}
	data, err := c.get("/firmware/" + id)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdFirmwareRuns(c *client, args []string) error {
	id, err := needArg(args, 0, "firmware ID")
	if err != nil {
		return fmt.Errorf("usage: firmware runs <firmware_id> [--verdict PASS|FAIL]")
	}
	path := "/firmware/" + id + "/runs"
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

