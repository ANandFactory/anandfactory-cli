package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	anandfactory "anandfactory/sdk"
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

func (c *client) printAnyResult(v any, breadcrumbs ...string) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal error: %v\n", err)
		return
	}
	c.printResult(data, breadcrumbs...)
}

func dispatch(c *client, cmd string, args []string) error {
	if cmd != "services" && cmd != "tasks" && cmd != "comments" && cmd != "cases" && cmd != "patches" {
		args = stripFlags(args)
	}

	spanName := cmd
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		spanName = cmd + "." + args[0]
	}
	c.startCommand(spanName)

	switch cmd {
	case "stats":
		return cmdStats(c)

	case "inspect":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: summary, health, host, pg, tasks, services, uptime, sla, logs, traces,\n       api-traffic, api-latency, api-errors, db-errors, db-slow, db-hot")
		}
		return cmdInspect(c, args)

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
		case "client-tokens":
			return cmdClientTokens(c, args[1:])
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
		case "changelog":
			return cmdRevisionChangelog(c, args[1:])
		case "lock":
			return cmdRevisionLock(c, args[1:])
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
			return fmt.Errorf("subcommand required: list, create, get, update, delete, publish, latest, upload-source, upload-binary, download-source, download-binary")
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
		case "publish":
			return cmdReleasePublish(c, args[1:])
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
			return fmt.Errorf("subcommand required: list, create, get, update, delete, assign, unassign, build, download, build-config, upload-build, upload-run, run-log")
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
		case "dev-env":
			return cmdStationDevEnv(c, args[1:])
		case "upload-build":
			return cmdStationUploadBuild(c, args[1:])
		case "upload-run":
			return cmdStationUploadRun(c, args[1:])
		case "encrypt-upload":
			return cmdStationEncryptUpload(c, args[1:])
		case "encrypt":
			return cmdStationEncrypt(c, args[1:])
		case "upload-age":
			return cmdStationUploadAge(c, args[1:])
		case "provision":
			return cmdStationProvision(c, args[1:])
		case "runs":
			return cmdStationRuns(c, args[1:])
		case "run-log":
			return cmdStationRunLog(c, args[1:])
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
	case "auth":
		if len(args) == 0 {
			return fmt.Errorf("usage: anandfactory auth <verify|login> <email>")
		}
		switch args[0] {
		case "verify":
			return cmdVerify(c, args[1:])
		case "login":
			return cmdLogin(c, args[1:])
		default:
			return fmt.Errorf("unknown auth command %q (available: verify, login)", args[0])
		}
	case "verify":
		if len(args) > 0 {
			switch args[0] {
			case "storage", "media", "platform", "auth", "all":
				return cmdVerifySystem(c, args)
			}
		}
		return fmt.Errorf("email verify moved: use `anandfactory auth verify <email>`")

	case "people":
		if len(args) == 0 {
			return cmdPeopleList(c)
		}
		switch args[0] {
		case "list", "ls":
			return cmdPeopleList(c)
		case "get":
			return cmdPersonGet(c, args[1:])
		case "update":
			return cmdPersonUpdate(c, args[1:])
		case "revoke":
			return cmdPersonRevoke(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: people %s", args[0])
		}

	case "bindings":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, remove, resource")
		}
		switch args[0] {
		case "list", "ls":
			return cmdBindingList(c, args[1:])
		case "create", "grant":
			return cmdBindingCreate(c, args[1:])
		case "remove", "revoke":
			return cmdBindingRemove(c, args[1:])
		case "resource":
			return cmdResourceBindings(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: bindings %s", args[0])
		}

	case "invites":
		if len(args) == 0 {
			return cmdInviteLinkList(c)
		}
		switch args[0] {
		case "list", "ls":
			return cmdInviteLinkList(c)
		case "create":
			return cmdInviteLinkCreate(c, args[1:])
		case "delete", "rm":
			return cmdInviteLinkDelete(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: invites %s", args[0])
		}

	case "access-audit":
		return cmdAccessAudit(c, args)

	case "capabilities":
		return cmdSystemCapabilities(c)

	case "patches":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, show, update, upload, files, comment, link-run, submit, apply, reject, resubmit")
		}
		switch args[0] {
		case "list", "ls":
			return cmdRevPatchList(c, args[1:])
		case "create":
			return cmdRevPatchCreate(c, args[1:])
		case "show":
			return cmdRevPatchShow(c, args[1:])
		case "update":
			return cmdRevPatchUpdate(c, args[1:])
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
		case "files":
			return cmdRevPatchFiles(c, args[1:])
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
		case "bind":
			return cmdDeviceBind(c, args[1:])
		case "unbind":
			return cmdDeviceUnbind(c, args[1:])
		case "recover":
			return cmdDeviceRecover(c, args[1:])
		case "reset":
			return cmdDeviceReset(c, args[1:])
		case "session":
			return cmdDeviceSession(c, args[1:])
		case "hardware-schema", "hw-schema":
			return cmdDeviceHardwareSchema(c, args[1:])
		case "templates", "tpl":
			return cmdDeviceTemplates(c, args[1:])
		case "firmware", "fw":
			return cmdFirmware(c, args[1:])
		case "groups":
			return cmdDeviceGroups(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: devices %s", args[0])
		}

	case "orgs":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, get, update, regen, logo, delete, manufacturers, storage")
		}
		switch args[0] {
		case "list", "ls":
			return cmdOrgList(c)
		case "create":
			return cmdOrgCreate(c, args[1:])
		case "get":
			return cmdOrgGet(c, args[1:])
		case "update":
			return cmdOrgUpdate(c, args[1:])
		case "regen":
			return cmdOrgRegen(c, args[1:])
		case "logo":
			return cmdOrgLogoUpload(c, args[1:])
		case "delete", "rm":
			return cmdOrgDelete(c, args[1:])
		case "manufacturers", "mfg":
			if len(args) < 2 {
				return fmt.Errorf("subcommand required: list, add, remove")
			}
			switch args[1] {
			case "list", "ls":
				return cmdOrgMfgList(c, args[2:])
			case "add":
				return cmdOrgMfgAdd(c, args[2:])
			case "remove", "rm":
				return cmdOrgMfgRemove(c, args[2:])
			default:
				return fmt.Errorf("unknown subcommand: orgs manufacturers %s", args[1])
			}
		case "storage":
			if len(args) < 2 {
				return fmt.Errorf("subcommand required: get, set, delete, test")
			}
			switch args[1] {
			case "get":
				return cmdOrgStorageGet(c, args[2:])
			case "set":
				return cmdOrgStorageSet(c, args[2:])
			case "delete", "rm":
				return cmdOrgStorageDelete(c, args[2:])
			case "test":
				return cmdOrgStorageTest(c, args[2:])
			case "failover":
				return cmdOrgStorageFailover(c, args[2:])
			case "migrate":
				return cmdOrgStorageMigrate(c, args[2:])
			case "scenarios":
				return fmt.Errorf("orgs storage scenarios is deprecated — use: anandfactory verify storage <org_id>")
			default:
				return fmt.Errorf("unknown subcommand: orgs storage %s", args[1])
			}
		default:
			return fmt.Errorf("unknown subcommand: orgs %s", args[0])
		}

	case "services", "ai":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: invoke, providers, transcribe, calibrate, usage, billing, budgets, sessions, bundles, media, device-vault")
		}
		switch args[0] {
		case "invoke":
			return cmdSvcInvoke(c, args[1:])
		case "providers":
			if len(args) < 2 {
				return cmdSvcProviderList(c)
			}
			switch args[1] {
			case "list", "ls":
				return cmdSvcProviderList(c)
			case "create":
				return cmdSvcProviderCreate(c, args[2:])
			case "get":
				return cmdSvcProviderGet(c, args[2:])
			case "update":
				return cmdSvcProviderUpdate(c, args[2:])
			case "delete", "rm":
				return cmdSvcProviderDelete(c, args[2:])
			case "instructions":
				return cmdSvcProviderInstructions(c, args[2:])
			case "health":
				if len(args) < 3 {
					return fmt.Errorf("usage: services providers health <id>")
				}
				data, err := c.get("/services/providers/" + args[2] + "/health")
				if err != nil {
					return err
				}
				c.printResult(data)
				return nil
			case "scale":
				if len(args) < 4 {
					return fmt.Errorf("usage: services providers scale <id> <up|down>")
				}
				data, err := c.post("/services/providers/"+args[2]+"/scale", map[string]string{"action": args[3]})
				if err != nil {
					return err
				}
				c.printResult(data)
				return nil
			default:
				return fmt.Errorf("unknown subcommand: services providers %s", args[1])
			}
		case "transcribe":
			return cmdSvcTranscribe(c, args[1:])
		case "transcribe-raw":
			return cmdSvcTranscribeRaw(c, args[1:])
		case "calibrate":
			return cmdSvcCalibrate(c, args[1:])
		case "usage":
			if len(args) > 1 && args[1] == "summary" {
				return cmdSvcUsageSummary(c)
			}
			return cmdSvcUsageList(c)
		case "billing":
			return cmdSvcBillingSummaries(c)
		case "budgets":
			if len(args) > 1 && args[1] == "set" {
				return cmdSvcBudgetSet(c, args[2:])
			}
			return cmdSvcBudgetGet(c, args[1:])
		case "sessions":
			if len(args) < 2 || args[1] == "list" || args[1] == "ls" {
				data, err := c.get("/services/sessions")
				if err != nil {
					return err
				}
				c.printResult(data)
				return nil
			}
			switch args[1] {
			case "create":
				return cmdSvcSessionCreate(c, args[2:])
			case "get":
				if len(args) < 3 {
					return fmt.Errorf("usage: services sessions get <id>")
				}
				data, err := c.get("/services/sessions/" + args[2])
				if err != nil {
					return err
				}
				c.printResult(data)
				return nil
			case "revoke":
				if len(args) < 3 {
					return fmt.Errorf("usage: services sessions revoke <id>")
				}
				data, err := c.del("/services/sessions/" + args[2])
				if err != nil {
					return err
				}
				c.printResult(data)
				return nil
			default:
				return cmdSvcSessionCreate(c, args[1:])
			}
		case "bundles":
			if len(args) < 2 {
				return cmdBundleList(c, args[1:])
			}
			switch args[1] {
			case "list", "ls":
				return cmdBundleList(c, args[2:])
			case "create":
				return cmdBundleCreate(c, args[2:])
			case "get":
				if len(args) < 3 {
					return fmt.Errorf("usage: services bundles get <bundle_id>")
				}
				return cmdBundleGet(c, args[2])
			case "update":
				return cmdBundleUpdate(c, args[2:])
			case "delete", "rm":
				if len(args) < 3 {
					return fmt.Errorf("usage: services bundles delete <bundle_id>")
				}
				return cmdBundleDelete(c, args[2])
			case "add-rule":
				return cmdBundleAddRule(c, args[2:])
			case "remove-rule":
				return cmdBundleRemoveRule(c, args[2:])
			case "assign":
				return cmdBundleAssign(c, args[2:])
			case "device":
				if len(args) < 3 {
					return fmt.Errorf("usage: services bundles device <device_id>")
				}
				return cmdDeviceUsage(c, args[2])
			default:
				return fmt.Errorf("unknown subcommand: services bundles %s", args[1])
			}
		case "media":
			return cmdSvcMedia(c, args[1:])
		case "device-vault", "vault":
			return cmdSvcDeviceVault(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: services %s", args[0])
		}

	case "tasks":
		if len(args) == 0 {
			return fmt.Errorf("usage: anandfactory tasks [list|get|wait|logs] <id>")
		}
		switch args[0] {
		case "list", "ls":
			return cmdTaskList(c, args[1:])
		case "get", "status":
			if len(args) < 2 {
				return fmt.Errorf("usage: anandfactory tasks get <id>")
			}
			return cmdTaskGet(c, args[1])
		case "wait":
			if len(args) < 2 {
				return fmt.Errorf("usage: anandfactory tasks wait <id>")
			}
			return cmdTaskWait(c, args[1])
		case "logs":
			if len(args) < 2 {
				return fmt.Errorf("usage: anandfactory tasks logs <id>")
			}
			return cmdTaskLogs(c, args[1])
		default:
			return fmt.Errorf("unknown subcommand: tasks %s", args[0])
		}

	case "traces":
		if len(args) == 0 {
			return fmt.Errorf("usage: anandfactory traces <trace_id>\n       anandfactory traces services\n       anandfactory traces search [--service <name>] [--limit <n>] [--lookback <duration>]")
		}
		switch args[0] {
		case "services":
			return cmdTracesServices(c)
		case "search":
			return cmdTracesSearch(c, args[1:])
		default:
			return cmdTracesGet(c, args[0])
		}

	case "audit-logs", "audit":
		return cmdAuditLogs(c, args)

	case "comments":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, delete")
		}
		switch args[0] {
		case "list", "ls":
			return cmdCommentList(c, args[1:])
		case "create":
			return cmdCommentCreate(c, args[1:])
		case "delete", "rm":
			return cmdCommentDelete(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: comments %s", args[0])
		}

	case "cases":
		if len(args) == 0 {
			return fmt.Errorf("subcommand required: list, create, reply, status, get, edit")
		}
		switch args[0] {
		case "list", "ls":
			return cmdCaseList(c, args[1:])
		case "create", "open":
			return cmdCaseCreate(c, args[1:])
		case "get", "show":
			return cmdCaseGet(c, args[1:])
		case "reply":
			return cmdCaseReply(c, args[1:])
		case "status":
			return cmdCaseStatus(c, args[1:])
		case "edit", "update":
			return cmdCaseEdit(c, args[1:])
		case "import-email":
			return cmdCaseImportEmail(c, args[1:])
		default:
			return fmt.Errorf("unknown subcommand: cases %s", args[0])
		}

	case "events":
		if len(args) == 0 {
			return fmt.Errorf("usage: anandfactory events <device-id>")
		}
		return cmdDeviceEvents(c, args)

	default:
		return fmt.Errorf("unknown command: %s (run 'omi-fct-cli help')", cmd)
	}
}

// --- Stats ---

func cmdStats(c *client) error {
	stats, err := c.sdk.GetStats(c.ctx())
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(stats, "anandfactory products list", "anandfactory stations list", "anandfactory orgs list")
		return nil
	}
	fmt.Printf("Dashboard\n")
	fmt.Printf("  Products:  %d\n", stats.Products)
	fmt.Printf("  Stations:  %d\n", stats.Stations)
	fmt.Printf("  Orgs:      %d\n", stats.Orgs)
	fmt.Printf("  Runs:      %d (passed: %d, failed: %d)\n", stats.TestRuns, stats.Passed, stats.Failed)
	fmt.Printf("  Releases:  %d\n", stats.ProgramReleases)
	fmt.Fprintf(os.Stderr, "\n--- next steps ---\n  anandfactory products list\n  anandfactory stations list\n  anandfactory orgs list\n")
	return nil
}

// --- Inspect ---

func cmdInspect(c *client, args []string) error {
	ctx := c.ctx()
	sub := args[0]
	switch sub {
	case "summary":
		s, err := c.sdk.InspectSummary(ctx)
		if err != nil {
			return err
		}
		if c.jsonOutput {
			c.printAnyResult(s)
			return nil
		}
		sections := []struct {
			title  string
			result anandfactory.InspectResult
		}{
			{"API Traffic (req/s)", s.Traffic},
			{"API Latency P95 (ms)", s.Latency},
			{"API Errors (err/s)", s.APIErrors},
			{"PG Errors", s.DBErrors},
		}
		for _, sec := range sections {
			fmt.Printf("=== %s ===\n", sec.title)
			printInspectItems(sec.result.Items, sec.result.Kind)
			fmt.Println()
		}
		return nil

	case "api-traffic":
		return inspectSingle(c, sub, c.sdk.InspectAPITraffic)
	case "api-latency":
		return inspectSingle(c, sub, c.sdk.InspectAPILatency)
	case "api-errors":
		return inspectSingle(c, sub, c.sdk.InspectAPIErrors)
	case "db-errors":
		return inspectSingle(c, sub, c.sdk.InspectDBErrors)
	case "db-slow":
		return inspectSingle(c, sub, c.sdk.InspectDBSlow)
	case "db-hot":
		return inspectSingle(c, sub, c.sdk.InspectDBHot)

	case "health":
		return inspectHealth(c)
	case "host":
		return inspectGeneric(c, "host", c.sdk.InspectHost)
	case "pg":
		return inspectGeneric(c, "pg", c.sdk.InspectPG)
	case "tasks":
		return inspectGeneric(c, "tasks", c.sdk.InspectTasks)
	case "services":
		return inspectGeneric(c, "services", c.sdk.InspectServiceMetrics)
	case "uptime":
		return inspectUptime(c)

	case "sla":
		window := "24h"
		orgID := ""
		for i := 1; i < len(args); i++ {
			if args[i] == "--org-id" && i+1 < len(args) {
				orgID = args[i+1]
				i++
			} else {
				window = args[i]
			}
		}
		return inspectSLA(c, window, orgID)
	case "logs":
		level := "ERROR"
		if len(args) > 1 {
			level = strings.ToUpper(args[1])
		}
		return inspectLogs(c, level)
	case "traces":
		window := "1h"
		if len(args) > 1 {
			window = args[1]
		}
		return inspectTraces(c, window)

	case "daily":
		orgID := ""
		for i := 1; i < len(args); i++ {
			if args[i] == "--org-id" && i+1 < len(args) {
				orgID = args[i+1]
				i++
			}
		}
		return inspectDaily(c, orgID)

	case "categories":
		return inspectCategories(c)

	case "test":
		return cmdInspectTest(c, args[1:])

	default:
		return fmt.Errorf("unknown inspect subcommand: %s\n  try: summary, daily, categories, health, host, pg, tasks, services, uptime,\n       sla, logs, traces, test, api-traffic, api-latency, api-errors, db-errors, db-slow, db-hot", sub)
	}
}

func inspectSingle(c *client, label string, fn func(context.Context) (*anandfactory.InspectResult, error)) error {
	r, err := fn(c.ctx())
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(r)
		return nil
	}
	fmt.Printf("=== %s ===\n", label)
	printInspectItems(r.Items, r.Kind)
	return nil
}

func printInspectItems(items []anandfactory.InspectItem, kind string) {
	if len(items) == 0 {
		fmt.Println("  (none)")
		return
	}
	for _, it := range items {
		switch {
		case it.Message != "":
			fmt.Printf("  %6d  %s\n", it.Count, it.Message)
		case it.DurationMs > 0:
			fmt.Printf("  %8.0fms  %s\n", it.DurationMs, it.Query)
		case it.TotalMs > 0:
			fmt.Printf("  total=%7.0fms  calls=%5d  avg=%6.0fms  %s\n",
				it.TotalMs, it.Calls, it.AvgMs, it.Query)
		case it.Status != "":
			fmt.Printf("  %10.4f/s  %-6s %-6s %s\n", it.Value, it.Method, it.Status, it.Route)
		case kind == "api-latency" || kind == "latency":
			fmt.Printf("  %10.1fms  %s\n", it.Value, it.Route)
		default:
			fmt.Printf("  %10.4f/s  %-6s %s\n", it.Value, it.Method, it.Route)
		}
	}
}

func inspectHealth(c *client) error {
	h, err := c.sdk.InspectHealth(c.ctx())
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(h)
		return nil
	}
	fmt.Printf("=== Platform Health: %s ===\n", strings.ToUpper(h.Status))
	for _, svc := range h.Services {
		mark := "OK"
		if svc.Status != "up" {
			mark = "DOWN"
		}
		ver := ""
		if svc.Commit != "" {
			ver = fmt.Sprintf(" (%s)", svc.Commit)
		}
		fmt.Printf("  %-4s  %-10s :%d  %5.1fms%s\n", mark, svc.Name, svc.Port, svc.LatencyMs, ver)
	}
	return nil
}

func inspectGeneric(c *client, label string, fn func(context.Context) (*anandfactory.InspectGeneric, error)) error {
	r, err := fn(c.ctx())
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(r)
		return nil
	}
	fmt.Printf("=== %s ===\n", label)
	if len(r.Items) == 0 {
		fmt.Println("  (none)")
		return nil
	}
	for _, it := range r.Items {
		unit := ""
		if it.Unit != "" {
			unit = " " + it.Unit
		}
		lbl := it.Label
		if it.Label2 != "" {
			lbl = it.Label + "/" + it.Label2
		}
		if lbl != "" {
			fmt.Printf("  %-20s  %10.1f%s  %s\n", it.Name, it.Value, unit, lbl)
		} else {
			fmt.Printf("  %-20s  %10.1f%s\n", it.Name, it.Value, unit)
		}
	}
	return nil
}

func inspectUptime(c *client) error {
	r, err := c.sdk.InspectUptime(c.ctx())
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(r)
		return nil
	}
	fmt.Println("=== uptime ===")
	if len(r.Items) == 0 {
		fmt.Println("  (none)")
		return nil
	}
	for _, it := range r.Items {
		fmt.Printf("  %-35s  %-20s  up %.1fh  (since %s)\n", it.Job+"/"+it.Instance, it.Job, it.UptimeH, it.StartedAt)
	}
	return nil
}

func inspectSLA(c *client, window, orgID string) error {
	r, err := c.sdk.InspectSLA(c.ctx(), window, orgID)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(r)
		return nil
	}
	fmt.Printf("=== SLA Report (%s) ===\n\n", r.Window)

	fmt.Println("  Availability")
	fmt.Printf("    Platform:  %6.2f%%\n", r.Availability.Platform)
	fmt.Printf("    Services:  %6.2f%%\n", r.Availability.Services)
	fmt.Printf("    Vault:     %6.2f%%\n", r.Availability.Vault)

	fmt.Println("\n  API")
	fmt.Printf("    Success rate:     %6.2f%%\n", r.API.SuccessRate)
	fmt.Printf("    Server errors:    %6.2f%%\n", r.API.ServerErrRate)
	fmt.Printf("    Client errors:    %6.2f%%\n", r.API.ClientErrRate)
	fmt.Printf("    P50 latency:      %6.1f ms\n", r.API.P50Ms)
	fmt.Printf("    P95 latency:      %6.1f ms\n", r.API.P95Ms)
	fmt.Printf("    P99 latency:      %6.1f ms\n", r.API.P99Ms)
	fmt.Printf("    Throughput:        %.4f req/s\n", r.API.TotalReqs)

	if r.Noise.Scanner > 0 || r.Noise.Crawler > 0 || r.Noise.Unmatched > 0 {
		fmt.Println("\n  Noise (excluded from above)")
		if r.Noise.Scanner > 0 { fmt.Printf("    Scanner probes: %.0f  (/.env, /.git, /config.json, ...)\n", r.Noise.Scanner) }
		if r.Noise.Crawler > 0 { fmt.Printf("    Crawlers:       %.0f  (/robots.txt, /sitemap.xml, ...)\n", r.Noise.Crawler) }
		if r.Noise.Unmatched > 0 { fmt.Printf("    Unmatched:      %.0f  (unknown paths → 404)\n", r.Noise.Unmatched) }
	}

	fmt.Println("\n  Traces")
	fmt.Printf("    Error traces:  %d\n", r.Traces.ErrorTraces)
	if r.Traces.SlowestOp != "" {
		fmt.Printf("    Slowest:       %.1f ms  %s\n", r.Traces.SlowestMs, r.Traces.SlowestOp)
	}

	fmt.Println("\n  Logs (today)")
	fmt.Printf("    Errors:    %d\n", r.Logs.Errors)
	fmt.Printf("    Warnings:  %d\n", r.Logs.Warnings)
	fmt.Printf("    Panics:    %d\n", r.Logs.Panics)

	fmt.Println("\n  Database")
	fmt.Printf("    Slow queries:  %d\n", r.DB.SlowQueries)
	fmt.Printf("    PG errors:     %d\n", r.DB.PGErrors)
	fmt.Printf("    Largest DB:    %.1f MB (%s)\n", r.DB.LargestDBMB, r.DB.LargestDBName)
	fmt.Printf("    Active locks:  %d\n", r.DB.ActiveLocks)
	return nil
}

func inspectLogs(c *client, level string) error {
	r, err := c.sdk.InspectLogs(c.ctx(), level, 20)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(r)
		return nil
	}
	fmt.Printf("=== logs (%s) — %d entries ===\n", r.Level, r.Count)
	for _, e := range r.Entries {
		ts := e.Time
		if len(ts) > 19 {
			ts = ts[:19]
		}
		if e.Method != "" {
			fmt.Printf("  %s  [%s] %s %s → %d (%dms)\n", ts, e.Instance, e.Method, e.Path, e.Status, e.LatencyMs)
		} else {
			fmt.Printf("  %s  [%s] %s\n", ts, e.Instance, e.Message)
		}
	}
	if r.Count == 0 {
		fmt.Println("  (none)")
	}
	return nil
}

func inspectTraces(c *client, window string) error {
	r, err := c.sdk.InspectTraces(c.ctx(), window, 20)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(r)
		return nil
	}
	fmt.Printf("=== traces (%s) — %d traces ===\n", window, r.Count)
	for _, t := range r.Items {
		status := "OK"
		if t.Status == "error" {
			status = "ERR"
		}
		fmt.Printf("  %-4s  %8.1fms  %d spans  %s  %s\n", status, t.DurationMs, t.SpanCount, t.TraceID[:min(16, len(t.TraceID))], t.Operation)
	}
	if r.Count == 0 {
		fmt.Println("  (none)")
	}
	return nil
}

func inspectDaily(c *client, orgID string) error {
	r, err := c.sdk.InspectDaily(c.ctx(), orgID)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(r)
		return nil
	}

	scoreLabel := "HEALTHY"
	if r.Score < 50 {
		scoreLabel = "CRITICAL"
	} else if r.Score < 80 {
		scoreLabel = "DEGRADED"
	}
	fmt.Printf("=== Daily Health Report — Score: %d/100 (%s) ===\n", r.Score, scoreLabel)
	fmt.Printf("    Generated: %s\n\n", r.GeneratedAt)

	sevIcon := map[string]string{"critical": "CRIT", "warning": "WARN", "info": "INFO", "ok": " OK "}
	lastCat := ""

	for _, f := range r.Findings {
		if f.Category != lastCat {
			if lastCat != "" {
				fmt.Println()
			}
			fmt.Printf("  [%s]\n", strings.ToUpper(f.Category))
			lastCat = f.Category
		}
		icon := sevIcon[f.Severity]
		fmt.Printf("    %s  %s", icon, f.Title)
		if f.Today != "" && f.Yesterday != "" {
			fmt.Printf("  (today: %s, yesterday: %s)", f.Today, f.Yesterday)
		} else if f.Today != "" {
			fmt.Printf("  (%s)", f.Today)
		}
		fmt.Println()
		if f.Detail != "" {
			fmt.Printf("          %s\n", f.Detail)
		}
		if f.Action != "" {
			fmt.Printf("          → %s\n", f.Action)
		}
	}
	fmt.Println()
	return nil
}

// --- Products ---

func inspectCategories(c *client) error {
	r, err := c.sdk.InspectCategories(c.ctx())
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(r)
		return nil
	}

	lastPersona := ""
	for _, cat := range r.Categories {
		if cat.Persona != lastPersona {
			if lastPersona != "" {
				fmt.Println()
			}
			fmt.Printf("=== %s ===\n", strings.ToUpper(cat.Persona))
			lastPersona = cat.Persona
		}

		status := " OK "
		if cat.Status == "over_budget" {
			status = "OVER"
		}
		fmt.Printf("  [%s] %s", status, cat.Name)
		if cat.Actual.RPS > 0 {
			fmt.Printf("  (%.3f req/s)", cat.Actual.RPS)
		}
		fmt.Println()

		fmt.Printf("         latency   P50: %.0f/%d ms   P95: %.0f/%d ms   P99: %.0f/%d ms\n",
			cat.Actual.P50, cat.Budget.P50, cat.Actual.P95, cat.Budget.P95, cat.Actual.P99, cat.Budget.P99)
		fmt.Printf("         errors    5xx: %.2f%%/%.2f%%", cat.Actual.Err, cat.Budget.Err)
		if cat.Budget.CE > 0 {
			fmt.Printf("   4xx: %.1f%%/%.1f%%", cat.Actual.CE, cat.Budget.CE)
		}
		fmt.Println()
		if cat.Budget.Avl > 0 {
			fmt.Printf("         avail     target: %.2f%%", cat.Budget.Avl)
			if cat.Budget.Tmo > 0 {
				fmt.Printf("   timeout: %dms", cat.Budget.Tmo)
			}
			fmt.Println()
		}

		for _, v := range cat.Violations {
			fmt.Printf("         !! %s: %s > budget %s\n", v.Metric, v.Actual, v.Budget)
		}
	}
	fmt.Println()
	return nil
}

func cmdProductList(c *client) error {
	products, err := c.sdk.ListProducts(c.ctx(), nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(products, "anandfactory products get <id>", "anandfactory products create <name>")
		return nil
	}
	if len(products) == 0 {
		fmt.Println("No products found.")
		return nil
	}
	var rows [][]string
	for _, p := range products {
		rows = append(rows, []string{truncID(p.ID), p.Name, p.SerialPrefix, p.ActivationMode})
	}
	c.printTable([]string{"ID", "NAME", "PREFIX", "ACTIVATION"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d product(s). Use --json for full detail.\n", len(products))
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
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/products", map[string]string{"name": name})
		c.printResult(data)
		return nil
	}
	product, err := c.sdk.CreateProduct(c.ctx(), name)
	if err != nil {
		return err
	}
	c.printAnyResult(product,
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
	product, err := c.sdk.GetProduct(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(product,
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
	var params anandfactory.ProductUpdateParams
	hasUpdate := false
	for _, arg := range args[1:] {
		k, v, ok := strings.Cut(arg, "=")
		if !ok {
			params.Name = arg
			hasUpdate = true
			continue
		}
		switch k {
		case "name":
			params.Name = v
			hasUpdate = true
		case "serial_prefix":
			params.SerialPrefix = v
			hasUpdate = true
		case "activation_mode":
			if v != "code" && v != "connect" {
				return fmt.Errorf("activation_mode must be 'code' or 'connect'")
			}
			params.ActivationMode = v
			hasUpdate = true
		case "hardware_id_schema":
			var schema []anandfactory.HardwareIDField
			if err := json.Unmarshal([]byte(v), &schema); err != nil {
				return fmt.Errorf("hardware_id_schema must be valid JSON: %w", err)
			}
			params.HardwareIDSchema = schema
			hasUpdate = true
		}
	}
	if !hasUpdate {
		return fmt.Errorf("no fields to update")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("PUT", "/products/"+id, params)
		c.printResult(data)
		return nil
	}
	product, err := c.sdk.UpdateProduct(c.ctx(), id, params)
	if err != nil {
		return err
	}
	c.printAnyResult(product)
	return nil
}

func cmdProductDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: products delete <product_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", "/products/"+id, nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.DeleteProduct(c.ctx(), id); err != nil {
		return err
	}
	fmt.Println("Product deleted.")
	return nil
}

func cmdProductLogoUpload(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: products logo <product_id> <logo_file>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/products/"+args[0]+"/logo", nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.UploadProductLogo(c.ctx(), args[0], args[1]); err != nil {
		return err
	}
	fmt.Println("Logo uploaded.")
	return nil
}

// --- Client Tokens ---

func cmdClientTokens(c *client, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: products client-tokens <list|create|revoke> <product_id> [label]")
	}
	switch args[0] {
	case "list", "ls":
		if len(args) < 2 {
			return fmt.Errorf("usage: products client-tokens list <product_id>")
		}
		tokens, err := c.sdk.ListClientTokens(c.ctx(), args[1])
		if err != nil {
			return err
		}
		c.printAnyResult(tokens)
		return nil
	case "create":
		if len(args) < 2 {
			return fmt.Errorf("usage: products client-tokens create <product_id> [label]")
		}
		label := "default"
		if len(args) >= 3 {
			label = args[2]
		}
		ct, err := c.sdk.CreateClientToken(c.ctx(), args[1], label)
		if err != nil {
			return err
		}
		c.printAnyResult(ct)
		return nil
	case "revoke":
		if len(args) < 2 {
			return fmt.Errorf("usage: products client-tokens revoke <token_id>")
		}
		if err := c.sdk.RevokeClientToken(c.ctx(), args[1]); err != nil {
			return err
		}
		fmt.Println("Client token revoked.")
		return nil
	default:
		return fmt.Errorf("unknown: products client-tokens %s (use list, create, revoke)", args[0])
	}
}

// --- Access ---

func cmdAccessList(c *client, args []string) error {
	productID, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: access list <product_id>")
	}
	access, err := c.sdk.ListProductAccess(c.ctx(), productID, nil)
	if err != nil {
		return err
	}
	c.printAnyResult(access)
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
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/products/"+productID+"/access", map[string]string{"org_id": orgID})
		c.printResult(data)
		return nil
	}
	if err := c.sdk.GrantProductAccess(c.ctx(), productID, orgID); err != nil {
		return err
	}
	fmt.Println("Access granted.")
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
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", "/products/"+productID+"/access/"+orgID, nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.RevokeProductAccess(c.ctx(), productID, orgID); err != nil {
		return err
	}
	fmt.Println("Access revoked.")
	return nil
}

// --- Revisions ---

func cmdRevisionList(c *client, args []string) error {
	productID, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: revisions list <product_id>")
	}
	revisions, err := c.sdk.ListRevisions(c.ctx(), productID, nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(revisions)
		return nil
	}
	if len(revisions) == 0 {
		fmt.Println("No revisions found.")
		return nil
	}
	var rows [][]string
	for _, r := range revisions {
		rows = append(rows, []string{truncID(r.ID), r.Name, parseTime(r.CreatedAt.Format("2006-01-02T15:04:05Z"))})
	}
	c.printTable([]string{"ID", "NAME", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d revision(s). Use --json for full detail.\n", len(revisions))
	return nil
}

func cmdRevisionCreate(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: revisions create <product_id> <name> [--from <revision_id> --include-patches <id1>,<id2>,...]")
	}
	productID := args[0]
	var name, fromRevID, patchesStr string
	var positionals []string
	for i := 1; i < len(args); i++ {
		if args[i] == "--from" && i+1 < len(args) {
			fromRevID = args[i+1]
			i++
		} else if args[i] == "--include-patches" && i+1 < len(args) {
			patchesStr = args[i+1]
			i++
		} else {
			positionals = append(positionals, args[i])
		}
	}
	if len(positionals) > 0 {
		name = positionals[0]
	}
	if name == "" {
		return fmt.Errorf("usage: revisions create <product_id> <name>")
	}

	if fromRevID != "" && patchesStr != "" {
		patchIDs := strings.Split(patchesStr, ",")
		params := anandfactory.CreateRevisionFromPatchesParams{
			Name:           name,
			FromRevisionID: fromRevID,
			PatchIDs:       patchIDs,
		}
		result, err := c.sdk.CreateRevisionFromPatches(c.ctx(), productID, params)
		if err != nil {
			return err
		}
		c.printAnyResult(result.Revision,
			fmt.Sprintf("Created locked revision %s from %s with %d patches applied", result.Revision.ID, fromRevID, len(patchIDs)),
			fmt.Sprintf("Files: %d", len(result.Files)),
			fmt.Sprintf("anandfactory revisions changelog %s", result.Revision.ID),
		)
		return nil
	}

	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/products/"+productID+"/revisions", map[string]string{"name": name})
		c.printResult(data)
		return nil
	}
	revision, err := c.sdk.CreateRevision(c.ctx(), productID, name)
	if err != nil {
		return err
	}
	c.printAnyResult(revision,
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
	revision, err := c.sdk.GetRevision(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(revision,
		fmt.Sprintf("anandfactory files list %s", id),
	)
	return nil
}

func cmdRevisionChangelog(c *client, args []string) error {
	id, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: revisions changelog <revision_id>")
	}
	changelog, err := c.sdk.GetRevisionChangelog(c.ctx(), id)
	if err != nil {
		return err
	}
	if len(changelog) == 0 {
		fmt.Println("No changelog (revision was not created from patches)")
		return nil
	}
	for _, e := range changelog {
		switch e.Action {
		case "added":
			fmt.Printf("  + %s/%s (from patch %s)\n", e.Category, e.FileName, e.PatchSubject)
		case "changed":
			fmt.Printf("  ~ %s/%s %s -> %s (from patch %s)\n", e.Category, e.FileName, shortHash(e.OldHash), shortHash(e.NewHash), e.PatchSubject)
		case "removed":
			fmt.Printf("  - %s/%s\n", e.Category, e.FileName)
		case "unchanged":
			fmt.Printf("    %s/%s\n", e.Category, e.FileName)
		}
	}
	return nil
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

func cmdRevisionLock(c *client, args []string) error {
	id, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: revisions lock <revision_id>")
	}
	revision, err := c.sdk.LockRevision(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(revision, "Revision locked — no further file mutations allowed")
	return nil
}

func cmdRevisionUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: revisions update <revision_id> [field=value ...]")
	}
	var params anandfactory.RevisionUpdateParams
	hasUpdate := false
	for _, a := range args[1:] {
		parts := strings.SplitN(a, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid field: %s (use field=value)", a)
		}
		switch parts[0] {
		case "name":
			params.Name = parts[1]
			hasUpdate = true
		case "stage":
			v := parts[1]
				params.Stage = &v
			hasUpdate = true
		default:
			return fmt.Errorf("unknown field: %s (valid: name, stage)", parts[0])
		}
	}
	if !hasUpdate {
		return fmt.Errorf("usage: revisions update <revision_id> name=<val> stage=<val>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("PUT", "/revisions/"+id, params)
		c.printResult(data)
		return nil
	}
	revision, err := c.sdk.UpdateRevision(c.ctx(), id, params)
	if err != nil {
		return err
	}
	c.printAnyResult(revision)
	return nil
}

func cmdRevisionDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: revisions delete <revision_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", "/revisions/"+id, nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.DeleteRevision(c.ctx(), id); err != nil {
		return err
	}
	fmt.Println("Revision deleted.")
	return nil
}

// --- Programs ---

func cmdProgramList(c *client, args []string) error {
	id, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: programs list <product_id>")
	}
	programs, err := c.sdk.ListPrograms(c.ctx(), id, nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(programs)
		return nil
	}
	if len(programs) == 0 {
		fmt.Println("No programs found.")
		return nil
	}
	var rows [][]string
	for _, p := range programs {
		rows = append(rows, []string{truncID(p.ID), p.Name, truncStr(p.BuildCmd, 40), parseTime(p.CreatedAt.Format("2006-01-02T15:04:05Z"))})
	}
	c.printTable([]string{"ID", "NAME", "BUILD_CMD", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d program(s). Use --json for full detail.\n", len(programs))
	return nil
}

func cmdProgramCreate(c *client, args []string) error {
	if len(args) < 4 {
		return fmt.Errorf("usage: programs create <product_id> <revision_id> <name> <build_cmd> [key=value ...]\n  keys: repo_url, repo_ref")
	}
	params := anandfactory.ProgramCreateParams{
		RevisionID: args[1],
		Name:       args[2],
		BuildCmd:   args[3],
	}
	for _, arg := range args[4:] {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) != 2 {
			continue
		}
		switch parts[0] {
		case "repo_url":
			params.RepoURL = parts[1]
		case "repo_ref":
			params.RepoRef = parts[1]
		}
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/products/"+args[0]+"/programs", params)
		c.printResult(data)
		return nil
	}
	program, err := c.sdk.CreateProgram(c.ctx(), args[0], params)
	if err != nil {
		return err
	}
	c.printAnyResult(program)
	return nil
}

func cmdProgramGet(c *client, args []string) error {
	id, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: programs get <program_id>")
	}
	program, err := c.sdk.GetProgram(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(program)
	return nil
}

func cmdProgramUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: programs update <program_id> [name=<val>] [build_cmd=<val>] [repo_url=<val>] [repo_ref=<val>]")
	}
	var params anandfactory.ProgramUpdateParams
	hasUpdate := false
	for _, arg := range args[1:] {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) != 2 {
			continue
		}
		switch parts[0] {
		case "name":
			params.Name = parts[1]
			hasUpdate = true
		case "build_cmd":
			params.BuildCmd = parts[1]
			hasUpdate = true
		case "repo_url":
			params.RepoURL = parts[1]
			hasUpdate = true
		case "repo_ref":
			params.RepoRef = parts[1]
			hasUpdate = true
		case "if_match", "if-match":
			params.IfMatch = fmt.Sprintf(`"%s"`, parts[1])
		}
	}
	if !hasUpdate {
		return fmt.Errorf("no fields to update")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("PUT", "/programs/"+id, params)
		c.printResult(data)
		return nil
	}
	program, err := c.sdk.UpdateProgram(c.ctx(), id, params)
	if err != nil {
		return err
	}
	c.printAnyResult(program)
	return nil
}

func cmdProgramDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: programs delete <program_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", "/programs/"+id, nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.DeleteProgram(c.ctx(), id); err != nil {
		return err
	}
	fmt.Println("Program deleted.")
	return nil
}

// --- Files ---

func cmdFileList(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: files list <revision_id>")
	}
	files, err := c.sdk.ListRevisionFiles(c.ctx(), revID, nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(files)
		return nil
	}
	if len(files) == 0 {
		fmt.Println("No files found.")
		return nil
	}
	var rows [][]string
	for _, f := range files {
		rows = append(rows, []string{fmt.Sprint(f.ID), f.FileName, f.Category, f.Part, f.Phase})
	}
	c.printTable([]string{"ID", "FILENAME", "CATEGORY", "PART", "PHASE"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d file(s). Use --json for full detail.\n", len(files))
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
	params := anandfactory.FileUploadParams{Category: category}
	for _, a := range args[3:] {
		if k, v, ok := strings.Cut(a, "="); ok {
			switch k {
			case "part":
				params.Part = v
			case "phase":
				params.Phase = v
			case "description":
				params.Description = v
			}
		}
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/revisions/"+revID+"/files", params)
		c.printResult(data)
		return nil
	}
	file, err := c.sdk.UploadRevisionFile(c.ctx(), revID, filePath, params)
	if err != nil {
		return err
	}
	c.printAnyResult(file)
	return nil
}

func cmdFileUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "file ID")
	if err != nil {
		return fmt.Errorf("usage: files update <file_id> [part=X] [phase=X] [description=X] [category=X]")
	}
	fileID, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid file ID: %s", id)
	}
	var params anandfactory.FileUpdateParams
	hasUpdate := false
	for _, a := range args[1:] {
		if k, v, ok := strings.Cut(a, "="); ok {
			switch k {
			case "part":
				params.Part = v
				hasUpdate = true
			case "phase":
				params.Phase = v
				hasUpdate = true
			case "description":
				params.Description = v
				hasUpdate = true
			case "category":
				params.Category = v
				hasUpdate = true
			}
		}
	}
	if !hasUpdate {
		return fmt.Errorf("usage: files update <file_id> [part=X] [phase=X] [description=X] [category=X]")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("PATCH", fmt.Sprintf("/revision-files/%d", fileID), params)
		c.printResult(data)
		return nil
	}
	file, err := c.sdk.UpdateRevisionFile(c.ctx(), uint(fileID), params)
	if err != nil {
		return err
	}
	c.printAnyResult(file)
	return nil
}

func cmdFileDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "file ID")
	if err != nil {
		return fmt.Errorf("usage: files delete <file_id>")
	}
	fileID, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid file ID: %s", id)
	}
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", fmt.Sprintf("/revision-files/%d", fileID), nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.DeleteRevisionFile(c.ctx(), uint(fileID)); err != nil {
		return err
	}
	fmt.Println("File deleted.")
	return nil
}

func cmdFileDownloadLogs(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: files downloads <revision_id>")
	}
	logs, err := c.sdk.ListFileDownloadLogs(c.ctx(), revID, nil)
	if err != nil {
		return err
	}
	c.printAnyResult(logs)
	return nil
}

// --- Stations ---

func cmdStationList(c *client) error {
	stations, err := c.sdk.ListStations(c.ctx(), nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(stations, "anandfactory stations get <id>", "anandfactory stations build <id> <target>")
		return nil
	}
	if len(stations) == 0 {
		fmt.Println("No stations found.")
		return nil
	}
	var rows [][]string
	for _, s := range stations {
		rows = append(rows, []string{truncID(s.ID), s.Location, s.Operator, parseTime(s.CreatedAt.Format("2006-01-02T15:04:05Z"))})
	}
	c.printTable([]string{"ID", "LOCATION", "OPERATOR", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d station(s). Use --json for full detail.\n", len(stations))
	return nil
}

func cmdStationCreate(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: stations create <location> <operator> [--org-id <id>] [--purpose <dev|production>] [--product <id>] [--revision <id>] [--program <id>]")
	}
	params := anandfactory.StationCreateParams{
		Location: args[0],
		Operator: args[1],
		OrgID:    flagVal(os.Args, "--org-id"),
		Purpose:  flagVal(os.Args, "--purpose"),
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/stations", params)
		c.printResult(data)
		return nil
	}
	station, err := c.sdk.CreateStation(c.ctx(), params)
	if err != nil {
		return err
	}
	stationID := station.ID
	productID := flagVal(os.Args, "--product")
	revisionID := flagVal(os.Args, "--revision")
	programID := flagVal(os.Args, "--program")
	if stationID != "" {
		if productID != "" {
			if err := c.sdk.AssignStationProduct(c.ctx(), stationID, productID); err != nil {
				fmt.Fprintf(os.Stderr, "warning: assign product failed: %v\n", err)
			}
		}
		if revisionID != "" {
			if err := c.sdk.AssignStationRevision(c.ctx(), stationID, revisionID); err != nil {
				fmt.Fprintf(os.Stderr, "warning: assign revision failed: %v\n", err)
			}
		}
		if programID != "" {
			if err := c.sdk.AssignStationProgram(c.ctx(), stationID, programID); err != nil {
				fmt.Fprintf(os.Stderr, "warning: assign program failed: %v\n", err)
			}
		}
	}
	c.printAnyResult(station,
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
	station, err := c.sdk.GetStation(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(station,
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
	var params anandfactory.StationUpdateParams
	hasUpdate := false
	for _, a := range args[1:] {
		parts := strings.SplitN(a, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid field: %s (use field=value)", a)
		}
		switch parts[0] {
		case "location":
			params.Location = parts[1]
			hasUpdate = true
		case "operator":
			params.Operator = parts[1]
			hasUpdate = true
		default:
			return fmt.Errorf("unknown field: %s (valid: location, operator)", parts[0])
		}
	}
	if !hasUpdate {
		return fmt.Errorf("no fields to update")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("PUT", "/stations/"+id, params)
		c.printResult(data)
		return nil
	}
	station, err := c.sdk.UpdateStation(c.ctx(), id, params)
	if err != nil {
		return err
	}
	c.printAnyResult(station)
	return nil
}

func cmdStationDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations delete <station_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", "/stations/"+id, nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.DeleteStation(c.ctx(), id); err != nil {
		return err
	}
	fmt.Println("Station deleted.")
	return nil
}

func cmdStationAssign(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: stations assign <station_id> <product|revision|program> <id>")
	}
	stationID, kind, targetID := args[0], args[1], args[2]
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/stations/"+stationID+"/"+kind+"s/"+targetID, nil)
		c.printResult(data)
		return nil
	}
	switch kind {
	case "product":
		if err := c.sdk.AssignStationProduct(c.ctx(), stationID, targetID); err != nil {
			return err
		}
	case "revision":
		if err := c.sdk.AssignStationRevision(c.ctx(), stationID, targetID); err != nil {
			return err
		}
	case "program":
		if err := c.sdk.AssignStationProgram(c.ctx(), stationID, targetID); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown type: %s (valid: product, revision, program)", kind)
	}
	fmt.Printf("Assigned %s to station.\n", kind)
	return nil
}

func cmdStationUnassign(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: stations unassign <station_id> <product|revision|program> <id>")
	}
	stationID, kind, targetID := args[0], args[1], args[2]
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", "/stations/"+stationID+"/"+kind+"s/"+targetID, nil)
		c.printResult(data)
		return nil
	}
	switch kind {
	case "product":
		if err := c.sdk.UnassignStationProduct(c.ctx(), stationID, targetID); err != nil {
			return err
		}
	case "revision":
		if err := c.sdk.UnassignStationRevision(c.ctx(), stationID, targetID); err != nil {
			return err
		}
	case "program":
		if err := c.sdk.UnassignStationProgram(c.ctx(), stationID, targetID); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown type: %s (valid: product, revision, program)", kind)
	}
	fmt.Printf("Unassigned %s from station.\n", kind)
	return nil
}

func cmdStationBuild(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations build <station_id> <target> [--program <id>] [--release <id>] [--version <ver>]\n  targets: linux-amd64, linux-arm64, windows-386, windows-amd64, windows-arm64, darwin-amd64, darwin-arm64, all\n  --release  build a specific release (by ID, including drafts)\n  --version  build a specific release (by version string)")
	}
	target := "linux-amd64"
	if len(args) > 1 {
		target = args[1]
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/stations/"+id+"/build/"+target, nil)
		c.printResult(data)
		return nil
	}
	var opts *anandfactory.BuildOpts
	if programID := flagVal(os.Args, "--program"); programID != "" {
		opts = &anandfactory.BuildOpts{ProgramID: programID}
	}
	if releaseID := flagVal(os.Args, "--release"); releaseID != "" {
		if opts == nil {
			opts = &anandfactory.BuildOpts{}
		}
		opts.ReleaseID = releaseID
	}
	if ver := flagVal(os.Args, "--version"); ver != "" {
		if opts == nil {
			opts = &anandfactory.BuildOpts{}
		}
		opts.Version = ver
	}
	if !c.jsonOutput {
		fmt.Fprintf(os.Stderr, "Building %s for station %s...\n", target, id)
	}
	bc := []string{fmt.Sprintf("anandfactory stations download %s %s", id, target)}
	result, err := c.sdk.BuildStation(c.ctx(), id, target, opts)
	if !c.jsonOutput {
		fmt.Fprintf(os.Stderr, "\r\033[K")
	}
	if err != nil {
		return err
	}
	c.printAnyResult(result, bc...)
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
	destPath := userDest
	if destPath == "" {
		destPath = fmt.Sprintf("station-%s-%s.zip", id[:min(8, len(id))], target)
	}
	var dlOpts *anandfactory.BuildOpts
	if programID := flagVal(os.Args, "--program"); programID != "" {
		dlOpts = &anandfactory.BuildOpts{ProgramID: programID}
	}
	if !c.jsonOutput {
		fmt.Fprintf(os.Stderr, "Downloading %s for station %s...\n", target, id)
	}
	if err := c.sdk.DownloadStationBinary(c.ctx(), id, target, destPath, dlOpts); err != nil {
		return err
	}
	fmt.Printf("Downloaded to %s\n", destPath)
	return nil
}

// --- Program Releases ---

func cmdProgramReleaseList(c *client) error {
	releases, err := c.sdk.ListAllReleases(c.ctx(), nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(releases)
		return nil
	}
	if len(releases) == 0 {
		fmt.Println("No program releases found.")
		return nil
	}
	var rows [][]string
	for _, r := range releases {
		rows = append(rows, []string{truncID(r.ID), r.Version, r.Status, parseTime(r.CreatedAt.Format("2006-01-02T15:04:05Z"))})
	}
	c.printTable([]string{"ID", "VERSION", "STATUS", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d release(s). Use --json for full detail.\n", len(releases))
	return nil
}

func cmdProgramReleaseGet(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: program-releases get <id>")
	}
	release, err := c.sdk.GetProgramRelease(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(release)
	return nil
}

func cmdProgramReleaseRuns(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: program-releases runs <id> [--verdict PASS|FAIL]")
	}
	runs, err := c.sdk.ListProgramReleaseRuns(c.ctx(), id, nil)
	if err != nil {
		return err
	}
	// Filter by verdict if specified
	verdict := flagVal(os.Args, "--verdict")
	if verdict != "" {
		var filtered []anandfactory.TestRun
		for _, r := range runs {
			if strings.EqualFold(r.Verdict, verdict) {
				filtered = append(filtered, r)
			}
		}
		runs = filtered
	}
	c.printAnyResult(runs)
	return nil
}

// --- Releases ---

func cmdReleaseList(c *client, args []string) error {
	programID, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: releases list <program_id>")
	}
	releases, err := c.sdk.ListReleases(c.ctx(), programID, nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(releases)
		return nil
	}
	if len(releases) == 0 {
		fmt.Println("No releases found.")
		return nil
	}
	var rows [][]string
	for _, r := range releases {
		rows = append(rows, []string{truncID(r.ID), r.Version, r.Status, r.BuildRef, parseTime(r.CreatedAt.Format("2006-01-02T15:04:05Z"))})
	}
	c.printTable([]string{"ID", "VERSION", "STATUS", "REF", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d release(s). Use --json for full detail.\n", len(releases))
	return nil
}

func cmdReleaseCreate(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: releases create <program_id> <version> [notes=<text>] [build_ref=<ref>]\n       releases create <program_id> version=<ver> [notes=<text>] [build_ref=<ref>]\n       to publish: releases publish <id>")
	}
	var params anandfactory.ReleaseCreateParams
	if strings.Contains(args[1], "=") {
		for _, arg := range args[1:] {
			parts := strings.SplitN(arg, "=", 2)
			if len(parts) == 2 {
				switch parts[0] {
				case "version":
					params.Version = parts[1]
				case "notes":
					params.Notes = parts[1]
				case "build_ref":
					params.BuildRef = parts[1]
				case "status":
					return fmt.Errorf("status cannot be set at creation — use 'releases publish <id>' after a successful test run")
				default:
					return fmt.Errorf("unknown parameter %q (valid: version, notes, build_ref)", parts[0])
				}
			}
		}
	} else {
		params.Version = args[1]
		for _, arg := range args[2:] {
			parts := strings.SplitN(arg, "=", 2)
			if len(parts) == 2 {
				switch parts[0] {
				case "notes":
					params.Notes = parts[1]
				case "build_ref":
					params.BuildRef = parts[1]
				case "status":
					return fmt.Errorf("status cannot be set at creation — use 'releases publish <id>' after a successful test run")
				default:
					return fmt.Errorf("unknown parameter %q (valid: notes, build_ref)", parts[0])
				}
			}
		}
	}
	if params.Version == "" {
		return fmt.Errorf("version is required: releases create <program_id> version=<ver>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/programs/"+args[0]+"/releases", params)
		c.printResult(data)
		return nil
	}
	release, err := c.sdk.CreateRelease(c.ctx(), args[0], params)
	if err != nil {
		return err
	}
	c.printAnyResult(release,
		"anandfactory releases publish <id>",
		"anandfactory stations build <station_id> <target>",
	)
	return nil
}

func cmdReleaseGet(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: releases get <release_id>")
	}
	release, err := c.sdk.GetRelease(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(release)
	return nil
}

func cmdReleaseUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: releases update <release_id> [notes=<text>] [build_ref=<ref>] [git_commit=<sha>]\n       to publish: releases publish <release_id>")
	}
	var params anandfactory.ReleaseUpdateParams
	hasUpdate := false
	for _, arg := range args[1:] {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) == 2 {
			switch parts[0] {
			case "status":
				return fmt.Errorf("status cannot be changed via update — use 'releases publish <id>' instead")
			case "notes":
				params.Notes = parts[1]
				hasUpdate = true
			case "git_commit":
				params.GitCommit = parts[1]
				hasUpdate = true
			}
		}
	}
	if !hasUpdate {
		return fmt.Errorf("no fields to update")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("PATCH", "/releases/"+id, params)
		c.printResult(data)
		return nil
	}
	release, err := c.sdk.UpdateRelease(c.ctx(), id, params)
	if err != nil {
		return err
	}
	c.printAnyResult(release)
	return nil
}

func cmdReleaseDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: releases delete <release_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", "/releases/"+id, nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.DeleteRelease(c.ctx(), id); err != nil {
		return err
	}
	fmt.Println("Release deleted.")
	return nil
}

func cmdReleasePublish(c *client, args []string) error {
	id, err := needArg(args, 0, "release ID")
	if err != nil {
		return fmt.Errorf("usage: releases publish <release_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/releases/"+id+"/publish", nil)
		c.printResult(data)
		return nil
	}
	result, err := c.sdk.PublishRelease(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(result, "anandfactory releases list <program_id>", "anandfactory stations build <station_id> <target>")
	return nil
}

func cmdReleaseLatest(c *client, args []string) error {
	programID, err := needArg(args, 0, "program ID")
	if err != nil {
		return fmt.Errorf("usage: releases latest <program_id>")
	}
	release, err := c.sdk.LatestRelease(c.ctx(), programID)
	if err != nil {
		return err
	}
	c.printAnyResult(release)
	return nil
}

// --- Station Access ---

func cmdStationAccessList(c *client, args []string) error {
	stationID, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: station-access list <station_id>")
	}
	acl, err := c.sdk.ListStationAccess(c.ctx(), stationID, nil)
	if err != nil {
		return err
	}
	c.printAnyResult(acl)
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
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/stations/"+stationID+"/access", map[string]string{"org_id": orgID, "role": role})
		c.printResult(data)
		return nil
	}
	if err := c.sdk.GrantStationAccess(c.ctx(), stationID, orgID, role); err != nil {
		return err
	}
	fmt.Println("Access granted.")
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
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", "/stations/"+stationID+"/access/"+orgID, nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.RevokeStationAccess(c.ctx(), stationID, orgID); err != nil {
		return err
	}
	fmt.Println("Access revoked.")
	return nil
}

// --- Build Config ---

func cmdStationBuildConfig(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations build-config <station_id>")
	}
	cfg, err := c.sdk.GetBuildConfig(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(cfg)
	return nil
}

func cmdStationDevEnv(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations dev-env <station_id> --program <id-or-name>")
	}
	program := flagVal(os.Args, "--program")
	if program == "" {
		return fmt.Errorf("--program <id-or-name> is required")
	}
	data, err := c.sdk.GetDevEnv(c.ctx(), id, program)
	if err != nil {
		return err
	}
	fmt.Print(string(data))
	return nil
}

func cmdStationEncryptUpload(c *client, args []string) error {
	runDir, err := needArg(args, 0, "run directory")
	if err != nil {
		return fmt.Errorf("usage: stations encrypt-upload <run_dir> --public-key <age_public_key>")
	}
	publicKey := flagVal(os.Args, "--public-key")
	if publicKey == "" {
		publicKey = os.Getenv("ANF_PUBLIC_KEY")
	}
	if publicKey == "" {
		return fmt.Errorf("--public-key or ANF_PUBLIC_KEY env var required")
	}
	result, err := c.sdk.EncryptAndUpload(c.ctx(), runDir, publicKey)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdStationEncrypt(c *client, args []string) error {
	runDir, err := needArg(args, 0, "run directory")
	if err != nil {
		return fmt.Errorf("usage: stations encrypt <run_dir> [output_path] --public-key <age_public_key>")
	}
	publicKey := flagVal(os.Args, "--public-key")
	if publicKey == "" {
		publicKey = os.Getenv("ANF_PUBLIC_KEY")
	}
	if publicKey == "" {
		return fmt.Errorf("--public-key or ANF_PUBLIC_KEY env var required")
	}
	outPath := ""
	if len(args) > 1 {
		outPath = args[1]
	}
	if outPath == "" {
		outPath = filepath.Base(runDir) + ".age"
	}
	if err := anandfactory.EncryptRunDir(runDir, publicKey, outPath); err != nil {
		return err
	}
	fmt.Println(outPath)
	return nil
}

func cmdStationUploadAge(c *client, args []string) error {
	agePath, err := needArg(args, 0, ".age file path")
	if err != nil {
		return fmt.Errorf("usage: stations upload-age <file.age>")
	}
	result, err := c.sdk.UploadAgeFile(c.ctx(), agePath)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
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
	if v := flagVal(os.Args, "--device-id"); v != "" {
		params.Set("device_id", v)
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
		"anandfactory runs list --device-id <device_id_or_uuid>",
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
	run, err := c.sdk.GetRun(c.ctx(), stationID, runID)
	if err != nil {
		return err
	}
	c.printAnyResult(run)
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
			warnings = append(warnings, "no \"serial\" or \"device_id\" — run will be accepted but not linked to a device until provisioning")
		} else if serial == "" && deviceID != "" {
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
	orgs, err := c.sdk.ListOrgs(c.ctx(), nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(orgs)
		return nil
	}
	if len(orgs) == 0 {
		fmt.Println("No organizations found.")
		return nil
	}
	var rows [][]string
	for _, o := range orgs {
		rows = append(rows, []string{truncID(o.ID), o.Name, parseTime(o.CreatedAt.Format("2006-01-02T15:04:05Z"))})
	}
	c.printTable([]string{"ID", "NAME", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d org(s). Use --json for full detail.\n", len(orgs))
	return nil
}

func cmdOrgCreate(c *client, args []string) error {
	name, err := needArg(args, 0, "name")
	if err != nil {
		return fmt.Errorf("usage: orgs create <name>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/orgs", map[string]string{"name": name})
		c.printResult(data)
		return nil
	}
	org, err := c.sdk.CreateOrg(c.ctx(), name)
	if err != nil {
		return err
	}
	c.printAnyResult(org)
	return nil
}

func cmdOrgGet(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs get <org_id>")
	}
	org, err := c.sdk.GetOrg(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(org)
	return nil
}

func cmdOrgRegen(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs regen <org_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/orgs/"+id+"/regen", nil)
		c.printResult(data)
		return nil
	}
	token, err := c.sdk.RegenOrgToken(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(map[string]string{"token": token})
	return nil
}

func cmdOrgDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs delete <org_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", "/orgs/"+id, nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.DeleteOrg(c.ctx(), id); err != nil {
		return err
	}
	fmt.Println("Organization deleted.")
	return nil
}

func cmdOrgLogoUpload(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: orgs logo <org_id> <logo_file>")
	}
	orgID := args[0]
	logoFile := args[1]
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/orgs/"+orgID+"/logo", map[string]string{"file": logoFile})
		c.printResult(data)
		return nil
	}
	if err := c.sdk.UploadOrgLogo(c.ctx(), orgID, logoFile); err != nil {
		return err
	}
	fmt.Println("Logo uploaded.")
	return nil
}

func cmdOrgUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs update <org_id> [name=X]")
	}
	body := map[string]any{}
	for _, arg := range os.Args[1:] {
		if k, v, ok := strings.Cut(arg, "="); ok {
			switch k {
			case "name":
				body["name"] = v
			}
		}
	}
	if len(body) == 0 {
		return fmt.Errorf("nothing to update — use name=X")
	}
	data, err := c.raw.Patch(c.ctx(), "/orgs/"+id, body)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdOrgMfgList(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs manufacturers list <org_id>")
	}
	data, err := c.raw.Get(c.ctx(), "/orgs/"+id+"/manufacturers")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdOrgMfgAdd(c *client, args []string) error {
	if len(args) < 4 {
		return fmt.Errorf("usage: orgs manufacturers add <org_id> <other_org_id> <role: manufacturer|brand> <mfg_code>")
	}
	body := map[string]string{
		"other_org_id": args[1],
		"role":         args[2],
		"mfg_code":     args[3],
	}
	data, err := c.raw.Post(c.ctx(), "/orgs/"+args[0]+"/manufacturers", body)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdOrgMfgRemove(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: orgs manufacturers remove <org_id> <other_org_id>")
	}
	data, err := c.raw.Delete(c.ctx(), "/orgs/"+args[0]+"/manufacturers/"+args[1])
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Org Storage ---

func cmdOrgStorageGet(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs storage get <org_id>")
	}
	cfg, err := c.sdk.GetOrgStorage(c.ctx(), id)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(cfg)
		return nil
	}
	if !cfg.Configured {
		fmt.Println("No storage configuration found for this org.")
		return nil
	}
	fmt.Printf("Provider:    %s\n", cfg.Provider)
	fmt.Printf("Bucket:      %s\n", cfg.Bucket)
	if cfg.Region != "" {
		fmt.Printf("Region:      %s\n", cfg.Region)
	}
	fmt.Printf("Auth:        %s\n", cfg.AuthMethod)
	if cfg.RoleARN != "" {
		fmt.Printf("Role ARN:    %s\n", cfg.RoleARN)
	}
	if cfg.ExternalID != "" {
		fmt.Printf("External ID: %s\n", cfg.ExternalID)
	}
	if cfg.CDNURL != "" {
		fmt.Printf("CDN URL:     %s\n", cfg.CDNURL)
	}
	fmt.Printf("Status:      %s\n", cfg.Status)
	fmt.Printf("Created:     %s\n", cfg.CreatedAt)
	fmt.Printf("Updated:     %s\n", cfg.UpdatedAt)
	return nil
}

func cmdOrgStorageSet(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs storage set <org_id> --provider <gcs|s3> --bucket <name> [--region <r>] [--cdn-url <url>] [--gcs-credentials <json>] [--s3-access-key <k>] [--s3-secret-key <k>]")
	}
	req := anandfactory.OrgStorageSetRequest{
		Provider:       flagVal(os.Args, "--provider"),
		Bucket:         flagVal(os.Args, "--bucket"),
		Region:         flagVal(os.Args, "--region"),
		AuthMethod:     flagVal(os.Args, "--auth-method"),
		CDNURL:         flagVal(os.Args, "--cdn-url"),
		CDNSignKey:     flagVal(os.Args, "--cdn-sign-key"),
		GCSCredentials: flagVal(os.Args, "--gcs-credentials"),
		S3AccessKey:    flagVal(os.Args, "--s3-access-key"),
		S3SecretKey:    flagVal(os.Args, "--s3-secret-key"),
		RoleARN:        flagVal(os.Args, "--role-arn"),
		ExternalID:     flagVal(os.Args, "--external-id"),
	}
	if req.Provider == "" || req.Bucket == "" {
		return fmt.Errorf("--provider and --bucket are required")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("PUT", "/orgs/"+id+"/storage", req)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.SetOrgStorage(c.ctx(), id, req); err != nil {
		return err
	}
	fmt.Println("Storage configuration saved.")
	return nil
}

func cmdOrgStorageDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs storage delete <org_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", "/orgs/"+id+"/storage", nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.DeleteOrgStorage(c.ctx(), id); err != nil {
		return err
	}
	fmt.Println("Storage configuration removed.")
	return nil
}

func cmdOrgStorageTest(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs storage test <org_id>")
	}
	result, err := c.sdk.TestOrgStorage(c.ctx(), id)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(result)
		return nil
	}
	if result.Status == "pass" {
		fmt.Println("Connection test passed.")
	} else {
		fmt.Printf("Connection test failed: %s\n", result.Error)
	}
	return nil
}

func cmdOrgStorageFailover(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs storage failover <org_id>")
	}
	status, err := c.sdk.GetOrgStorageStatus(c.ctx(), id)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(status)
		return nil
	}
	fmt.Printf("Total keys: %d\n", status.TotalKeys)
	fmt.Printf("Pending platform keys: %d\n", status.Pending)
	return nil
}

func cmdOrgStorageMigrate(c *client, args []string) error {
	id, err := needArg(args, 0, "org ID")
	if err != nil {
		return fmt.Errorf("usage: orgs storage migrate <org_id>")
	}
	result, err := c.sdk.MigrateOrgStorage(c.ctx(), id)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(result)
		return nil
	}
	fmt.Printf("Status: %s\n", result.Status)
	fmt.Printf("Pending keys: %d\n", result.Pending)
	if result.TaskID > 0 {
		fmt.Printf("Task ID: %d\n", result.TaskID)
	}
	return nil
}

// --- Roles ---

func cmdRoleList(c *client) error {
	roles, err := c.sdk.ListRoles(c.ctx(), nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(roles)
		return nil
	}
	if len(roles) == 0 {
		fmt.Println("No roles found.")
		return nil
	}
	var rows [][]string
	for _, r := range roles {
		rows = append(rows, []string{r.ID, r.Name})
	}
	c.printTable([]string{"ID", "NAME"}, rows)
	return nil
}

func cmdRoleGet(c *client, args []string) error {
	id, err := needArg(args, 0, "role ID")
	if err != nil {
		return fmt.Errorf("usage: roles get <role_id>")
	}
	role, err := c.sdk.GetRole(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(role)
	return nil
}

// --- Revision-Program management ---

func cmdRevisionProgramList(c *client, args []string) error {
	revID, err := needArg(args, 0, "revision ID")
	if err != nil {
		return fmt.Errorf("usage: revision-programs list <revision_id>")
	}
	programs, err := c.sdk.ListRevisionPrograms(c.ctx(), revID, nil)
	if err != nil {
		return err
	}
	c.printAnyResult(programs)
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
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/revisions/"+revID+"/programs/"+progID, nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.AssignRevisionProgram(c.ctx(), revID, progID); err != nil {
		return err
	}
	fmt.Println("Program assigned to revision.")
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
	if c.dryRun {
		data, _ := c.dryRunResult("DELETE", "/revisions/"+revID+"/programs/"+progID, nil)
		c.printResult(data)
		return nil
	}
	if err := c.sdk.UnassignRevisionProgram(c.ctx(), revID, progID); err != nil {
		return err
	}
	fmt.Println("Program unassigned from revision.")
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
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/releases/"+id+"/source", map[string]string{"file": filePath})
		c.printResult(data)
		return nil
	}
	release, err := c.sdk.UploadReleaseSource(c.ctx(), id, filePath)
	if err != nil {
		return err
	}
	c.printAnyResult(release)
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
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/releases/"+id+"/binary", map[string]string{"file": filePath})
		c.printResult(data)
		return nil
	}
	release, err := c.sdk.UploadReleaseBinary(c.ctx(), id, filePath)
	if err != nil {
		return err
	}
	c.printAnyResult(release)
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
	patches, err := c.sdk.ListPatches(c.ctx(), revID, nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(patches)
		return nil
	}
	if len(patches) == 0 {
		fmt.Println("No patches found.")
		return nil
	}
	var rows [][]string
	for _, p := range patches {
		rows = append(rows, []string{truncID(p.ID), p.Subject, p.Status, parseTime(p.CreatedAt.Format("2006-01-02T15:04:05Z"))})
	}
	c.printTable([]string{"ID", "SUBJECT", "STATUS", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d patch(es). Use --json for full detail.\n", len(patches))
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
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/revisions/"+revID+"/patches", map[string]string{"subject": subject, "body": body})
		c.printResult(data)
		return nil
	}
	patch, err := c.sdk.CreatePatch(c.ctx(), revID, anandfactory.PatchCreateParams{
		Subject: subject,
		Body:    body,
	})
	if err != nil {
		return err
	}
	c.printAnyResult(patch, "patches upload <patch_id> <file>", "patches comment <patch_id> <message>", "patches submit <patch_id>")
	return nil
}

func cmdRevPatchShow(c *client, args []string) error {
	id, err := needArg(args, 0, "patch ID")
	if err != nil {
		return fmt.Errorf("usage: patches show <patch_id>")
	}
	patch, err := c.sdk.GetPatch(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(patch)
	return nil
}

func cmdRevPatchUpdate(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: patches update <patch_id> subject=<text> [body=<text>]")
	}
	id := args[0]
	params := anandfactory.PatchCreateParams{}
	for _, a := range args[1:] {
		parts := strings.SplitN(a, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid key=value: %s", a)
		}
		switch parts[0] {
		case "subject":
			params.Subject = parts[1]
		case "body":
			params.Body = parts[1]
		default:
			return fmt.Errorf("unknown field: %s (valid: subject, body)", parts[0])
		}
	}
	patch, err := c.sdk.UpdatePatch(c.ctx(), id, params)
	if err != nil {
		return err
	}
	c.printAnyResult(patch)
	return nil
}

func cmdRevPatchUpload(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: patches upload <patch_id> <file> [--replaces <file_id>]")
	}
	patchID := args[0]
	filePath := args[1]
	replacesStr := flagVal(os.Args, "--replaces")
	var replacesID *string
	if replacesStr != "" {
		replacesID = &replacesStr
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/patches/"+patchID+"/files", map[string]string{"file": filePath})
		c.printResult(data)
		return nil
	}
	pf, err := c.sdk.UploadPatchFile(c.ctx(), patchID, filePath, replacesID)
	if err != nil {
		return err
	}
	c.printAnyResult(pf)
	return nil
}

func cmdRevPatchComment(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: patches comment <patch_id> [--attach <file> ...] <message>")
	}
	patchID := args[0]
	var files []string
	var msgParts []string
	for i := 1; i < len(args); i++ {
		if args[i] == "--attach" && i+1 < len(args) {
			files = append(files, args[i+1])
			i++
		} else {
			msgParts = append(msgParts, args[i])
		}
	}
	message := strings.Join(msgParts, " ")
	if message == "" {
		return fmt.Errorf("message body required")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/patches/"+patchID+"/comments", map[string]string{"body": message})
		c.printResult(data)
		return nil
	}
	var result *anandfactory.CommentResult
	var err error
	if len(files) > 0 {
		result, err = c.sdk.CreatePatchCommentWithFiles(c.ctx(), patchID, message, files)
	} else {
		result, err = c.sdk.CreatePatchComment(c.ctx(), patchID, message)
	}
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdRevPatchLinkRun(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: patches link-run <patch_id> <run_id>")
	}
	patchID := args[0]
	runID := args[1]
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/patches/"+patchID+"/runs", map[string]string{"test_run_id": runID})
		c.printResult(data)
		return nil
	}
	if err := c.sdk.LinkPatchRun(c.ctx(), patchID, runID); err != nil {
		return err
	}
	fmt.Println("Run linked to patch.")
	return nil
}

func cmdRevPatchSubmit(c *client, args []string) error {
	id, err := needArg(args, 0, "patch ID")
	if err != nil {
		return fmt.Errorf("usage: patches submit <patch_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/patches/"+id+"/submit", nil)
		c.printResult(data)
		return nil
	}
	patch, err := c.sdk.SubmitPatch(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(patch)
	return nil
}

func cmdRevPatchApply(c *client, args []string) error {
	id, err := needArg(args, 0, "patch ID")
	if err != nil {
		return fmt.Errorf("usage: patches apply <patch_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/patches/"+id+"/apply", nil)
		c.printResult(data)
		return nil
	}
	patch, err := c.sdk.ApplyPatch(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(patch)
	return nil
}

func cmdRevPatchReject(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: patches reject <patch_id> <reason>")
	}
	patchID := args[0]
	reason := strings.Join(args[1:], " ")
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/patches/"+patchID+"/reject", map[string]string{"reason": reason})
		c.printResult(data)
		return nil
	}
	patch, err := c.sdk.RejectPatch(c.ctx(), patchID, reason)
	if err != nil {
		return err
	}
	c.printAnyResult(patch)
	return nil
}

func cmdRevPatchResubmit(c *client, args []string) error {
	id, err := needArg(args, 0, "patch ID")
	if err != nil {
		return fmt.Errorf("usage: patches resubmit <patch_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/patches/"+id+"/resubmit", nil)
		c.printResult(data)
		return nil
	}
	patch, err := c.sdk.ResubmitPatch(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(patch, "patches upload <new_patch_id> <file>", "patches submit <new_patch_id>")
	return nil
}

func cmdRevPatchFiles(c *client, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: patches files <list|delete> <patch_id> [file_id]")
	}
	switch args[0] {
	case "list", "ls":
		patchID, err := needArg(args, 1, "patch ID")
		if err != nil {
			return fmt.Errorf("usage: patches files list <patch_id>")
		}
		files, err := c.sdk.ListPatchFiles(c.ctx(), patchID, nil)
		if err != nil {
			return err
		}
		if c.jsonOutput {
			c.printAnyResult(files)
			return nil
		}
		if len(files) == 0 {
			fmt.Println("No files on this patch.")
			return nil
		}
		rows := [][]string{}
		for _, f := range files {
			hash := ""
			if f.ContentHash != "" && len(f.ContentHash) > 12 {
				hash = f.ContentHash[:12]
			}
			replaces := ""
			if f.ReplacesFileID != "" && len(f.ReplacesFileID) >= 8 {
				replaces = f.ReplacesFileID[:8]
			}
			rows = append(rows, []string{truncID(f.ID), f.Filename, fmt.Sprintf("%d", f.Size), hash, replaces, f.CreatedAt.Format("2006-01-02 15:04")})
		}
		c.printTable([]string{"ID", "Filename", "Size", "Hash", "Replaces", "Created"}, rows)
		return nil
	case "delete", "rm":
		patchID, err := needArg(args, 1, "patch ID")
		if err != nil {
			return fmt.Errorf("usage: patches files delete <patch_id> <file_id>")
		}
		fileID, err := needArg(args, 2, "file ID")
		if err != nil {
			return fmt.Errorf("usage: patches files delete <patch_id> <file_id>")
		}
		if err := c.sdk.DeletePatchFile(c.ctx(), patchID, fileID); err != nil {
			return err
		}
		fmt.Println("Deleted.")
		return nil
	default:
		return fmt.Errorf("unknown subcommand: patches files %s (valid: list, delete)", args[0])
	}
}

// --- Identity ---

func cmdWhoami(c *client) error {
	me, err := c.sdk.WhoAmI(c.ctx())
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(me)
		return nil
	}
	if me.OrgName != "" {
		fmt.Printf("Org:          %s\n", me.OrgName)
	}
	if me.AdminName != "" {
		fmt.Printf("Admin:        %s\n", me.AdminName)
	}
	fmt.Printf("Token Type:   %s\n", me.TokenType)
	if me.TokenPrefix != "" {
		fmt.Printf("Token Prefix: %s\n", me.TokenPrefix)
	}
	if me.Email != "" {
		status := "not verified"
		if me.EmailVerified {
			status = "verified"
		}
		fmt.Printf("Email:        %s (%s)\n", me.Email, status)
	} else {
		fmt.Printf("Email:        (not set)\n")
	}
	if !me.EmailVerified {
		fmt.Printf("\nTo verify (optional): anandfactory auth verify <your-email>\n")
	}
	return nil
}

func cmdLogin(c *client, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: anandfactory auth login <email>")
	}
	email := strings.ToLower(strings.TrimSpace(args[0]))

	data, err := c.post("/auth/login", map[string]string{"email": email})
	if err != nil {
		return fmt.Errorf("login request failed: %w", err)
	}
	if c.jsonOutput {
		c.printJSON(data)
		return nil
	}
	var resp map[string]any
	json.Unmarshal(data, &resp)
	code := jsonStr(resp, "code")
	mailto := jsonStr(resp, "mailto")

	fmt.Printf("Login code for %s\n\n", email)
	fmt.Printf("Send an email to hello@anandfactory.com with this exact subject:\n\n")
	fmt.Printf("  %s\n\n", code)
	if mailto != "" {
		fmt.Printf("Or open this link:\n  %s\n\n", mailto)
	}
	fmt.Printf("Waiting for email verification")

	for i := 0; i < 120; i++ {
		time.Sleep(3 * time.Second)
		fmt.Printf(".")
		checkData, err := c.get("/auth/login/check/" + code)
		if err != nil {
			continue
		}
		var check map[string]any
		json.Unmarshal(checkData, &check)
		if ready, _ := check["ready"].(bool); ready {
			token := jsonStr(check, "token")
			if token == "" {
				return fmt.Errorf("\nlogin succeeded but no token returned")
			}
			cfg := loadClientConfig()
			if cfg == nil {
				cfg = &clientConfig{}
			}
			cfg.Token = token
			if err := saveClientConfig(cfg); err != nil {
				return fmt.Errorf("\nlogin succeeded but failed to save config: %w", err)
			}
			fmt.Printf("\nLogged in! Token saved to %s\n", configPath())
			return nil
		}
	}
	return fmt.Errorf("\ntimed out waiting for email (6 minutes). Try again.")
}

func cmdVerify(c *client, args []string) error {
	if len(args) > 0 {
		email := args[0]
		data, err := c.patch("/auth/email", map[string]string{"email": email})
		if err != nil {
			return err
		}
		if c.jsonOutput {
			c.printJSON(data)
		} else {
			fmt.Printf("Email set to %s\n", email)
		}
	}

	data, err := c.get("/auth/verify")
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
		return fmt.Errorf("no email set — run: anandfactory auth verify <your-email>")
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
	sets, err := c.sdk.ListProgramPatchSets(c.ctx(), progID, nil)
	if err != nil {
		return err
	}
	c.printAnyResult(sets)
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
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/stations/"+id+"/builds", map[string]string{"target": target, "file": filePath})
		c.printResult(data)
		return nil
	}
	result, err := c.sdk.UploadBuild(c.ctx(), id, filePath, target)
	if err != nil {
		return err
	}
	c.printResult([]byte(result))
	return nil
}

// --- Station Upload Run ---

func cmdStationUploadRun(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations upload-run <station_id> <manifest_path> [results_path] [report_path] [log_path]")
	}
	manifestPath, err := needArg(args, 1, "manifest file path")
	if err != nil {
		return fmt.Errorf("usage: stations upload-run <station_id> <manifest_path> [results_path] [report_path] [log_path]")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/stations/"+id+"/runs", map[string]string{"manifest": manifestPath})
		c.printResult(data)
		return nil
	}
	var opts *anandfactory.UploadRunOptions
	if len(args) > 2 {
		opts = &anandfactory.UploadRunOptions{}
		if len(args) > 2 {
			opts.ResultsPath = args[2]
		}
		if len(args) > 3 {
			opts.ReportPath = args[3]
		}
		if len(args) > 4 {
			opts.LogPath = args[4]
		}
	}
	run, err := c.sdk.UploadRun(c.ctx(), id, manifestPath, opts)
	if err != nil {
		return err
	}
	c.printAnyResult(run)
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
	params := anandfactory.ProvisionParams{
		PersistentID: args[1],
	}
	if v := flagVal(os.Args, "--program"); v != "" {
		params.ProgramID = v
	}
	if v := flagVal(os.Args, "--run"); v != "" {
		params.RunID = v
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
		params.HardwareIDs = hwIDs
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/stations/"+args[0]+"/provision", params)
		c.printResult(data)
		return nil
	}
	result, err := c.sdk.StationProvision(c.ctx(), args[0], params)
	if err != nil {
		return err
	}
	c.printAnyResult(result,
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
	runs, err := c.sdk.ListStationRuns(c.ctx(), id, nil)
	if err != nil {
		return err
	}
	c.printAnyResult(runs,
		"anandfactory runs get <station_id> <run_id>",
	)
	return nil
}

func cmdStationRunLog(c *client, args []string) error {
	id, err := needArg(args, 0, "station ID")
	if err != nil {
		return fmt.Errorf("usage: stations run-log <station_id> <run_id>")
	}
	runID, err := needArg(args, 1, "run ID")
	if err != nil {
		return fmt.Errorf("usage: stations run-log <station_id> <run_id>")
	}
	data, err := c.sdk.GetRunLog(c.ctx(), id, runID)
	if err != nil {
		return err
	}
	fmt.Print(string(data))
	return nil
}

// --- Devices ---

func cmdDeviceList(c *client, args []string) error {
	productID := flagVal(os.Args, "--product")
	if productID == "" && len(args) > 0 {
		productID = args[0]
	}
	devices, err := c.sdk.ListDevices(c.ctx(), productID, nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(devices)
		return nil
	}
	if len(devices) == 0 {
		fmt.Println("No devices found.")
		return nil
	}
	var rows [][]string
	for _, d := range devices {
		rows = append(rows, []string{truncID(d.ID), d.Serial, d.Status, parseTime(d.CreatedAt.Format("2006-01-02T15:04:05Z"))})
	}
	c.printTable([]string{"ID", "SERIAL", "STATUS", "CREATED"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d device(s). Use --json for full detail.\n", len(devices))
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
	device, err := c.sdk.GetDevice(c.ctx(), args[0])
	if err != nil {
		return err
	}
	c.printAnyResult(device)
	return nil
}

func cmdDeviceLookup(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: devices lookup <persistent_id> <product_id> | devices lookup serial=<serial> | devices lookup code=<activation_code>")
	}
	var params anandfactory.DeviceLookupParams
	if strings.HasPrefix(args[0], "serial=") {
		params.Serial = strings.TrimPrefix(args[0], "serial=")
	} else if strings.HasPrefix(args[0], "code=") {
		params.ActivationCode = strings.TrimPrefix(args[0], "code=")
	} else {
		if len(args) < 2 {
			return fmt.Errorf("usage: devices lookup <persistent_id> <product_id>")
		}
		params.PersistentID = args[0]
		params.ProductID = args[1]
	}
	device, err := c.sdk.LookupDevice(c.ctx(), params)
	if err != nil {
		return err
	}
	c.printAnyResult(device)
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
		return fmt.Errorf("usage: devices activate <serial> [activation_code]")
	}
	code := ""
	if len(args) > 1 {
		code = args[1]
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/devices/activate", map[string]string{"serial": serial, "activation_code": code})
		c.printResult(data)
		return nil
	}
	result, err := c.sdk.ActivateDevice(c.ctx(), serial, code)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdDeviceRecover(c *client, args []string) error {
	serial, err := needArg(args, 0, "serial")
	if err != nil {
		return fmt.Errorf("usage: devices recover <serial> <recovery_key>")
	}
	key, err := needArg(args, 1, "recovery_key")
	if err != nil {
		return fmt.Errorf("usage: devices recover <serial> <recovery_key>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/devices/recover", map[string]string{"serial": serial, "recovery_key": key})
		c.printResult(data)
		return nil
	}
	result, err := c.sdk.RecoverDevice(c.ctx(), serial, key)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdDeviceBind(c *client, args []string) error {
	serial, err := needArg(args, 0, "serial")
	if err != nil {
		return fmt.Errorf("usage: devices bind <serial> <bind_id>")
	}
	bindID, err := needArg(args, 1, "bind_id")
	if err != nil {
		return fmt.Errorf("usage: devices bind <serial> <bind_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/devices/bind", map[string]string{"serial": serial, "bind_id": bindID})
		c.printResult(data)
		return nil
	}
	result, err := c.sdk.BindDevice(c.ctx(), serial, bindID)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdDeviceUnbind(c *client, args []string) error {
	serial, err := needArg(args, 0, "serial")
	if err != nil {
		return fmt.Errorf("usage: devices unbind <serial>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/devices/unbind", map[string]string{"serial": serial})
		c.printResult(data)
		return nil
	}
	result, err := c.sdk.UnbindDevice(c.ctx(), serial)
	if err != nil {
		return err
	}
	c.printResult([]byte(*result))
	return nil
}

func cmdDeviceReset(c *client, args []string) error {
	id, err := needArg(args, 0, "device_id")
	if err != nil {
		return fmt.Errorf("usage: devices reset <device_id>")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", fmt.Sprintf("/devices/%s/reset", id), nil)
		c.printResult(data)
		return nil
	}
	result, err := c.sdk.ResetDevice(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printResult([]byte(*result))
	return nil
}

func cmdDeviceSession(c *client, args []string) error {
	service, err := needArg(args, 0, "service")
	if err != nil {
		return fmt.Errorf("usage: devices session <service>  (e.g. media, transcribe, invoke)")
	}
	if c.dryRun {
		data, _ := c.dryRunResult("POST", "/devices/sessions", map[string]string{"service": service})
		c.printResult(data)
		return nil
	}
	result, err := c.sdk.CreateDeviceSession(c.ctx(), service)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdDeviceHardwareSchema(c *client, args []string) error {
	id, err := needArg(args, 0, "product ID")
	if err != nil {
		return fmt.Errorf("usage: devices hardware-schema <product_id>")
	}
	schema, err := c.sdk.GetHardwareIDSchema(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(schema,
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

// --- Services ---

func cmdSvcInvoke(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: services invoke <provider_id> <model> <prompt> [--station <id>] [--program <id>] [--device <serial>] [--max-tokens <n>]")
	}
	providerID := args[0]
	model := args[1]
	prompt := args[2]
	stationID, programID, deviceSerial := "", "", ""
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
		case "--device":
			if i+1 < len(args) {
				deviceSerial = args[i+1]
				i++
			}
		case "--max-tokens":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &maxTokens)
				i++
			}
		}
	}

	req := anandfactory.InvokeRequest{
		ProviderID:   providerID,
		Model:        model,
		Messages:     []map[string]string{{"role": "user", "content": prompt}},
		MaxTokens:    maxTokens,
		StationID:    stationID,
		ProgramID:    programID,
		DeviceSerial: deviceSerial,
	}
	resp, err := c.sdk.Invoke(c.ctx(), req)
	if err != nil {
		return err
	}
	data, _ := json.Marshal(resp)
	c.printResult(data)
	return nil
}

func cmdSvcProviderList(c *client) error {
	data, err := c.get("/services/providers")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data, "anandfactory services providers create ...", "anandfactory services providers get <id>")
		return nil
	}
	var providers []map[string]any
	json.Unmarshal(data, &providers)
	if len(providers) == 0 {
		fmt.Println("No service providers configured.")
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

func cmdSvcProviderCreate(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: services providers create <name> <provider> <api_key> [--org <id>] [--base-url <url>] [--models <m1,m2>]")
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
	data, err := c.post("/services/providers", body)
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory services providers list", "anandfactory services invoke <provider_id> <model> <prompt>")
	return nil
}

func cmdSvcProviderGet(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: services providers get <id>")
	}
	data, err := c.get("/services/providers/" + args[0])
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory services providers update <id> ...", "anandfactory services invoke <provider_id> <model> <prompt>")
	return nil
}

func cmdSvcProviderUpdate(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: services providers update <id> [--name <n>] [--api-key <k>] [--enabled true|false] [--models <m1,m2>]")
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
	data, err := c.patch("/services/providers/"+args[0], body)
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory services providers get "+args[0])
	return nil
}

func cmdSvcProviderDelete(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: services providers delete <id>")
	}
	data, err := c.del("/services/providers/" + args[0])
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory services providers list")
	return nil
}

func cmdSvcProviderInstructions(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: services providers instructions <id> [--creds]")
	}
	path := "/services/providers/" + args[0] + "/instructions"
	for _, a := range args[1:] {
		if a == "--creds" {
			path += "?creds=true"
		}
	}
	data, err := c.get(path)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var result map[string]any
	json.Unmarshal(data, &result)
	if inst, ok := result["instructions"].(string); ok && inst != "" {
		fmt.Println(inst)
	} else {
		fmt.Println("No instructions available for this provider.")
	}
	return nil
}

func cmdSvcUsageList(c *client) error {
	data, err := c.get("/services/usage")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data, "anandfactory services usage summary")
		return nil
	}
	var usage []map[string]any
	json.Unmarshal(data, &usage)
	if len(usage) == 0 {
		fmt.Println("No service usage recorded.")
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

func cmdSvcUsageSummary(c *client) error {
	data, err := c.get("/services/usage/summary")
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory services usage")
	return nil
}

func cmdSvcBillingSummaries(c *client) error {
	data, err := c.get("/services/billing/summaries")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdSvcBudgetGet(c *client, args []string) error {
	path := "/services/budgets"
	if len(args) > 0 {
		path += "?org_id=" + args[0]
	}
	data, err := c.get(path)
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory services budgets set <org_id> <limit_cents>")
	return nil
}

func cmdSvcBudgetSet(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: services budgets set <org_id> <monthly_limit_cents>")
	}
	var limitCents int
	fmt.Sscanf(args[1], "%d", &limitCents)
	data, err := c.put("/services/budgets", map[string]any{
		"org_id":              args[0],
		"monthly_limit_cents": limitCents,
	})
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory services budgets")
	return nil
}

func cmdSvcTranscribe(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: services transcribe <provider_id> <program_id> <audio_file> [--station <id>] [--device <serial>]")
	}
	providerID := args[0]
	programID := args[1]
	filePath := args[2]
	stationID, deviceSerial := "", ""
	for i := 3; i < len(args); i++ {
		switch args[i] {
		case "--station":
			if i+1 < len(args) {
				stationID = args[i+1]
				i++
			}
		case "--device":
			if i+1 < len(args) {
				deviceSerial = args[i+1]
				i++
			}
		}
	}
	resp, err := c.sdk.Transcribe(c.ctx(), providerID, programID, filePath, &anandfactory.TranscribeOptions{
		StationID:    stationID,
		DeviceSerial: deviceSerial,
	})
	if err != nil {
		return err
	}
	data, _ := json.Marshal(resp)
	c.printResult(data)
	return nil
}

func cmdSvcTranscribeRaw(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: services transcribe-raw <provider_id> <program_id> <audio_file> --codec <name> --sample-rate <hz> [--channels <n>] [--station <id>] [--device <serial>]")
	}
	providerID := args[0]
	programID := args[1]
	filePath := args[2]
	opts := &anandfactory.TranscribeRawOptions{Channels: 1}
	stationID, deviceSerial := "", ""
	for i := 3; i < len(args); i++ {
		switch args[i] {
		case "--codec":
			if i+1 < len(args) {
				opts.Codec = args[i+1]
				i++
			}
		case "--sample-rate":
			if i+1 < len(args) {
				n, _ := strconv.Atoi(args[i+1])
				opts.SampleRate = n
				i++
			}
		case "--channels":
			if i+1 < len(args) {
				n, _ := strconv.Atoi(args[i+1])
				opts.Channels = n
				i++
			}
		case "--station":
			if i+1 < len(args) {
				stationID = args[i+1]
				i++
			}
		case "--device":
			if i+1 < len(args) {
				deviceSerial = args[i+1]
				i++
			}
		}
	}
	opts.StationID = stationID
	opts.DeviceSerial = deviceSerial

	raw, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}
	resp, err := c.sdk.TranscribeRaw(c.ctx(), providerID, programID, [][]byte{raw}, opts)
	if err != nil {
		return err
	}
	data, _ := json.Marshal(resp)
	c.printResult(data)
	return nil
}

func cmdSvcCalibrate(c *client, args []string) error {
	if len(args) < 3 {
		return fmt.Errorf("usage: services calibrate <provider_id> <program_id> <image_file> [--station <id>] [--device <serial>]")
	}
	providerID := args[0]
	programID := args[1]
	filePath := args[2]
	stationID, deviceSerial := "", ""
	for i := 3; i < len(args); i++ {
		switch args[i] {
		case "--station":
			if i+1 < len(args) {
				stationID = args[i+1]
				i++
			}
		case "--device":
			if i+1 < len(args) {
				deviceSerial = args[i+1]
				i++
			}
		}
	}
	resp, err := c.sdk.Calibrate(c.ctx(), providerID, programID, filePath, &anandfactory.CalibrateOptions{
		StationID:    stationID,
		DeviceSerial: deviceSerial,
	})
	if err != nil {
		return err
	}
	data, _ := json.Marshal(resp)
	c.printResult(data)
	return nil
}

// --- Audit Logs ---

func cmdAuditLogs(c *client, args []string) error {
	filters := &anandfactory.AuditLogFilters{Limit: 50}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--action":
			if i+1 < len(args) {
				filters.Action = args[i+1]
				i++
			}
		case "--actor":
			if i+1 < len(args) {
				filters.Actor = args[i+1]
				i++
			}
		case "--since":
			if i+1 < len(args) {
				filters.Since = args[i+1]
				i++
			}
		case "--limit":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					filters.Limit = n
				}
				i++
			}
		}
	}
	if c.dryRun {
		data, _ := c.dryRunResult("GET", "/audit-logs", filters)
		c.printResult(data)
		return nil
	}
	logs, err := c.sdk.ListAuditLogs(c.ctx(), filters, nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(logs)
		return nil
	}
	if len(logs) == 0 {
		fmt.Println("No audit logs found.")
		return nil
	}
	var rows [][]string
	for _, l := range logs {
		ts := l.Timestamp.Format("2006-01-02 15:04:05")
		rows = append(rows, []string{ts, l.Action, l.ActorName, l.IP})
	}
	c.printTable([]string{"TIME", "ACTION", "ACTOR", "IP"}, rows)
	fmt.Fprintf(os.Stderr, "\n%d log(s). Use --json for full detail.\n", len(logs))
	return nil
}

// --- IAM: Members ---

func cmdPeopleList(c *client) error {
	people, err := c.sdk.ListPeople(c.ctx(), nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(people)
		return nil
	}
	if len(people) == 0 {
		fmt.Println("No people.")
		return nil
	}
	var rows [][]string
	for _, p := range people {
		verified := "no"
		if p.Verified {
			verified = "yes"
		}
		rows = append(rows, []string{p.ID[:8], p.Name, p.Email, verified})
	}
	c.printTable([]string{"ID", "NAME", "EMAIL", "VERIFIED"}, rows)
	return nil
}

func cmdPersonGet(c *client, args []string) error {
	id, err := needArg(args, 0, "person ID")
	if err != nil {
		return fmt.Errorf("usage: people get <person_id>")
	}
	detail, err := c.sdk.GetPerson(c.ctx(), id)
	if err != nil {
		return err
	}
	c.printAnyResult(detail)
	return nil
}

func cmdPersonUpdate(c *client, args []string) error {
	id, err := needArg(args, 0, "person ID")
	if err != nil {
		return fmt.Errorf("usage: people update <person_id> [name=<val>]")
	}
	updates := map[string]any{}
	for _, a := range args[1:] {
		parts := strings.SplitN(a, "=", 2)
		if len(parts) != 2 {
			continue
		}
		updates[parts[0]] = parts[1]
	}
	if len(updates) == 0 {
		return fmt.Errorf("no updates specified (name=)")
	}
	person, err := c.sdk.UpdatePerson(c.ctx(), id, updates)
	if err != nil {
		return err
	}
	c.printAnyResult(person)
	return nil
}

func cmdPersonRevoke(c *client, args []string) error {
	id, err := needArg(args, 0, "person ID")
	if err != nil {
		return fmt.Errorf("usage: people revoke <person_id>")
	}
	if err := c.sdk.RevokePerson(c.ctx(), id); err != nil {
		return err
	}
	fmt.Println("Person access revoked.")
	return nil
}

// --- IAM: Bindings ---

func cmdBindingList(c *client, args []string) error {
	pid, err := needArg(args, 0, "person ID")
	if err != nil {
		return fmt.Errorf("usage: bindings list <person_id>")
	}
	bindings, err := c.sdk.ListPersonBindings(c.ctx(), pid, nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(bindings)
		return nil
	}
	if len(bindings) == 0 {
		fmt.Println("No bindings.")
		return nil
	}
	var rows [][]string
	for _, b := range bindings {
		resID := b.ResourceID
		if len(resID) > 8 {
			resID = resID[:8]
		}
		rows = append(rows, []string{b.RoleID, b.ResourceType, resID, b.Source})
	}
	c.printTable([]string{"ROLE", "RESOURCE TYPE", "RESOURCE ID", "SOURCE"}, rows)
	return nil
}

func cmdBindingCreate(c *client, args []string) error {
	pid, err := needArg(args, 0, "person ID")
	if err != nil {
		return fmt.Errorf("usage: bindings create <person_id> <role_id> <resource_type> <resource_id>")
	}
	roleID, err := needArg(args, 1, "role ID")
	if err != nil {
		return fmt.Errorf("usage: bindings create <person_id> <role_id> <resource_type> <resource_id>")
	}
	resType, err := needArg(args, 2, "resource type")
	if err != nil {
		return fmt.Errorf("usage: bindings create <person_id> <role_id> <resource_type> <resource_id>")
	}
	resID, err := needArg(args, 3, "resource ID")
	if err != nil {
		return fmt.Errorf("usage: bindings create <person_id> <role_id> <resource_type> <resource_id>")
	}
	binding, err := c.sdk.CreatePersonBinding(c.ctx(), pid, roleID, resType, resID)
	if err != nil {
		return err
	}
	c.printAnyResult(binding)
	return nil
}

func cmdBindingRemove(c *client, args []string) error {
	pid, err := needArg(args, 0, "person ID")
	if err != nil {
		return fmt.Errorf("usage: bindings remove <person_id> <resource_type> <resource_id>")
	}
	resType, err := needArg(args, 1, "resource type")
	if err != nil {
		return fmt.Errorf("usage: bindings remove <person_id> <resource_type> <resource_id>")
	}
	resID, err := needArg(args, 2, "resource ID")
	if err != nil {
		return fmt.Errorf("usage: bindings remove <person_id> <resource_type> <resource_id>")
	}
	if err := c.sdk.RemovePersonBinding(c.ctx(), pid, resType, resID); err != nil {
		return err
	}
	fmt.Println("Binding removed.")
	return nil
}

func cmdResourceBindings(c *client, args []string) error {
	resType, err := needArg(args, 0, "resource type")
	if err != nil {
		return fmt.Errorf("usage: bindings resource <resource_type> <resource_id>")
	}
	resID, err := needArg(args, 1, "resource ID")
	if err != nil {
		return fmt.Errorf("usage: bindings resource <resource_type> <resource_id>")
	}
	bindings, err := c.sdk.ListResourceBindings(c.ctx(), resType, resID, nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(bindings)
		return nil
	}
	if len(bindings) == 0 {
		fmt.Println("No bindings.")
		return nil
	}
	var rows [][]string
	for _, b := range bindings {
		tokenID := b.AccessTokenID
		if len(tokenID) > 8 {
			tokenID = tokenID[:8]
		}
		rows = append(rows, []string{tokenID, b.RoleID, b.Source})
	}
	c.printTable([]string{"PERSON ID", "ROLE", "SOURCE"}, rows)
	return nil
}

// --- IAM: Invite Links ---

func cmdInviteLinkList(c *client) error {
	links, err := c.sdk.ListInviteLinks(c.ctx(), nil)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(links)
		return nil
	}
	if len(links) == 0 {
		fmt.Println("No invite links.")
		return nil
	}
	var rows [][]string
	for _, l := range links {
		expires := "never"
		if l.ExpiresAt != nil {
			expires = l.ExpiresAt.Format("2006-01-02")
		}
		rows = append(rows, []string{l.ID[:8], l.Name, fmt.Sprintf("%d/%d", l.UseCount, l.MaxUses), expires})
	}
	c.printTable([]string{"ID", "NAME", "USES", "EXPIRES"}, rows)
	return nil
}

func cmdInviteLinkCreate(c *client, args []string) error {
	name, err := needArg(args, 0, "link name")
	if err != nil {
		return fmt.Errorf("usage: invites create <name> <bindings> [max_uses] [ttl_hours]\n  bindings: role_id:resource_type:resource_id[,...]")
	}
	bindingsStr, err := needArg(args, 1, "bindings")
	if err != nil {
		return fmt.Errorf("usage: invites create <name> <bindings> [max_uses] [ttl_hours]")
	}
	var bindings []anandfactory.InviteLinkBinding
	for _, b := range strings.Split(bindingsStr, ",") {
		parts := strings.SplitN(b, ":", 3)
		if len(parts) != 3 {
			return fmt.Errorf("invalid binding format: %s (expected role_id:resource_type:resource_id)", b)
		}
		bindings = append(bindings, anandfactory.InviteLinkBinding{
			RoleID:       parts[0],
			ResourceType: parts[1],
			ResourceID:   parts[2],
		})
	}

	maxUses := 0
	ttlHours := 0
	if len(args) > 2 {
		maxUses, _ = strconv.Atoi(args[2])
	}
	if len(args) > 3 {
		ttlHours, _ = strconv.Atoi(args[3])
	}

	result, err := c.sdk.CreateInviteLink(c.ctx(), name, bindings, maxUses, ttlHours)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(result)
		return nil
	}
	fmt.Printf("Link ID:     %s\n", result.Link.ID)
	fmt.Printf("Invite URL:  %s\n", result.InviteURL)
	fmt.Printf("Raw token:   %s\n", result.RawToken)
	fmt.Fprintf(os.Stderr, "\nShare the invite URL with the person you want to grant access to.\n")
	return nil
}

func cmdInviteLinkDelete(c *client, args []string) error {
	id, err := needArg(args, 0, "link ID")
	if err != nil {
		return fmt.Errorf("usage: invites delete <link_id>")
	}
	if err := c.sdk.DeleteInviteLink(c.ctx(), id); err != nil {
		return err
	}
	fmt.Println("Invite link deleted.")
	return nil
}

// --- IAM: Access Audit ---

func cmdAccessAudit(c *client, args []string) error {
	filters := map[string]string{}
	limit := 50
	for _, a := range args {
		parts := strings.SplitN(a, "=", 2)
		if len(parts) != 2 {
			continue
		}
		switch parts[0] {
		case "member":
			filters["member_id"] = parts[1]
		case "resource_type":
			filters["resource_type"] = parts[1]
		case "resource_id":
			filters["resource_id"] = parts[1]
		case "action":
			filters["action"] = parts[1]
		case "limit":
			limit, _ = strconv.Atoi(parts[1])
		}
	}
	entries, err := c.sdk.ListAccessAudit(c.ctx(), filters, &anandfactory.ListOptions{Limit: limit})
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(entries)
		return nil
	}
	if len(entries) == 0 {
		fmt.Println("No audit entries.")
		return nil
	}
	var rows [][]string
	for _, e := range entries {
		ts := e.Timestamp.Format("2006-01-02 15:04")
		target := e.TargetMemberID
		if len(target) > 8 {
			target = target[:8]
		}
		resource := ""
		if e.ResourceType != "" {
			resID := e.ResourceID
			if len(resID) > 8 {
				resID = resID[:8]
			}
			resource = e.ResourceType + ":" + resID
		}
		rows = append(rows, []string{ts, e.Action, e.ActorName, target, resource, e.Source})
	}
	c.printTable([]string{"TIME", "ACTION", "ACTOR", "MEMBER", "RESOURCE", "SOURCE"}, rows)
	return nil
}

// --- IAM: System Capabilities ---

func cmdSystemCapabilities(c *client) error {
	caps, err := c.sdk.GetSystemCapabilities(c.ctx())
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(caps)
		return nil
	}
	fmt.Println("Capabilities:")
	for _, cap := range caps.Capabilities {
		fmt.Printf("  %s\n", cap)
	}
	fmt.Println("\nSystem Roles:")
	for _, r := range caps.SystemRoles {
		fmt.Printf("  %-20s %v\n", r.Name, r.Capabilities)
	}
	return nil
}

// --- Service keys CLI ---

func cmdSvcSessionCreate(c *client, args []string) error {
	body := map[string]any{}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--service":
			if i+1 < len(args) {
				body["service"] = args[i+1]
				i++
			}
		case "--device", "--serial":
			if i+1 < len(args) {
				body["device_serial"] = args[i+1]
				i++
			}
		case "--program":
			if i+1 < len(args) {
				body["program_id"] = args[i+1]
				i++
			}
		case "--station":
			if i+1 < len(args) {
				body["station_id"] = args[i+1]
				i++
			}
		}
	}
	if body["service"] == nil {
		return fmt.Errorf("usage: services sessions --service <type> [--device <serial> | --program <id>] [--station <id>]")
	}
	data, err := c.post("/services/sessions", body)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

// --- Service limit bundles CLI ---

func cmdBundleCreate(c *client, args []string) error {
	body := map[string]any{}
	for i := 0; i < len(args); i++ {
		if args[i] == "--name" && i+1 < len(args) {
			body["name"] = args[i+1]
			i++
		}
	}
	if body["name"] == nil {
		return fmt.Errorf("usage: services bundles create --name <name>")
	}
	data, err := c.post("/services/bundles", body)
	if err != nil {
		return err
	}
	c.printResult(data, "anandfactory services bundles add-rule <bundle_id> --service <svc> --requests-per-day <n>")
	return nil
}

func cmdBundleList(c *client, args []string) error {
	data, err := c.get("/services/bundles")
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdBundleGet(c *client, id string) error {
	data, err := c.get(fmt.Sprintf("/services/bundles/%s", id))
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdBundleUpdate(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: services bundles update <bundle_id> [--name <name>]")
	}
	body := map[string]any{}
	for i := 1; i < len(args); i++ {
		if args[i] == "--name" && i+1 < len(args) {
			body["name"] = args[i+1]
			i++
		}
	}
	data, err := c.patch(fmt.Sprintf("/services/bundles/%s", args[0]), body)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdBundleDelete(c *client, id string) error {
	data, err := c.del(fmt.Sprintf("/services/bundles/%s", id))
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdBundleAddRule(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: services bundles add-rule <bundle_id> --provider <id> --metric <metric> --limit <n> [--window <per_day|per_hour|per_minute|per_month>]")
	}
	body := map[string]any{}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--provider":
			if i+1 < len(args) {
				body["provider_id"] = args[i+1]
				i++
			}
		case "--metric":
			if i+1 < len(args) {
				body["metric"] = args[i+1]
				i++
			}
		case "--limit":
			if i+1 < len(args) {
				n, _ := strconv.ParseInt(args[i+1], 10, 64)
				body["limit_value"] = n
				i++
			}
		case "--window":
			if i+1 < len(args) {
				body["time_window"] = args[i+1]
				i++
			}
		}
	}
	if body["provider_id"] == nil || body["metric"] == nil {
		return fmt.Errorf("usage: services bundles add-rule <bundle_id> --provider <id> --metric <metric> --limit <n> [--window <per_day|per_hour|per_minute|per_month>]")
	}
	data, err := c.post(fmt.Sprintf("/services/bundles/%s/rules", args[0]), body)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdBundleRemoveRule(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: services bundles remove-rule <bundle_id> <rule_id>")
	}
	data, err := c.del(fmt.Sprintf("/services/bundles/%s/rules/%s", args[0], args[1]))
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdBundleAssign(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: services bundles assign <device_id> <bundle_id>")
	}
	body := map[string]any{
		"bundle_id": args[1],
	}
	data, err := c.post(fmt.Sprintf("/services/devices/%s/bundle", args[0]), body)
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdDeviceUsage(c *client, deviceID string) error {
	data, err := c.get(fmt.Sprintf("/services/devices/%s/usage", deviceID))
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}

func cmdTaskWait(c *client, id string) error {
	var taskID int64
	if _, err := fmt.Sscanf(id, "%d", &taskID); err != nil {
		return fmt.Errorf("invalid task id: %s", id)
	}
	fmt.Fprintf(os.Stderr, "Waiting for task %d...\n", taskID)
	task, err := c.sdk.WaitForTask(c.ctx(), taskID)
	fmt.Fprintf(os.Stderr, "\r\033[K")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printAnyResult(task)
		return nil
	}
	fmt.Printf("Task %d: %s\n", task.ID, task.Status)
	if task.Result != nil {
		var pretty json.RawMessage
		pretty = task.Result
		formatted, err := json.MarshalIndent(pretty, "", "  ")
		if err == nil {
			fmt.Printf("Result:\n%s\n", formatted)
		}
	}
	if task.LastError != "" {
		fmt.Printf("Error: %s\n", task.LastError)
	}
	return nil
}

func cmdTaskGet(c *client, id string) error {
	data, err := c.get(fmt.Sprintf("/tasks/%s", id))
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		c.printResult(data)
		return nil
	}
	str := func(k string) string { v, _ := m[k].(string); return v }
	num := func(k string) float64 { v, _ := m[k].(float64); return v }

	fmt.Printf("Task %.0f\n", num("id"))
	fmt.Printf("  Type:    %s\n", str("task_type"))
	fmt.Printf("  Status:  %s\n", str("status"))
	if v := str("org_id"); v != "" {
		fmt.Printf("  Org:     %s\n", v)
	}
	if v := num("attempts"); v > 0 {
		fmt.Printf("  Attempts: %.0f\n", v)
	}
	if v := str("last_error"); v != "" {
		fmt.Printf("  Error:   %s\n", v)
	}
	if v, ok := m["result"]; ok && v != nil {
		rj, _ := json.MarshalIndent(v, "           ", "  ")
		fmt.Printf("  Result:  %s\n", rj)
	}
	if v := str("created_at"); v != "" {
		fmt.Printf("  Created: %s\n", v)
	}
	if v := str("finished_at"); v != "" {
		fmt.Printf("  Finished: %s\n", v)
	}
	return nil
}

func cmdTaskList(c *client, args []string) error {
	var qType, qStatus, qLimit string
	for i := 0; i < len(args)-1; i += 2 {
		switch args[i] {
		case "--type", "-t":
			qType = args[i+1]
		case "--status", "-s":
			qStatus = args[i+1]
		case "--limit", "-n":
			qLimit = args[i+1]
		}
	}
	v := url.Values{}
	if qType != "" {
		v.Set("type", qType)
	}
	if qStatus != "" {
		v.Set("status", qStatus)
	}
	if qLimit != "" {
		v.Set("limit", qLimit)
	}
	path := "/tasks"
	if enc := v.Encode(); enc != "" {
		path += "?" + enc
	}
	data, err := c.get(path)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printResult(data)
		return nil
	}
	var resp struct {
		Tasks []struct {
			ID        float64 `json:"id"`
			TaskType  string  `json:"task_type"`
			Status    string  `json:"status"`
			Attempts  float64 `json:"attempts"`
			LastError string  `json:"last_error"`
			DeviceID  string  `json:"device_id"`
			CreatedAt string  `json:"created_at"`
		} `json:"tasks"`
		Total float64 `json:"total"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		c.printResult(data)
		return nil
	}
	fmt.Printf("Tasks (%.0f total)\n\n", resp.Total)
	fmt.Printf("%-6s %-12s %-12s %-4s %-20s %s\n", "ID", "TYPE", "STATUS", "ATT", "CREATED", "ERROR")
	fmt.Printf("%-6s %-12s %-12s %-4s %-20s %s\n", "------", "------------", "------------", "----", "--------------------", "-----")
	for _, t := range resp.Tasks {
		errStr := t.LastError
		if len(errStr) > 50 {
			errStr = errStr[:50] + "..."
		}
		created := t.CreatedAt
		if len(created) > 19 {
			created = created[:19]
		}
		fmt.Printf("%-6.0f %-12s %-12s %-4.0f %-20s %s\n", t.ID, t.TaskType, t.Status, t.Attempts, created, errStr)
	}
	return nil
}

func cmdTaskLogs(c *client, id string) error {
	data, err := c.get(fmt.Sprintf("/tasks/%s", id))
	if err != nil {
		return err
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}

	fmt.Printf("Task %s — %s (%s)\n", id, m["task_type"], m["status"])
	if v, _ := m["last_error"].(string); v != "" {
		fmt.Printf("Error: %s\n", v)
	}
	fmt.Println()

	result, ok := m["result"]
	if !ok || result == nil {
		fmt.Println("(no logs available)")
		return nil
	}

	rm, ok := result.(map[string]any)
	if !ok {
		rj, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(rj))
		return nil
	}

	if logs, ok := rm["logs"].(string); ok && logs != "" {
		fmt.Println("--- Build Logs ---")
		fmt.Println(logs)
		fmt.Println("--- End Logs ---")
	} else {
		fmt.Println("(no logs in result)")
	}

	if dur, ok := rm["duration_ms"].(float64); ok && dur > 0 {
		fmt.Printf("\nDuration: %.1fs\n", dur/1000)
	}
	return nil
}

func cmdSvcMedia(c *client, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("subcommand required: recordings, stream, playback, hls, upload, sync, pending, test")
	}
	switch args[0] {
	case "sync":
		if len(args) < 2 {
			return fmt.Errorf("usage: services media sync {hello|chunks} --root-id <root_id>")
		}
		switch args[1] {
		case "hello":
			rootID := ""
			for i := 2; i < len(args)-1; i += 2 {
				switch args[i] {
				case "--root-id":
					rootID = args[i+1]
				}
			}
			if rootID == "" {
				return fmt.Errorf("usage: services media sync hello --root-id <root_id>")
			}
			data, err := c.post("/services/media/sync", map[string]any{"root_id": rootID, "safe_seq": 0})
			if err != nil {
				return err
			}
			c.printResult(data)
			return nil
		case "chunks":
			rootID, b64data := "", ""
			mediaType, codec, sampleRate, channels, durationMs := 0, 0, 16000, 1, 20
			for i := 2; i < len(args)-1; i += 2 {
				switch args[i] {
				case "--root-id":
					rootID = args[i+1]
				case "--data":
					b64data = args[i+1]
				case "--media-type":
					fmt.Sscanf(args[i+1], "%d", &mediaType)
				case "--codec":
					fmt.Sscanf(args[i+1], "%d", &codec)
				case "--sample-rate":
					fmt.Sscanf(args[i+1], "%d", &sampleRate)
				case "--channels":
					fmt.Sscanf(args[i+1], "%d", &channels)
				case "--duration-ms":
					fmt.Sscanf(args[i+1], "%d", &durationMs)
				}
			}
			if rootID == "" || b64data == "" {
				return fmt.Errorf("usage: services media sync chunks --root-id <root_id> --data <base64> [--media-type 0|1] [--codec 0-18] [--sample-rate N] [--channels N] [--duration-ms N]")
			}
			data, err := c.post("/services/media/sync/chunks", map[string]any{
				"root_id": rootID,
				"chunks": []map[string]any{{
					"chunk_seq": 1, "media_type": mediaType, "codec": codec,
					"sample_rate": sampleRate, "channels": channels, "duration_ms": durationMs,
					"data": b64data,
				}},
			})
			if err != nil {
				return err
			}
			c.printResult(data)
			return nil
		default:
			return fmt.Errorf("unknown sync subcommand: %s (hello, chunks)", args[1])
		}

	case "stream":
		data, err := c.get("/services/media/stream")
		if err != nil {
			return err
		}
		c.printResult(data)
		return nil

	case "playback":
		rootID, from, to := "", "", ""
		for i := 1; i < len(args)-1; i += 2 {
			switch args[i] {
			case "--root-id":
				rootID = args[i+1]
			case "--from":
				from = args[i+1]
			case "--to":
				to = args[i+1]
			}
		}
		if rootID == "" {
			return fmt.Errorf("usage: services media playback --root-id <root_id> [--from <ms>] [--to <ms>]")
		}
		path := fmt.Sprintf("/services/media/playback?root_id=%s", rootID)
		if from != "" {
			path += "&from=" + from
		}
		if to != "" {
			path += "&to=" + to
		}
		data, err := c.get(path)
		if err != nil {
			return err
		}
		fmt.Printf("Streaming %d bytes\n", len(data))
		return nil

	case "hls":
		rootID, from, to := "", "", ""
		for i := 1; i < len(args)-1; i += 2 {
			switch args[i] {
			case "--root-id":
				rootID = args[i+1]
			case "--from":
				from = args[i+1]
			case "--to":
				to = args[i+1]
			}
		}
		if rootID == "" {
			return fmt.Errorf("usage: services media hls --root-id <root_id> [--from <ms>] [--to <ms>]")
		}
		path := fmt.Sprintf("/services/media/hls/playlist?root_id=%s", rootID)
		if from != "" {
			path += "&from=" + from
		}
		if to != "" {
			path += "&to=" + to
		}
		data, err := c.get(path)
		if err != nil {
			return err
		}
		fmt.Print(string(data))
		return nil

	case "upload":
		rootID, filePath, recordedAt := "", "", ""
		for i := 1; i < len(args)-1; i += 2 {
			switch args[i] {
			case "--root-id":
				rootID = args[i+1]
			case "--file":
				filePath = args[i+1]
			case "--recorded-at":
				recordedAt = args[i+1]
			}
		}
		if rootID == "" || filePath == "" {
			return fmt.Errorf("usage: services media upload --root-id <root_id> --file <path> [--recorded-at <ms_epoch>]")
		}
		extra := []string{}
		if recordedAt != "" {
			extra = append(extra, "recorded_at", recordedAt)
		}
		data, err := c.uploadFile(fmt.Sprintf("/services/media/upload?root_id=%s", rootID), "file", filePath, "", extra...)
		if err != nil {
			return err
		}
		c.printResult(data)
		return nil

	case "recordings":
		if len(args) < 2 {
			return fmt.Errorf("subcommand required: list, stream")
		}
		switch args[1] {
		case "list", "ls":
			rootID, status, limit := "", "", ""
			for i := 2; i < len(args)-1; i += 2 {
				switch args[i] {
				case "--root-id":
					rootID = args[i+1]
				case "--status":
					status = args[i+1]
				case "--limit":
					limit = args[i+1]
				}
			}
			if rootID == "" {
				return fmt.Errorf("usage: services media recordings list --root-id <root_id> [--status active|complete] [--limit 50]")
			}
			path := fmt.Sprintf("/services/media/recordings?root_id=%s", rootID)
			if status != "" {
				path += "&status=" + status
			}
			if limit != "" {
				path += "&limit=" + limit
			}
			data, err := c.get(path)
			if err != nil {
				return err
			}
			c.printResult(data, "services", "media", "recordings")
			return nil
		case "stream":
			device := ""
			for i := 2; i < len(args)-1; i += 2 {
				if args[i] == "--device" {
					device = args[i+1]
				}
			}
			if device == "" {
				return fmt.Errorf("usage: services media recordings stream --device <root_id>")
			}
			return c.streamSSE("/services/media/recordings/stream?device=" + device)
		default:
			return fmt.Errorf("unknown subcommand: services media recordings %s", args[1])
		}

	case "test":
		return cmdSvcMediaTest(c, args[1:])

	default:
		return fmt.Errorf("unknown subcommand: services media %s", args[0])
	}
}

// --- Device Vault (storage infra) commands ---

func cmdSvcDeviceVault(c *client, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("subcommand required: devices, entries, segments, status, download, hooks, shares")
	}
	switch args[0] {
	case "devices":
		data, err := c.get("/services/device-vault/devices")
		if err != nil {
			return err
		}
		c.printResult(data)
		return nil

	case "entries":
		rootID := ""
		afterLSN := ""
		limit := ""
		lanes := ""
		for i := 1; i < len(args)-1; i += 2 {
			switch args[i] {
			case "--root-id":
				rootID = args[i+1]
			case "--after-lsn":
				afterLSN = args[i+1]
			case "--limit":
				limit = args[i+1]
			case "--lanes":
				lanes = args[i+1]
			}
		}
		if rootID == "" {
			return fmt.Errorf("usage: services device-vault entries --root-id <root_id> [--after-lsn <lsn>] [--limit <n>] [--lanes <0,10>]")
		}
		path := fmt.Sprintf("/services/device-vault/entries?root_id=%s", rootID)
		if afterLSN != "" {
			path += "&after_lsn=" + afterLSN
		}
		if limit != "" {
			path += "&limit=" + limit
		}
		if lanes != "" {
			path += "&lanes=" + lanes
		}
		data, err := c.get(path)
		if err != nil {
			return err
		}
		c.printResult(data)
		return nil

	case "segments":
		rootID := ""
		for i := 1; i < len(args)-1; i += 2 {
			if args[i] == "--root-id" {
				rootID = args[i+1]
			}
		}
		if rootID == "" {
			return fmt.Errorf("usage: services device-vault segments --root-id <root_id>")
		}
		data, err := c.get(fmt.Sprintf("/services/device-vault/segments?root_id=%s", rootID))
		if err != nil {
			return err
		}
		c.printResult(data)
		return nil

	case "status":
		rootID := ""
		for i := 1; i < len(args)-1; i += 2 {
			if args[i] == "--root-id" {
				rootID = args[i+1]
			}
		}
		if rootID == "" {
			return fmt.Errorf("usage: services device-vault status --root-id <root_id>")
		}
		data, err := c.get(fmt.Sprintf("/services/device-vault/status?root_id=%s", rootID))
		if err != nil {
			return err
		}
		c.printResult(data)
		return nil

	case "hooks":
		if len(args) < 2 {
			data, err := c.get("/services/device-vault/hooks")
			if err != nil {
				return err
			}
			c.printResult(data)
			return nil
		}
		switch args[1] {
		case "list":
			data, err := c.get("/services/device-vault/hooks")
			if err != nil {
				return err
			}
			c.printResult(data)
			return nil
		case "get":
			if len(args) < 3 {
				return fmt.Errorf("usage: services device-vault hooks get <hook-name>")
			}
			data, err := c.get(fmt.Sprintf("/services/device-vault/hooks/%s", url.PathEscape(args[2])))
			if err != nil {
				return err
			}
			c.printResult(data)
			return nil
		case "metrics":
			if len(args) < 3 {
				return fmt.Errorf("usage: services device-vault hooks metrics <hook-name>")
			}
			data, err := c.get(fmt.Sprintf("/services/device-vault/hooks/%s/metrics", url.PathEscape(args[2])))
			if err != nil {
				return err
			}
			c.printResult(data)
			return nil
		case "delete":
			if len(args) < 3 {
				return fmt.Errorf("usage: services device-vault hooks delete <hook-name>")
			}
			data, err := c.del(fmt.Sprintf("/services/device-vault/hooks/%s", url.PathEscape(args[2])))
			if err != nil {
				return err
			}
			c.printResult(data)
			return nil
		default:
			return fmt.Errorf("unknown subcommand: services device-vault hooks %s", args[1])
		}

	case "shares":
		if len(args) < 2 {
			return fmt.Errorf("usage: services device-vault shares [list|create|revoke|metrics] --root-id <root_id>")
		}
		rootID := ""
		for i := 2; i < len(args)-1; i += 2 {
			if args[i] == "--root-id" {
				rootID = args[i+1]
			}
		}
		switch args[1] {
		case "list":
			if rootID == "" {
				return fmt.Errorf("usage: services device-vault shares list --root-id <root_id>")
			}
			data, err := c.get(fmt.Sprintf("/services/device-vault/shares?root_id=%s", rootID))
			if err != nil {
				return err
			}
			c.printResult(data)
			return nil
		default:
			return fmt.Errorf("unknown subcommand: services device-vault shares %s", args[1])
		}

	default:
		return fmt.Errorf("unknown subcommand: services device-vault %s", args[0])
	}
}

// --- Firmware OTA commands ---

func cmdFirmware(c *client, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("subcommand required: list, create, get, upload, download, test, promote, update, pause, resume, rollback, delete, compat-set, compat-delete, rule-add, rule-delete, files, file-upload, file-download, file-delete, check, available, report")
	}
	switch args[0] {
	case "list", "ls":
		productID, err := needArg(args, 1, "product_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware list <product_id>")
		}
		data, err := c.get("/products/" + productID + "/firmware")
		if err != nil {
			return err
		}
		c.printResult(data, "products", productID, "firmware")
		return nil

	case "create":
		productID, err := needArg(args, 1, "product_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware create <product_id> <version> [--channel stable|beta|canary] [--notes text] [--test-group-id id]")
		}
		version, err := needArg(args, 2, "version")
		if err != nil {
			return fmt.Errorf("usage: devices firmware create <product_id> <version>")
		}
		body := map[string]any{"version": version}
		if v := flagVal(os.Args, "--channel"); v != "" {
			body["channel"] = v
		}
		if v := flagVal(os.Args, "--notes"); v != "" {
			body["release_notes"] = v
		}
		if v := flagVal(os.Args, "--test-group-id"); v != "" {
			body["test_group_id"] = v
		}
		data, err := c.post("/products/"+productID+"/firmware", body)
		if err != nil {
			return err
		}
		c.printResult(data, "products", productID, "firmware")
		return nil

	case "get":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware get <firmware_id>")
		}
		data, err := c.get("/firmware/" + fwID)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID)
		return nil

	case "upload":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware upload <firmware_id> <file_path>")
		}
		filePath, err := needArg(args, 2, "file_path")
		if err != nil {
			return fmt.Errorf("usage: devices firmware upload <firmware_id> <file_path>")
		}
		data, err := c.uploadFile("/firmware/"+fwID+"/binary", "binary", filePath, "firmware")
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "binary")
		return nil

	case "test":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware test <firmware_id>")
		}
		data, err := c.post("/firmware/"+fwID+"/test", nil)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "test")
		return nil

	case "promote":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware promote <firmware_id> [--rollout-percent 5]")
		}
		body := map[string]any{}
		if v := flagVal(os.Args, "--rollout-percent"); v != "" {
			pct, _ := strconv.Atoi(v)
			body["rollout_percent"] = pct
		}
		data, err := c.post("/firmware/"+fwID+"/promote", body)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "promote")
		return nil

	case "update":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware update <firmware_id> [--rollout-percent N] [--notes text] [--channel ch]")
		}
		body := map[string]any{}
		if v := flagVal(os.Args, "--rollout-percent"); v != "" {
			pct, _ := strconv.Atoi(v)
			body["rollout_percent"] = pct
		}
		if v := flagVal(os.Args, "--notes"); v != "" {
			body["release_notes"] = v
		}
		if v := flagVal(os.Args, "--channel"); v != "" {
			body["channel"] = v
		}
		if v := flagVal(os.Args, "--test-group-id"); v != "" {
			body["test_group_id"] = v
		}
		data, err := c.patch("/firmware/"+fwID, body)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID)
		return nil

	case "pause":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware pause <firmware_id> [--reason text]")
		}
		body := map[string]any{}
		if v := flagVal(os.Args, "--reason"); v != "" {
			body["reason"] = v
		}
		data, err := c.post("/firmware/"+fwID+"/pause", body)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "pause")
		return nil

	case "resume":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware resume <firmware_id>")
		}
		data, err := c.post("/firmware/"+fwID+"/resume", nil)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "resume")
		return nil

	case "rollback":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware rollback <firmware_id>")
		}
		data, err := c.post("/firmware/"+fwID+"/rollback", nil)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "rollback")
		return nil

	case "delete":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware delete <firmware_id>")
		}
		data, err := c.del("/firmware/" + fwID)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID)
		return nil

	case "download":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware download <firmware_id> [--output path]")
		}
		destPath := flagVal(os.Args, "--output")
		if destPath == "" {
			destPath = "."
		}
		return c.downloadFile("/firmware/"+fwID+"/download", destPath, true)

	case "compat-set":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware compat-set <firmware_id> <key> <value> [--type string|number|bool|array]")
		}
		key, err := needArg(args, 2, "key")
		if err != nil {
			return fmt.Errorf("usage: devices firmware compat-set <firmware_id> <key> <value>")
		}
		val, err := needArg(args, 3, "value")
		if err != nil {
			return fmt.Errorf("usage: devices firmware compat-set <firmware_id> <key> <value>")
		}
		body := map[string]any{"key": key, "value": val}
		if v := flagVal(os.Args, "--type"); v != "" {
			body["type"] = v
		}
		data, err := c.post("/firmware/"+fwID+"/compat", body)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "compat")
		return nil

	case "compat-delete":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware compat-delete <firmware_id> <key>")
		}
		key, err := needArg(args, 2, "key")
		if err != nil {
			return fmt.Errorf("usage: devices firmware compat-delete <firmware_id> <key>")
		}
		data, err := c.del("/firmware/" + fwID + "/compat/" + key)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "compat")
		return nil

	case "rule-add":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware rule-add <firmware_id> <field> <op> <value>")
		}
		field, err := needArg(args, 2, "field")
		if err != nil {
			return fmt.Errorf("usage: devices firmware rule-add <firmware_id> <field> <op> <value>")
		}
		op, err := needArg(args, 3, "operator")
		if err != nil {
			return fmt.Errorf("usage: devices firmware rule-add <firmware_id> <field> <op> <value>")
		}
		val, err := needArg(args, 4, "value")
		if err != nil {
			return fmt.Errorf("usage: devices firmware rule-add <firmware_id> <field> <op> <value>")
		}
		data, err := c.post("/firmware/"+fwID+"/rules", map[string]any{"field": field, "op": op, "value": val})
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "rules")
		return nil

	case "rule-delete":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware rule-delete <firmware_id> <index>")
		}
		idx, err := needArg(args, 2, "index")
		if err != nil {
			return fmt.Errorf("usage: devices firmware rule-delete <firmware_id> <index>")
		}
		data, err := c.del("/firmware/" + fwID + "/rules/" + idx)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "rules")
		return nil

	case "files":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware files <firmware_id>")
		}
		data, err := c.get("/firmware/" + fwID + "/files")
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "files")
		return nil

	case "file-upload":
		fwID, err := needArg(args, 1, "firmware_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware file-upload <firmware_id> <file_path> [--category artifact|hex|doc] [--description text]")
		}
		filePath, err := needArg(args, 2, "file_path")
		if err != nil {
			return fmt.Errorf("usage: devices firmware file-upload <firmware_id> <file_path>")
		}
		var extras []string
		if v := flagVal(os.Args, "--category"); v != "" {
			extras = append(extras, "category", v)
		}
		if v := flagVal(os.Args, "--description"); v != "" {
			extras = append(extras, "description", v)
		}
		data, err := c.uploadFile("/firmware/"+fwID+"/files", "file", filePath, "", extras...)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware", fwID, "files")
		return nil

	case "file-download":
		fileID, err := needArg(args, 1, "file_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware file-download <file_id> [--output path]")
		}
		destPath := flagVal(os.Args, "--output")
		if destPath == "" {
			destPath = "."
		}
		return c.downloadFile("/firmware-files/"+fileID+"/download", destPath, true)

	case "file-delete":
		fileID, err := needArg(args, 1, "file_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware file-delete <file_id>")
		}
		data, err := c.del("/firmware-files/" + fileID)
		if err != nil {
			return err
		}
		c.printResult(data, "firmware-files", fileID)
		return nil

	case "check":
		body := map[string]any{}
		if v := flagVal(os.Args, "--firmware-version"); v != "" {
			body["firmware_version"] = v
		}
		data, err := c.post("/devices/firmware/check", body)
		if err != nil {
			return err
		}
		c.printResult(data, "devices", "firmware", "check")
		return nil

	case "available":
		data, err := c.get("/devices/firmware")
		if err != nil {
			return err
		}
		c.printResult(data, "devices", "firmware")
		return nil

	case "report":
		fwID, err := needArg(args, 1, "firmware_version_id")
		if err != nil {
			return fmt.Errorf("usage: devices firmware report <firmware_version_id> <status> [--error text]")
		}
		status, err := needArg(args, 2, "status")
		if err != nil {
			return fmt.Errorf("usage: devices firmware report <firmware_version_id> <status>  (downloaded|installed|failed|rolled_back)")
		}
		body := map[string]any{
			"firmware_version_id": fwID,
			"status":             status,
		}
		if v := flagVal(os.Args, "--error"); v != "" {
			body["error_message"] = v
		}
		data, err := c.post("/devices/firmware/report", body)
		if err != nil {
			return err
		}
		c.printResult(data, "devices", "firmware", "report")
		return nil

	default:
		return fmt.Errorf("unknown subcommand: devices firmware %s", args[0])
	}
}

// --- Device Groups commands ---

func cmdDeviceGroups(c *client, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("subcommand required: list, create, get, delete, add-member, remove-member")
	}
	switch args[0] {
	case "list", "ls":
		productID, err := needArg(args, 1, "product_id")
		if err != nil {
			return fmt.Errorf("usage: devices groups list <product_id>")
		}
		data, err := c.get("/products/" + productID + "/device-groups")
		if err != nil {
			return err
		}
		c.printResult(data, "products", productID, "device-groups")
		return nil

	case "create":
		productID, err := needArg(args, 1, "product_id")
		if err != nil {
			return fmt.Errorf("usage: devices groups create <product_id> <name>")
		}
		name, err := needArg(args, 2, "name")
		if err != nil {
			return fmt.Errorf("usage: devices groups create <product_id> <name>")
		}
		data, err := c.post("/products/"+productID+"/device-groups", map[string]string{"name": name})
		if err != nil {
			return err
		}
		c.printResult(data, "products", productID, "device-groups")
		return nil

	case "get":
		groupID, err := needArg(args, 1, "group_id")
		if err != nil {
			return fmt.Errorf("usage: devices groups get <group_id>")
		}
		data, err := c.get("/device-groups/" + groupID)
		if err != nil {
			return err
		}
		c.printResult(data, "device-groups", groupID)
		return nil

	case "delete":
		groupID, err := needArg(args, 1, "group_id")
		if err != nil {
			return fmt.Errorf("usage: devices groups delete <group_id>")
		}
		data, err := c.del("/device-groups/" + groupID)
		if err != nil {
			return err
		}
		c.printResult(data, "device-groups", groupID)
		return nil

	case "add-member", "add":
		groupID, err := needArg(args, 1, "group_id")
		if err != nil {
			return fmt.Errorf("usage: devices groups add-member <group_id> <device_id>")
		}
		deviceID, err := needArg(args, 2, "device_id")
		if err != nil {
			return fmt.Errorf("usage: devices groups add-member <group_id> <device_id>")
		}
		data, err := c.post("/device-groups/"+groupID+"/members", map[string]string{"device_id": deviceID})
		if err != nil {
			return err
		}
		c.printResult(data, "device-groups", groupID, "members")
		return nil

	case "remove-member", "remove":
		groupID, err := needArg(args, 1, "group_id")
		if err != nil {
			return fmt.Errorf("usage: devices groups remove-member <group_id> <device_id>")
		}
		deviceID, err := needArg(args, 2, "device_id")
		if err != nil {
			return fmt.Errorf("usage: devices groups remove-member <group_id> <device_id>")
		}
		data, err := c.del("/device-groups/" + groupID + "/members/" + deviceID)
		if err != nil {
			return err
		}
		c.printResult(data, "device-groups", groupID, "members")
		return nil

	default:
		return fmt.Errorf("unknown subcommand: devices groups %s", args[0])
	}
}

// --- Traces ---

func cmdTracesGet(c *client, traceID string) error {
	data, err := c.get("/traces/" + traceID)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printJSON(data)
		return nil
	}
	var result map[string]any
	if json.Unmarshal(data, &result) != nil {
		c.printJSON(data)
		return nil
	}
	resourceSpans, ok := result["resourceSpans"].([]any)
	if !ok || len(resourceSpans) == 0 {
		fmt.Println("No spans found for trace", traceID)
		return nil
	}
	fmt.Printf("Trace %s\n\n", traceID)
	for _, rs := range resourceSpans {
		rsMap, _ := rs.(map[string]any)
		if rsMap == nil {
			continue
		}
		svcName := extractServiceName(rsMap)
		scopeSpans, _ := rsMap["scopeSpans"].([]any)
		for _, ss := range scopeSpans {
			ssMap, _ := ss.(map[string]any)
			if ssMap == nil {
				continue
			}
			spans, _ := ssMap["spans"].([]any)
			for _, sp := range spans {
				spMap, _ := sp.(map[string]any)
				if spMap == nil {
					continue
				}
				name := mapStr(spMap, "operationName")
				if name == "" {
					name = mapStr(spMap, "name")
				}
				dur := ""
				if startStr := mapStr(spMap, "startTimeUnixNano"); startStr != "" {
					if endStr := mapStr(spMap, "endTimeUnixNano"); endStr != "" {
						s, _ := strconv.ParseInt(startStr, 10, 64)
						e, _ := strconv.ParseInt(endStr, 10, 64)
						if s > 0 && e > 0 {
							dur = fmt.Sprintf("%.1fms", float64(e-s)/1e6)
						}
					}
				}
				statusCode := ""
				if st, ok := spMap["status"].(map[string]any); ok {
					if code := mapStr(st, "code"); code != "" && code != "0" && code != "STATUS_CODE_UNSET" {
						statusCode = " [ERROR]"
					}
				}
				if dur != "" {
					fmt.Printf("  %-28s %-40s %8s%s\n", svcName, name, dur, statusCode)
				} else {
					fmt.Printf("  %-28s %-40s%s\n", svcName, name, statusCode)
				}
			}
		}
	}
	return nil
}

func extractServiceName(rsMap map[string]any) string {
	res, _ := rsMap["resource"].(map[string]any)
	if res == nil {
		return ""
	}
	attrs, _ := res["attributes"].([]any)
	for _, a := range attrs {
		aMap, _ := a.(map[string]any)
		if aMap == nil {
			continue
		}
		if mapStr(aMap, "key") == "service.name" {
			if v, ok := aMap["value"].(map[string]any); ok {
				return mapStr(v, "stringValue")
			}
		}
	}
	return ""
}

func cmdTracesServices(c *client) error {
	data, err := c.get("/traces/services")
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printJSON(data)
		return nil
	}
	var result map[string]any
	if json.Unmarshal(data, &result) != nil {
		c.printJSON(data)
		return nil
	}
	services, _ := result["services"].([]any)
	if len(services) == 0 {
		fmt.Println("No services reporting traces.")
		return nil
	}
	fmt.Println("Services reporting traces:")
	for _, s := range services {
		fmt.Printf("  %s\n", s)
	}
	return nil
}

func cmdTracesSearch(c *client, args []string) error {
	service := flagVal(os.Args, "--service")
	limit := flagVal(os.Args, "--limit")
	lookback := flagVal(os.Args, "--lookback")
	operation := flagVal(os.Args, "--operation")

	path := "/traces?"
	params := []string{}
	if service != "" {
		params = append(params, "service="+service)
	}
	if limit != "" {
		params = append(params, "limit="+limit)
	}
	if lookback != "" {
		params = append(params, "lookback="+lookback)
	}
	if operation != "" {
		params = append(params, "operation="+operation)
	}
	path += strings.Join(params, "&")

	data, err := c.get(path)
	if err != nil {
		return err
	}
	if c.jsonOutput {
		c.printJSON(data)
		return nil
	}
	var result map[string]any
	if json.Unmarshal(data, &result) != nil {
		c.printJSON(data)
		return nil
	}
	resourceSpans, ok := result["resourceSpans"].([]any)
	if !ok || len(resourceSpans) == 0 {
		fmt.Println("No traces found.")
		return nil
	}
	fmt.Printf("Found %d trace resource span(s):\n\n", len(resourceSpans))
	for i, rs := range resourceSpans {
		if i >= 50 {
			fmt.Printf("  ... and %d more\n", len(resourceSpans)-50)
			break
		}
		rsMap, _ := rs.(map[string]any)
		if rsMap == nil {
			continue
		}
		svcName := extractServiceName(rsMap)
		scopeSpans, _ := rsMap["scopeSpans"].([]any)
		for _, ss := range scopeSpans {
			ssMap, _ := ss.(map[string]any)
			if ssMap == nil {
				continue
			}
			spans, _ := ssMap["spans"].([]any)
			for _, sp := range spans {
				spMap, _ := sp.(map[string]any)
				if spMap == nil {
					continue
				}
				traceID := mapStr(spMap, "traceId")
				name := mapStr(spMap, "operationName")
				if name == "" {
					name = mapStr(spMap, "name")
				}
				fmt.Printf("  %s  %-24s  %s\n", traceID, svcName, name)
			}
		}
	}
	return nil
}

// --- Comments ---

func cmdCommentList(c *client, args []string) error {
	var entityType, entityID string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--entity-type":
			if i+1 < len(args) {
				entityType = args[i+1]
				i++
			}
		case "--entity-id":
			if i+1 < len(args) {
				entityID = args[i+1]
				i++
			}
		}
	}
	if entityType == "" || entityID == "" {
		return fmt.Errorf("usage: anandfactory comments list --entity-type <type> --entity-id <id>")
	}
	result, err := c.sdk.ListComments(c.ctx(), entityType, entityID, nil)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdCommentCreate(c *client, args []string) error {
	var entityType, entityID, body, parentID string
	var files []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--entity-type":
			if i+1 < len(args) {
				entityType = args[i+1]
				i++
			}
		case "--entity-id":
			if i+1 < len(args) {
				entityID = args[i+1]
				i++
			}
		case "--body":
			if i+1 < len(args) {
				body = args[i+1]
				i++
			}
		case "--parent":
			if i+1 < len(args) {
				parentID = args[i+1]
				i++
			}
		case "--file":
			if i+1 < len(args) {
				files = append(files, args[i+1])
				i++
			}
		}
	}
	if entityType == "" || entityID == "" || body == "" {
		return fmt.Errorf("usage: anandfactory comments create --entity-type <type> --entity-id <id> --body <text> [--file <path>]...")
	}
	params := anandfactory.CreateCommentParams{
		EntityType: entityType,
		EntityID:   entityID,
		Body:       body,
		ParentID:   parentID,
	}
	if len(files) > 0 {
		result, err := c.sdk.CreateCommentWithFiles(c.ctx(), params, files)
		if err != nil {
			return err
		}
		c.printAnyResult(result)
	} else {
		comment, err := c.sdk.CreateComment(c.ctx(), params)
		if err != nil {
			return err
		}
		c.printAnyResult(comment)
	}
	return nil
}

func cmdCommentDelete(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: anandfactory comments delete <comment-id>")
	}
	return c.sdk.DeleteComment(c.ctx(), args[0])
}

// --- Cases ---

func cmdCaseList(c *client, args []string) error {
	var entityType, entityID, status string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--entity-type":
			if i+1 < len(args) {
				entityType = args[i+1]
				i++
			}
		case "--entity-id":
			if i+1 < len(args) {
				entityID = args[i+1]
				i++
			}
		case "--status":
			if i+1 < len(args) {
				status = args[i+1]
				i++
			}
		}
	}
	result, err := c.sdk.ListCases(c.ctx(), entityType, entityID, status, nil)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdCaseCreate(c *client, args []string) error {
	var entityType, entityID, body, title string
	var files []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--entity-type":
			if i+1 < len(args) {
				entityType = args[i+1]
				i++
			}
		case "--entity-id":
			if i+1 < len(args) {
				entityID = args[i+1]
				i++
			}
		case "--body":
			if i+1 < len(args) {
				body = args[i+1]
				i++
			}
		case "--title":
			if i+1 < len(args) {
				title = args[i+1]
				i++
			}
		case "--file":
			if i+1 < len(args) {
				files = append(files, args[i+1])
				i++
			}
		}
	}
	if body == "" {
		return fmt.Errorf("usage: anandfactory cases create --body <text> [--title <title>] [--entity-type <type> --entity-id <id>] [--file path ...]")
	}
	params := anandfactory.CreateCaseParams{
		EntityType: entityType,
		EntityID:   entityID,
		Title:      title,
		Body:       body,
	}
	var result *anandfactory.CommentResult
	var err error
	if len(files) > 0 {
		result, err = c.sdk.CreateCaseWithFiles(c.ctx(), params, files)
	} else {
		result, err = c.sdk.CreateCase(c.ctx(), params)
	}
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdCaseGet(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: anandfactory cases get <case-id>")
	}
	result, err := c.sdk.GetCase(c.ctx(), args[0], nil)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdCaseReply(c *client, args []string) error {
	var caseID, body string
	var files []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--case":
			if i+1 < len(args) {
				caseID = args[i+1]
				i++
			}
		case "--body":
			if i+1 < len(args) {
				body = args[i+1]
				i++
			}
		case "--file":
			if i+1 < len(args) {
				files = append(files, args[i+1])
				i++
			}
		}
	}
	if caseID == "" || body == "" {
		return fmt.Errorf("usage: anandfactory cases reply --case <case-id> --body <text> [--file path ...]")
	}
	var result *anandfactory.CommentResult
	var err error
	if len(files) > 0 {
		result, err = c.sdk.ReplyCaseWithFiles(c.ctx(), caseID, body, files)
	} else {
		result, err = c.sdk.ReplyCaseComment(c.ctx(), caseID, body)
	}
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdCaseEdit(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: anandfactory cases edit <case-id> [--title <title>] [--body <body>] [--entity-type <type>] [--entity-id <id>]")
	}
	caseID := args[0]
	var params anandfactory.UpdateCaseParams
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--title":
			if i+1 < len(args) {
				params.Title = args[i+1]
				i++
			}
		case "--body":
			if i+1 < len(args) {
				params.Body = args[i+1]
				i++
			}
		case "--entity-type":
			if i+1 < len(args) {
				params.EntityType = args[i+1]
				i++
			}
		case "--entity-id":
			if i+1 < len(args) {
				params.EntityID = args[i+1]
				i++
			}
		}
	}
	result, err := c.sdk.UpdateCase(c.ctx(), caseID, params)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

func cmdCaseStatus(c *client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: anandfactory cases status <case-id> <open|investigating|resolved|closed>")
	}
	return c.sdk.UpdateCaseStatus(c.ctx(), args[0], args[1])
}

func cmdCaseImportEmail(c *client, args []string) error {
	var threadFile string
	var files []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--file":
			if i+1 < len(args) {
				files = append(files, args[i+1])
				i++
			}
		default:
			if threadFile == "" {
				threadFile = args[i]
			}
		}
	}
	if threadFile == "" {
		return fmt.Errorf("usage: anandfactory cases import-email <thread.json> [--file f1.png --file f2.png]")
	}
	result, err := c.sdk.ImportEmailCase(c.ctx(), threadFile, files)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

// --- Device Events ---

func cmdDeviceEvents(c *client, args []string) error {
	deviceID := args[0]
	result, err := c.sdk.ListDeviceEvents(c.ctx(), deviceID, nil)
	if err != nil {
		return err
	}
	c.printAnyResult(result)
	return nil
}

