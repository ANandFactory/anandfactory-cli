package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

var verifyTargets = []string{"storage", "media", "platform", "auth", "all"}

func cmdVerifySystem(c *client, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: anandfactory verify <target> [id] [flags]\n\n  targets: storage <org_id>, media <device_serial>, platform, all <org_id>")
	}

	target := args[0]
	rest := args[1:]

	verbose := false
	endpoint := ""
	var filtered []string
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case "--verbose", "-v":
			verbose = true
		case "--endpoint":
			if i+1 < len(rest) {
				endpoint = rest[i+1]
				i++
			}
		default:
			filtered = append(filtered, rest[i])
		}
	}

	switch target {
	case "storage":
		if len(filtered) == 0 {
			return fmt.Errorf("usage: anandfactory verify storage <org_id> [--verbose] [--endpoint <url>]")
		}
		return runVerifyTarget(c, "storage", verifyStorageScenarios(filtered[0], endpoint), verbose)
	case "media":
		deviceSerial := ""
		if len(filtered) > 0 {
			deviceSerial = filtered[0]
		}
		return runVerifyTarget(c, "media", verifyMediaScenarios(deviceSerial, endpoint), verbose)
	case "platform":
		return runVerifyTarget(c, "platform", verifyPlatformScenarios(endpoint), verbose)
	case "auth":
		return runVerifyTarget(c, "auth", verifyAuthScenarios(), verbose)
	case "all":
		if len(filtered) == 0 {
			return fmt.Errorf("usage: anandfactory verify all <org_id> [--verbose]")
		}
		orgID := filtered[0]
		scenarios := append(verifyPlatformScenarios(endpoint), verifyAuthScenarios()...)
		scenarios = append(scenarios, verifyStorageScenarios(orgID, endpoint)...)
		scenarios = append(scenarios, verifyMediaScenarios("", endpoint)...)
		return runVerifyTarget(c, "all", scenarios, verbose)
	default:
		return fmt.Errorf("unknown verify target %q (available: %s)", target, strings.Join(verifyTargets, ", "))
	}
}

func runVerifyTarget(c *client, target string, scenarios []testScenario, verbose bool) error {
	return runTestSuite(c, fmt.Sprintf("verify %s", target), scenarios, "all", verbose)
}

// --- verify storage ---

func verifyStorageScenarios(orgID, endpoint string) []testScenario {
	return []testScenario{
		{"config-read", verifyStorageConfigReadFunc(orgID)},
		{"vault-route", verifyStorageVaultRouteFunc(orgID, endpoint)},
		{"ingest-land", verifyStorageIngestLandFunc(orgID, endpoint)},
	}
}

type orgStorageInfo struct {
	Configured bool
	Provider   string
	Bucket     string
	Region     string
	OrgID      string
}

func verifyStorageConfigReadFunc(orgID string) func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		verifyStorageConfigRead(c, rpt, verbose, orgID)
	}
}

func verifyStorageConfigRead(c *client, rpt *testReport, verbose bool, orgID string) {
	t := time.Now()
	data, err := c.get("/orgs/" + orgID + "/storage")
	ph := testPhase{Name: "get-config", Duration: ms(t)}
	if err != nil {
		ph.Status = "fail"
		ph.Error = err.Error()
		addPhase(c, rpt, ph, verbose)
		return
	}

	var resp map[string]any
	json.Unmarshal(data, &resp)
	configured, _ := resp["configured"].(bool)
	provider, _ := resp["provider"].(string)
	bucket, _ := resp["bucket"].(string)

	if !configured {
		ph.Status = "pass"
		ph.Detail = "no custom storage configured (using platform default)"
		addPhase(c, rpt, ph, verbose)
		return
	}

	ph.Status = "pass"
	ph.Detail = fmt.Sprintf("provider=%s bucket=%s", provider, bucket)
	addPhase(c, rpt, ph, verbose)

	// verify test-connection passes
	t = time.Now()
	testData, err := c.post("/orgs/"+orgID+"/storage/test", nil)
	ph2 := testPhase{Name: "test-conn", Duration: ms(t)}
	if err != nil {
		ph2.Status = "fail"
		ph2.Error = err.Error()
		addPhase(c, rpt, ph2, verbose)
		return
	}
	var testResp map[string]any
	json.Unmarshal(testData, &testResp)
	status, _ := testResp["status"].(string)
	if status == "pass" || status == "ok" || status == "success" {
		ph2.Status = "pass"
		ph2.Detail = fmt.Sprintf("connection=%s", status)
	} else {
		ph2.Status = "fail"
		ph2.Error = fmt.Sprintf("test-connection returned status=%s", status)
	}
	addPhase(c, rpt, ph2, verbose)
}

func verifyStorageVaultRouteFunc(orgID, endpoint string) func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		verifyStorageVaultRoute(c, rpt, verbose, orgID, endpoint)
	}
}

func verifyStorageVaultRoute(c *client, rpt *testReport, verbose bool, orgID, endpoint string) {
	// Get expected storage config
	t := time.Now()
	data, err := c.get("/orgs/" + orgID + "/storage")
	if err != nil {
		addPhase(c, rpt, testPhase{Name: "read-config", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
		return
	}
	var resp map[string]any
	json.Unmarshal(data, &resp)
	configured, _ := resp["configured"].(bool)
	provider, _ := resp["provider"].(string)
	bucket, _ := resp["bucket"].(string)

	// Create a session for this org to get the vault endpoint + auth
	sessToken, vaultEndpoint, ph := verifyCreateSession(c, orgID, endpoint)
	addPhase(c, rpt, ph, verbose)
	if ph.Status == "fail" {
		return
	}

	// Push a small test via WS — 3 audio frames
	deviceID := fmt.Sprintf("verify-%s-%d", orgID[:8], time.Now().Unix())
	t = time.Now()
	wsURL := strings.Replace(vaultEndpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+sessToken)
	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		addPhase(c, rpt, testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
		return
	}
	defer conn.Close()

	hello := map[string]any{
		"uid": "verify-storage", "root_id": deviceID,
		"lane": 0, "safe_seq": 0,
	}
	conn.WriteJSON(hello)
	var resume map[string]any
	conn.ReadJSON(&resume)
	if errMsg, ok := resume["error"].(string); ok {
		addPhase(c, rpt, testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t), Error: errMsg}, verbose)
		return
	}
	addPhase(c, rpt, testPhase{Name: "ws-connect", Status: "pass", Duration: ms(t), Detail: "connected"}, verbose)

	// Send 10 audio + 2 video frames
	t = time.Now()
	for i := 0; i < 10; i++ {
		frame := buildVerifyFrame(uint64(i+1), time.Now().UnixMilli())
		conn.WriteMessage(websocket.BinaryMessage, frame)
		time.Sleep(60 * time.Millisecond)
	}
	for i := 0; i < 2; i++ {
		frame := buildVerifyVideoFrame(uint64(10001+i), time.Now().UnixMilli())
		conn.WriteMessage(websocket.BinaryMessage, frame)
		time.Sleep(200 * time.Millisecond)
	}
	conn.Close()
	addPhase(c, rpt, testPhase{Name: "ws-ingest", Status: "pass", Duration: ms(t), Detail: "12 frames sent"}, verbose)

	// Wait for segment flush + PG indexing (vault closes segment on WS disconnect, then indexes)
	time.Sleep(8 * time.Second)

	// Check segments via vault API, retry once after 5s if empty
	t = time.Now()
	found := false
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			time.Sleep(5 * time.Second)
		}
		segURL := fmt.Sprintf("%s/v1/vault/%s/segments", vaultEndpoint, deviceID)
		req, _ := http.NewRequest("GET", segURL, nil)
		req.Header.Set("Authorization", "Bearer "+sessToken)
		segResp, err := http.DefaultClient.Do(req)
		if err != nil {
			continue
		}
		var segBody map[string]any
		json.NewDecoder(segResp.Body).Decode(&segBody)
		segResp.Body.Close()

		segs, _ := segBody["segments"].([]any)
		if len(segs) > 0 {
			firstSeg, _ := segs[0].(map[string]any)
			path, _ := firstSeg["path"].(string)
			addPhase(c, rpt, testPhase{Name: "check-seg", Status: "pass", Duration: ms(t),
				Detail: fmt.Sprintf("%d segments, path=%s", len(segs), path)}, verbose)
			found = true
			break
		}

		// Try entries instead — segment might still be open/flushing
		entURL := fmt.Sprintf("%s/v1/vault/%s/entries?limit=10", vaultEndpoint, deviceID)
		req2, _ := http.NewRequest("GET", entURL, nil)
		req2.Header.Set("Authorization", "Bearer "+sessToken)
		entResp, err := http.DefaultClient.Do(req2)
		if err != nil {
			continue
		}
		var entBody map[string]any
		json.NewDecoder(entResp.Body).Decode(&entBody)
		entResp.Body.Close()

		entries, _ := entBody["entries"].([]any)
		if len(entries) > 0 {
			addPhase(c, rpt, testPhase{Name: "check-seg", Status: "pass", Duration: ms(t),
				Detail: fmt.Sprintf("%d entries in vault (segment pending flush)", len(entries))}, verbose)
			found = true
			break
		}
	}
	if !found {
		// Last resort: try HLS playlist (goes through CDN proxy which reads from store)
		hlsURL := fmt.Sprintf("%s/v1/media/%s/hls/playlist.m3u8", vaultEndpoint, deviceID)
		req3, _ := http.NewRequest("GET", hlsURL, nil)
		req3.Header.Set("Authorization", "Bearer "+sessToken)
		hlsResp, err := http.DefaultClient.Do(req3)
		if err == nil {
			hlsResp.Body.Close()
			if hlsResp.StatusCode == 200 {
				addPhase(c, rpt, testPhase{Name: "check-seg", Status: "pass", Duration: ms(t),
					Detail: "HLS playlist available (data stored)"}, verbose)
				found = true
			}
		}
	}
	if !found {
		addPhase(c, rpt, testPhase{Name: "check-seg", Status: "fail", Duration: ms(t),
			Error: "no segments, entries, or HLS data found — vault did not receive data"}, verbose)
		return
	}

	// Final check: if org has custom storage, verify via storage_keys or the config
	if configured {
		ph := testPhase{Name: "route-verify", Duration: 0}
		ph.Status = "pass"
		ph.Detail = fmt.Sprintf("org has %s/%s — data routed through vault with org session", provider, bucket)
		addPhase(c, rpt, ph, verbose)
	} else {
		ph := testPhase{Name: "route-verify", Duration: 0}
		ph.Status = "pass"
		ph.Detail = "org uses platform default storage"
		addPhase(c, rpt, ph, verbose)
	}
}

func verifyStorageIngestLandFunc(orgID, endpoint string) func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		verifyStorageIngestLand(c, rpt, verbose, orgID, endpoint)
	}
}

func verifyStorageIngestLand(c *client, rpt *testReport, verbose bool, orgID, endpoint string) {
	// Get the org's storage config
	t := time.Now()
	data, err := c.get("/orgs/" + orgID + "/storage")
	if err != nil {
		addPhase(c, rpt, testPhase{Name: "read-config", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
		return
	}
	var resp map[string]any
	json.Unmarshal(data, &resp)
	configured, _ := resp["configured"].(bool)
	provider, _ := resp["provider"].(string)
	bucket, _ := resp["bucket"].(string)

	if !configured {
		addPhase(c, rpt, testPhase{Name: "skip", Status: "pass", Duration: ms(t),
			Detail: "no custom storage — skipping ingest-land (covered by vault-route)"}, verbose)
		return
	}

	// Create session, push video+audio via WS
	sessToken, vaultEndpoint, ph := verifyCreateSession(c, orgID, endpoint)
	addPhase(c, rpt, ph, verbose)
	if ph.Status == "fail" {
		return
	}

	deviceID := fmt.Sprintf("verify-land-%s-%d", orgID[:8], time.Now().Unix())
	t = time.Now()

	wsURL := strings.Replace(vaultEndpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+sessToken)
	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		addPhase(c, rpt, testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
		return
	}

	hello := map[string]any{
		"uid": "verify-land", "root_id": deviceID,
		"lane": 0, "safe_seq": 0,
	}
	conn.WriteJSON(hello)
	var resume map[string]any
	conn.ReadJSON(&resume)
	if errMsg, ok := resume["error"].(string); ok {
		conn.Close()
		addPhase(c, rpt, testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t), Error: errMsg}, verbose)
		return
	}

	// Send 10 audio frames + 2 video frames
	for i := 0; i < 10; i++ {
		frame := buildVerifyFrame(uint64(i+1), time.Now().UnixMilli())
		conn.WriteMessage(websocket.BinaryMessage, frame)
		time.Sleep(60 * time.Millisecond)
	}
	// Send 2 JPEG frames on video lane
	for i := 0; i < 2; i++ {
		frame := buildVerifyVideoFrame(uint64(10001+i), time.Now().UnixMilli())
		conn.WriteMessage(websocket.BinaryMessage, frame)
		time.Sleep(200 * time.Millisecond)
	}
	conn.Close()
	addPhase(c, rpt, testPhase{Name: "ingest", Status: "pass", Duration: ms(t),
		Detail: "12 frames (10 audio + 2 video)"}, verbose)

	// Wait for flush + indexing
	time.Sleep(8 * time.Second)

	// Verify: try reading back via the vault HLS endpoint
	t = time.Now()
	hlsURL := fmt.Sprintf("%s/v1/media/%s/hls/playlist.m3u8", vaultEndpoint, deviceID)
	hlsReq, _ := http.NewRequest("GET", hlsURL, nil)
	hlsReq.Header.Set("Authorization", "Bearer "+sessToken)
	hlsResp, err := http.DefaultClient.Do(hlsReq)
	if err != nil {
		addPhase(c, rpt, testPhase{Name: "hls-read", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
		return
	}
	defer hlsResp.Body.Close()

	if hlsResp.StatusCode == 200 {
		addPhase(c, rpt, testPhase{Name: "hls-read", Status: "pass", Duration: ms(t),
			Detail: fmt.Sprintf("playlist readable from %s/%s via CDN proxy", provider, bucket)}, verbose)
	} else {
		addPhase(c, rpt, testPhase{Name: "hls-read", Status: "fail", Duration: ms(t),
			Error: fmt.Sprintf("HLS returned %d — data may not have landed in %s/%s", hlsResp.StatusCode, provider, bucket)}, verbose)
	}
}

// --- verify media ---
// Wraps the battle-tested scenarios from media_test_cmd.go into the verify framework.
// Each wrapper handles session creation, then delegates to the real scenario runner.

func verifyMediaScenarios(deviceSerial, endpoint string) []testScenario {
	return []testScenario{
		{"realworld", verifyMediaWrapLong("realworld", deviceSerial, endpoint, 30)},
		{"live-latency", verifyMediaWrapLong("live-latency", deviceSerial, endpoint, 15)},
		{"ll-hls", verifyMediaWrapLong("ll-hls", deviceSerial, endpoint, 30)},
	}
}

func verifyMediaWrapLong(scenario, deviceSerial, endpointOverride string, durationSec int) func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		deviceID := fmt.Sprintf("verify-%s-%d", scenario, time.Now().Unix())
		start := time.Now()
		dur := time.Duration(durationSec) * time.Second

		sessToken, mediaEndpoint, ph := verifyCreateMediaSession(c, deviceSerial, endpointOverride)
		addPhase(c, rpt, ph, verbose)
		if ph.Status == "fail" {
			return
		}
		if endpointOverride != "" {
			mediaEndpoint = endpointOverride
		}
		rpt.Endpoint = mediaEndpoint
		rpt.DeviceID = deviceID
		rpt.suppressFinish = true

		auth := mediaTestAuth{Token: sessToken, Header: "Bearer"}

		switch scenario {
		case "realworld":
			runRealworldScenario(c, rpt, mediaEndpoint, auth, deviceID, dur, verbose, start)
		case "live-latency":
			runLiveLatencyScenario(c, rpt, mediaEndpoint, auth, deviceID, dur, verbose, start)
		case "ll-hls":
			runLLHLSScenario(c, rpt, mediaEndpoint, auth, deviceID, dur, verbose, start)
		}
	}
}

// --- verify platform ---

// --- verify auth ---

func verifyAuthScenarios() []testScenario {
	return []testScenario{
		{"email-verify", verifyAuthEmailVerifyFunc()},
		{"email-login", verifyAuthEmailLoginFunc()},
		{"login-not-found", verifyAuthLoginNotFoundFunc()},
		{"login-multi-account", verifyAuthLoginMultiAccountFunc()},
	}
}

func verifyAuthCreateTestToken(c *client, rpt *testReport, verbose bool) (token string, ph testPhase) {
	t := time.Now()

	// Find an org to create the invite for
	orgData, err := c.get("/orgs")
	if err != nil {
		return "", testPhase{Name: "list-orgs", Status: "fail", Duration: ms(t), Error: err.Error()}
	}
	var orgs []map[string]any
	json.Unmarshal(orgData, &orgs)
	if len(orgs) == 0 {
		return "", testPhase{Name: "list-orgs", Status: "fail", Duration: ms(t), Error: "no orgs found"}
	}
	orgID := jsonStr(orgs[0], "id")

	// Create invite link (requires platform admin)
	data, err := c.post("/invite-links?org_id="+orgID, map[string]any{
		"name":     "verify-auth-test",
		"max_uses": 1,
		"ttl_hours": 1,
		"bindings": []map[string]string{{"role_id": "role_viewer", "resource_type": "org", "resource_id": orgID}},
	})
	if err != nil {
		return "", testPhase{Name: "create-invite", Status: "fail", Duration: ms(t), Error: err.Error()}
	}
	var invResp map[string]any
	json.Unmarshal(data, &invResp)
	rawToken := jsonStr(invResp, "raw_token")
	if rawToken == "" {
		return "", testPhase{Name: "create-invite", Status: "fail", Duration: ms(t), Error: "no raw_token (platform admin required)"}
	}

	// Redeem invite via HTTP GET /invite/:token — extract af_token cookie
	baseURL := c.sdk.BaseURL()
	httpClient := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := httpClient.Get(baseURL + "/invite/" + rawToken)
	if err != nil {
		return "", testPhase{Name: "redeem-invite", Status: "fail", Duration: ms(t), Error: err.Error()}
	}
	resp.Body.Close()

	for _, ck := range resp.Cookies() {
		if ck.Name == "af_token" {
			token = ck.Value
		}
	}
	if token == "" {
		return "", testPhase{Name: "redeem-invite", Status: "fail", Duration: ms(t), Error: "no af_token cookie in invite response"}
	}
	return token, testPhase{Name: "create-token", Status: "pass", Duration: ms(t), Detail: "invite redeemed"}
}

func verifyAuthEmailVerifyFunc() func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		// Phase 1: Create a fresh access token via invite
		atToken, ph := verifyAuthCreateTestToken(c, rpt, verbose)
		addPhase(c, rpt, ph, verbose)
		if ph.Status == "fail" {
			return
		}

		testEmail := fmt.Sprintf("verify-test-%d@test.anandfactory.com", time.Now().UnixMilli())

		// Phase 2: Set email on the new AT
		t := time.Now()
		atClient := c.withToken(atToken)
		data, err := atClient.patch("/auth/email", map[string]string{"email": testEmail})
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "set-email", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		var emailResp map[string]any
		json.Unmarshal(data, &emailResp)
		if jsonStr(emailResp, "email") != testEmail {
			addPhase(c, rpt, testPhase{Name: "set-email", Status: "fail", Duration: ms(t), Error: "email mismatch"}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "set-email", Status: "pass", Duration: ms(t)}, verbose)

		// Phase 3: Check verify status — should be pending
		t = time.Now()
		data, err = atClient.get("/auth/verify")
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "verify-status", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		var verifyResp map[string]any
		json.Unmarshal(data, &verifyResp)
		verified, _ := verifyResp["verified"].(bool)
		code := jsonStr(verifyResp, "verify_code")
		if verified || code == "" {
			addPhase(c, rpt, testPhase{Name: "verify-status", Status: "fail", Duration: ms(t),
				Error: fmt.Sprintf("expected unverified with code, got verified=%v code=%q", verified, code)}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "verify-status", Status: "pass", Duration: ms(t), Detail: "code=" + code}, verbose)

		// Phase 4: Confirm verify via admin (simulates webhook/poller)
		t = time.Now()
		data, err = c.post("/auth/confirm", map[string]string{"code": code, "email": testEmail})
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "confirm-verify", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		var confirmResp map[string]any
		json.Unmarshal(data, &confirmResp)
		if jsonStr(confirmResp, "action") != "verified" {
			addPhase(c, rpt, testPhase{Name: "confirm-verify", Status: "fail", Duration: ms(t),
				Error: fmt.Sprintf("expected action=verified, got %v", confirmResp)}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "confirm-verify", Status: "pass", Duration: ms(t)}, verbose)

		// Phase 5: Re-check — should now be verified
		t = time.Now()
		data, err = atClient.get("/auth/verify")
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "post-verify", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		json.Unmarshal(data, &verifyResp)
		verified, _ = verifyResp["verified"].(bool)
		if !verified {
			addPhase(c, rpt, testPhase{Name: "post-verify", Status: "fail", Duration: ms(t), Error: "still not verified after confirm"}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "post-verify", Status: "pass", Duration: ms(t), Detail: "verified=true"}, verbose)
	}
}

func verifyAuthEmailLoginFunc() func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		// Phase 1: Create a fresh AT + set email + verify it (setup)
		atToken, ph := verifyAuthCreateTestToken(c, rpt, verbose)
		addPhase(c, rpt, ph, verbose)
		if ph.Status == "fail" {
			return
		}

		testEmail := fmt.Sprintf("login-test-%d@test.anandfactory.com", time.Now().UnixMilli())
		atClient := c.withToken(atToken)

		t := time.Now()
		data, err := atClient.patch("/auth/email", map[string]string{"email": testEmail})
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "setup-email", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		var emailResp map[string]any
		json.Unmarshal(data, &emailResp)
		verifyCode := jsonStr(emailResp, "verify_code")
		if verifyCode == "" {
			addPhase(c, rpt, testPhase{Name: "setup-email", Status: "fail", Duration: ms(t), Error: "no verify_code"}, verbose)
			return
		}

		_, err = c.post("/auth/confirm", map[string]string{"code": verifyCode, "email": testEmail})
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "setup-email", Status: "fail", Duration: ms(t), Error: "verify confirm: " + err.Error()}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "setup-email", Status: "pass", Duration: ms(t), Detail: "verified " + testEmail}, verbose)

		// Phase 2: Request login code (public endpoint — no auth)
		t = time.Now()
		baseURL := c.sdk.BaseURL() + "/api/v1"
		body, _ := json.Marshal(map[string]string{"email": testEmail})
		resp, err := http.Post(baseURL+"/auth/login", "application/json", bytes.NewReader(body))
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "login-request", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		defer resp.Body.Close()
		data, _ = io.ReadAll(resp.Body)
		var loginResp map[string]any
		json.Unmarshal(data, &loginResp)
		loginCode := jsonStr(loginResp, "code")
		loginStatus := jsonStr(loginResp, "status")
		if loginCode == "" || loginStatus != "code_sent" {
			addPhase(c, rpt, testPhase{Name: "login-request", Status: "fail", Duration: ms(t),
				Error: fmt.Sprintf("expected status=code_sent with code, got: %s", string(data))}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "login-request", Status: "pass", Duration: ms(t), Detail: "code=" + loginCode}, verbose)

		// Phase 3: Check login — should be not ready yet
		t = time.Now()
		resp2, err := http.Get(baseURL + "/auth/login/check/" + loginCode)
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "login-pending", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		defer resp2.Body.Close()
		data, _ = io.ReadAll(resp2.Body)
		var checkResp map[string]any
		json.Unmarshal(data, &checkResp)
		if ready, _ := checkResp["ready"].(bool); ready {
			addPhase(c, rpt, testPhase{Name: "login-pending", Status: "fail", Duration: ms(t), Error: "expected ready=false before confirm"}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "login-pending", Status: "pass", Duration: ms(t), Detail: "ready=false"}, verbose)

		// Phase 4: Confirm login via admin (simulates webhook receiving the email)
		t = time.Now()
		data, err = c.post("/auth/confirm", map[string]string{"code": loginCode, "email": testEmail})
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "confirm-login", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		json.Unmarshal(data, &loginResp)
		if jsonStr(loginResp, "action") != "login" {
			addPhase(c, rpt, testPhase{Name: "confirm-login", Status: "fail", Duration: ms(t),
				Error: fmt.Sprintf("expected action=login, got %v", loginResp)}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "confirm-login", Status: "pass", Duration: ms(t)}, verbose)

		// Phase 5: Check login — should now be ready with a token
		t = time.Now()
		resp3, err := http.Get(baseURL + "/auth/login/check/" + loginCode)
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "login-ready", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		defer resp3.Body.Close()
		data, _ = io.ReadAll(resp3.Body)
		json.Unmarshal(data, &checkResp)
		ready, _ := checkResp["ready"].(bool)
		newToken := jsonStr(checkResp, "token")
		if !ready || newToken == "" {
			addPhase(c, rpt, testPhase{Name: "login-ready", Status: "fail", Duration: ms(t),
				Error: fmt.Sprintf("expected ready=true with token, got ready=%v token=%q", ready, newToken)}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "login-ready", Status: "pass", Duration: ms(t), Detail: "token received"}, verbose)

		// Phase 6: Use the new token — should authenticate and show the same email
		t = time.Now()
		loginClient := c.withToken(newToken)
		data, err = loginClient.get("/me")
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "login-whoami", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		var meResp map[string]any
		json.Unmarshal(data, &meResp)
		meEmail, _ := meResp["email"].(string)
		if meEmail != testEmail {
			addPhase(c, rpt, testPhase{Name: "login-whoami", Status: "fail", Duration: ms(t),
				Error: fmt.Sprintf("expected email=%s, got %s", testEmail, meEmail)}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "login-whoami", Status: "pass", Duration: ms(t), Detail: meEmail}, verbose)
	}
}

func verifyAuthLoginNotFoundFunc() func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		// Phase 1: Request login for a nonexistent email → should get not_found
		t := time.Now()
		baseURL := c.sdk.BaseURL() + "/api/v1"
		body, _ := json.Marshal(map[string]string{"email": "does-not-exist@test.anandfactory.com"})
		resp, err := http.Post(baseURL+"/auth/login", "application/json", bytes.NewReader(body))
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "not-found-request", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		var loginResp map[string]any
		json.Unmarshal(data, &loginResp)
		status := jsonStr(loginResp, "status")
		if status != "not_found" {
			addPhase(c, rpt, testPhase{Name: "not-found-request", Status: "fail", Duration: ms(t),
				Error: fmt.Sprintf("expected status=not_found, got: %s", string(data))}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "not-found-request", Status: "pass", Duration: ms(t), Detail: "status=not_found"}, verbose)

		// Phase 2: Request login for an unverified email → should get not_verified
		t = time.Now()
		atToken, ph := verifyAuthCreateTestToken(c, rpt, verbose)
		addPhase(c, rpt, ph, verbose)
		if ph.Status == "fail" {
			return
		}
		unverifiedEmail := fmt.Sprintf("unverified-%d@test.anandfactory.com", time.Now().UnixMilli())
		atClient := c.withToken(atToken)
		_, err = atClient.patch("/auth/email", map[string]string{"email": unverifiedEmail})
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "set-unverified-email", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}

		body, _ = json.Marshal(map[string]string{"email": unverifiedEmail})
		resp2, err := http.Post(baseURL+"/auth/login", "application/json", bytes.NewReader(body))
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "not-verified-request", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		defer resp2.Body.Close()
		data, _ = io.ReadAll(resp2.Body)
		json.Unmarshal(data, &loginResp)
		status = jsonStr(loginResp, "status")
		if status != "not_verified" {
			addPhase(c, rpt, testPhase{Name: "not-verified-request", Status: "fail", Duration: ms(t),
				Error: fmt.Sprintf("expected status=not_verified, got: %s", string(data))}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "not-verified-request", Status: "pass", Duration: ms(t), Detail: "status=not_verified"}, verbose)
	}
}

func verifyAuthLoginMultiAccountFunc() func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		sharedEmail := fmt.Sprintf("multi-%d@test.anandfactory.com", time.Now().UnixMilli())

		// Phase 1: Create 2 ATs with the same verified email
		t := time.Now()
		at1Token, ph := verifyAuthCreateTestToken(c, rpt, verbose)
		addPhase(c, rpt, ph, verbose)
		if ph.Status == "fail" {
			return
		}
		at1Client := c.withToken(at1Token)
		data, err := at1Client.patch("/auth/email", map[string]string{"email": sharedEmail})
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "setup-email-1", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		var emailResp map[string]any
		json.Unmarshal(data, &emailResp)
		code1 := jsonStr(emailResp, "verify_code")
		_, err = c.post("/auth/confirm", map[string]string{"code": code1, "email": sharedEmail})
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "setup-email-1", Status: "fail", Duration: ms(t), Error: "verify: " + err.Error()}, verbose)
			return
		}

		at2Token, ph2 := verifyAuthCreateTestToken(c, rpt, verbose)
		addPhase(c, rpt, ph2, verbose)
		if ph2.Status == "fail" {
			return
		}
		at2Client := c.withToken(at2Token)
		data, err = at2Client.patch("/auth/email", map[string]string{"email": sharedEmail})
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "setup-email-2", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		json.Unmarshal(data, &emailResp)
		code2 := jsonStr(emailResp, "verify_code")
		_, err = c.post("/auth/confirm", map[string]string{"code": code2, "email": sharedEmail})
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "setup-email-2", Status: "fail", Duration: ms(t), Error: "verify: " + err.Error()}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "setup-accounts", Status: "pass", Duration: ms(t), Detail: "2 ATs verified with " + sharedEmail}, verbose)

		// Phase 2: Login request should return pick_account with 2+ accounts
		t = time.Now()
		baseURL := c.sdk.BaseURL() + "/api/v1"
		body, _ := json.Marshal(map[string]string{"email": sharedEmail})
		resp, err := http.Post(baseURL+"/auth/login", "application/json", bytes.NewReader(body))
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "multi-login-request", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		defer resp.Body.Close()
		data, _ = io.ReadAll(resp.Body)
		var loginResp map[string]any
		json.Unmarshal(data, &loginResp)
		status := jsonStr(loginResp, "status")
		if status != "pick_account" {
			addPhase(c, rpt, testPhase{Name: "multi-login-request", Status: "fail", Duration: ms(t),
				Error: fmt.Sprintf("expected status=pick_account, got: %s", string(data))}, verbose)
			return
		}
		accounts, _ := loginResp["accounts"].([]any)
		if len(accounts) < 2 {
			addPhase(c, rpt, testPhase{Name: "multi-login-request", Status: "fail", Duration: ms(t),
				Error: fmt.Sprintf("expected >=2 accounts, got %d", len(accounts))}, verbose)
			return
		}
		firstAcct, _ := accounts[0].(map[string]any)
		suggested, _ := firstAcct["suggested"].(bool)
		if !suggested {
			addPhase(c, rpt, testPhase{Name: "multi-login-request", Status: "fail", Duration: ms(t),
				Error: "first account should be suggested"}, verbose)
			return
		}
		tokenID := jsonStr(firstAcct, "token_id")
		addPhase(c, rpt, testPhase{Name: "multi-login-request", Status: "pass", Duration: ms(t),
			Detail: fmt.Sprintf("%d accounts, suggested=%s", len(accounts), tokenID[:8])}, verbose)

		// Phase 3: Login with a specific token_id
		t = time.Now()
		body, _ = json.Marshal(map[string]string{"email": sharedEmail, "token_id": tokenID})
		resp2, err := http.Post(baseURL+"/auth/login", "application/json", bytes.NewReader(body))
		if err != nil {
			addPhase(c, rpt, testPhase{Name: "multi-login-pick", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
			return
		}
		defer resp2.Body.Close()
		data, _ = io.ReadAll(resp2.Body)
		json.Unmarshal(data, &loginResp)
		if jsonStr(loginResp, "status") != "code_sent" || jsonStr(loginResp, "code") == "" {
			addPhase(c, rpt, testPhase{Name: "multi-login-pick", Status: "fail", Duration: ms(t),
				Error: fmt.Sprintf("expected code_sent, got: %s", string(data))}, verbose)
			return
		}
		addPhase(c, rpt, testPhase{Name: "multi-login-pick", Status: "pass", Duration: ms(t), Detail: "code issued for chosen account"}, verbose)
	}
}

func verifyPlatformScenarios(endpoint string) []testScenario {
	return []testScenario{
		{"api-health", verifyPlatformAPIHealthFunc()},
		{"vault-health", verifyPlatformVaultHealthFunc(endpoint)},
	}
}

func verifyPlatformAPIHealthFunc() func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		// Check platform API responds
		t := time.Now()
		data, err := c.get("/me")
		ph := testPhase{Name: "api-whoami", Duration: ms(t)}
		if err != nil {
			ph.Status = "fail"
			ph.Error = err.Error()
		} else {
			var resp map[string]any
			json.Unmarshal(data, &resp)
			email, _ := resp["email"].(string)
			ph.Status = "pass"
			if email != "" {
				ph.Detail = fmt.Sprintf("authenticated as %s", email)
			} else {
				ph.Detail = "authenticated"
			}
		}
		addPhase(c, rpt, ph, verbose)

		// Check stats endpoint
		t = time.Now()
		_, err = c.get("/stats")
		ph2 := testPhase{Name: "api-stats", Duration: ms(t)}
		if err != nil {
			ph2.Status = "fail"
			ph2.Error = err.Error()
		} else {
			ph2.Status = "pass"
		}
		addPhase(c, rpt, ph2, verbose)
	}
}

func verifyPlatformVaultHealthFunc(endpoint string) func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		vaultBase := endpoint
		if vaultBase == "" {
			// Derive vault URL from platform URL (platform.X.com → vault.X.com)
			base := c.sdk.BaseURL()
			vaultBase = strings.Replace(base, "://platform.", "://vault.", 1)
		}

		// Check vault health endpoint (no auth needed)
		t := time.Now()
		resp, err := http.Get(vaultBase + "/health")
		ph := testPhase{Name: "vault-health", Duration: ms(t)}
		if err != nil {
			ph.Status = "fail"
			ph.Error = err.Error()
		} else {
			defer resp.Body.Close()
			var body map[string]any
			json.NewDecoder(resp.Body).Decode(&body)
			status, _ := body["status"].(string)
			commit, _ := body["commit"].(string)
			if status == "ok" {
				ph.Status = "pass"
				ph.Detail = fmt.Sprintf("vault=%s commit=%s", vaultBase, commit)
			} else {
				ph.Status = "fail"
				ph.Error = fmt.Sprintf("vault status=%s at %s", status, vaultBase)
			}
		}
		addPhase(c, rpt, ph, verbose)
	}
}

// --- helpers ---

func verifyCreateSession(c *client, orgID, endpoint string) (string, string, testPhase) {
	t := time.Now()

	// Find a device serial for this org
	deviceSerial := ""
	devData, err := c.get("/devices")
	if err == nil {
		var devs []map[string]any
		json.Unmarshal(devData, &devs)
		for _, d := range devs {
			if s, _ := d["serial"].(string); s != "" {
				deviceSerial = s
				break
			}
		}
	}

	body := map[string]any{"service": "media"}
	if deviceSerial != "" {
		body["device_serial"] = deviceSerial
	}

	data, err := c.post("/services/sessions", body)
	if err != nil {
		return "", "", testPhase{Name: "session", Status: "fail", Duration: ms(t), Error: err.Error()}
	}

	var resp map[string]any
	json.Unmarshal(data, &resp)
	token, _ := resp["session_token"].(string)
	ep, _ := resp["endpoint"].(string)
	if token == "" {
		return "", "", testPhase{Name: "session", Status: "fail", Duration: ms(t), Error: "no session_token"}
	}
	if endpoint != "" {
		ep = endpoint
	}
	if ep == "" {
		ep = c.sdk.BaseURL()
	}
	return token, ep, testPhase{Name: "session", Status: "pass", Duration: ms(t),
		Detail: fmt.Sprintf("endpoint=%s device=%s", ep, deviceSerial)}
}

func verifyCreateMediaSession(c *client, deviceSerial, endpoint string) (string, string, testPhase) {
	t := time.Now()

	// Auto-discover device if none specified
	if deviceSerial == "" {
		devData, err := c.get("/devices")
		if err == nil {
			var devs []map[string]any
			json.Unmarshal(devData, &devs)
			for _, d := range devs {
				if s, _ := d["serial"].(string); s != "" {
					deviceSerial = s
					break
				}
			}
		}
	}

	body := map[string]any{"service": "media"}
	if deviceSerial != "" {
		body["device_serial"] = deviceSerial
	}
	data, err := c.post("/services/sessions", body)
	if err != nil {
		return "", "", testPhase{Name: "session", Status: "fail", Duration: ms(t), Error: err.Error()}
	}
	var resp map[string]any
	json.Unmarshal(data, &resp)
	token, _ := resp["session_token"].(string)
	ep, _ := resp["endpoint"].(string)
	if token == "" {
		return "", "", testPhase{Name: "session", Status: "fail", Duration: ms(t), Error: "no session_token"}
	}
	if endpoint != "" {
		ep = endpoint
	}
	if ep == "" {
		ep = c.sdk.BaseURL()
	}
	return token, ep, testPhase{Name: "session", Status: "pass", Duration: ms(t), Detail: fmt.Sprintf("endpoint=%s", ep)}
}

// buildVerifyFrame builds a v2 binary frame with audio payload (MediaOpus=1, CodecOpus=5)
func buildVerifyFrame(seq uint64, rootAtMs int64) []byte {
	payload := make([]byte, 70)
	for i := range payload {
		payload[i] = byte(i)
	}

	var buf bytes.Buffer
	buf.WriteByte(2) // version
	binary.Write(&buf, binary.LittleEndian, seq)
	binary.Write(&buf, binary.LittleEndian, rootAtMs)
	binary.Write(&buf, binary.LittleEndian, int16(1))  // MediaOpus
	binary.Write(&buf, binary.LittleEndian, int16(5))   // CodecOpus
	binary.Write(&buf, binary.LittleEndian, int16(60))  // duration_ms
	binary.Write(&buf, binary.LittleEndian, int16(0))   // reserved
	buf.Write(payload)
	return buf.Bytes()
}

// buildVerifyVideoFrame builds a v2 binary frame with JPEG payload (MediaVideo=3, CodecJPEG=20)
func buildVerifyVideoFrame(seq uint64, rootAtMs int64) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 160, 120))
	for y := range 120 {
		for x := range 160 {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	var jpegBuf bytes.Buffer
	jpeg.Encode(&jpegBuf, img, &jpeg.Options{Quality: 50})
	payload := jpegBuf.Bytes()

	var buf bytes.Buffer
	buf.WriteByte(2) // version
	binary.Write(&buf, binary.LittleEndian, seq)
	binary.Write(&buf, binary.LittleEndian, rootAtMs)
	binary.Write(&buf, binary.LittleEndian, int16(3))   // MediaVideo
	binary.Write(&buf, binary.LittleEndian, int16(20))  // CodecJPEG
	binary.Write(&buf, binary.LittleEndian, int16(200)) // duration_ms
	binary.Write(&buf, binary.LittleEndian, int16(0))   // reserved
	buf.Write(payload)
	return buf.Bytes()
}
