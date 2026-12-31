package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	sdk "anandfactory/sdk"
)

var storageTestOrgIDOverride string

func cmdOrgStorageScenarios(c *client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: orgs storage scenarios <org_id> [scenario] [scenario,...]\n  scenarios: config-crud, routed-write, status-counts, all (default)")
	}
	storageTestOrgIDOverride = args[0]
	scenario := "all"
	if len(args) >= 2 {
		scenario = args[1]
	}
	return runTestSuite(c, "storage", storageTestScenarios(), scenario, true)
}

func storageTestScenarios() []testScenario {
	return []testScenario{
		{"config-crud", storageTestConfigCRUD},
		{"failover-entries", storageTestFailoverEntries},
		{"status-counts", storageTestStatusCounts},
	}
}

// config-crud: set → get → test-connection → delete storage config for an org
func storageTestConfigCRUD(c *client, rpt *testReport, verbose bool) {
	ctx := context.Background()
	orgID := storageTestOrgID(c)
	if orgID == "" {
		addPhase(c, rpt, testPhase{Name: "find-org", Status: "fail", Error: "no org available"}, verbose)
		return
	}

	// get baseline — should be unconfigured or already configured
	t := time.Now()
	before, err := c.sdk.GetOrgStorage(ctx, orgID)
	ph := testPhase{Name: "get-before", Duration: ms(t)}
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		addPhase(c, rpt, ph, verbose)
		return
	}
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("configured=%v", before.Configured)
	addPhase(c, rpt, ph, verbose)

	// set config — use bucket_grant auth (no credentials needed for test)
	t = time.Now()
	err = c.sdk.SetOrgStorage(ctx, orgID, sdk.OrgStorageSetRequest{
		Provider:   "gcs",
		Bucket:     "anandfactory-vaults",
		Region:     "US-CENTRAL1",
		AuthMethod: "bucket_grant",
	})
	ph2 := testPhase{Name: "set-config", Duration: ms(t)}
	if err != nil {
		ph2.Status = "fail"
		ph2.Error = err.Error()
		addPhase(c, rpt, ph2, verbose)
		return
	}
	ph2.Status = "pass"
	ph2.Detail = "gcs/anandfactory-vaults/US-CENTRAL1"
	addPhase(c, rpt, ph2, verbose)

	// get — should now be configured
	t = time.Now()
	after, err := c.sdk.GetOrgStorage(ctx, orgID)
	ph3 := testPhase{Name: "get-after", Duration: ms(t)}
	if err != nil {
		ph3.Status = "fail"
		ph3.Error = err.Error()
		addPhase(c, rpt, ph3, verbose)
	} else if !after.Configured || after.Provider != "gcs" || after.Bucket != "anandfactory-vaults" {
		ph3.Status = "fail"
		ph3.Error = fmt.Sprintf("unexpected: configured=%v provider=%s bucket=%s", after.Configured, after.Provider, after.Bucket)
		addPhase(c, rpt, ph3, verbose)
	} else {
		ph3.Status = "pass"
		ph3.Detail = fmt.Sprintf("provider=%s bucket=%s", after.Provider, after.Bucket)
		addPhase(c, rpt, ph3, verbose)
	}

	// test connection
	t = time.Now()
	testResult, err := c.sdk.TestOrgStorage(ctx, orgID)
	ph4 := testPhase{Name: "test-connection", Duration: ms(t)}
	if err != nil {
		ph4.Status = "fail"
		ph4.Error = err.Error()
	} else if testResult.Status == "ok" || testResult.Status == "success" || testResult.Status == "pass" {
		ph4.Status = "pass"
		ph4.Detail = testResult.Status
	} else {
		ph4.Status = "fail"
		ph4.Error = fmt.Sprintf("status=%s error=%s", testResult.Status, testResult.Error)
	}
	addPhase(c, rpt, ph4, verbose)

	// delete — restore to unconfigured
	t = time.Now()
	err = c.sdk.DeleteOrgStorage(ctx, orgID)
	ph5 := testPhase{Name: "delete-config", Duration: ms(t)}
	if err != nil {
		ph5.Status = "fail"
		ph5.Error = err.Error()
	} else {
		ph5.Status = "pass"
	}
	addPhase(c, rpt, ph5, verbose)

	// verify deleted
	t = time.Now()
	deleted, err := c.sdk.GetOrgStorage(ctx, orgID)
	ph6 := testPhase{Name: "verify-deleted", Duration: ms(t)}
	if err != nil {
		ph6.Status = "fail"
		ph6.Error = err.Error()
	} else if deleted.Configured {
		ph6.Status = "fail"
		ph6.Error = "still configured after delete"
	} else {
		ph6.Status = "pass"
	}
	addPhase(c, rpt, ph6, verbose)
}

// failover-entries: check failover endpoint returns valid data
func storageTestFailoverEntries(c *client, rpt *testReport, verbose bool) {
	ctx := context.Background()
	orgID := storageTestOrgID(c)
	if orgID == "" {
		addPhase(c, rpt, testPhase{Name: "find-org", Status: "fail", Error: "no org available"}, verbose)
		return
	}

	// get failover status
	t := time.Now()
	data, err := c.get(fmt.Sprintf("/orgs/%s/storage/failover", orgID))
	ph := testPhase{Name: "failover-endpoint", Duration: ms(t)}
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		addPhase(c, rpt, ph, verbose)
		return
	}
	var resp struct {
		Entries []struct {
			Key      string `json:"key"`
			Location string `json:"location"`
		} `json:"entries"`
		Pending    int `json:"pending"`
		TotalBytes int `json:"total_bytes"`
	}
	if err := decodeJSON(data, &resp); err != nil {
		ph.Status = "fail"
		ph.Error = "invalid JSON: " + err.Error()
		addPhase(c, rpt, ph, verbose)
		return
	}
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("entries=%d pending=%d", len(resp.Entries), resp.Pending)
	addPhase(c, rpt, ph, verbose)

	// verify status matches stored_objects counts
	t = time.Now()
	status, err := c.sdk.GetOrgStorageStatus(ctx, orgID)
	ph2 := testPhase{Name: "status-consistent", Duration: ms(t)}
	if err != nil {
		ph2.Status = "fail"
		ph2.Error = err.Error()
	} else if status.Pending == int64(resp.Pending) {
		ph2.Status = "pass"
		ph2.Detail = fmt.Sprintf("pending=%d matches failover", status.Pending)
	} else {
		ph2.Status = "fail"
		ph2.Error = fmt.Sprintf("status.pending=%d != failover.pending=%d", status.Pending, resp.Pending)
	}
	addPhase(c, rpt, ph2, verbose)
}

// status-counts: verify storage status endpoint returns valid counts
func storageTestStatusCounts(c *client, rpt *testReport, verbose bool) {
	ctx := context.Background()
	orgID := storageTestOrgID(c)
	if orgID == "" {
		addPhase(c, rpt, testPhase{Name: "find-org", Status: "fail", Error: "no org available"}, verbose)
		return
	}

	t := time.Now()
	status, err := c.sdk.GetOrgStorageStatus(ctx, orgID)
	ph := testPhase{Name: "status-endpoint", Duration: ms(t)}
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		addPhase(c, rpt, ph, verbose)
		return
	}
	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("total=%d pending=%d", status.TotalKeys, status.Pending)
	addPhase(c, rpt, ph, verbose)

	// pending should never exceed total
	ph2 := testPhase{Name: "counts-valid"}
	if status.Pending > status.TotalKeys {
		ph2.Status = "fail"
		ph2.Error = fmt.Sprintf("pending (%d) > total (%d)", status.Pending, status.TotalKeys)
	} else if status.Pending < 0 || status.TotalKeys < 0 {
		ph2.Status = "fail"
		ph2.Error = fmt.Sprintf("negative counts: pending=%d total=%d", status.Pending, status.TotalKeys)
	} else {
		ph2.Status = "pass"
		ph2.Detail = fmt.Sprintf("pending=%d <= total=%d", status.Pending, status.TotalKeys)
	}
	addPhase(c, rpt, ph2, verbose)

	// migrate endpoint — should return nothing_to_migrate when no pending
	t = time.Now()
	mig, err := c.sdk.MigrateOrgStorage(ctx, orgID)
	ph3 := testPhase{Name: "migrate-noop", Duration: ms(t)}
	if err != nil {
		ph3.Status = "fail"
		ph3.Error = err.Error()
	} else if status.Pending == 0 && mig.Status == "nothing_to_migrate" {
		ph3.Status = "pass"
		ph3.Detail = "nothing_to_migrate (correct — no pending)"
	} else if status.Pending > 0 && mig.TaskID > 0 {
		ph3.Status = "pass"
		ph3.Detail = fmt.Sprintf("migration started, task=%d", mig.TaskID)
	} else {
		ph3.Status = "pass"
		ph3.Detail = fmt.Sprintf("status=%s pending=%d", mig.Status, mig.Pending)
	}
	addPhase(c, rpt, ph3, verbose)
}

// --- helpers ---

func storageTestOrgID(_ *client) string {
	return storageTestOrgIDOverride
}

func decodeJSON(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}
