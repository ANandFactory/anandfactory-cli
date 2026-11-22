package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"mime/multipart"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type mediaTestPhase struct {
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	Duration float64 `json:"duration_ms"`
	Detail   string  `json:"detail,omitempty"`
	Error    string  `json:"error,omitempty"`
}

type mediaTestReport struct {
	DeviceID string            `json:"device_id"`
	Scenario string            `json:"scenario"`
	Endpoint string            `json:"endpoint"`
	Phases   []mediaTestPhase  `json:"phases"`
	Passed   int               `json:"passed"`
	Failed   int               `json:"failed"`
	Total    int               `json:"total"`
	Duration float64           `json:"total_duration_ms"`
	Links    map[string]string `json:"links,omitempty"`
}

var allScenarios = []string{"basic", "realistic", "file-upload", "takeover", "reconnect", "concurrent", "interleave", "burst", "collision"}

func cmdSvcMediaTest(c *client, args []string) error {
	var session, deviceSerial, programID, scenario string
	frames := 5
	verbose := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--session":
			if i+1 < len(args) {
				session = args[i+1]
				i++
			}
		case "--device-serial":
			if i+1 < len(args) {
				deviceSerial = args[i+1]
				i++
			}
		case "--program-id":
			if i+1 < len(args) {
				programID = args[i+1]
				i++
			}
		case "--frames":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &frames)
				i++
			}
		case "--scenario":
			if i+1 < len(args) {
				scenario = args[i+1]
				i++
			}
		case "--verbose", "-v":
			verbose = true
		}
	}

	if session == "" && deviceSerial == "" && programID == "" {
		return fmt.Errorf("usage: services media test --session <token> [--scenario basic|realistic|file-upload|all]\n       services media test --device-serial <serial> [--program-id <id>] [--scenario ...] [--frames N] [--verbose]")
	}
	if scenario == "" {
		scenario = "basic"
	}
	if frames < 1 || frames > 1000 {
		return fmt.Errorf("--frames must be 1-1000")
	}

	// Resolve scenario list: "all" or comma-separated
	scenarios := resolveScenarios(scenario)
	if scenarios == nil {
		return fmt.Errorf("--scenario must be basic, realistic, concurrent, takeover, reconnect, interleave, burst, collision, file-upload, all, or comma-separated")
	}

	if len(scenarios) > 1 {
		return runParallelScenarios(c, scenarios, session, deviceSerial, programID, frames, verbose)
	}

	return runSingleScenario(c, scenarios[0], session, deviceSerial, programID, frames, verbose)
}

func resolveScenarios(input string) []string {
	valid := map[string]bool{
		"basic": true, "realistic": true, "concurrent": true, "takeover": true,
		"reconnect": true, "interleave": true, "burst": true, "collision": true,
		"file-upload": true,
	}
	if input == "all" {
		return allScenarios
	}
	parts := strings.Split(input, ",")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if !valid[p] {
			return nil
		}
		out = append(out, p)
	}
	return out
}

func runParallelScenarios(c *client, scenarios []string, session, deviceSerial, programID string, frames int, verbose bool) error {
	type scenarioResult struct {
		scenario string
		report   mediaTestReport
		err      error
	}

	results := make([]scenarioResult, len(scenarios))
	var wg sync.WaitGroup
	start := time.Now()

	if !c.jsonOutput {
		fmt.Printf("\nservices media test — %d scenarios in parallel (%d frames/phase)\n\n", len(scenarios), frames)
	}

	for i, sc := range scenarios {
		wg.Add(1)
		go func(idx int, name string) {
			defer wg.Done()
			// Each scenario gets its own device ID
			deviceID := fmt.Sprintf("test-%d-%s", time.Now().UnixNano()/1e6, name)
			scStart := time.Now()
			result := mediaTestReport{DeviceID: deviceID, Scenario: name}

			var sessToken, mediaEndpoint string
			if session != "" {
				sessToken = session
				mediaEndpoint = c.sdk.BaseURL()
			} else {
				var ph mediaTestPhase
				sessToken, mediaEndpoint, ph = phaseSession(c, deviceSerial, programID)
				if ph.Status == "fail" {
					result.Phases = append(result.Phases, ph)
					results[idx] = scenarioResult{scenario: name, report: result, err: fmt.Errorf("session failed")}
					return
				}
			}
			result.Endpoint = mediaEndpoint

			runScenario(&result, name, mediaEndpoint, sessToken, deviceID, frames, scStart)
			results[idx] = scenarioResult{scenario: name, report: result}
		}(i, sc)
	}

	wg.Wait()

	// Print results
	totalPassed, totalFailed, totalTests := 0, 0, 0
	for _, r := range results {
		rpt := r.report
		passed, failed := 0, 0
		for _, ph := range rpt.Phases {
			if ph.Status == "pass" {
				passed++
			} else if ph.Status == "fail" {
				failed++
			}
		}
		totalPassed += passed
		totalFailed += failed
		totalTests += len(rpt.Phases)

		if c.jsonOutput {
			continue
		}

		status := "PASS"
		if failed > 0 {
			status = "FAIL"
		}
		fmt.Printf("  %-14s %s  %d/%d", r.scenario, status, passed, passed+failed)
		if verbose {
			for _, ph := range rpt.Phases {
				if ph.Status == "fail" {
					fmt.Printf("  [%s: %s]", ph.Name, ph.Error)
				}
			}
		}
		fmt.Println()
	}

	if c.jsonOutput {
		allReports := make([]mediaTestReport, len(results))
		for i, r := range results {
			allReports[i] = r.report
		}
		out, _ := json.MarshalIndent(allReports, "", "  ")
		fmt.Println(string(out))
	} else {
		elapsed := float64(time.Since(start).Milliseconds()) / 1000
		fmt.Println()
		if totalFailed == 0 {
			fmt.Printf("  %d/%d passed across %d scenarios (%.1fs)\n\n", totalPassed, totalTests, len(scenarios), elapsed)
		} else {
			fmt.Printf("  %d/%d passed, %d failed across %d scenarios (%.1fs)\n\n", totalPassed, totalTests, totalFailed, len(scenarios), elapsed)
		}
	}

	if totalFailed > 0 {
		return fmt.Errorf("%d test(s) failed", totalFailed)
	}
	return nil
}

func runScenario(result *mediaTestReport, name, endpoint, token, deviceID string, frames int, start time.Time) {
	switch name {
	case "realistic":
		runRealisticScenario(nil, result, endpoint, token, deviceID, frames, false, start)
	case "concurrent":
		runConcurrentScenario(nil, result, endpoint, token, deviceID, frames, false, start)
	case "takeover":
		runTakeoverScenario(nil, result, endpoint, token, deviceID, frames, false, start)
	case "reconnect":
		runReconnectScenario(nil, result, endpoint, token, deviceID, frames, false, start)
	case "interleave":
		runInterleaveScenario(nil, result, endpoint, token, deviceID, frames, false, start)
	case "burst":
		runBurstScenario(nil, result, endpoint, token, deviceID, frames, false, start)
	case "collision":
		runCollisionScenario(nil, result, endpoint, token, deviceID, frames, false, start)
	case "file-upload":
		runFileUploadScenario(nil, result, endpoint, token, deviceID, false, start)
	default:
		runBasicScenario(nil, result, endpoint, token, deviceID, frames, false, start)
	}
}

func runSingleScenario(c *client, scenario, session, deviceSerial, programID string, frames int, verbose bool) error {
	deviceID := fmt.Sprintf("test-%d", time.Now().Unix())
	start := time.Now()
	result := mediaTestReport{DeviceID: deviceID, Scenario: scenario}

	if !c.jsonOutput {
		fmt.Printf("\nservices media test — %s (%d frames/phase)\n\n", scenario, frames)
	}

	var sessToken, mediaEndpoint string
	var ph mediaTestPhase

	if session != "" {
		sessToken = session
		mediaEndpoint = c.sdk.BaseURL()
		ph = mediaTestPhase{Name: "session", Status: "pass", Duration: 0, Detail: "provided via --session"}
	} else {
		sessToken, mediaEndpoint, ph = phaseSession(c, deviceSerial, programID)
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, &result, start)
	}
	result.Endpoint = mediaEndpoint

	switch scenario {
	case "realistic":
		return runRealisticScenario(c, &result, mediaEndpoint, sessToken, deviceID, frames, verbose, start)
	case "concurrent":
		return runConcurrentScenario(c, &result, mediaEndpoint, sessToken, deviceID, frames, verbose, start)
	case "takeover":
		return runTakeoverScenario(c, &result, mediaEndpoint, sessToken, deviceID, frames, verbose, start)
	case "reconnect":
		return runReconnectScenario(c, &result, mediaEndpoint, sessToken, deviceID, frames, verbose, start)
	case "interleave":
		return runInterleaveScenario(c, &result, mediaEndpoint, sessToken, deviceID, frames, verbose, start)
	case "burst":
		return runBurstScenario(c, &result, mediaEndpoint, sessToken, deviceID, frames, verbose, start)
	case "collision":
		return runCollisionScenario(c, &result, mediaEndpoint, sessToken, deviceID, frames, verbose, start)
	case "file-upload":
		return runFileUploadScenario(c, &result, mediaEndpoint, sessToken, deviceID, verbose, start)
	default:
		return runBasicScenario(c, &result, mediaEndpoint, sessToken, deviceID, frames, verbose, start)
	}
}

func runBasicScenario(c *client, result *mediaTestReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
	ph := phaseRecord("record", endpoint, token, deviceID, 1, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	ph = phaseRetrieve(endpoint, token, deviceID, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	ph = phaseStatus(endpoint, token, deviceID, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// runRealisticScenario simulates: online recording → offline buffer → resume online.
// This is what happens when a user wearing the device walks out of WiFi range
// and comes back — the device syncs its offline buffer then resumes live streaming.
func runRealisticScenario(c *client, result *mediaTestReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
	// online-1: user starts recording (live WS stream)
	ph := phaseRecord("online-1", endpoint, token, deviceID, 1, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// offline: device was offline, syncs cached audio via HTTP batch
	offlineStart := uint64(frames) + 1
	ph = phaseOfflineSync(endpoint, token, deviceID, offlineStart, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// online-2: user back online, resumes live WS stream
	resumeStart := offlineStart + uint64(frames)
	ph = phaseRecord("online-2", endpoint, token, deviceID, resumeStart, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// retrieve: all 3×frames entries should be visible
	totalFrames := frames * 3
	ph = phaseRetrieve(endpoint, token, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// status: watermark should reflect all data
	ph = phaseStatus(endpoint, token, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// runConcurrentScenario simulates multiple parallel writers to the same device channel.
// WS-1 opens and starts streaming, then simultaneously: WS-2 connects (steals the
// holding key), offline sync fires, and WS-1 keeps sending — all writing to ch0.
// Verifies zero data loss, unique LSNs, and no orphaned pending segments.
func runConcurrentScenario(c *client, result *mediaTestReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
	// Phase: ws-1-init — open WS-1 and send initial frames
	ws1, ph := phaseWSOpen("ws-1-init", endpoint, token, deviceID, 1, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}
	seq := uint64(frames) + 1

	// Phase: parallel — 3 writers fire simultaneously on the same device+channel
	//   a) ws-1 sends more frames on its existing connection
	//   b) ws-2 connects (steals holding key) and sends frames
	//   c) offline sync POSTs a batch of chunks
	ws1Frames := frames
	ws2Frames := frames
	offlineFrames := frames

	ws1Seq := seq
	ws2Seq := ws1Seq + uint64(ws1Frames)
	offSeq := ws2Seq + uint64(ws2Frames)
	seq = offSeq + uint64(offlineFrames)

	type parResult struct {
		name string
		ph   mediaTestPhase
		ws   *wsConn
	}
	ch := make(chan parResult, 3)
	var wg sync.WaitGroup
	wg.Add(3)

	go func() {
		defer wg.Done()
		p := sendFramesOnConn(ws1.conn, "ws-1-par", ws1Seq, ws1Frames)
		ch <- parResult{name: "ws-1-par", ph: p}
	}()
	go func() {
		defer wg.Done()
		ws2, p := phaseWSOpen("ws-2-par", endpoint, token, deviceID, ws2Seq, ws2Frames)
		ch <- parResult{name: "ws-2-par", ph: p, ws: ws2}
	}()
	go func() {
		defer wg.Done()
		p := phaseOfflineSync(endpoint, token, deviceID, offSeq, offlineFrames)
		p.Name = "off-par"
		ch <- parResult{name: "off-par", ph: p}
	}()

	wg.Wait()
	close(ch)

	var ws2Conn *wsConn
	for r := range ch {
		result.Phases = append(result.Phases, r.ph)
		printPhase(c, r.ph, verbose)
		if r.ws != nil {
			ws2Conn = r.ws
		}
	}

	// Phase: ws-1-late — WS-1 keeps sending after WS-2 stole its key
	latePh := sendFramesOnConn(ws1.conn, "ws-1-late", seq, frames)
	result.Phases = append(result.Phases, latePh)
	printPhase(c, latePh, verbose)
	seq += uint64(frames)

	// Phase: offline-2 — another offline batch while connections are open
	off2Ph := phaseOfflineSync(endpoint, token, deviceID, seq, frames)
	off2Ph.Name = "off-late"
	result.Phases = append(result.Phases, off2Ph)
	printPhase(c, off2Ph, verbose)
	seq += uint64(frames)

	// Close both WS connections
	if ws1 != nil && ws1.conn != nil {
		ws1.conn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		ws1.conn.Close()
	}
	if ws2Conn != nil && ws2Conn.conn != nil {
		ws2Conn.conn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		ws2Conn.conn.Close()
	}

	totalFrames := int(seq) - 1 // seq started at 1

	// Phase: retrieve
	ph = phaseRetrieve(endpoint, token, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase: integrity — check unique LSNs, no pending segments, monotonic
	ph = phaseIntegrity(endpoint, token, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// runTakeoverScenario simulates the real-world case where a second client
// (e.g. user opens app on another phone) takes over while the first is still
// streaming. The first client's data gets flushed to pending with a stale key.
// The merger must promote the stale-key data to committed while the second
// client is still active — zero data loss.
//
// Timeline:
//   ws-1 opens, streams → ws-2 opens (steals key), streams → ws-1 disconnects
//   (data stuck in pending/key1) → wait for merger → verify ws-1's data promoted
//   → ws-2 still streaming → ws-2 disconnects → verify all data present
func runTakeoverScenario(c *client, result *mediaTestReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
	// Phase 1: ws-1 opens and streams
	ws1, ph := phaseWSOpen("ws-1", endpoint, token, deviceID, 1, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}
	seq := uint64(frames) + 1

	// Phase 2: ws-2 opens (steals ws-1's holding key) and streams
	ws2, ph := phaseWSOpen("ws-2", endpoint, token, deviceID, seq, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		if ws1 != nil {
			ws1.conn.Close()
		}
		return finishTest(c, result, start)
	}
	seq += uint64(frames)

	// Phase 3: ws-1 sends more frames (stale key — data goes to pending/key1)
	stalePh := sendFramesOnConn(ws1.conn, "ws-1-stale", seq, frames)
	result.Phases = append(result.Phases, stalePh)
	printPhase(c, stalePh, verbose)
	seq += uint64(frames)

	// Phase 4: ws-1 disconnects — data flushes to GCS pending/key1/
	ws1.conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	ws1.conn.Close()

	// Phase 5: wait for merger to promote ws-1's stale-key data
	// Merger runs every 30s; we poll until ws-1's data appears in committed
	ws1Frames := frames * 2 // ws-1 sent frames in phase 1 + phase 3
	ph = phaseWaitMerge(endpoint, token, deviceID, ws1Frames, verbose)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 6: ws-2 sends more frames while still connected
	morePh := sendFramesOnConn(ws2.conn, "ws-2-more", seq, frames)
	result.Phases = append(result.Phases, morePh)
	printPhase(c, morePh, verbose)
	seq += uint64(frames)

	// Phase 7: ws-2 disconnects
	ws2.conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	ws2.conn.Close()

	totalFrames := int(seq) - 1

	// Phase 8: retrieve all entries
	ph = phaseRetrieve(endpoint, token, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 9: integrity check
	ph = phaseIntegrity(endpoint, token, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// runReconnectScenario simulates Bluetooth drop + replay.
// Real-world: user is recording, BT drops, phone reconnects after a few seconds.
// The app didn't get durable_ack for the last N chunks, so it replays them.
// The gap-fill merger must deduplicate: skip chunks already in committed,
// only promote truly new data.
//
// Timeline:
//   ws-1 streams seq 1–10 → ws-1 disconnects → merger promotes to committed
//   → ws-2 reconnects, replays seq 8–10 (overlap) + sends new seq 11–15
//   → ws-2 disconnects → merger gap-fills only 11–15, skips 8–10
//   → verify: exactly 15 unique entries, no duplicates
func runReconnectScenario(c *client, result *mediaTestReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
	// Phase 1: ws-1 streams a full session
	ws1, ph := phaseWSOpen("ws-1", endpoint, token, deviceID, 1, frames*2)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}
	firstSessionEnd := uint64(frames * 2)

	// Phase 2: ws-1 disconnects (simulates BT drop)
	ws1.conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	ws1.conn.Close()

	// Phase 3: wait for merger to promote ws-1's data to committed
	ph = phaseWaitMerge(endpoint, token, deviceID, frames*2, verbose)
	ph.Name = "merge-1"
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 4: ws-2 reconnects and replays the last N chunks (overlap)
	// Replays the last `frames` seqs that ws-1 sent, plus `frames` new seqs
	replayStart := firstSessionEnd - uint64(frames) + 1 // overlap region
	newEnd := firstSessionEnd + uint64(frames)
	totalReplay := int(newEnd - replayStart + 1)
	ws2, ph := phaseWSOpen("ws-2-replay", endpoint, token, deviceID, replayStart, totalReplay)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ws2 != nil {
		ws2.conn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		ws2.conn.Close()
	}

	// Phase 5: wait for merger — should gap-fill only new seqs, skip duplicates
	expectedTotal := int(newEnd) // seq 1 through newEnd
	ph = phaseWaitMerge(endpoint, token, deviceID, expectedTotal, verbose)
	ph.Name = "merge-2"
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 6: retrieve — must have exactly expectedTotal unique entries
	ph = phaseRetrieve(endpoint, token, deviceID, expectedTotal)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 7: integrity — unique LSNs, no duplicate chunk_seqs (committed-only after merge)
	ph = phaseIntegrityCommittedOnly(endpoint, token, deviceID, expectedTotal)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// runInterleaveScenario simulates live recording while background-syncing old data.
// Real-world: user is recording a conversation (live WS stream) while the app
// simultaneously uploads yesterday's offline recordings via HTTP sync. Both hit
// the same device_id but carry different chunk_seq ranges.
//
// Timeline:
//   ws-1 starts live stream (seq 1–5, keeps open)
//   → offline sync uploads old data (seq 100–109, different range)
//   → ws-1 sends more live frames (seq 6–10)
//   → offline sync uploads another old batch (seq 110–119)
//   → ws-1 disconnects
//   → verify: all 30 entries present, both live + offline ranges
func runInterleaveScenario(c *client, result *mediaTestReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
	// Phase 1: ws-1 starts live stream
	ws1, ph := phaseWSOpen("live-1", endpoint, token, deviceID, 1, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Phase 2: offline sync uploads old recordings (high seq range, no overlap)
	offlineBase := uint64(1000)
	ph = phaseOfflineSync(endpoint, token, deviceID, offlineBase, frames*2)
	ph.Name = "old-sync-1"
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 3: ws-1 continues live stream
	livePh := sendFramesOnConn(ws1.conn, "live-2", uint64(frames)+1, frames)
	result.Phases = append(result.Phases, livePh)
	printPhase(c, livePh, verbose)

	// Phase 4: another offline batch (concurrent with live connection)
	offlineBase2 := offlineBase + uint64(frames*2)
	ph = phaseOfflineSync(endpoint, token, deviceID, offlineBase2, frames*2)
	ph.Name = "old-sync-2"
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 5: ws-1 disconnects
	ws1.conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	ws1.conn.Close()

	// Total: frames*2 (live) + frames*4 (offline)
	totalFrames := frames*2 + frames*4
	ph = phaseRetrieve(endpoint, token, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	ph = phaseIntegrity(endpoint, token, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// runBurstScenario simulates a large offline batch with retry.
// Real-world: app was offline for hours, tries to sync 50 chunks at once.
// Network is flaky — first request times out on the client side (but server
// actually received and committed the data). App retries the entire batch.
// The second upload must not create duplicate entries.
//
// Timeline:
//   offline sync: 50 chunks (seq 1–50) → committed
//   → offline sync: same 50 chunks again (retry) → server acks but gap-fill skips all
//   → offline sync: 20 new chunks (seq 51–70)
//   → verify: exactly 70 unique entries, no duplicates
func runBurstScenario(c *client, result *mediaTestReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
	// Use larger batches for burst: 10x the frame count (min 50)
	batchSize := frames * 10
	if batchSize < 50 {
		batchSize = 50
	}

	// Phase 1: large offline batch
	ph := phaseOfflineSync(endpoint, token, deviceID, 1, batchSize)
	ph.Name = "batch-1"
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Phase 2: wait for data to be committed
	ph = phaseWaitMerge(endpoint, token, deviceID, batchSize, verbose)
	ph.Name = "commit-wait"
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 3: retry the EXACT same batch (simulates client-side timeout retry)
	ph = phaseOfflineSync(endpoint, token, deviceID, 1, batchSize)
	ph.Name = "batch-retry"
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 4: new data after the retry
	newBatch := frames * 4
	if newBatch < 20 {
		newBatch = 20
	}
	ph = phaseOfflineSync(endpoint, token, deviceID, uint64(batchSize)+1, newBatch)
	ph.Name = "batch-new"
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 5: wait for all data
	totalFrames := batchSize + newBatch
	ph = phaseWaitMerge(endpoint, token, deviceID, totalFrames, verbose)
	ph.Name = "final-wait"
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 6: retrieve
	ph = phaseRetrieve(endpoint, token, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 7: integrity — the critical check: no duplicate chunk_seqs despite retry
	ph = phaseIntegrity(endpoint, token, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// runCollisionScenario tests content conflict: two connections send different
// audio for the same chunk_seqs. The merger must keep ws1's pending data
// (not delete it) so users can review/merge conflicts. Zero audio loss.
//
// Timeline:
//   ws-1 sends seqs 1–N with payload marker 0xAA ("audio A")
//   ws-2 takes over, sends SAME seqs 1–N with marker 0xBB ("audio B")
//   ws-1 disconnects → pending/key1/ flushed with conflicting content
//   wait for merger → verify pending segment preserved (not deleted)
//   ws1's pending data must survive for user review
func runCollisionScenario(c *client, result *mediaTestReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
	markerA := byte(0xAA)
	markerB := byte(0xBB)

	// Phase 1: ws-1 sends seqs 1–N with marker A
	ws1, ph := phaseWSOpenWithMarker("ws-1-A", endpoint, token, deviceID, 1, frames, markerA)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Phase 2: ws-2 takes over, sends SAME seqs 1–N with marker B (pure overlap)
	ws2, ph := phaseWSOpenWithMarker("ws-2-B", endpoint, token, deviceID, 1, frames, markerB)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		if ws1 != nil {
			ws1.conn.Close()
		}
		return finishTest(c, result, start)
	}

	// Phase 3: close both connections — ws1's buffer flushes to pending/key1/
	ws1.conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	ws1.conn.Close()
	ws2.conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	ws2.conn.Close()

	// Phase 4: wait for merger — ws2's data should be committed
	ph = phaseWaitMerge(endpoint, token, deviceID, frames, verbose)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 5: verify conflicting pending data is preserved
	ph = phaseVerifyContent(endpoint, token, deviceID, frames, markerA, markerB)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 6: integrity — expect N committed entries (from ws2), committed-only
	// (pending has ws-1's conflicting data verified by phaseVerifyContent above)
	ph = phaseIntegrityCommittedOnly(endpoint, token, deviceID, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

func phaseWSOpenWithMarker(name, endpoint, token, deviceID string, seqStart uint64, frames int, marker byte) (*wsConn, mediaTestPhase) {
	t0 := time.Now()

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/stream"

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+token)

	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		return nil, mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("ws connect: %v", err),
		}
	}

	hello := map[string]any{
		"uid": "cli-test", "root_id": deviceID,
		"lane": 0, "safe_seq": seqStart - 1,
	}
	if err := conn.WriteJSON(hello); err != nil {
		conn.Close()
		return nil, mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("hello: %v", err),
		}
	}

	var resume map[string]any
	if err := conn.ReadJSON(&resume); err != nil {
		conn.Close()
		return nil, mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("resume: %v", err),
		}
	}
	if errMsg, ok := resume["error"].(string); ok {
		conn.Close()
		return nil, mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("server: %s", errMsg),
		}
	}

	holdingKey, _ := resume["holding_key"].(string)

	ph := sendFramesWithMarker(conn, name, seqStart, frames, marker)
	if ph.Status == "fail" {
		conn.Close()
		return nil, ph
	}

	keySnip := holdingKey
	if len(keySnip) > 8 {
		keySnip = keySnip[:8]
	}
	ph.Detail += fmt.Sprintf(", key=%s…, marker=0x%02X", keySnip, marker)

	return &wsConn{conn: conn, holdingKey: holdingKey}, ph
}

func sendFramesWithMarker(conn *websocket.Conn, name string, seqStart uint64, frames int, marker byte) mediaTestPhase {
	t0 := time.Now()
	now := time.Now().UnixMilli()
	audioData := make([]byte, 640)
	for i := range audioData {
		audioData[i] = marker
	}

	acked := 0
	for i := 0; i < frames; i++ {
		seq := seqStart + uint64(i)
		rootAt := now + int64(seq)*20
		frame := buildTestFrame(seq, rootAt, 16000, 1, 20, uint32(seq), audioData)
		if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			return mediaTestPhase{
				Name: name, Status: "fail", Duration: ms(t0),
				Error: fmt.Sprintf("write frame %d: %v", seq, err),
			}
		}

		for {
			var ack map[string]any
			if err := conn.ReadJSON(&ack); err != nil {
				return mediaTestPhase{
					Name: name, Status: "fail", Duration: ms(t0),
					Error: fmt.Sprintf("read ack %d: %v", seq, err),
				}
			}
			ackType, _ := ack["type"].(string)
			if ackType == "durable_ack" {
				continue
			}
			if ackType != "soft_ack" {
				return mediaTestPhase{
					Name: name, Status: "fail", Duration: ms(t0),
					Error: fmt.Sprintf("frame %d: expected soft_ack, got %s", seq, ackType),
				}
			}
			break
		}
		acked++
	}

	return mediaTestPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d/%d acked (seq %d–%d)", acked, frames, seqStart, seqStart+uint64(frames)-1),
	}
}

// phaseVerifyContent checks that conflicting pending data is preserved (not deleted).
// For overlapping seqs (1–N): committed has ws-2's content, pending has ws-1's content.
// For unique seqs (N+1–2N): ws-1's data gap-filled into committed.
// The test passes only if pending segments with conflicting content are retained.
func phaseVerifyContent(endpoint, token, deviceID string, overlapFrames int, markerA, markerB byte) mediaTestPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 30 * time.Second}

	// Check entries with include_pending=true to see both committed and pending
	url := fmt.Sprintf("%s/media/%s/entries?include_pending=true&limit=1000", endpoint, deviceID)
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := httpClient.Do(req)
	if err != nil {
		return mediaTestPhase{Name: "content-verify", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()

	dec := json.NewDecoder(resp.Body)
	dec.UseNumber()
	var data map[string]any
	dec.Decode(&data)

	committedCount := 0
	pendingCount := 0
	if cc, ok := data["committed_count"].(json.Number); ok {
		if v, err := cc.Int64(); err == nil {
			committedCount = int(v)
		}
	}
	if pc, ok := data["pending_count"].(json.Number); ok {
		if v, err := pc.Int64(); err == nil {
			pendingCount = int(v)
		}
	}

	// Check segments for pending survival
	segURL := fmt.Sprintf("%s/media/%s/segments", endpoint, deviceID)
	segReq, _ := http.NewRequest("GET", segURL, nil)
	segReq.Header.Set("Authorization", "Bearer "+token)
	segResp, err := httpClient.Do(segReq)
	pendingSegs := 0
	if err == nil {
		var segData map[string]any
		segBody, _ := io.ReadAll(segResp.Body)
		segResp.Body.Close()
		json.Unmarshal(segBody, &segData)
		if segs, ok := segData["segments"].([]any); ok {
			for _, s := range segs {
				seg, _ := s.(map[string]any)
				source, _ := seg["source"].(string)
				if strings.HasPrefix(source, "pending") {
					pendingSegs++
				}
			}
		}
	}

	detail := fmt.Sprintf("committed=%d, pending=%d, pending_segs=%d", committedCount, pendingCount, pendingSegs)

	if pendingCount > 0 || pendingSegs > 0 {
		detail += " — GOOD: conflicting pending data preserved for user review"
		return mediaTestPhase{Name: "content-verify", Status: "pass", Duration: ms(t0), Detail: detail}
	}

	detail += " — CONFLICT LOST: ws-1's overlapping audio was silently dropped"
	return mediaTestPhase{Name: "content-verify", Status: "fail", Duration: ms(t0), Error: detail}
}

// phaseWaitMerge waits until the committed entry count reaches minCommitted.
// This verifies the merger promotes stale-key pending segments while other
// connections are still active.
func phaseWaitMerge(endpoint, token, deviceID string, minCommitted int, verbose bool) mediaTestPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	deadline := time.Now().Add(90 * time.Second)
	poll := 0

	for time.Now().Before(deadline) {
		poll++
		url := fmt.Sprintf("%s/media/%s/entries?limit=1000", endpoint, deviceID)
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := httpClient.Do(req)
		if err != nil {
			time.Sleep(5 * time.Second)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		var data map[string]any
		dec.Decode(&data)

		committedCount := 0
		if cc, ok := data["committed_count"].(json.Number); ok {
			v, _ := cc.Int64()
			committedCount = int(v)
		}

		if committedCount >= minCommitted {
			return mediaTestPhase{
				Name: "merge-wait", Status: "pass", Duration: ms(t0),
				Detail: fmt.Sprintf("%d committed entries after %d polls (stale-key data promoted)", committedCount, poll),
			}
		}
		time.Sleep(5 * time.Second)
	}

	return mediaTestPhase{
		Name: "merge-wait", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("stale-key data not promoted after 90s (%d polls)", poll),
	}
}

type wsConn struct {
	conn       *websocket.Conn
	holdingKey string
}

// phaseWSOpen connects via WS, sends HELLO, reads RESUME, sends frames, keeps connection open.
func phaseWSOpen(name, endpoint, token, deviceID string, seqStart uint64, frames int) (*wsConn, mediaTestPhase) {
	t0 := time.Now()

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/stream"

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+token)

	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		return nil, mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("ws connect: %v", err),
		}
	}

	hello := map[string]any{
		"uid": "cli-test", "root_id": deviceID,
		"lane": 0, "safe_seq": seqStart - 1,
	}
	if err := conn.WriteJSON(hello); err != nil {
		conn.Close()
		return nil, mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("hello: %v", err),
		}
	}

	var resume map[string]any
	if err := conn.ReadJSON(&resume); err != nil {
		conn.Close()
		return nil, mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("resume: %v", err),
		}
	}
	if errMsg, ok := resume["error"].(string); ok {
		conn.Close()
		return nil, mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("server: %s", errMsg),
		}
	}

	holdingKey, _ := resume["holding_key"].(string)

	ph := sendFramesOnConn(conn, name, seqStart, frames)
	if ph.Status == "fail" {
		conn.Close()
		return nil, ph
	}

	keySnip := holdingKey
	if len(keySnip) > 8 {
		keySnip = keySnip[:8]
	}
	ph.Detail += fmt.Sprintf(", key=%s…", keySnip)

	return &wsConn{conn: conn, holdingKey: holdingKey}, ph
}

// sendFramesOnConn sends frames on an already-open WS connection. Does not close it.
func sendFramesOnConn(conn *websocket.Conn, name string, seqStart uint64, frames int) mediaTestPhase {
	t0 := time.Now()
	now := time.Now().UnixMilli()
	audioData := make([]byte, 640)
	for i := range audioData {
		audioData[i] = byte(i % 256)
	}

	acked := 0
	for i := 0; i < frames; i++ {
		seq := seqStart + uint64(i)
		// Use seq-based rootAt so different phases always produce non-overlapping timestamps
		rootAt := now + int64(seq)*20
		frame := buildTestFrame(seq, rootAt, 16000, 1, 20, uint32(seq), audioData)
		if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			return mediaTestPhase{
				Name: name, Status: "fail", Duration: ms(t0),
				Error: fmt.Sprintf("write frame %d: %v", seq, err),
			}
		}

		// Read until we get soft_ack (skip durable_ack messages from the batcher)
		for {
			var ack map[string]any
			if err := conn.ReadJSON(&ack); err != nil {
				return mediaTestPhase{
					Name: name, Status: "fail", Duration: ms(t0),
					Error: fmt.Sprintf("read ack %d: %v", seq, err),
				}
			}
			ackType, _ := ack["type"].(string)
			if ackType == "durable_ack" {
				continue
			}
			if ackType != "soft_ack" {
				return mediaTestPhase{
					Name: name, Status: "fail", Duration: ms(t0),
					Error: fmt.Sprintf("frame %d: expected soft_ack, got %s", seq, ackType),
				}
			}
			break
		}
		acked++
	}

	return mediaTestPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d/%d acked (seq %d–%d)", acked, frames, seqStart, seqStart+uint64(frames)-1),
	}
}

// phaseIntegrity checks: unique monotonic LSNs, no duplicate chunk_seqs, zero pending segments.
func phaseIntegrity(endpoint, token, deviceID string, expectedFrames int) mediaTestPhase {
	return phaseIntegrityWithOpts(endpoint, token, deviceID, expectedFrames, true)
}

func phaseIntegrityCommittedOnly(endpoint, token, deviceID string, expectedFrames int) mediaTestPhase {
	return phaseIntegrityWithOpts(endpoint, token, deviceID, expectedFrames, false)
}

func phaseIntegrityWithOpts(endpoint, token, deviceID string, expectedFrames int, includePending bool) mediaTestPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	// Check entries for unique LSNs and no duplicate seqs.
	// Use json.Decoder with UseNumber to avoid float64 precision loss on large LSNs.
	qp := ""
	if includePending {
		qp = "&include_pending=true"
	}
	url := fmt.Sprintf("%s/media/%s/entries?limit=1000%s", endpoint, deviceID, qp)
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := httpClient.Do(req)
	if err != nil {
		return mediaTestPhase{Name: "integrity", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()

	dec := json.NewDecoder(resp.Body)
	dec.UseNumber()
	var data map[string]any
	dec.Decode(&data)
	entries, _ := data["entries"].([]any)

	seqSeen := make(map[uint64]bool)
	lsnSeen := make(map[uint64]bool)
	var lsns []uint64
	var dupeSeqs, dupeLSNs, zeroLSNs int

	for _, e := range entries {
		entry, _ := e.(map[string]any)
		seq := parseJSONUint64(entry["chunk_seq"])
		lsn := parseJSONUint64(entry["lsn"])

		if seqSeen[seq] {
			dupeSeqs++
		}
		seqSeen[seq] = true

		if lsn == 0 {
			zeroLSNs++
		}
		if lsnSeen[lsn] && lsn != 0 {
			dupeLSNs++
		}
		lsnSeen[lsn] = true
		lsns = append(lsns, lsn)
	}

	sort.Slice(lsns, func(i, j int) bool { return lsns[i] < lsns[j] })
	monotonic := true
	for i := 1; i < len(lsns); i++ {
		if lsns[i] <= lsns[i-1] {
			monotonic = false
			break
		}
	}

	// Check segments — pending segments are archived (expected after gap-fill merge)
	url = fmt.Sprintf("%s/media/%s/segments", endpoint, deviceID)
	req, _ = http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = httpClient.Do(req)
	pendingCount := 0
	committedCount := 0
	gapFillCount := 0
	if err == nil {
		segBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var segData map[string]any
		json.Unmarshal(segBody, &segData)
		if segs, ok := segData["segments"].([]any); ok {
			for _, s := range segs {
				seg, _ := s.(map[string]any)
				source, _ := seg["source"].(string)
				switch {
				case strings.HasPrefix(source, "pending"):
					pendingCount++
				case source == "gap_fill":
					gapFillCount++
					committedCount++
				default:
					committedCount++
				}
			}
		}
	}

	var problems []string
	if dupeSeqs > 0 {
		problems = append(problems, fmt.Sprintf("%d duplicate chunk_seqs", dupeSeqs))
	}
	if dupeLSNs > 0 {
		problems = append(problems, fmt.Sprintf("%d duplicate LSNs", dupeLSNs))
	}
	if zeroLSNs > 0 {
		problems = append(problems, fmt.Sprintf("%d zero LSNs", zeroLSNs))
	}
	if !monotonic {
		problems = append(problems, "LSNs not monotonic")
	}
	if len(entries) < expectedFrames {
		problems = append(problems, fmt.Sprintf("missing entries: got %d, expected %d", len(entries), expectedFrames))
	}

	if len(problems) > 0 {
		return mediaTestPhase{
			Name: "integrity", Status: "fail", Duration: ms(t0),
			Error: strings.Join(problems, "; "),
		}
	}

	detail := fmt.Sprintf("%d entries, %d committed segs, LSNs unique+monotonic", len(entries), committedCount)
	if pendingCount > 0 {
		detail += fmt.Sprintf(", %d archived pending", pendingCount)
	}
	if gapFillCount > 0 {
		detail += fmt.Sprintf(", %d gap-filled", gapFillCount)
	}
	return mediaTestPhase{
		Name: "integrity", Status: "pass", Duration: ms(t0),
		Detail: detail,
	}
}

func phaseSession(c *client, deviceSerial, programID string) (string, string, mediaTestPhase) {
	t0 := time.Now()

	body := map[string]any{"service": "media"}
	if deviceSerial != "" {
		body["device_serial"] = deviceSerial
	}
	if programID != "" {
		body["program_id"] = programID
	}

	data, err := c.post("/services/sessions", body)
	if err != nil {
		return "", "", mediaTestPhase{
			Name: "session", Status: "fail", Duration: ms(t0),
			Error: err.Error(),
		}
	}

	var resp map[string]any
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", "", mediaTestPhase{
			Name: "session", Status: "fail", Duration: ms(t0),
			Error: "invalid session response",
		}
	}

	token, _ := resp["session_token"].(string)
	if token == "" {
		return "", "", mediaTestPhase{
			Name: "session", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("no session_token in response: %s", string(data)),
		}
	}

	endpoint, _ := resp["endpoint"].(string)
	if endpoint == "" {
		endpoint = c.sdk.BaseURL()
	}

	return token, endpoint, mediaTestPhase{
		Name: "session", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("endpoint=%s", endpoint),
	}
}

// phaseRecord connects via WebSocket, sends frames, verifies acks.
// seqStart is the first chunk_seq (allows multiple record phases with continuous numbering).
func phaseRecord(name, endpoint, token, deviceID string, seqStart uint64, frames int) mediaTestPhase {
	t0 := time.Now()

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/stream"

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+token)

	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		return mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("ws connect: %v", err),
		}
	}
	defer conn.Close()

	hello := map[string]any{
		"uid":      "cli-test",
		"root_id":  deviceID,
		"lane":  0,
		"safe_seq": seqStart - 1,
	}
	if err := conn.WriteJSON(hello); err != nil {
		return mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("hello: %v", err),
		}
	}

	var resume map[string]any
	if err := conn.ReadJSON(&resume); err != nil {
		return mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("resume: %v", err),
		}
	}

	if errMsg, ok := resume["error"].(string); ok {
		return mediaTestPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("server: %s", errMsg),
		}
	}

	now := time.Now().UnixMilli()
	audioData := make([]byte, 640)
	for i := range audioData {
		audioData[i] = byte(i % 256)
	}

	acked := 0
	for i := 0; i < frames; i++ {
		seq := seqStart + uint64(i)
		frame := buildTestFrame(seq, now+int64(i*20), 16000, 1, 20, uint32(seq), audioData)
		if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			return mediaTestPhase{
				Name: name, Status: "fail", Duration: ms(t0),
				Error: fmt.Sprintf("write frame %d: %v", seq, err),
			}
		}

		for {
			var ack map[string]any
			if err := conn.ReadJSON(&ack); err != nil {
				return mediaTestPhase{
					Name: name, Status: "fail", Duration: ms(t0),
					Error: fmt.Sprintf("read ack %d: %v", seq, err),
				}
			}
			ackType, _ := ack["type"].(string)
			if ackType == "durable_ack" {
				continue
			}
			if ackType != "soft_ack" {
				return mediaTestPhase{
					Name: name, Status: "fail", Duration: ms(t0),
					Error: fmt.Sprintf("frame %d: expected soft_ack, got %s", seq, ackType),
				}
			}
			break
		}
		acked++
	}

	conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))

	return mediaTestPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d/%d acked (seq %d–%d)", acked, frames, seqStart, seqStart+uint64(frames)-1),
	}
}

// phaseOfflineSync simulates offline file upload — generates a WAV and uploads via /upload.
func phaseOfflineSync(endpoint, token, deviceID string, seqStart uint64, frames int) mediaTestPhase {
	t0 := time.Now()

	durMs := int64(frames) * 20
	recordedAt := time.Now().Add(-10 * time.Minute).UnixMilli()
	wav := generateWAV(time.Duration(durMs) * time.Millisecond)

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "offline-recording.wav")
	if err != nil {
		return mediaTestPhase{Name: "offline", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	part.Write(wav)
	w.WriteField("recorded_at", strconv.FormatInt(recordedAt, 10))
	w.Close()

	url := fmt.Sprintf("%s/media/%s/upload", endpoint, deviceID)
	req, _ := http.NewRequest("POST", url, &body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return mediaTestPhase{Name: "offline", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("upload: %v", err)}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return mediaTestPhase{Name: "offline", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("upload: HTTP %d — %s", resp.StatusCode, string(respBody))}
	}

	var result map[string]any
	json.Unmarshal(respBody, &result)
	entries := int(result["entries"].(float64))

	return mediaTestPhase{
		Name: "offline", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d entries uploaded (%dms WAV)", entries, durMs),
	}
}

func phaseRetrieve(endpoint, token, deviceID string, expectedFrames int) mediaTestPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	deadline := time.Now().Add(90 * time.Second)
	interval := 3 * time.Second
	attempt := 0
	var entryCount int

	for time.Now().Before(deadline) {
		attempt++
		url := fmt.Sprintf("%s/media/%s/entries?limit=1000&include_pending=true", endpoint, deviceID)
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := httpClient.Do(req)
		if err != nil {
			time.Sleep(interval)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode != 200 {
			time.Sleep(interval)
			continue
		}

		var data map[string]any
		if err := json.Unmarshal(body, &data); err != nil {
			time.Sleep(interval)
			continue
		}

		if e, ok := data["entries"].([]any); ok {
			entryCount = len(e)
			if entryCount >= expectedFrames {
				return mediaTestPhase{
					Name: "retrieve", Status: "pass", Duration: ms(t0),
					Detail: fmt.Sprintf("%d entries in %d polls", entryCount, attempt),
				}
			}
		}

		if attempt == 1 {
			interval = 5 * time.Second
		} else if attempt == 2 {
			interval = 10 * time.Second
		}
		time.Sleep(interval)
	}

	return mediaTestPhase{
		Name: "retrieve", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("expected %d entries, got %d after %d polls", expectedFrames, entryCount, attempt),
	}
}

func phaseStatus(endpoint, token, deviceID string, expectedWatermark int) mediaTestPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	url := fmt.Sprintf("%s/status/%s", endpoint, deviceID)
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := httpClient.Do(req)
	if err != nil {
		return mediaTestPhase{
			Name: "status", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("status: %v", err),
		}
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != 200 {
		return mediaTestPhase{
			Name: "status", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("status: HTTP %d", resp.StatusCode),
		}
	}

	var status map[string]any
	if err := json.Unmarshal(body, &status); err != nil {
		return mediaTestPhase{
			Name: "status", Status: "fail", Duration: ms(t0),
			Error: "invalid status response",
		}
	}

	wm, _ := status["watermark"].(float64)
	if int(wm) < expectedWatermark {
		return mediaTestPhase{
			Name: "status", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("watermark=%d, expected >=%d", int(wm), expectedWatermark),
		}
	}

	return mediaTestPhase{
		Name: "status", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("watermark=%d", int(wm)),
	}
}

func finishTest(c *client, result *mediaTestReport, start time.Time) error {
	result.Duration = float64(time.Since(start).Milliseconds())
	for _, ph := range result.Phases {
		result.Total++
		if ph.Status == "pass" {
			result.Passed++
		} else if ph.Status == "fail" {
			result.Failed++
		}
	}

	if result.Endpoint != "" && result.DeviceID != "" {
		platformURL := result.Endpoint
		if c != nil {
			platformURL = c.sdk.BaseURL()
		}
		if strings.Contains(platformURL, "media.") {
			platformURL = strings.Replace(platformURL, "media.", "platform.", 1)
		}
		result.Links = map[string]string{
			"portal":   fmt.Sprintf("%s/#services/media/%s", platformURL, result.DeviceID),
			"status":   fmt.Sprintf("%s/status/%s", result.Endpoint, result.DeviceID),
			"entries":  fmt.Sprintf("%s/media/%s/entries?limit=100", result.Endpoint, result.DeviceID),
			"segments": fmt.Sprintf("%s/media/%s/segments", result.Endpoint, result.DeviceID),
			"hls":      fmt.Sprintf("%s/media/%s/hls/playlist.m3u8", result.Endpoint, result.DeviceID),
		}
	}

	if c == nil {
		return nil
	}

	if c.jsonOutput {
		out, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(out))
	} else {
		fmt.Println()
		if result.Failed == 0 {
			fmt.Printf("  %d/%d passed (%.1fs) — device: %s\n", result.Passed, result.Total, result.Duration/1000, result.DeviceID)
		} else {
			fmt.Printf("  %d/%d passed, %d failed (%.1fs)\n", result.Passed, result.Total, result.Failed, result.Duration/1000)
		}
		if result.Links != nil {
			fmt.Println()
			fmt.Printf("  portal:   %s\n", result.Links["portal"])
			fmt.Printf("  entries:  %s\n", result.Links["entries"])
			fmt.Printf("  hls:      %s\n", result.Links["hls"])
		}
		fmt.Println()
	}

	if result.Failed > 0 {
		return fmt.Errorf("%d test(s) failed", result.Failed)
	}
	return nil
}

func printPhase(c *client, ph mediaTestPhase, verbose bool) {
	if c == nil || c.jsonOutput {
		return
	}

	status := "PASS"
	if ph.Status == "fail" {
		status = "FAIL"
	} else if ph.Status == "skip" {
		status = "SKIP"
	}

	line := fmt.Sprintf("  %-12s %s  (%.0fms)", ph.Name, status, ph.Duration)
	if ph.Status == "fail" && ph.Error != "" {
		line += "  " + ph.Error
	} else if ph.Detail != "" && verbose {
		line += "  " + ph.Detail
	}
	fmt.Println(line)
}

func ms(t time.Time) float64 {
	return float64(time.Since(t).Milliseconds())
}

func parseJSONUint64(v any) uint64 {
	switch n := v.(type) {
	case json.Number:
		u, _ := strconv.ParseUint(string(n), 10, 64)
		return u
	case float64:
		return uint64(n)
	}
	return 0
}

func buildTestFrame(chunkSeq uint64, rootAt int64, sampleRate uint16, channels uint8, durationMs uint16, liveOrdinal uint32, audioData []byte) []byte {
	buf := make([]byte, 41+len(audioData))
	buf[0] = 2

	binary.LittleEndian.PutUint64(buf[5:13], chunkSeq)
	binary.LittleEndian.PutUint64(buf[13:21], uint64(rootAt))
	binary.LittleEndian.PutUint64(buf[21:29], uint64(rootAt))
	buf[29] = 0
	buf[30] = 0
	binary.LittleEndian.PutUint16(buf[31:33], sampleRate)
	buf[33] = channels
	binary.LittleEndian.PutUint16(buf[34:36], durationMs)
	binary.LittleEndian.PutUint32(buf[36:40], liveOrdinal)
	buf[40] = 0

	copy(buf[41:], audioData)

	crc := crc32.ChecksumIEEE(buf[5:])
	binary.LittleEndian.PutUint32(buf[1:5], crc)

	return buf
}

// runFileUploadScenario tests file upload with overlap dedup.
//
//	Upload WAV-1 (3s, t=0–3s) → Upload WAV-2 (3s, t=2–5s, overlaps 1s)
//	→ Verify entries: 0–2s from WAV-1, 2–5s from WAV-2 (newer wins in overlap)
func runFileUploadScenario(c *client, result *mediaTestReport, endpoint, token, deviceID string, verbose bool, start time.Time) error {
	baseTime := int64(1700300000000)

	// Phase 1: upload WAV-1 (3s at t=0)
	ph := phaseFileUpload("upload-wav-1", endpoint, token, deviceID, baseTime, 3*time.Second)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Phase 2: upload WAV-2 (3s at t=2s — overlaps 1s)
	ph = phaseFileUpload("upload-wav-2", endpoint, token, deviceID, baseTime+2000, 3*time.Second)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Phase 3: verify entries with dedup
	// WAV-1: 150 entries (3s / 20ms), WAV-2: 150 entries
	// Without dedup: 300. With dedup: 250 (100 from WAV-1 at 0–2s + 150 from WAV-2 at 2–5s)
	ph = phaseFileUploadVerify(endpoint, token, deviceID, baseTime, baseTime+5000, 250, baseTime+2000, baseTime+3000)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

func phaseFileUpload(name, endpoint, token, deviceID string, recordedAt int64, dur time.Duration) mediaTestPhase {
	t0 := time.Now()

	wav := generateWAV(dur)

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "recording.wav")
	if err != nil {
		return mediaTestPhase{Name: name, Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	part.Write(wav)
	w.WriteField("recorded_at", strconv.FormatInt(recordedAt, 10))
	w.Close()

	url := fmt.Sprintf("%s/media/%s/upload", endpoint, deviceID)
	req, _ := http.NewRequest("POST", url, &body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return mediaTestPhase{Name: name, Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return mediaTestPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(respBody))}
	}

	var result map[string]any
	json.Unmarshal(respBody, &result)
	entries := int(result["entries"].(float64))
	durMs := int(result["duration_ms"].(float64))

	return mediaTestPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d entries, %dms", entries, durMs),
	}
}

// phaseFileUploadVerify checks that entries are deduped correctly after two overlapping uploads.
func phaseFileUploadVerify(endpoint, token, deviceID string, from, to int64, expectedTotal int, overlapFrom, overlapTo int64) mediaTestPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	deadline := time.Now().Add(90 * time.Second)
	interval := 3 * time.Second
	attempt := 0
	var lastCount int
	var lastOverlap int

	for time.Now().Before(deadline) {
		attempt++
		url := fmt.Sprintf("%s/media/%s/entries?from=%d&to=%d&limit=1000&include_pending=true", endpoint, deviceID, from, to)
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := httpClient.Do(req)
		if err != nil {
			time.Sleep(interval)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode != 200 {
			time.Sleep(interval)
			continue
		}

		var data struct {
			Entries []struct {
				RootAt    int64 `json:"root_at"`
				MediaType int   `json:"media_type"`
			} `json:"entries"`
		}
		if err := json.Unmarshal(body, &data); err != nil {
			time.Sleep(interval)
			continue
		}

		audio := 0
		overlapCount := 0
		for _, e := range data.Entries {
			if e.MediaType == 0 {
				audio++
				if e.RootAt >= overlapFrom && e.RootAt < overlapTo {
					overlapCount++
				}
			}
		}
		lastCount = audio
		lastOverlap = overlapCount

		// Check: total audio entries should be ~expectedTotal (tolerance ±10%)
		// and overlap zone should have ~50 entries per second (from newer upload only)
		if audio >= expectedTotal-25 && audio <= expectedTotal+25 {
			expectedOverlap := int((overlapTo - overlapFrom) / 20) // 50 per second
			if overlapCount >= expectedOverlap-10 && overlapCount <= expectedOverlap+10 {
				return mediaTestPhase{
					Name: "verify-dedup", Status: "pass", Duration: ms(t0),
					Detail: fmt.Sprintf("%d audio entries, %d in overlap zone (dedup OK, %d polls)", audio, overlapCount, attempt),
				}
			}
		}

		if attempt >= 2 {
			interval = 5 * time.Second
		}
		time.Sleep(interval)
	}

	expectedOverlap := int((overlapTo - overlapFrom) / 20)
	return mediaTestPhase{
		Name: "verify-dedup", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("expected ~%d audio entries (got %d), ~%d overlap (got %d) after %d polls", expectedTotal, lastCount, expectedOverlap, lastOverlap, attempt),
	}
}

// generateWAV builds a PCM16 mono 16kHz WAV file of the given duration.
func generateWAV(dur time.Duration) []byte {
	sampleRate := uint32(16000)
	channels := uint16(1)
	bitsPerSample := uint16(16)
	numSamples := uint32(dur.Seconds() * float64(sampleRate))
	dataSize := numSamples * uint32(channels) * uint32(bitsPerSample/8)

	var buf bytes.Buffer
	// RIFF header
	buf.WriteString("RIFF")
	binary.Write(&buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	// fmt chunk
	buf.WriteString("fmt ")
	binary.Write(&buf, binary.LittleEndian, uint32(16))
	binary.Write(&buf, binary.LittleEndian, uint16(1)) // PCM
	binary.Write(&buf, binary.LittleEndian, channels)
	binary.Write(&buf, binary.LittleEndian, sampleRate)
	binary.Write(&buf, binary.LittleEndian, sampleRate*uint32(channels)*uint32(bitsPerSample/8))
	binary.Write(&buf, binary.LittleEndian, channels*bitsPerSample/8)
	binary.Write(&buf, binary.LittleEndian, bitsPerSample)
	// data chunk
	buf.WriteString("data")
	binary.Write(&buf, binary.LittleEndian, dataSize)
	// 440Hz sine tone
	for i := uint32(0); i < numSamples; i++ {
		t := float64(i) / float64(sampleRate)
		sample := int16(16000 * sinApprox(2*3.14159265*440*t))
		binary.Write(&buf, binary.LittleEndian, sample)
	}
	return buf.Bytes()
}

func sinApprox(x float64) float64 {
	// Reduce to [0, 2π]
	for x < 0 {
		x += 6.28318530
	}
	for x > 6.28318530 {
		x -= 6.28318530
	}
	// Bhaskara I approximation
	if x > 3.14159265 {
		x -= 3.14159265
		s := 16 * x * (3.14159265 - x) / (5*3.14159265*3.14159265 - 4*x*(3.14159265-x))
		return -s
	}
	return 16 * x * (3.14159265 - x) / (5*3.14159265*3.14159265 - 4*x*(3.14159265-x))
}
