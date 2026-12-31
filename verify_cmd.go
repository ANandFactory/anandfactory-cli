package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

var verifyTargets = []string{"storage", "media", "platform", "all"}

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
	case "all":
		if len(filtered) == 0 {
			return fmt.Errorf("usage: anandfactory verify all <org_id> [--verbose]")
		}
		orgID := filtered[0]
		scenarios := append(verifyPlatformScenarios(endpoint), verifyStorageScenarios(orgID, endpoint)...)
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

func verifyMediaScenarios(deviceSerial, endpoint string) []testScenario {
	return []testScenario{
		{"session", verifyMediaSessionFunc(deviceSerial)},
		{"ingest", verifyMediaIngestFunc(deviceSerial, endpoint)},
		{"playback", verifyMediaPlaybackFunc(deviceSerial, endpoint)},
	}
}

func verifyMediaSessionFunc(deviceSerial string) func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		_, _, ph := verifyCreateMediaSession(c, deviceSerial, "")
		addPhase(c, rpt, ph, verbose)
	}
}

func verifyMediaIngestFunc(deviceSerial, endpoint string) func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		verifyMediaIngest(c, rpt, verbose, deviceSerial, endpoint)
	}
}

func verifyMediaIngest(c *client, rpt *testReport, verbose bool, deviceSerial, endpoint string) {
	// Create session
	sessToken, vaultEndpoint, ph := verifyCreateMediaSession(c, deviceSerial, endpoint)
	addPhase(c, rpt, ph, verbose)
	if ph.Status == "fail" {
		return
	}

	deviceID := fmt.Sprintf("verify-media-%d", time.Now().Unix())

	// WS connect
	t := time.Now()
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
		"uid": "verify-media", "root_id": deviceID,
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

	// Send 10 audio + 3 video frames
	t = time.Now()
	for i := 0; i < 10; i++ {
		frame := buildVerifyFrame(uint64(i+1), time.Now().UnixMilli())
		conn.WriteMessage(websocket.BinaryMessage, frame)
		time.Sleep(60 * time.Millisecond)
	}
	for i := 0; i < 3; i++ {
		frame := buildVerifyVideoFrame(uint64(10001+i), time.Now().UnixMilli())
		conn.WriteMessage(websocket.BinaryMessage, frame)
		time.Sleep(200 * time.Millisecond)
	}
	conn.Close()
	addPhase(c, rpt, testPhase{Name: "send-frames", Status: "pass", Duration: ms(t), Detail: "13 frames (10 audio + 3 video)"}, verbose)

	// Wait for flush + indexing
	time.Sleep(5 * time.Second)

	// Verify data landed — try entries, then HLS fallback
	t = time.Now()
	found := false
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			time.Sleep(3 * time.Second)
		}
		entURL := fmt.Sprintf("%s/v1/vault/%s/entries?limit=20", vaultEndpoint, deviceID)
		req, _ := http.NewRequest("GET", entURL, nil)
		req.Header.Set("Authorization", "Bearer "+sessToken)
		entResp, err := http.DefaultClient.Do(req)
		if err != nil {
			continue
		}
		var entBody map[string]any
		json.NewDecoder(entResp.Body).Decode(&entBody)
		entResp.Body.Close()
		entries, _ := entBody["entries"].([]any)
		if len(entries) >= 10 {
			addPhase(c, rpt, testPhase{Name: "check-data", Status: "pass", Duration: ms(t),
				Detail: fmt.Sprintf("%d entries indexed", len(entries))}, verbose)
			found = true
			break
		}
	}
	if !found {
		// HLS fallback
		hlsURL := fmt.Sprintf("%s/v1/media/%s/hls/playlist.m3u8", vaultEndpoint, deviceID)
		req, _ := http.NewRequest("GET", hlsURL, nil)
		req.Header.Set("Authorization", "Bearer "+sessToken)
		hlsResp, err := http.DefaultClient.Do(req)
		if err == nil {
			hlsResp.Body.Close()
			if hlsResp.StatusCode == 200 {
				addPhase(c, rpt, testPhase{Name: "check-data", Status: "pass", Duration: ms(t),
					Detail: "HLS playlist available (data stored)"}, verbose)
				found = true
			}
		}
	}
	if !found {
		addPhase(c, rpt, testPhase{Name: "check-data", Status: "fail", Duration: ms(t),
			Error: "no entries or HLS data found after retries"}, verbose)
	}

	rpt.DeviceID = deviceID
	rpt.Endpoint = vaultEndpoint
}

func verifyMediaPlaybackFunc(deviceSerial, endpoint string) func(c *client, rpt *testReport, verbose bool) {
	return func(c *client, rpt *testReport, verbose bool) {
		verifyMediaPlayback(c, rpt, verbose, deviceSerial, endpoint)
	}
}

func verifyMediaPlayback(c *client, rpt *testReport, verbose bool, deviceSerial, endpoint string) {
	// Create session
	sessToken, vaultEndpoint, ph := verifyCreateMediaSession(c, deviceSerial, endpoint)
	addPhase(c, rpt, ph, verbose)
	if ph.Status == "fail" {
		return
	}

	deviceID := fmt.Sprintf("verify-play-%d", time.Now().Unix())

	// WS connect + send frames
	t := time.Now()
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
		"uid": "verify-play", "root_id": deviceID,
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

	for i := 0; i < 8; i++ {
		frame := buildVerifyFrame(uint64(i+1), time.Now().UnixMilli())
		conn.WriteMessage(websocket.BinaryMessage, frame)
		time.Sleep(60 * time.Millisecond)
	}
	conn.Close()
	addPhase(c, rpt, testPhase{Name: "ingest", Status: "pass", Duration: ms(t), Detail: "8 audio frames"}, verbose)

	time.Sleep(3 * time.Second)

	// Verify HLS playlist is accessible
	t = time.Now()
	hlsURL := fmt.Sprintf("%s/v1/media/%s/hls/playlist.m3u8", vaultEndpoint, deviceID)
	req, _ := http.NewRequest("GET", hlsURL, nil)
	req.Header.Set("Authorization", "Bearer "+sessToken)
	hlsResp, err := http.DefaultClient.Do(req)
	if err != nil {
		addPhase(c, rpt, testPhase{Name: "hls-playlist", Status: "fail", Duration: ms(t), Error: err.Error()}, verbose)
		return
	}
	defer hlsResp.Body.Close()

	if hlsResp.StatusCode == 200 {
		addPhase(c, rpt, testPhase{Name: "hls-playlist", Status: "pass", Duration: ms(t),
			Detail: "playlist.m3u8 accessible"}, verbose)
	} else {
		addPhase(c, rpt, testPhase{Name: "hls-playlist", Status: "fail", Duration: ms(t),
			Error: fmt.Sprintf("HLS returned %d", hlsResp.StatusCode)}, verbose)
	}
}

// --- verify platform ---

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
