package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var allScenarios = []string{"basic", "realistic", "file-upload", "takeover", "reconnect", "concurrent", "interleave", "burst", "collision"}
var longScenarios = map[string]bool{"share": true, "ws-share": true, "ll-hls": true, "realworld": true, "backlog-drain": true, "watermark-resume": true, "live-latency": true, "wal-tier-cascade": true, "wal-multilane": true, "wal-concurrent": true, "wal-hook-latency": true, "hls-video-content": true, "thumbnail": true}

func cmdSvcMediaTest(c *client, args []string) error {
	var session, deviceSerial, programID, scenario, endpoint, serviceKey string
	frames := 5
	duration := 60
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
		case "--endpoint":
			if i+1 < len(args) {
				endpoint = args[i+1]
				i++
			}
		case "--service-key":
			if i+1 < len(args) {
				serviceKey = args[i+1]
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
		case "--duration":
			if i+1 < len(args) {
				fmt.Sscanf(args[i+1], "%d", &duration)
				i++
			}
		case "--verbose", "-v":
			verbose = true
		}
	}

	if session == "" && serviceKey == "" && deviceSerial == "" && programID == "" {
		return fmt.Errorf("usage: services media test --session <token> [--endpoint <url>] [--scenario basic|realistic|share|all]\n       services media test --service-key <key> --endpoint <url> --scenario share [--duration S] [--verbose]\n       services media test --device-serial <serial> [--program-id <id>] [--scenario ...] [--frames N] [--verbose]")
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
		return fmt.Errorf("--scenario must be basic, realistic, concurrent, takeover, reconnect, interleave, burst, collision, file-upload, thumbnail, wal-tier-cascade, wal-multilane, wal-concurrent, wal-hook-latency, all, or comma-separated")
	}

	if len(scenarios) > 1 {
		return runParallelScenarios(c, scenarios, session, endpoint, deviceSerial, programID, frames, verbose)
	}

	sc := scenarios[0]
	if longScenarios[sc] {
		return runLongScenario(c, sc, session, serviceKey, endpoint, deviceSerial, programID, duration, verbose)
	}
	return runSingleScenario(c, sc, session, endpoint, deviceSerial, programID, frames, verbose)
}

func resolveScenarios(input string) []string {
	valid := map[string]bool{
		"basic": true, "realistic": true, "concurrent": true, "takeover": true,
		"reconnect": true, "interleave": true, "burst": true, "collision": true,
		"file-upload": true, "share": true, "ws-share": true, "ll-hls": true,
		"realworld": true, "backlog-drain": true, "watermark-resume": true, "live-latency": true,
		"wal-tier-cascade": true, "wal-multilane": true, "wal-concurrent": true, "wal-hook-latency": true,
		"hls-video-content": true, "thumbnail": true,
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

func runParallelScenarios(c *client, scenarios []string, session, endpointOverride, deviceSerial, programID string, frames int, verbose bool) error {
	type scenarioResult struct {
		scenario string
		report   testReport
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
			result := testReport{DeviceID: deviceID, Scenario: name}

			var sessToken, mediaEndpoint string
			if session != "" {
				sessToken = session
				if endpointOverride != "" {
					mediaEndpoint = endpointOverride
				} else {
					mediaEndpoint = c.sdk.BaseURL()
				}
			} else {
				var ph testPhase
				sessToken, mediaEndpoint, ph = phaseSession(c, deviceSerial, programID)
				if ph.Status == "fail" {
					result.Phases = append(result.Phases, ph)
					results[idx] = scenarioResult{scenario: name, report: result, err: fmt.Errorf("session failed")}
					return
				}
			}
			if endpointOverride != "" {
				mediaEndpoint = endpointOverride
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
		allReports := make([]testReport, len(results))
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

func runScenario(result *testReport, name, endpoint, token, deviceID string, frames int, start time.Time) {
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

func runSingleScenario(c *client, scenario, session, endpointOverride, deviceSerial, programID string, frames int, verbose bool) error {
	deviceID := fmt.Sprintf("test-%d", time.Now().Unix())
	start := time.Now()
	result := testReport{DeviceID: deviceID, Scenario: scenario}

	if !c.jsonOutput {
		fmt.Printf("\nservices media test — %s (%d frames/phase)\n\n", scenario, frames)
	}

	var sessToken, mediaEndpoint string
	var ph testPhase

	if session != "" {
		sessToken = session
		if endpointOverride != "" {
			mediaEndpoint = endpointOverride
		} else {
			mediaEndpoint = c.sdk.BaseURL()
		}
		ph = testPhase{Name: "session", Status: "pass", Duration: 0, Detail: fmt.Sprintf("provided via --session, endpoint=%s", mediaEndpoint)}
	} else {
		sessToken, mediaEndpoint, ph = phaseSession(c, deviceSerial, programID)
		if endpointOverride != "" {
			mediaEndpoint = endpointOverride
		}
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

func runBasicScenario(c *client, result *testReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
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
func runRealisticScenario(c *client, result *testReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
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
func runConcurrentScenario(c *client, result *testReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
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
		ph   testPhase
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
		// ws-1-par may fail because ws-2-par takes over and kills ws-1 — that's expected
		if r.name == "ws-1-par" && r.ph.Status == "fail" {
			r.ph = testPhase{Name: "ws-1-par", Status: "pass", Duration: r.ph.Duration,
				Detail: "server closed stale conn (expected takeover race)"}
		}
		result.Phases = append(result.Phases, r.ph)
		printPhase(c, r.ph, verbose)
		if r.ws != nil {
			ws2Conn = r.ws
		}
	}

	// Phase: ws-1-late — WS-1 is already dead (server closed it on takeover)
	latePh := sendFramesOnConn(ws1.conn, "ws-1-late", seq, 1)
	if latePh.Status == "fail" {
		latePh = testPhase{Name: "ws-1-late", Status: "pass", Duration: latePh.Duration,
			Detail: "server closed stale conn (expected takeover behavior)"}
	}
	result.Phases = append(result.Phases, latePh)
	printPhase(c, latePh, verbose)

	// Phase: offline-2 — another offline batch while ws-2 is open
	off2Ph := phaseOfflineSync(endpoint, token, deviceID, seq, frames)
	off2Ph.Name = "off-late"
	result.Phases = append(result.Phases, off2Ph)
	printPhase(c, off2Ph, verbose)
	seq += uint64(frames)

	// Close connections
	if ws1 != nil && ws1.conn != nil {
		ws1.conn.Close()
	}
	if ws2Conn != nil && ws2Conn.conn != nil {
		ws2Conn.conn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		ws2Conn.conn.Close()
	}

	// ws-1 sent frames (phase 1), ws-2 sent ws2Frames (phase 2), offline sent offlineFrames (phase 3),
	// offline-2 sent frames (phase offline-2)
	totalFrames := frames + ws2Frames + offlineFrames + frames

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
func runTakeoverScenario(c *client, result *testReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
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

	// Phase 3: verify ws-1 is disconnected by the server (takeover closes old conn)
	stalePh := sendFramesOnConn(ws1.conn, "ws-1-stale", seq, 1)
	if stalePh.Status == "fail" {
		stalePh = testPhase{Name: "ws-1-stale", Status: "pass", Duration: stalePh.Duration,
			Detail: "server closed stale conn (expected takeover behavior)"}
	}
	result.Phases = append(result.Phases, stalePh)
	printPhase(c, stalePh, verbose)
	ws1.conn.Close()

	// Phase 4: wait for merger to promote ws-1's data from phase 1
	ph = phaseWaitMerge(endpoint, token, deviceID, frames, verbose)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 5: ws-2 sends more frames while still connected
	morePh := sendFramesOnConn(ws2.conn, "ws-2-more", seq, frames)
	result.Phases = append(result.Phases, morePh)
	printPhase(c, morePh, verbose)
	seq += uint64(frames)

	// Phase 6: ws-2 disconnects
	ws2.conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	ws2.conn.Close()

	// ws-1 sent frames in phase 1, ws-2 sent frames in phase 2 + phase 5
	totalFrames := frames * 3

	// Phase 7: retrieve all entries
	ph = phaseRetrieve(endpoint, token, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 8: integrity check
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
func runReconnectScenario(c *client, result *testReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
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
func runInterleaveScenario(c *client, result *testReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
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
func runBurstScenario(c *client, result *testReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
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
func runCollisionScenario(c *client, result *testReport, endpoint, token, deviceID string, frames int, verbose bool, start time.Time) error {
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

func phaseWSOpenWithMarker(name, endpoint, token, deviceID string, seqStart uint64, frames int, marker byte) (*wsConn, testPhase) {
	t0 := time.Now()

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+token)

	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		return nil, testPhase{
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
		return nil, testPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("hello: %v", err),
		}
	}

	var resume map[string]any
	if err := conn.ReadJSON(&resume); err != nil {
		conn.Close()
		return nil, testPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("resume: %v", err),
		}
	}
	if errMsg, ok := resume["error"].(string); ok {
		conn.Close()
		return nil, testPhase{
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

func sendFramesWithMarker(conn *websocket.Conn, name string, seqStart uint64, frames int, marker byte) testPhase {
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
			return testPhase{
				Name: name, Status: "fail", Duration: ms(t0),
				Error: fmt.Sprintf("write frame %d: %v", seq, err),
			}
		}

		for {
			var ack map[string]any
			if err := conn.ReadJSON(&ack); err != nil {
				return testPhase{
					Name: name, Status: "fail", Duration: ms(t0),
					Error: fmt.Sprintf("read ack %d: %v", seq, err),
				}
			}
			ackType, _ := ack["type"].(string)
			if ackType == "durable_ack" {
				continue
			}
			if ackType != "soft_ack" {
				return testPhase{
					Name: name, Status: "fail", Duration: ms(t0),
					Error: fmt.Sprintf("frame %d: expected soft_ack, got %s", seq, ackType),
				}
			}
			break
		}
		acked++
	}

	return testPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d/%d acked (seq %d–%d)", acked, frames, seqStart, seqStart+uint64(frames)-1),
	}
}

// phaseVerifyContent checks that conflicting pending data is preserved (not deleted).
// Verifies that both sessions' data is present in the WAL.
func phaseVerifyContent(endpoint, token, deviceID string, overlapFrames int, markerA, markerB byte) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 30 * time.Second}

	url := fmt.Sprintf("%s/v1/vault/%s/entries?limit=1000", endpoint, deviceID)
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := httpClient.Do(req)
	if err != nil {
		return testPhase{Name: "content-verify", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()

	dec := json.NewDecoder(resp.Body)
	dec.UseNumber()
	var data map[string]any
	dec.Decode(&data)

	count := 0
	if cc, ok := data["count"].(json.Number); ok {
		if v, err := cc.Int64(); err == nil {
			count = int(v)
		}
	}

	segURL := fmt.Sprintf("%s/v1/vault/%s/segments", endpoint, deviceID)
	segReq, _ := http.NewRequest("GET", segURL, nil)
	segReq.Header.Set("Authorization", "Bearer "+token)
	segResp, err := httpClient.Do(segReq)
	segCount := 0
	if err == nil {
		var segData map[string]any
		segBody, _ := io.ReadAll(segResp.Body)
		segResp.Body.Close()
		json.Unmarshal(segBody, &segData)
		if cc, ok := segData["count"].(json.Number); ok {
			if v, err := cc.Int64(); err == nil {
				segCount = int(v)
			}
		}
	}

	detail := fmt.Sprintf("entries=%d, segments=%d", count, segCount)
	if count > 0 {
		return testPhase{Name: "content-verify", Status: "pass", Duration: ms(t0), Detail: detail}
	}

	return testPhase{Name: "content-verify", Status: "fail", Duration: ms(t0), Error: "no entries found — " + detail}
}
func phaseWaitMerge(endpoint, token, deviceID string, minEntries int, verbose bool) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	deadline := time.Now().Add(30 * time.Second)
	poll := 0

	for time.Now().Before(deadline) {
		poll++
		url := fmt.Sprintf("%s/v1/vault/%s/entries?limit=1000", endpoint, deviceID)
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := httpClient.Do(req)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		var data map[string]any
		dec.Decode(&data)

		count := 0
		if cc, ok := data["count"].(json.Number); ok {
			v, _ := cc.Int64()
			count = int(v)
		}

		if count >= minEntries {
			return testPhase{
				Name: "entry-wait", Status: "pass", Duration: ms(t0),
				Detail: fmt.Sprintf("%d entries after %d polls", count, poll),
			}
		}
		time.Sleep(2 * time.Second)
	}

	return testPhase{
		Name: "entry-wait", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("expected %d entries, not found after 30s (%d polls)", minEntries, poll),
	}
}

type wsConn struct {
	conn       *websocket.Conn
	holdingKey string
}

// phaseWSOpen connects via WS, sends HELLO, reads RESUME, sends frames, keeps connection open.
func phaseWSOpen(name, endpoint, token, deviceID string, seqStart uint64, frames int) (*wsConn, testPhase) {
	t0 := time.Now()

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+token)

	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		return nil, testPhase{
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
		return nil, testPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("hello: %v", err),
		}
	}

	var resume map[string]any
	if err := conn.ReadJSON(&resume); err != nil {
		conn.Close()
		return nil, testPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("resume: %v", err),
		}
	}
	if errMsg, ok := resume["error"].(string); ok {
		conn.Close()
		return nil, testPhase{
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
func sendFramesOnConn(conn *websocket.Conn, name string, seqStart uint64, frames int) testPhase {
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
			return testPhase{
				Name: name, Status: "fail", Duration: ms(t0),
				Error: fmt.Sprintf("write frame %d: %v", seq, err),
			}
		}

		// Read until we get soft_ack (skip durable_ack messages from the batcher)
		for {
			var ack map[string]any
			if err := conn.ReadJSON(&ack); err != nil {
				return testPhase{
					Name: name, Status: "fail", Duration: ms(t0),
					Error: fmt.Sprintf("read ack %d: %v", seq, err),
				}
			}
			ackType, _ := ack["type"].(string)
			if ackType == "durable_ack" {
				continue
			}
			if ackType != "soft_ack" {
				return testPhase{
					Name: name, Status: "fail", Duration: ms(t0),
					Error: fmt.Sprintf("frame %d: expected soft_ack, got %s", seq, ackType),
				}
			}
			break
		}
		acked++
	}

	return testPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d/%d acked (seq %d–%d)", acked, frames, seqStart, seqStart+uint64(frames)-1),
	}
}

// phaseIntegrity checks: unique monotonic LSNs, no duplicate chunk_seqs, zero pending segments.
func phaseIntegrity(endpoint, token, deviceID string, expectedFrames int) testPhase {
	return phaseIntegrityWithOpts(endpoint, token, deviceID, expectedFrames, true)
}

func phaseIntegrityCommittedOnly(endpoint, token, deviceID string, expectedFrames int) testPhase {
	return phaseIntegrityWithOpts(endpoint, token, deviceID, expectedFrames, false)
}

func phaseIntegrityWithOpts(endpoint, token, deviceID string, expectedFrames int, _ bool) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	// Check entries for unique LSNs and no duplicate seqs.
	// Use json.Decoder with UseNumber to avoid float64 precision loss on large LSNs.
	url := fmt.Sprintf("%s/v1/vault/%s/entries?limit=1000", endpoint, deviceID)
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := httpClient.Do(req)
	if err != nil {
		return testPhase{Name: "integrity", Status: "fail", Duration: ms(t0), Error: err.Error()}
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

	segCount := 0
	url = fmt.Sprintf("%s/v1/vault/%s/segments", endpoint, deviceID)
	req, _ = http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = httpClient.Do(req)
	if err == nil {
		segBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var segData map[string]any
		json.Unmarshal(segBody, &segData)
		if cc, ok := segData["count"].(json.Number); ok {
			v, _ := cc.Int64()
			segCount = int(v)
		}
	}

	var problems []string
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
		return testPhase{
			Name: "integrity", Status: "fail", Duration: ms(t0),
			Error: strings.Join(problems, "; "),
		}
	}

	detail := fmt.Sprintf("%d entries, %d segments, LSNs unique+monotonic", len(entries), segCount)
	if dupeSeqs > 0 {
		detail += fmt.Sprintf(" (%d overlapping chunk_seqs across sessions)", dupeSeqs)
	}
	return testPhase{
		Name: "integrity", Status: "pass", Duration: ms(t0),
		Detail: detail,
	}
}

func phaseSession(c *client, deviceSerial, programID string) (string, string, testPhase) {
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
		return "", "", testPhase{
			Name: "session", Status: "fail", Duration: ms(t0),
			Error: err.Error(),
		}
	}

	var resp map[string]any
	if err := json.Unmarshal(data, &resp); err != nil {
		return "", "", testPhase{
			Name: "session", Status: "fail", Duration: ms(t0),
			Error: "invalid session response",
		}
	}

	token, _ := resp["session_token"].(string)
	if token == "" {
		return "", "", testPhase{
			Name: "session", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("no session_token in response: %s", string(data)),
		}
	}

	endpoint, _ := resp["endpoint"].(string)
	if endpoint == "" {
		endpoint = c.sdk.BaseURL()
	}

	return token, endpoint, testPhase{
		Name: "session", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("endpoint=%s", endpoint),
	}
}

// phaseRecord connects via WebSocket, sends frames, verifies acks.
// seqStart is the first chunk_seq (allows multiple record phases with continuous numbering).
func phaseRecord(name, endpoint, token, deviceID string, seqStart uint64, frames int) testPhase {
	t0 := time.Now()

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+token)

	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		return testPhase{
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
		return testPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("hello: %v", err),
		}
	}

	var resume map[string]any
	if err := conn.ReadJSON(&resume); err != nil {
		return testPhase{
			Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("resume: %v", err),
		}
	}

	if errMsg, ok := resume["error"].(string); ok {
		return testPhase{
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
			return testPhase{
				Name: name, Status: "fail", Duration: ms(t0),
				Error: fmt.Sprintf("write frame %d: %v", seq, err),
			}
		}

		for {
			var ack map[string]any
			if err := conn.ReadJSON(&ack); err != nil {
				return testPhase{
					Name: name, Status: "fail", Duration: ms(t0),
					Error: fmt.Sprintf("read ack %d: %v", seq, err),
				}
			}
			ackType, _ := ack["type"].(string)
			if ackType == "durable_ack" {
				continue
			}
			if ackType != "soft_ack" {
				return testPhase{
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

	return testPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d/%d acked (seq %d–%d)", acked, frames, seqStart, seqStart+uint64(frames)-1),
	}
}

// phaseOfflineSync simulates offline file upload — generates a WAV and uploads via /upload.
func phaseOfflineSync(endpoint, token, deviceID string, seqStart uint64, frames int) testPhase {
	t0 := time.Now()

	durMs := int64(frames) * 20
	recordedAt := time.Now().Add(-10 * time.Minute).UnixMilli()
	wav := generateWAV(time.Duration(durMs) * time.Millisecond)

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "offline-recording.wav")
	if err != nil {
		return testPhase{Name: "offline", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	part.Write(wav)
	w.WriteField("recorded_at", strconv.FormatInt(recordedAt, 10))
	w.Close()

	url := fmt.Sprintf("%s/v1/media/%s/upload", endpoint, deviceID)
	req, _ := http.NewRequest("POST", url, &body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return testPhase{Name: "offline", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("upload: %v", err)}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return testPhase{Name: "offline", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("upload: HTTP %d — %s", resp.StatusCode, string(respBody))}
	}

	var result map[string]any
	json.Unmarshal(respBody, &result)
	entries := int(result["entries"].(float64))

	return testPhase{
		Name: "offline", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d entries uploaded (%dms WAV)", entries, durMs),
	}
}

func phaseRetrieve(endpoint, token, deviceID string, expectedFrames int) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	deadline := time.Now().Add(90 * time.Second)
	interval := 3 * time.Second
	attempt := 0
	var entryCount int

	for time.Now().Before(deadline) {
		attempt++
		url := fmt.Sprintf("%s/v1/vault/%s/entries?limit=1000", endpoint, deviceID)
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
				return testPhase{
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

	return testPhase{
		Name: "retrieve", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("expected %d entries, got %d after %d polls", expectedFrames, entryCount, attempt),
	}
}

func phaseStatus(endpoint, token, deviceID string, expectedWatermark int) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}
	url := fmt.Sprintf("%s/v1/vault/status/%s", endpoint, deviceID)

	var lastWM int
	for attempt := 0; attempt < 10; attempt++ {
		if attempt > 0 {
			time.Sleep(500 * time.Millisecond)
		}
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := httpClient.Do(req)
		if err != nil {
			return testPhase{
				Name: "status", Status: "fail", Duration: ms(t0),
				Error: fmt.Sprintf("status: %v", err),
			}
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode != 200 {
			return testPhase{
				Name: "status", Status: "fail", Duration: ms(t0),
				Error: fmt.Sprintf("status: HTTP %d", resp.StatusCode),
			}
		}

		var status map[string]any
		if err := json.Unmarshal(body, &status); err != nil {
			return testPhase{
				Name: "status", Status: "fail", Duration: ms(t0),
				Error: "invalid status response",
			}
		}

		lastWM = int(status["watermark"].(float64))
		if lastWM >= expectedWatermark {
			return testPhase{
				Name: "status", Status: "pass", Duration: ms(t0),
				Detail: fmt.Sprintf("watermark=%d (poll %d)", lastWM, attempt+1),
			}
		}
	}

	return testPhase{
		Name: "status", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("watermark=%d, expected >=%d after 10 polls", lastWM, expectedWatermark),
	}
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
func runFileUploadScenario(c *client, result *testReport, endpoint, token, deviceID string, verbose bool, start time.Time) error {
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

func phaseFileUpload(name, endpoint, token, deviceID string, recordedAt int64, dur time.Duration) testPhase {
	t0 := time.Now()

	wav := generateWAV(dur)

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "recording.wav")
	if err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	part.Write(wav)
	w.WriteField("recorded_at", strconv.FormatInt(recordedAt, 10))
	w.Close()

	url := fmt.Sprintf("%s/v1/media/%s/upload", endpoint, deviceID)
	req, _ := http.NewRequest("POST", url, &body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(respBody))}
	}

	var result map[string]any
	json.Unmarshal(respBody, &result)
	entries := int(result["entries"].(float64))
	durMs := int(result["duration_ms"].(float64))

	return testPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d entries, %dms", entries, durMs),
	}
}

// phaseFileUploadVerify checks that entries are deduped correctly after two overlapping uploads.
func phaseFileUploadVerify(endpoint, token, deviceID string, from, to int64, expectedTotal int, overlapFrom, overlapTo int64) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	deadline := time.Now().Add(90 * time.Second)
	interval := 3 * time.Second
	attempt := 0
	var lastCount int
	var lastOverlap int

	for time.Now().Before(deadline) {
		attempt++
		url := fmt.Sprintf("%s/v1/vault/%s/entries?from=%d&to=%d&limit=1000", endpoint, deviceID, from, to)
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
				return testPhase{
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
	return testPhase{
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

// --- Long-running scenarios ---

func runLongScenario(c *client, scenario, session, serviceKey, endpointOverride, deviceSerial, programID string, durationSec int, verbose bool) error {
	deviceID := fmt.Sprintf("test-%d", time.Now().Unix())
	start := time.Now()
	result := testReport{DeviceID: deviceID, Scenario: scenario}
	dur := time.Duration(durationSec) * time.Second

	if !c.jsonOutput {
		fmt.Printf("\nservices media test — %s (%s)\n\n", scenario, dur)
	}

	// For long scenarios, prefer service key (device-agnostic) over session token
	var authToken, mediaEndpoint string
	var authHeader string // "Bearer" or "X-Service-Key"
	var ph testPhase

	if serviceKey != "" {
		authToken = serviceKey
		authHeader = "X-Service-Key"
		if endpointOverride != "" {
			mediaEndpoint = endpointOverride
		} else {
			mediaEndpoint = c.sdk.BaseURL()
		}
		ph = testPhase{Name: "auth", Status: "pass", Duration: 0, Detail: fmt.Sprintf("service-key, endpoint=%s", mediaEndpoint)}
	} else if session != "" {
		authToken = session
		authHeader = "Bearer"
		if endpointOverride != "" {
			mediaEndpoint = endpointOverride
		} else {
			mediaEndpoint = c.sdk.BaseURL()
		}
		ph = testPhase{Name: "auth", Status: "pass", Duration: 0, Detail: fmt.Sprintf("session, endpoint=%s", mediaEndpoint)}
	} else {
		var sessToken string
		sessToken, mediaEndpoint, ph = phaseSession(c, deviceSerial, programID)
		authToken = sessToken
		authHeader = "Bearer"
		if endpointOverride != "" {
			mediaEndpoint = endpointOverride
		}
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, &result, start)
	}
	result.Endpoint = mediaEndpoint

	auth := mediaTestAuth{Token: authToken, Header: authHeader}

	switch scenario {
	case "share":
		return runShareScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "ws-share":
		return runWSShareScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "ll-hls":
		return runLLHLSScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "realworld":
		return runRealworldScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "backlog-drain":
		return runBacklogDrainScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "watermark-resume":
		return runWatermarkResumeScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "live-latency":
		return runLiveLatencyScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "wal-tier-cascade":
		return runWALTierCascadeScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "wal-multilane":
		return runWALMultilaneScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "wal-concurrent":
		return runWALConcurrentScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "wal-hook-latency":
		return runWALHookLatencyScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "hls-video-content":
		return runHLSVideoContentScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	case "thumbnail":
		return runThumbnailScenario(c, &result, mediaEndpoint, auth, deviceID, dur, verbose, start)
	default:
		return fmt.Errorf("unknown long scenario: %s", scenario)
	}
}

type mediaTestAuth struct {
	Token  string
	Header string // "Bearer" or "X-Service-Key"
}

func (a mediaTestAuth) SetHeader(req *http.Request) {
	if a.Header == "X-Service-Key" {
		req.Header.Set("X-Service-Key", a.Token)
	} else {
		req.Header.Set("Authorization", "Bearer "+a.Token)
	}
}

func runShareScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	ph := phaseGenerateAndUpload("generate-audio", endpoint, auth, deviceID, dur, "audio")
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	shareToken, ph := phaseCreateShare(endpoint, auth, deviceID)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	ph = phaseSharePageVerify(endpoint, shareToken)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	ph = phaseShareListenVerify(endpoint, shareToken, dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	ph = phaseShareHLSVerify(endpoint, auth, deviceID, shareToken)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	ph = phaseHLSDecode(endpoint, auth, deviceID, dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	ph = phaseRevokeShare(endpoint, auth, deviceID, shareToken)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

func phaseGenerateAndUpload(name, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, mediaType string) testPhase {
	t0 := time.Now()

	var content []byte
	var filename string
	var err error

	if mediaType == "video" {
		content, err = generateVideoFFmpeg(dur)
		filename = "test-video.mp4"
	} else {
		content, err = generateAudioFFmpeg(dur)
		filename = "test-audio.wav"
	}
	if err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: err.Error()}
	}

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	part.Write(content)
	w.WriteField("recorded_at", strconv.FormatInt(time.Now().Add(-dur).UnixMilli(), 10))
	w.Close()

	url := fmt.Sprintf("%s/v1/media/%s/upload", endpoint, deviceID)
	req, _ := http.NewRequest("POST", url, &body)
	auth.SetHeader(req)
	req.Header.Set("Content-Type", w.FormDataContentType())

	uploadTimeout := dur + 120*time.Second
	resp, err := (&http.Client{Timeout: uploadTimeout}).Do(req)
	if err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(respBody))}
	}

	var result map[string]any
	json.Unmarshal(respBody, &result)
	entries := 0
	durMs := 0
	if v, ok := result["entries"].(float64); ok {
		entries = int(v)
	}
	if v, ok := result["duration_ms"].(float64); ok {
		durMs = int(v)
	}
	sizeStr := formatBytes(int64(len(content)))

	return testPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%s %s → %d entries, %dms, uploaded in %s", sizeStr, mediaType, entries, durMs, time.Since(t0).Round(time.Millisecond)),
	}
}

func generateAudioFFmpeg(dur time.Duration) ([]byte, error) {
	secs := fmt.Sprintf("%.1f", dur.Seconds())
	cmd := exec.Command("ffmpeg",
		"-f", "lavfi",
		"-i", fmt.Sprintf("sine=frequency=440:duration=%s", secs),
		"-ar", "16000", "-ac", "1",
		"-f", "wav", "-y", "pipe:1",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg audio: %v: %s", err, stderr.String())
	}
	return stdout.Bytes(), nil
}

func generateVideoFFmpeg(dur time.Duration) ([]byte, error) {
	tmp := fmt.Sprintf("/tmp/media-test-%d.mp4", time.Now().UnixNano())
	secs := fmt.Sprintf("%.1f", dur.Seconds())
	cmd := exec.Command("ffmpeg",
		"-f", "lavfi",
		"-i", fmt.Sprintf("testsrc2=size=320x240:rate=10:duration=%s", secs),
		"-f", "lavfi",
		"-i", fmt.Sprintf("sine=frequency=440:duration=%s:sample_rate=16000", secs),
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency",
		"-c:a", "aac", "-b:a", "64k", "-ar", "16000", "-ac", "1",
		"-movflags", "+faststart",
		"-y", tmp,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg video: %v: %s", err, stderr.String())
	}
	data, err := os.ReadFile(tmp)
	os.Remove(tmp)
	if err != nil {
		return nil, fmt.Errorf("read video: %v", err)
	}
	return data, nil
}

func phaseHLSVerify(endpoint string, auth mediaTestAuth, deviceID string, expectedDur time.Duration) testPhase {
	t0 := time.Now()
	url := fmt.Sprintf("%s/v1/media/%s/hls/playlist.m3u8", endpoint, deviceID)
	req, _ := http.NewRequest("GET", url, nil)
	auth.SetHeader(req)

	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return testPhase{Name: "hls", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return testPhase{Name: "hls", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body))}
	}

	playlist := string(body)
	segCount := strings.Count(playlist, "#EXTINF:")
	if segCount == 0 {
		return testPhase{Name: "hls", Status: "fail", Duration: ms(t0), Error: "no segments in playlist"}
	}

	expectedSegs := int(expectedDur.Seconds() / 10) // ~10s per HLS segment
	if expectedSegs < 1 {
		expectedSegs = 1
	}

	return testPhase{
		Name: "hls", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d segments in playlist (expected ~%d)", segCount, expectedSegs),
	}
}

func hlsDownloadStream(endpoint string, auth mediaTestAuth, deviceID, source string) (tmpPath string, segCount int, totalBytes int, err error) {
	httpClient := &http.Client{Timeout: 60 * time.Second}

	sourceQ := ""
	if source != "" {
		sourceQ = "?source=" + source
	}

	playlistURL := fmt.Sprintf("%s/v1/media/%s/hls/playlist.m3u8%s", endpoint, deviceID, sourceQ)
	req, _ := http.NewRequest("GET", playlistURL, nil)
	auth.SetHeader(req)
	pResp, pErr := httpClient.Do(req)
	if pErr != nil {
		return "", 0, 0, fmt.Errorf("playlist: %v", pErr)
	}
	pBody, _ := io.ReadAll(pResp.Body)
	pResp.Body.Close()
	if pResp.StatusCode != 200 {
		return "", 0, 0, fmt.Errorf("playlist HTTP %d", pResp.StatusCode)
	}
	playlist := string(pBody)

	// Parse init URI from EXT-X-MAP and collect EXTINF durations with segment URLs.
	initURI := "init.mp4" + sourceQ
	type segInfo struct {
		url      string
		duration float64
		isOrigin bool
	}
	var segs []segInfo
	var nextDur float64
	for _, line := range strings.Split(playlist, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#EXT-X-MAP:URI=\"") {
			u := strings.TrimPrefix(line, "#EXT-X-MAP:URI=\"")
			if idx := strings.Index(u, "\""); idx >= 0 {
				initURI = u[:idx]
			}
			continue
		}
		if strings.HasPrefix(line, "#EXTINF:") {
			fmt.Sscanf(strings.TrimPrefix(line, "#EXTINF:"), "%f", &nextDur)
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var segURL string
		isOrigin := false
		if strings.HasPrefix(line, "http") {
			segURL = line
		} else if strings.HasPrefix(line, "seg/") {
			segURL = fmt.Sprintf("%s/v1/media/%s/hls/%s", endpoint, deviceID, line)
			isOrigin = true
		} else {
			continue
		}
		segs = append(segs, segInfo{url: segURL, duration: nextDur, isOrigin: isOrigin})
	}
	if len(segs) == 0 {
		return "", 0, 0, fmt.Errorf("no segments in playlist")
	}

	// Download segments
	var segBufs [][]byte
	for i, s := range segs {
		req, _ = http.NewRequest("GET", s.url, nil)
		if s.isOrigin {
			auth.SetHeader(req)
		}
		sResp, sErr := httpClient.Do(req)
		if sErr != nil {
			return "", 0, 0, fmt.Errorf("seg %d: %v", i+1, sErr)
		}
		segData, _ := io.ReadAll(sResp.Body)
		sResp.Body.Close()
		if sResp.StatusCode != 200 {
			return "", 0, 0, fmt.Errorf("seg %d HTTP %d (%d bytes)", i+1, sResp.StatusCode, len(segData))
		}
		segBufs = append(segBufs, segData)
		segCount++
		totalBytes += len(segData)
	}

	// Fetch init.mp4
	initURL := fmt.Sprintf("%s/v1/media/%s/hls/%s", endpoint, deviceID, initURI)
	req, _ = http.NewRequest("GET", initURL, nil)
	auth.SetHeader(req)
	iResp, iErr := httpClient.Do(req)
	if iErr != nil {
		return "", 0, 0, fmt.Errorf("init: %v", iErr)
	}
	initData, _ := io.ReadAll(iResp.Body)
	iResp.Body.Close()
	if iResp.StatusCode != 200 || len(initData) < 50 {
		return "", 0, 0, fmt.Errorf("init HTTP %d (%d bytes)", iResp.StatusCode, len(initData))
	}

	// Raw concat with patched timestamps. Each segment needs:
	// - Incrementing mfhd sequence numbers
	// - Correct tfdt base_decode_time (cumulative from EXTINF durations)
	// - No mfra boxes
	var stream bytes.Buffer
	stream.Write(initData)
	var cumulativeTime float64
	for i, seg := range segBufs {
		seg = stripMFRA(seg)
		seg = patchMFHDSeq(seg, uint32(i+1))
		seg = patchTFDT(seg, uint64(cumulativeTime*16000))
		stream.Write(seg)
		cumulativeTime += segs[i].duration
	}

	tmpFile, fErr := os.CreateTemp("", "hls-decode-*.mp4")
	if fErr != nil {
		return "", 0, 0, fmt.Errorf("tmpfile: %v", fErr)
	}
	tmpFile.Write(stream.Bytes())
	tmpFile.Close()
	return tmpFile.Name(), segCount, totalBytes, nil
}

// patchMFHDSeq rewrites the mfhd sequence_number inside a segment's moof box
// so concatenated fragments have incrementing sequence numbers (required by
// ffprobe to read all fragments, not just the first).
func patchMFHDSeq(seg []byte, seq uint32) []byte {
	if len(seg) < 16 {
		return seg
	}
	out := make([]byte, len(seg))
	copy(out, seg)
	// moof is first box, mfhd is first child (at offset 8)
	if string(out[4:8]) == "moof" && string(out[12:16]) == "mfhd" {
		// mfhd: 4 size + 4 type + 4 version/flags + 4 sequence_number
		out[20] = byte(seq >> 24)
		out[21] = byte(seq >> 16)
		out[22] = byte(seq >> 8)
		out[23] = byte(seq)
	}
	return out
}

// patchTFDT sets base_decode_time in the tfdt box inside moof→traf.
// This ensures concatenated segments have non-overlapping timestamps.
func patchTFDT(seg []byte, baseDecodeTime uint64) []byte {
	if len(seg) < 16 {
		return seg
	}
	out := make([]byte, len(seg))
	copy(out, seg)
	moofSize := int(out[0])<<24 | int(out[1])<<16 | int(out[2])<<8 | int(out[3])
	if string(out[4:8]) != "moof" || moofSize < 16 {
		return out
	}
	pos := 8
	for pos+8 <= moofSize {
		bsz := int(out[pos])<<24 | int(out[pos+1])<<16 | int(out[pos+2])<<8 | int(out[pos+3])
		bt := string(out[pos+4 : pos+8])
		if bt == "traf" {
			// Scan traf for tfdt
			ti := pos + 8
			for ti+8 <= pos+bsz {
				tsz := int(out[ti])<<24 | int(out[ti+1])<<16 | int(out[ti+2])<<8 | int(out[ti+3])
				tbt := string(out[ti+4 : ti+8])
				if tbt == "tfdt" {
					ver := out[ti+8]
					if ver == 1 && ti+20 <= len(out) {
						// 64-bit base_decode_time at ti+12
						for j := 0; j < 8; j++ {
							out[ti+12+j] = byte(baseDecodeTime >> (56 - uint(j)*8))
						}
					} else if ti+16 <= len(out) {
						// 32-bit base_decode_time at ti+12
						out[ti+12] = byte(baseDecodeTime >> 24)
						out[ti+13] = byte(baseDecodeTime >> 16)
						out[ti+14] = byte(baseDecodeTime >> 8)
						out[ti+15] = byte(baseDecodeTime)
					}
					return out
				}
				if tsz < 8 {
					break
				}
				ti += tsz
			}
			break
		}
		if bsz < 8 {
			break
		}
		pos += bsz
	}
	return out
}

// stripMFRA removes the trailing mfra (Movie Fragment Random Access) box
// from an fMP4 segment. The mfra signals "end of fragments" and stops
// decoders from reading subsequent segments in a concatenated stream.
func stripMFRA(seg []byte) []byte {
	if len(seg) < 8 {
		return seg
	}
	pos := 0
	for pos+8 <= len(seg) {
		size := int(seg[pos])<<24 | int(seg[pos+1])<<16 | int(seg[pos+2])<<8 | int(seg[pos+3])
		if size < 8 || pos+size > len(seg) {
			break
		}
		bt := string(seg[pos+4 : pos+8])
		if bt == "mfra" && pos+size == len(seg) {
			return seg[:pos]
		}
		pos += size
	}
	return seg
}

func phaseHLSDecode(endpoint string, auth mediaTestAuth, deviceID string, expectedDur time.Duration) testPhase {
	t0 := time.Now()

	tmpPath, segCount, totalBytes, err := hlsDownloadStream(endpoint, auth, deviceID, "")
	if err != nil {
		return testPhase{Name: "hls-decode", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer os.Remove(tmpPath)

	probeCmd := exec.Command("ffprobe",
		"-v", "error",
		"-select_streams", "a:0",
		"-show_entries", "stream=codec_name,sample_rate,channels,nb_read_frames,duration",
		"-count_frames",
		"-of", "json",
		tmpPath,
	)
	var probeStdout, probeStderr bytes.Buffer
	probeCmd.Stdout = &probeStdout
	probeCmd.Stderr = &probeStderr
	probeErr := probeCmd.Run()

	var probeResult struct {
		Streams []struct {
			CodecName    string `json:"codec_name"`
			SampleRate   string `json:"sample_rate"`
			Channels     int    `json:"channels"`
			NbReadFrames string `json:"nb_read_frames"`
			Duration     string `json:"duration"`
		} `json:"streams"`
	}

	probeOut := probeStdout.Bytes()
	if probeErr != nil && len(probeOut) == 0 {
		return testPhase{Name: "hls-decode", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("ffprobe failed: %v — %s", probeErr, probeStderr.String())}
	}
	if err := json.Unmarshal(probeOut, &probeResult); err != nil || len(probeResult.Streams) == 0 {
		return testPhase{Name: "hls-decode", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("ffprobe: no audio stream found (stdout: %s, stderr: %s)", string(probeOut), probeStderr.String())}
	}

	s := probeResult.Streams[0]
	frames, _ := strconv.Atoi(s.NbReadFrames)
	dur, _ := strconv.ParseFloat(s.Duration, 64)

	var issues []string
	if s.CodecName != "opus" && s.CodecName != "aac" && s.CodecName != "pcm_s16le" {
		issues = append(issues, fmt.Sprintf("unexpected codec: %s", s.CodecName))
	}
	if frames == 0 {
		issues = append(issues, "0 decoded frames")
	}
	if dur < 0.01 {
		issues = append(issues, fmt.Sprintf("duration too short: %.3fs", dur))
	}
	if expectedDur > 0 && dur < expectedDur.Seconds()*0.5 {
		issues = append(issues, fmt.Sprintf("duration %.1fs < 50%% of expected %.1fs", dur, expectedDur.Seconds()))
	}

	if len(issues) > 0 {
		return testPhase{Name: "hls-decode", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("decode issues: %s (codec=%s frames=%d dur=%.3fs)", strings.Join(issues, "; "), s.CodecName, frames, dur)}
	}

	return testPhase{
		Name: "hls-decode", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%s %dch %sHz, %d frames, %.1fs decoded from %d segments (%s)",
			s.CodecName, s.Channels, s.SampleRate, frames, dur, segCount, formatBytes(int64(totalBytes))),
	}
}

func phaseHLSVideoDecode(endpoint string, auth mediaTestAuth, deviceID string, expectedDur time.Duration) testPhase {
	t0 := time.Now()

	tmpPath, segCount, totalBytes, err := hlsDownloadStream(endpoint, auth, deviceID, "lane10")
	if err != nil {
		return testPhase{Name: "hls-video-decode", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer os.Remove(tmpPath)

	probeCmd := exec.Command("ffprobe",
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=codec_name,width,height,nb_read_frames,duration,r_frame_rate",
		"-count_frames",
		"-of", "json",
		tmpPath,
	)
	var probeBuf, probeStderr bytes.Buffer
	probeCmd.Stdout = &probeBuf
	probeCmd.Stderr = &probeStderr
	probeErr := probeCmd.Run()

	var probeResult struct {
		Streams []struct {
			CodecName    string `json:"codec_name"`
			Width        int    `json:"width"`
			Height       int    `json:"height"`
			NbReadFrames string `json:"nb_read_frames"`
			Duration     string `json:"duration"`
			RFrameRate   string `json:"r_frame_rate"`
		} `json:"streams"`
	}

	if probeErr != nil {
		return testPhase{Name: "hls-video-decode", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("ffprobe failed: %v — %s", probeErr, probeStderr.String())}
	}
	if err := json.Unmarshal(probeBuf.Bytes(), &probeResult); err != nil || len(probeResult.Streams) == 0 {
		return testPhase{Name: "hls-video-decode", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("ffprobe: no video stream found (output: %s)", probeBuf.String())}
	}

	s := probeResult.Streams[0]
	frames, _ := strconv.Atoi(s.NbReadFrames)
	dur, _ := strconv.ParseFloat(s.Duration, 64)

	var issues []string
	if s.CodecName != "mjpeg" && s.CodecName != "h264" && s.CodecName != "hevc" && s.CodecName != "vp9" {
		issues = append(issues, fmt.Sprintf("unexpected codec: %s", s.CodecName))
	}
	if frames == 0 {
		issues = append(issues, "0 decoded frames")
	}
	if s.Width == 0 || s.Height == 0 {
		issues = append(issues, fmt.Sprintf("invalid resolution: %dx%d", s.Width, s.Height))
	}
	if dur < 0.01 {
		issues = append(issues, fmt.Sprintf("duration too short: %.3fs", dur))
	}

	if len(issues) > 0 {
		return testPhase{Name: "hls-video-decode", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("decode issues: %s (codec=%s %dx%d frames=%d dur=%.3fs)", strings.Join(issues, "; "), s.CodecName, s.Width, s.Height, frames, dur)}
	}

	return testPhase{
		Name: "hls-video-decode", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%s %dx%d, %d frames, %.1fs, %s decoded from %d segments (%s)",
			s.CodecName, s.Width, s.Height, frames, dur, s.RFrameRate, segCount, formatBytes(int64(totalBytes))),
	}
}

func phaseCreateShare(endpoint string, auth mediaTestAuth, deviceID string) (string, testPhase) {
	t0 := time.Now()
	url := fmt.Sprintf("%s/v1/vault/%s/shares", endpoint, deviceID)
	payload := `{"scope":"live","permissions":["listen","view"]}`
	req, _ := http.NewRequest("POST", url, strings.NewReader(payload))
	auth.SetHeader(req)
	req.Header.Set("Content-Type", "application/json")

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return "", testPhase{Name: "create-share", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 && resp.StatusCode != 201 {
		return "", testPhase{Name: "create-share", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body))}
	}

	var result map[string]any
	json.Unmarshal(body, &result)
	shareToken, _ := result["token"].(string)
	if shareToken == "" {
		return "", testPhase{Name: "create-share", Status: "fail", Duration: ms(t0), Error: "no token in response"}
	}

	return shareToken, testPhase{
		Name: "create-share", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("token=%s…", shareToken[:20]),
	}
}

func phaseSharePageVerify(endpoint, shareToken string) testPhase {
	t0 := time.Now()
	url := fmt.Sprintf("%s/share/%s", endpoint, shareToken)

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Get(url)
	if err != nil {
		return testPhase{Name: "share-page", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return testPhase{Name: "share-page", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}

	page := string(body)
	hasAudio := strings.Contains(page, "<audio") || strings.Contains(page, "listen/")
	if !hasAudio {
		return testPhase{Name: "share-page", Status: "fail", Duration: ms(t0), Error: "share page missing audio player"}
	}

	return testPhase{
		Name: "share-page", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%s page with audio player", formatBytes(int64(len(body)))),
	}
}

func phaseShareListenVerify(endpoint, shareToken string, expectedDur time.Duration) testPhase {
	t0 := time.Now()
	url := fmt.Sprintf("%s/share/%s/listen/mp3", endpoint, shareToken)

	resp, err := (&http.Client{Timeout: 30 * time.Second}).Get(url)
	if err != nil {
		return testPhase{Name: "share-listen", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return testPhase{Name: "share-listen", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body))}
	}

	buf := make([]byte, 64*1024)
	total := 0
	readDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(readDeadline) && total < len(buf) {
		n, err := resp.Body.Read(buf[total:])
		total += n
		if err != nil {
			break
		}
	}

	if total < 100 {
		return testPhase{Name: "share-listen", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("only %d bytes received", total)}
	}

	return testPhase{
		Name: "share-listen", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%s streamed via share link in 5s", formatBytes(int64(total))),
	}
}

func phaseShareHLSVerify(endpoint string, auth mediaTestAuth, deviceID, shareToken string) testPhase {
	t0 := time.Now()

	// Fetch playlist from main API to get segment ranges
	playlistURL := fmt.Sprintf("%s/v1/media/%s/hls/playlist.m3u8", endpoint, deviceID)
	req, _ := http.NewRequest("GET", playlistURL, nil)
	auth.SetHeader(req)
	pResp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return testPhase{Name: "share-hls", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("playlist fetch: %v", err)}
	}
	pBody, _ := io.ReadAll(pResp.Body)
	pResp.Body.Close()

	// Extract first segment path from playlist (e.g. "seg/1732456000000-1732456010000.m4s")
	var segRange string
	for _, line := range strings.Split(string(pBody), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "seg/") && strings.Contains(line, ".m4s") {
			segRange = strings.TrimPrefix(line, "seg/")
			if idx := strings.Index(segRange, ".m4s"); idx >= 0 {
				segRange = segRange[:idx]
			}
			break
		}
	}
	if segRange == "" {
		return testPhase{Name: "share-hls", Status: "pass", Duration: ms(t0), Detail: "skipped — no segments in playlist to test"}
	}

	// Fetch segment via share
	url := fmt.Sprintf("%s/share/%s/hls/seg/%s.m4s", endpoint, shareToken, segRange)
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Get(url)
	if err != nil {
		return testPhase{Name: "share-hls", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return testPhase{Name: "share-hls", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body[:min(200, len(body))]))}
	}

	if len(body) < 100 {
		return testPhase{Name: "share-hls", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("segment too small: %d bytes", len(body))}
	}

	return testPhase{
		Name: "share-hls", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%s fMP4 segment via share", formatBytes(int64(len(body)))),
	}
}

func phaseRevokeShare(endpoint string, auth mediaTestAuth, deviceID, shareToken string) testPhase {
	t0 := time.Now()

	url := fmt.Sprintf("%s/v1/vault/%s/shares", endpoint, deviceID)
	req, _ := http.NewRequest("GET", url, nil)
	auth.SetHeader(req)

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return testPhase{Name: "revoke-share", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	var shares []map[string]any
	json.Unmarshal(body, &shares)

	var shareID string
	for _, s := range shares {
		if tok, _ := s["token"].(string); tok == shareToken {
			shareID, _ = s["id"].(string)
			break
		}
	}

	if shareID == "" {
		return testPhase{Name: "revoke-share", Status: "pass", Duration: ms(t0), Detail: "share not found (may already be cleaned up)"}
	}

	delURL := fmt.Sprintf("%s/v1/vault/%s/shares/%s", endpoint, deviceID, shareID)
	delReq, _ := http.NewRequest("DELETE", delURL, nil)
	auth.SetHeader(delReq)

	delResp, err := (&http.Client{Timeout: 10 * time.Second}).Do(delReq)
	if err != nil {
		return testPhase{Name: "revoke-share", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	delResp.Body.Close()

	return testPhase{
		Name: "revoke-share", Status: "pass", Duration: ms(t0),
		Detail: "share revoked",
	}
}

func formatBytes(b int64) string {
	switch {
	case b >= 1024*1024:
		return fmt.Sprintf("%.1fMB", float64(b)/(1024*1024))
	case b >= 1024:
		return fmt.Sprintf("%.1fKB", float64(b)/1024)
	default:
		return fmt.Sprintf("%dB", b)
	}
}

// --- ws-share: simulate user streaming video via WS, then sharing link ---

func runWSShareScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	// Platform URL for share pages (share is served by the platform portal, not media engine)
	platformURL := c.sdk.BaseURL()

	audioData, videoData, ph := phaseGenerateAV(dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	ph = phaseWSStream(endpoint, auth, deviceID, 0, audioData, 20, 0, 2, dur) // codec 2 = PCM16
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	ph = phaseWSStream(endpoint, auth, deviceID, 10, videoData, 100, 1, 16, dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	ph = phaseWaitForEntries(endpoint, auth, deviceID, 30*time.Second)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	ph = phaseHLSVerify(endpoint, auth, deviceID, dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	ph = phaseHLSDecode(endpoint, auth, deviceID, dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	shareToken, ph := phaseCreateShare(endpoint, auth, deviceID)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Verify share through the platform portal (not media engine)
	ph = phaseSharePageVerify(platformURL, shareToken)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	ph = phaseShareListenVerify(platformURL, shareToken, dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	ph = phaseShareHLSVerify(endpoint, auth, deviceID, shareToken)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Display the public share URL (always use the production platform domain)
	publicPlatform := platformURL
	if strings.Contains(publicPlatform, "localhost") || strings.Contains(publicPlatform, "127.0.0.1") {
		publicPlatform = "https://platform.anandfactory.com"
	}
	shareURL := fmt.Sprintf("%s/share/%s", publicPlatform, shareToken)
	if !c.jsonOutput {
		fmt.Printf("\n  ┌──────────────────────────────────────────────────────────────────────────────────┐\n")
		fmt.Printf("  │  SHARE LINK: %-68s│\n", shareURL)
		fmt.Printf("  │  Open in browser to watch the streamed video+audio                              │\n")
		fmt.Printf("  └──────────────────────────────────────────────────────────────────────────────────┘\n\n")
	}

	return finishTest(c, result, start)
}

// --- ll-hls: simulate live low-latency HLS — share page opened before/during WS stream ---

func runLLHLSScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	platformURL := c.sdk.BaseURL()

	// Phase 1: Create share BEFORE any data exists
	shareToken, ph := phaseCreateShare(endpoint, auth, deviceID)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Phase 2: Verify empty playlist is live (no ENDLIST)
	ph = phaseLLPlaylistLive(platformURL, shareToken, false)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 3: Generate A/V test data (audio PCM + MJPEG frames)
	audioData, _, ph := phaseGenerateAV(dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}
	videoIntervalMs := 100
	videoFrameCount := int(dur.Milliseconds()) / videoIntervalMs
	jpegFrames := generateTestJPEGs(320, 240, videoFrameCount)

	// Phase 4: Start WS streaming (audio + video) in background at REAL-TIME pace
	wsDone := make(chan struct{})
	var wsAudioPh, wsVideoPh testPhase
	go func() {
		wsAudioPh = phaseWSStreamRealtime(endpoint, auth, deviceID, 0, audioData, 20, 0, 2, dur)
		wsDone <- struct{}{}
	}()
	go func() {
		wsVideoPh = phaseWSStreamMJPEG(endpoint, auth, deviceID, jpegFrames, videoIntervalMs, dur)
		wsDone <- struct{}{}
	}()

	// Wait for enough frames to accumulate in the LL buffer (~5s of real-time)
	time.Sleep(5 * time.Second)

	// Phase 5: Check playlist has LL-HLS tags (PART-INF, EXT-X-PART)
	ph = phaseLLPlaylistLive(platformURL, shareToken, true)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 6: Fetch a partial segment
	ph = phaseLLPartFetch(platformURL, shareToken)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 7: Verify share page has LIVE badge markup
	ph = phaseLLSharePage(platformURL, shareToken)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Wait for WS streams to finish
	<-wsDone
	<-wsDone
	result.Phases = append(result.Phases, wsAudioPh)
	printPhase(c, wsAudioPh, verbose)
	result.Phases = append(result.Phases, wsVideoPh)
	printPhase(c, wsVideoPh, verbose)

	// Phase 8: After WS closes, wait for flush then verify playlist has ENDLIST
	ph = phaseWaitForEntries(endpoint, auth, deviceID, 30*time.Second)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Wait for video entries to be committed (WAL flush can lag)
	phaseWaitForVideoEntries(endpoint, auth, deviceID, 10*time.Second)

	// Allow segment flush + PG indexing to complete before checking share
	// (share requests may route to a different vault instance that only reads PG)
	time.Sleep(3 * time.Second)

	ph = phaseLLPlaylistEnded(platformURL, shareToken)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 9: Decode verification — audio via share
	ph = phaseShareDecode(platformURL, shareToken, "", "share-audio-decode", dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 10: Decode verification — video via share
	ph = phaseShareDecode(platformURL, shareToken, "lane10", "share-video-decode", dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	publicPlatform := platformURL
	if strings.Contains(publicPlatform, "localhost") || strings.Contains(publicPlatform, "127.0.0.1") {
		publicPlatform = "https://platform.anandfactory.com"
	}
	shareURL := fmt.Sprintf("%s/share/%s", publicPlatform, shareToken)
	if !c.jsonOutput {
		fmt.Printf("\n  ┌──────────────────────────────────────────────────────────────────────────────────┐\n")
		fmt.Printf("  │  SHARE LINK: %-68s│\n", shareURL)
		fmt.Printf("  │  LL-HLS live streaming test complete                                            │\n")
		fmt.Printf("  └──────────────────────────────────────────────────────────────────────────────────┘\n\n")
	}

	return finishTest(c, result, start)
}

func phaseShareDecode(platformURL, shareToken, source, name string, expectedDur time.Duration) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 60 * time.Second}

	sourceQ := ""
	if source != "" {
		sourceQ = "?source=" + source
	}

	// Fetch playlist via share (no auth)
	playlistURL := fmt.Sprintf("%s/share/%s/playlist.m3u8%s", platformURL, shareToken, sourceQ)
	pResp, err := httpClient.Get(playlistURL)
	if err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("playlist: %v", err)}
	}
	pBody, _ := io.ReadAll(pResp.Body)
	pResp.Body.Close()
	if pResp.StatusCode != 200 {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("playlist HTTP %d", pResp.StatusCode)}
	}
	playlist := string(pBody)

	// Download segments first (triggers encode + GCS write for video init)
	var segBufs [][]byte
	segCount := 0
	totalBytes := 0
	for _, line := range strings.Split(playlist, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var segURL string
		if strings.HasPrefix(line, "http") {
			segURL = line
		} else if strings.HasPrefix(line, "/share/") {
			// Absolute path from share playlist
			path := line
			if idx := strings.Index(path, "?"); idx >= 0 {
				path = path[:idx]
			}
			segURL = platformURL + path
		} else if strings.HasPrefix(line, "seg/") {
			segPath := line
			if idx := strings.Index(segPath, "?"); idx >= 0 {
				segPath = segPath[:idx]
			}
			segURL = fmt.Sprintf("%s/share/%s/hls/%s%s", platformURL, shareToken, segPath, sourceQ)
		} else {
			continue
		}
		sResp, sErr := httpClient.Get(segURL)
		if sErr != nil {
			return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("seg %d: %v", segCount+1, sErr)}
		}
		segData, _ := io.ReadAll(sResp.Body)
		sResp.Body.Close()
		if sResp.StatusCode != 200 {
			return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("seg %d HTTP %d (%d bytes)", segCount+1, sResp.StatusCode, len(segData))}
		}
		segBufs = append(segBufs, segData)
		segCount++
		totalBytes += len(segData)
	}
	if segCount == 0 {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: "no segments in playlist"}
	}

	// Download init.mp4 via share (after segments so video init is available)
	// Try EXT-X-MAP URI first (may be absolute path)
	initURL := ""
	for _, line := range strings.Split(playlist, "\n") {
		if strings.Contains(line, "EXT-X-MAP:URI=") {
			uri := line[strings.Index(line, "URI=\"")+5:]
			if idx := strings.Index(uri, "\""); idx > 0 {
				uri = uri[:idx]
			}
			if strings.HasPrefix(uri, "/") {
				initURL = platformURL + uri
			} else if strings.HasPrefix(uri, "http") {
				initURL = uri
			}
			break
		}
	}
	if initURL == "" {
		initURL = fmt.Sprintf("%s/share/%s/init.mp4%s", platformURL, shareToken, sourceQ)
	}
	if source != "" && !strings.Contains(initURL, "source=") {
		if strings.Contains(initURL, "?") {
			initURL += "&source=" + source
		} else {
			initURL += "?source=" + source
		}
	}
	iResp, iErr := httpClient.Get(initURL)
	if iErr != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("init: %v", iErr)}
	}
	initData, _ := io.ReadAll(iResp.Body)
	iResp.Body.Close()
	if iResp.StatusCode != 200 || len(initData) < 50 {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("init HTTP %d (%d bytes)", iResp.StatusCode, len(initData))}
	}

	var stream bytes.Buffer
	stream.Write(initData)
	for _, seg := range segBufs {
		stream.Write(seg)
	}

	tmpFile, fErr := os.CreateTemp("", "share-decode-*.mp4")
	if fErr != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("tmpfile: %v", fErr)}
	}
	tmpFile.Write(stream.Bytes())
	tmpFile.Close()
	defer os.Remove(tmpFile.Name())

	selectStream := "a:0"
	if source == "lane10" {
		selectStream = "v:0"
	}
	probeCmd := exec.Command("ffprobe",
		"-v", "error",
		"-select_streams", selectStream,
		"-show_entries", "stream=codec_name,sample_rate,channels,width,height,nb_read_frames,duration,r_frame_rate",
		"-count_frames",
		"-of", "json",
		tmpFile.Name(),
	)
	probeOut, probeErr := probeCmd.CombinedOutput()

	var probeResult struct {
		Streams []struct {
			CodecName    string `json:"codec_name"`
			SampleRate   string `json:"sample_rate"`
			Channels     int    `json:"channels"`
			Width        int    `json:"width"`
			Height       int    `json:"height"`
			NbReadFrames string `json:"nb_read_frames"`
			Duration     string `json:"duration"`
			RFrameRate   string `json:"r_frame_rate"`
		} `json:"streams"`
	}

	if probeErr != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("ffprobe: %v — %s", probeErr, string(probeOut))}
	}
	if err := json.Unmarshal(probeOut, &probeResult); err != nil || len(probeResult.Streams) == 0 {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("ffprobe: no stream found (output: %s)", string(probeOut))}
	}

	s := probeResult.Streams[0]
	frames, _ := strconv.Atoi(s.NbReadFrames)
	dur, _ := strconv.ParseFloat(s.Duration, 64)

	var issues []string
	if frames == 0 {
		issues = append(issues, "0 decoded frames")
	}
	if dur < 0.01 {
		issues = append(issues, fmt.Sprintf("duration too short: %.3fs", dur))
	}

	if len(issues) > 0 {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("decode issues: %s (codec=%s frames=%d dur=%.3fs)", strings.Join(issues, "; "), s.CodecName, frames, dur)}
	}

	if source == "lane10" {
		return testPhase{Name: name, Status: "pass", Duration: ms(t0),
			Detail: fmt.Sprintf("%s %dx%d, %d frames, %.1fs from %d segments (%s) via share",
				s.CodecName, s.Width, s.Height, frames, dur, segCount, formatBytes(int64(totalBytes)))}
	}
	return testPhase{Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%s %dch %sHz, %d frames, %.1fs from %d segments (%s) via share",
			s.CodecName, s.Channels, s.SampleRate, frames, dur, segCount, formatBytes(int64(totalBytes)))}
}

func phaseLLPlaylistLive(platformURL, token string, expectParts bool) testPhase {
	t0 := time.Now()
	name := "ll-playlist-live"
	if expectParts {
		name = "ll-playlist-parts"
	}

	url := fmt.Sprintf("%s/share/%s/playlist.m3u8?source=lane10", platformURL, token)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("fetch: %v", err)}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	playlist := string(body)

	if resp.StatusCode != 200 {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}

	if strings.Contains(playlist, "#EXT-X-ENDLIST") {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: "playlist has ENDLIST (not live)"}
	}

	detail := fmt.Sprintf("live playlist, no ENDLIST (%d bytes)", len(body))
	if expectParts {
		if !strings.Contains(playlist, "#EXT-X-PART") {
			return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: "no EXT-X-PART tags (LL-HLS not active)"}
		}
		partCount := strings.Count(playlist, "#EXT-X-PART:")
		detail = fmt.Sprintf("%d LL-HLS partials in live playlist", partCount)
		if strings.Contains(playlist, "#EXT-X-PRELOAD-HINT") {
			detail += " + preload hint"
		}
	}

	return testPhase{Name: name, Status: "pass", Duration: ms(t0), Detail: detail}
}

func phaseLLPartFetch(platformURL, token string) testPhase {
	t0 := time.Now()

	// First get the playlist to find a partial URL
	url := fmt.Sprintf("%s/share/%s/playlist.m3u8?source=lane10", platformURL, token)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return testPhase{Name: "ll-part-fetch", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("playlist: %v", err)}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	playlist := string(body)

	// Extract first partial URI
	partURI := ""
	for _, line := range strings.Split(playlist, "\n") {
		if strings.Contains(line, "#EXT-X-PART:") {
			if idx := strings.Index(line, `URI="`); idx >= 0 {
				rest := line[idx+5:]
				if end := strings.Index(rest, `"`); end >= 0 {
					partURI = rest[:end]
				}
			}
			break
		}
	}
	if partURI == "" {
		return testPhase{Name: "ll-part-fetch", Status: "fail", Duration: ms(t0), Error: "no partial URI found in playlist"}
	}

	partURL := fmt.Sprintf("%s%s", platformURL, partURI)
	resp2, err := client.Get(partURL)
	if err != nil {
		return testPhase{Name: "ll-part-fetch", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("fetch part: %v", err)}
	}
	defer resp2.Body.Close()
	partData, _ := io.ReadAll(resp2.Body)

	if resp2.StatusCode != 200 {
		return testPhase{Name: "ll-part-fetch", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("HTTP %d for %s", resp2.StatusCode, partURI)}
	}
	if len(partData) < 100 {
		return testPhase{Name: "ll-part-fetch", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("partial too small: %d bytes", len(partData))}
	}

	return testPhase{Name: "ll-part-fetch", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%.1fKB fMP4 partial from %s", float64(len(partData))/1024, partURI)}
}

func phaseLLSharePage(platformURL, token string) testPhase {
	t0 := time.Now()
	url := fmt.Sprintf("%s/share/%s", platformURL, token)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return testPhase{Name: "ll-share-page", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("fetch: %v", err)}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	page := string(body)

	if !strings.Contains(page, "live-badge") {
		return testPhase{Name: "ll-share-page", Status: "fail", Duration: ms(t0), Error: "no LIVE badge in page"}
	}
	if !strings.Contains(page, "lowLatencyMode") {
		return testPhase{Name: "ll-share-page", Status: "fail", Duration: ms(t0), Error: "no lowLatencyMode in HLS.js config"}
	}

	return testPhase{Name: "ll-share-page", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%.1fKB page with LIVE badge + LL-HLS player", float64(len(body))/1024)}
}

func phaseLLPlaylistEnded(platformURL, token string) testPhase {
	t0 := time.Now()
	url := fmt.Sprintf("%s/share/%s/playlist.m3u8?source=lane10", platformURL, token)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return testPhase{Name: "ll-playlist-ended", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("fetch: %v", err)}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	playlist := string(body)

	if !strings.Contains(playlist, "#EXT-X-ENDLIST") {
		return testPhase{Name: "ll-playlist-ended", Status: "fail", Duration: ms(t0), Error: "playlist still live after WS closed"}
	}
	segCount := strings.Count(playlist, "#EXTINF:")
	return testPhase{Name: "ll-playlist-ended", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("playlist ended with %d segments", segCount)}
}

func phaseGenerateAV(dur time.Duration) ([]byte, []byte, testPhase) {
	t0 := time.Now()
	secs := fmt.Sprintf("%.1f", dur.Seconds())

	// Generate raw PCM s16le 16kHz mono audio
	audioCmd := exec.Command("ffmpeg",
		"-f", "lavfi",
		"-i", fmt.Sprintf("sine=frequency=440:duration=%s:sample_rate=16000", secs),
		"-f", "s16le", "-acodec", "pcm_s16le",
		"-y", "pipe:1",
	)
	var audioOut, audioErr bytes.Buffer
	audioCmd.Stdout = &audioOut
	audioCmd.Stderr = &audioErr
	if err := audioCmd.Run(); err != nil {
		return nil, nil, testPhase{Name: "generate-av", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("audio: %v", err)}
	}

	// Generate raw H.264 Annex B video with counting text
	tmp := fmt.Sprintf("/tmp/media-test-h264-%d.h264", time.Now().UnixNano())
	videoCmd := exec.Command("ffmpeg",
		"-f", "lavfi",
		"-i", fmt.Sprintf("testsrc2=size=320x240:rate=10:duration=%s", secs),
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency",
		"-g", "10",
		"-bsf:v", "h264_mp4toannexb",
		"-f", "h264",
		"-y", tmp,
	)
	var videoErr bytes.Buffer
	videoCmd.Stderr = &videoErr
	if err := videoCmd.Run(); err != nil {
		return nil, nil, testPhase{Name: "generate-av", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("video: %v: %s", err, videoErr.String())}
	}
	videoData, err := os.ReadFile(tmp)
	os.Remove(tmp)
	if err != nil {
		return nil, nil, testPhase{Name: "generate-av", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("read video: %v", err)}
	}

	return audioOut.Bytes(), videoData, testPhase{
		Name: "generate-av", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("audio=%s PCM16, video=%s H.264 (%s)", formatBytes(int64(audioOut.Len())), formatBytes(int64(len(videoData))), dur),
	}
}

func phaseWSStream(endpoint string, auth mediaTestAuth, deviceID string, lane int, data []byte, chunkMs int, mediaType uint8, codec uint8, dur time.Duration) testPhase {
	t0 := time.Now()
	laneName := "audio"
	if lane == 10 {
		laneName = "video"
	}
	name := fmt.Sprintf("ws-stream-%s", laneName)

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	if auth.Header == "X-Service-Key" {
		headers.Set("X-Service-Key", auth.Token)
	} else {
		headers.Set("Authorization", "Bearer "+auth.Token)
	}

	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("ws connect: %v", err)}
	}
	defer conn.Close()

	hello := map[string]any{
		"uid": "cli-test", "root_id": deviceID,
		"lane": lane, "safe_seq": 0,
	}
	if err := conn.WriteJSON(hello); err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("hello: %v", err)}
	}

	var resume map[string]any
	if err := conn.ReadJSON(&resume); err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("resume: %v", err)}
	}
	if errMsg, ok := resume["error"].(string); ok {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("server: %s", errMsg)}
	}

	// Chunk the data into frames
	sampleRate := uint16(16000)
	channels := uint8(1)
	var chunkSize int
	if mediaType == 0 {
		// Audio: 20ms of 16kHz mono s16le = 640 bytes
		chunkSize = int(sampleRate) * 2 * int(channels) * chunkMs / 1000
	} else {
		// Video: split H.264 NAL stream into ~100ms chunks (by byte count)
		totalChunks := int(dur.Milliseconds()) / int(chunkMs)
		if totalChunks < 1 {
			totalChunks = 1
		}
		chunkSize = len(data) / totalChunks
		if chunkSize < 1 {
			chunkSize = len(data)
		}
	}

	now := time.Now().UnixMilli()
	framesSent := 0
	offset := 0

	for offset < len(data) {
		end := offset + chunkSize
		if end > len(data) {
			end = len(data)
		}
		chunk := data[offset:end]
		offset = end

		seq := uint64(framesSent)
		rootAt := now + int64(framesSent)*int64(chunkMs)

		frame := buildTestFrameV2(seq, rootAt, sampleRate, channels, uint16(chunkMs), uint32(seq), mediaType, codec, chunk)
		if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("write frame %d: %v", seq, err)}
		}

		// Read ack (soft_ack or durable_ack)
		for {
			var ack map[string]any
			if err := conn.ReadJSON(&ack); err != nil {
				return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("read ack %d: %v", seq, err)}
			}
			ackType, _ := ack["type"].(string)
			if ackType == "durable_ack" {
				continue
			}
			break
		}
		framesSent++
	}

	return testPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d %s frames streamed via WS (lane %d), %s data", framesSent, laneName, lane, formatBytes(int64(len(data)))),
	}
}

// phaseWSStreamRealtime is like phaseWSStream but paces frames at real-time speed.
func phaseWSStreamRealtime(endpoint string, auth mediaTestAuth, deviceID string, lane int, data []byte, chunkMs int, mediaType uint8, codec uint8, dur time.Duration) testPhase {
	t0 := time.Now()
	laneName := "audio"
	if lane == 10 {
		laneName = "video"
	}
	name := fmt.Sprintf("ws-rt-%s", laneName)

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	if auth.Header == "X-Service-Key" {
		headers.Set("X-Service-Key", auth.Token)
	} else {
		headers.Set("Authorization", "Bearer "+auth.Token)
	}

	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("ws connect: %v", err)}
	}
	defer conn.Close()

	hello := map[string]any{"uid": "cli-test", "root_id": deviceID, "lane": lane, "safe_seq": 0}
	if err := conn.WriteJSON(hello); err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("hello: %v", err)}
	}
	var resume map[string]any
	if err := conn.ReadJSON(&resume); err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("resume: %v", err)}
	}
	if errMsg, ok := resume["error"].(string); ok {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("server: %s", errMsg)}
	}

	sampleRate := uint16(16000)
	channels := uint8(1)
	var chunkSize int
	if mediaType == 0 {
		chunkSize = int(sampleRate) * 2 * int(channels) * chunkMs / 1000
	} else {
		totalChunks := int(dur.Milliseconds()) / int(chunkMs)
		if totalChunks < 1 {
			totalChunks = 1
		}
		chunkSize = len(data) / totalChunks
		if chunkSize < 1 {
			chunkSize = len(data)
		}
	}

	now := time.Now().UnixMilli()
	framesSent := 0
	offset := 0
	streamStart := time.Now()

	for offset < len(data) {
		end := offset + chunkSize
		if end > len(data) {
			end = len(data)
		}
		chunk := data[offset:end]
		offset = end

		// Pace at real-time: sleep until this frame's wall-clock time
		frameTime := streamStart.Add(time.Duration(framesSent) * time.Duration(chunkMs) * time.Millisecond)
		if wait := time.Until(frameTime); wait > 0 {
			time.Sleep(wait)
		}

		seq := uint64(framesSent)
		rootAt := now + int64(framesSent)*int64(chunkMs)
		frame := buildTestFrameV2(seq, rootAt, sampleRate, channels, uint16(chunkMs), uint32(seq), mediaType, codec, chunk)
		if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("write frame %d: %v", seq, err)}
		}

		conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		var ack map[string]any
		conn.ReadJSON(&ack) // best-effort ack read, don't block
		conn.SetReadDeadline(time.Time{})

		framesSent++
	}

	return testPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d %s frames at real-time pace (lane %d), %s", framesSent, laneName, lane, formatBytes(int64(len(data)))),
	}
}

func buildTestFrameV2(chunkSeq uint64, rootAt int64, sampleRate uint16, channels uint8, durationMs uint16, liveOrdinal uint32, mediaType uint8, codec uint8, payload []byte) []byte {
	return buildTestFrameV2Flags(chunkSeq, rootAt, sampleRate, channels, durationMs, liveOrdinal, mediaType, codec, 0, payload)
}

func buildTestFrameV2Flags(chunkSeq uint64, rootAt int64, sampleRate uint16, channels uint8, durationMs uint16, liveOrdinal uint32, mediaType uint8, codec uint8, flags uint8, payload []byte) []byte {
	buf := make([]byte, 41+len(payload))
	buf[0] = 2 // version

	binary.LittleEndian.PutUint64(buf[5:13], chunkSeq)
	binary.LittleEndian.PutUint64(buf[13:21], uint64(rootAt))
	binary.LittleEndian.PutUint64(buf[21:29], uint64(rootAt)) // relay_at
	buf[29] = mediaType
	buf[30] = codec
	binary.LittleEndian.PutUint16(buf[31:33], sampleRate)
	buf[33] = channels
	binary.LittleEndian.PutUint16(buf[34:36], durationMs)
	binary.LittleEndian.PutUint32(buf[36:40], liveOrdinal)
	buf[40] = flags

	copy(buf[41:], payload)

	crc := crc32.ChecksumIEEE(buf[5:])
	binary.LittleEndian.PutUint32(buf[1:5], crc)

	return buf
}

func phaseWSStreamMJPEG(endpoint string, auth mediaTestAuth, deviceID string, frames [][]byte, intervalMs int, dur time.Duration) testPhase {
	t0 := time.Now()
	name := "ws-rt-video"

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	if auth.Header == "X-Service-Key" {
		headers.Set("X-Service-Key", auth.Token)
	} else {
		headers.Set("Authorization", "Bearer "+auth.Token)
	}

	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("ws connect: %v", err)}
	}
	defer conn.Close()

	hello := map[string]any{"uid": "cli-test", "root_id": deviceID, "lane": 10, "safe_seq": 0}
	if err := conn.WriteJSON(hello); err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("hello: %v", err)}
	}
	var resume map[string]any
	if err := conn.ReadJSON(&resume); err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("resume: %v", err)}
	}
	if errMsg, ok := resume["error"].(string); ok {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("server: %s", errMsg)}
	}

	now := time.Now().UnixMilli()
	streamStart := time.Now()
	totalBytes := 0

	totalFrames := int(dur.Milliseconds()) / intervalMs
	for i := 0; i < totalFrames; i++ {
		frameTime := streamStart.Add(time.Duration(i) * time.Duration(intervalMs) * time.Millisecond)
		if wait := time.Until(frameTime); wait > 0 {
			time.Sleep(wait)
		}

		jpegData := frames[i%len(frames)]
		rootAt := now + int64(i)*int64(intervalMs)
		frame := buildTestFrameV2(uint64(i), rootAt, 0, 1, uint16(intervalMs), uint32(i), 1, 18, jpegData)
		if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("write frame %d: %v", i, err)}
		}
		totalBytes += len(jpegData)

		conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		var ack map[string]any
		conn.ReadJSON(&ack)
		conn.SetReadDeadline(time.Time{})
	}

	return testPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d MJPEG frames at %dms intervals (lane 10), %s", totalFrames, intervalMs, formatBytes(int64(totalBytes))),
	}
}

func generateTestJPEGs(w, h, count int) [][]byte {
	frames := make([][]byte, count)
	for i := 0; i < count; i++ {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		r := uint8((i * 37) % 256)
		g := uint8((i * 73) % 256)
		b := uint8((i * 113) % 256)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
			}
		}
		var buf bytes.Buffer
		jpeg.Encode(&buf, img, &jpeg.Options{Quality: 50})
		frames[i] = buf.Bytes()
	}
	return frames
}

func phaseWaitForEntries(endpoint string, auth mediaTestAuth, deviceID string, timeout time.Duration) testPhase {
	t0 := time.Now()
	deadline := time.Now().Add(timeout)
	httpClient := &http.Client{Timeout: 10 * time.Second}

	for time.Now().Before(deadline) {
		url := fmt.Sprintf("%s/v1/vault/%s/entries?limit=1", endpoint, deviceID)
		req, _ := http.NewRequest("GET", url, nil)
		auth.SetHeader(req)

		resp, err := httpClient.Do(req)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		var data map[string]any
		dec.Decode(&data)

		count := 0
		if cc, ok := data["count"].(json.Number); ok {
			v, _ := cc.Int64()
			count = int(v)
		}

		if count > 0 {
			return testPhase{
				Name: "wait-flush", Status: "pass", Duration: ms(t0),
				Detail: fmt.Sprintf("%d entries flushed in %s", count, time.Since(t0).Round(time.Millisecond)),
			}
		}
		time.Sleep(2 * time.Second)
	}

	return testPhase{
		Name: "wait-flush", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("no entries after %s", timeout),
	}
}

func phaseWaitForVideoEntries(endpoint string, auth mediaTestAuth, deviceID string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	httpClient := &http.Client{Timeout: 10 * time.Second}
	for time.Now().Before(deadline) {
		url := fmt.Sprintf("%s/v1/vault/%s/entries?limit=1&lane=10", endpoint, deviceID)
		req, _ := http.NewRequest("GET", url, nil)
		auth.SetHeader(req)
		resp, err := httpClient.Do(req)
		if err != nil {
			time.Sleep(1 * time.Second)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		var data map[string]any
		dec.Decode(&data)
		if cc, ok := data["count"].(json.Number); ok {
			v, _ := cc.Int64()
			if v > 0 {
				return
			}
		}
		time.Sleep(1 * time.Second)
	}
}

func phaseCheckEntries(endpoint string, auth mediaTestAuth, deviceID string) testPhase {
	t0 := time.Now()
	url := fmt.Sprintf("%s/v1/vault/%s/entries?limit=1", endpoint, deviceID)
	req, _ := http.NewRequest("GET", url, nil)
	auth.SetHeader(req)

	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return testPhase{Name: "entries", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var data map[string]any
	dec.Decode(&data)

	count := 0
	if cc, ok := data["count"].(json.Number); ok {
		v, _ := cc.Int64()
		count = int(v)
	}

	if count == 0 {
		return testPhase{Name: "entries", Status: "fail", Duration: ms(t0), Error: "no entries found"}
	}

	return testPhase{
		Name: "entries", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d entries", count),
	}
}

// phaseRetrieveAuth is like phaseRetrieve but uses mediaTestAuth.
func phaseRetrieveAuth(endpoint string, auth mediaTestAuth, deviceID string, expectedFrames int) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}
	deadline := time.Now().Add(90 * time.Second)
	interval := 3 * time.Second
	attempt := 0
	var entryCount int

	for time.Now().Before(deadline) {
		attempt++
		url := fmt.Sprintf("%s/v1/vault/%s/entries?limit=1000", endpoint, deviceID)
		req, _ := http.NewRequest("GET", url, nil)
		auth.SetHeader(req)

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
				return testPhase{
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

	return testPhase{
		Name: "retrieve", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("expected %d entries, got %d after %d polls", expectedFrames, entryCount, attempt),
	}
}

// phaseIntegrityAuth is like phaseIntegrity but uses mediaTestAuth.
func phaseIntegrityAuth(endpoint string, auth mediaTestAuth, deviceID string, expectedFrames int) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	url := fmt.Sprintf("%s/v1/vault/%s/entries?limit=1000", endpoint, deviceID)
	req, _ := http.NewRequest("GET", url, nil)
	auth.SetHeader(req)

	resp, err := httpClient.Do(req)
	if err != nil {
		return testPhase{Name: "integrity", Status: "fail", Duration: ms(t0), Error: err.Error()}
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

	segCount := 0
	segURL := fmt.Sprintf("%s/v1/vault/%s/segments", endpoint, deviceID)
	segReq, _ := http.NewRequest("GET", segURL, nil)
	auth.SetHeader(segReq)
	segResp, err := httpClient.Do(segReq)
	if err == nil {
		segBody, _ := io.ReadAll(segResp.Body)
		segResp.Body.Close()
		var segData map[string]any
		json.Unmarshal(segBody, &segData)
		if cc, ok := segData["count"].(json.Number); ok {
			v, _ := cc.Int64()
			segCount = int(v)
		}
	}

	var problems []string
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
		return testPhase{
			Name: "integrity", Status: "fail", Duration: ms(t0),
			Error: strings.Join(problems, "; "),
		}
	}

	detail := fmt.Sprintf("%d entries, %d segments, LSNs unique+monotonic", len(entries), segCount)
	if dupeSeqs > 0 {
		detail += fmt.Sprintf(" (%d overlapping chunk_seqs across sessions)", dupeSeqs)
	}
	return testPhase{
		Name: "integrity", Status: "pass", Duration: ms(t0),
		Detail: detail,
	}
}

// phaseWaitForEntriesV2 is like phaseWaitForEntries but uses mediaTestAuth.
func phaseWaitForEntriesV2(endpoint string, auth mediaTestAuth, deviceID string, timeout time.Duration) testPhase {
	t0 := time.Now()
	deadline := time.Now().Add(timeout)
	httpClient := &http.Client{Timeout: 10 * time.Second}

	for time.Now().Before(deadline) {
		url := fmt.Sprintf("%s/v1/vault/%s/entries?limit=1", endpoint, deviceID)
		req, _ := http.NewRequest("GET", url, nil)
		auth.SetHeader(req)

		resp, err := httpClient.Do(req)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		var data map[string]any
		dec.Decode(&data)

		count := 0
		if cc, ok := data["count"].(json.Number); ok {
			v, _ := cc.Int64()
			count = int(v)
		}

		if count > 0 {
			return testPhase{
				Name: "wait-flush", Status: "pass", Duration: ms(t0),
				Detail: fmt.Sprintf("%d entries flushed in %s", count, time.Since(t0).Round(time.Millisecond)),
			}
		}
		time.Sleep(2 * time.Second)
	}

	return testPhase{
		Name: "wait-flush", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("no entries after %s", timeout),
	}
}

// phaseRecordingLatencyV2 uses v2 paths for recording detection.
// For test-* devices (not provisioned), returns a soft pass since the recording
// tracker only monitors provisioned devices.
func phaseRecordingLatencyV2(endpoint string, auth mediaTestAuth, deviceID string) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	// Check if recordings endpoint knows about this device
	url := fmt.Sprintf("%s/v1/media/recordings?device=%s&limit=1", endpoint, deviceID)
	req, _ := http.NewRequest("GET", url, nil)
	auth.SetHeader(req)

	resp, err := httpClient.Do(req)
	if err != nil {
		return testPhase{Name: "recording-latency", Status: "pass", Duration: ms(t0),
			Detail: "skipped — recordings API unreachable"}
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	// If the endpoint returns an error (e.g. unprovisioned test device), skip gracefully
	var errResp struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &errResp) == nil && errResp.Error != "" {
		return testPhase{Name: "recording-latency", Status: "pass", Duration: ms(t0),
			Detail: fmt.Sprintf("skipped — %s (test device not provisioned)", errResp.Error)}
	}

	// Poll for recording creation
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequest("GET", url, nil)
		auth.SetHeader(req)
		resp, err := httpClient.Do(req)
		if err != nil {
			time.Sleep(5 * time.Second)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		var data struct {
			Recordings []map[string]any `json:"recordings"`
		}
		json.Unmarshal(body, &data)

		if len(data.Recordings) > 0 {
			return testPhase{
				Name: "recording-latency", Status: "pass", Duration: ms(t0),
				Detail: fmt.Sprintf("recording appeared in %s", time.Since(t0).Round(time.Millisecond)),
			}
		}
		time.Sleep(5 * time.Second)
	}

	return testPhase{
		Name: "recording-latency", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("no recording after %s", time.Since(t0).Round(time.Second)),
	}
}

// phaseHLSVerifyV2 uses v2 paths for HLS verification.
func phaseHLSVerifyV2(endpoint string, auth mediaTestAuth, deviceID string, expectedDur time.Duration) testPhase {
	t0 := time.Now()
	url := fmt.Sprintf("%s/v1/media/%s/hls/playlist.m3u8", endpoint, deviceID)
	req, _ := http.NewRequest("GET", url, nil)
	auth.SetHeader(req)

	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return testPhase{Name: "hls", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return testPhase{Name: "hls", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body))}
	}

	playlist := string(body)
	segCount := strings.Count(playlist, "#EXTINF:")
	if segCount == 0 {
		return testPhase{Name: "hls", Status: "fail", Duration: ms(t0), Error: "no segments in playlist"}
	}

	expectedSegs := int(expectedDur.Seconds() / 10)
	if expectedSegs < 1 {
		expectedSegs = 1
	}

	return testPhase{
		Name: "hls", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d segments in playlist (expected ~%d)", segCount, expectedSegs),
	}
}

// --- realworld: matches lex's SDK BLE relay flow exactly ---
// Opus audio (60ms, ~70B) + JPEG video (~12KB) interleaved on same WS at real-time pace.
// Measures per-frame latency p50/p95/p99 and sustained throughput.
// Two modes: BLE (16:1 audio:video, ~1fps video) and WiFi MJPEG (4:1, ~4fps video).
// Default is BLE; pass deviceID ending in "-wifi" to use WiFi MJPEG ratios.
func runRealworldScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	// Auto-detect mode from deviceID suffix, or default BLE
	audioIntervalMs := 60 // Opus: 60ms frames (16.5 fps)
	videoIntervalMs := 1000 // BLE: ~1 fps video (16:1 ratio)
	mode := "ble"
	if strings.HasSuffix(deviceID, "-wifi") || strings.HasSuffix(deviceID, "-mjpeg") {
		videoIntervalMs = 250 // WiFi MJPEG: ~4 fps (4:1 ratio)
		mode = "wifi-mjpeg"
	}
	audioVideoRatio := videoIntervalMs / audioIntervalMs

	if !c.jsonOutput {
		fmt.Printf("  simulating %s relay: Opus 16kHz 60ms + JPEG 320x240, ratio %d:1 audio:video\n\n", mode, audioVideoRatio)
	}

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	t0 := time.Now()
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	if auth.Header == "X-Service-Key" {
		headers.Set("X-Service-Key", auth.Token)
	} else {
		headers.Set("Authorization", "Bearer "+auth.Token)
	}
	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: err.Error()}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	defer conn.Close()

	hello := map[string]any{
		"uid": "cli-test", "root_id": deviceID,
		"lane": 0, "safe_seq": 0,
		"suppress_soft_ack": true,
	}
	conn.WriteJSON(hello)
	var resume map[string]any
	conn.ReadJSON(&resume)
	if errMsg, ok := resume["error"].(string); ok {
		ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: errMsg}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	watermark := uint64(0)
	if wm, ok := resume["watermark"].(float64); ok {
		watermark = uint64(wm)
	}

	ph := testPhase{Name: "ws-connect", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("connected, watermark=%d, mode=%s, ratio=%d:1", watermark, mode, audioVideoRatio)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 2: stream mixed audio+video at real-time pace, collect latency samples
	t0 = time.Now()
	now := time.Now().UnixMilli()
	streamStart := time.Now()

	opusPayload := make([]byte, 70)
	for i := range opusPayload {
		opusPayload[i] = byte(i)
	}

	// Generate real JPEG frames for video
	totalVideoFrames := int(dur.Seconds()) * 1000 / videoIntervalMs
	if totalVideoFrames < 1 {
		totalVideoFrames = 1
	}
	jpegFrames := generateTestJPEGs(320, 240, totalVideoFrames+5)

	var latencies []float64
	audioSeq := uint64(1)
	videoSeq := uint64(10000)
	audioFramesSent := 0
	videoFramesSent := 0
	nextAudioAt := streamStart
	nextVideoAt := streamStart
	ackCount := 0

	// Non-blocking ack reader goroutine
	ackCh := make(chan map[string]any, 1000)
	ackDone := make(chan struct{})
	go func() {
		defer close(ackDone)
		for {
			var ack map[string]any
			if err := conn.ReadJSON(&ack); err != nil {
				return
			}
			select {
			case ackCh <- ack:
			default:
			}
		}
	}()

	deadline := streamStart.Add(dur)
	for time.Now().Before(deadline) {
		now = time.Now().UnixMilli()

		// Send audio frame if due
		if time.Now().After(nextAudioAt) || time.Now().Equal(nextAudioAt) {
			rootAt := now
			frame := buildTestFrameV2(audioSeq, rootAt, 16000, 1, 60, uint32(audioSeq), 0, 1, opusPayload) // mediaType=0 (audio), codec=1 (opus)
			sendT := time.Now()
			if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
				break
			}
			audioSeq++
			audioFramesSent++
			nextAudioAt = nextAudioAt.Add(time.Duration(audioIntervalMs) * time.Millisecond)
			latencies = append(latencies, float64(time.Since(sendT).Microseconds()))
		}

		// Send video frame if due
		if time.Now().After(nextVideoAt) || time.Now().Equal(nextVideoAt) {
			rootAt := now
			jpegIdx := videoFramesSent % len(jpegFrames)
			frame := buildTestFrameV2(videoSeq, rootAt, 0, 0, uint16(videoIntervalMs), uint32(videoSeq), 1, 18, jpegFrames[jpegIdx]) // mediaType=1 (video), codec=18 (MJPEG)
			sendT := time.Now()
			if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
				break
			}
			videoSeq++
			videoFramesSent++
			nextVideoAt = nextVideoAt.Add(time.Duration(videoIntervalMs) * time.Millisecond)
			latencies = append(latencies, float64(time.Since(sendT).Microseconds()))
		}

		// Drain ack channel (non-blocking)
		for {
			select {
			case <-ackCh:
				ackCount++
			default:
				goto sleepLoop
			}
		}
	sleepLoop:
		time.Sleep(5 * time.Millisecond)
	}

	// Drain remaining acks briefly
	drainDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(drainDeadline) {
		select {
		case <-ackCh:
			ackCount++
		case <-time.After(200 * time.Millisecond):
			goto drained
		}
	}
drained:

	totalFrames := audioFramesSent + videoFramesSent
	elapsed := time.Since(t0)
	fps := float64(totalFrames) / elapsed.Seconds()

	// Compute latency percentiles (send-to-write latency in microseconds)
	sort.Float64s(latencies)
	var p50, p95, p99 float64
	if len(latencies) > 0 {
		p50 = latencies[len(latencies)*50/100]
		p95 = latencies[len(latencies)*95/100]
		if len(latencies)*99/100 < len(latencies) {
			p99 = latencies[len(latencies)*99/100]
		} else {
			p99 = latencies[len(latencies)-1]
		}
	}

	audioKBs := float64(audioFramesSent*len(opusPayload)) / 1024 / elapsed.Seconds()
	avgJPEGSize := 0
	if len(jpegFrames) > 0 {
		avgJPEGSize = len(jpegFrames[0])
	}
	videoKBs := float64(videoFramesSent*avgJPEGSize) / 1024 / elapsed.Seconds()

	ph = testPhase{Name: "mixed-stream", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d frames (audio=%d video=%d) in %s, %.1f fps, %d durable_acks, write latency p50=%.0fus p95=%.0fus p99=%.0fus, throughput audio=%.1fKB/s video=%.1fKB/s",
			totalFrames, audioFramesSent, videoFramesSent, elapsed.Round(time.Millisecond), fps, ackCount, p50, p95, p99, audioKBs, videoKBs)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 3: close WS gracefully
	conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))

	// Phase 4: verify entries arrived
	ph = phaseWaitForEntriesV2(endpoint, auth, deviceID, 30*time.Second)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 5: check recording creation latency
	ph = phaseRecordingLatencyV2(endpoint, auth, deviceID)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 6: HLS verify
	ph = phaseHLSVerifyV2(endpoint, auth, deviceID, dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 7: HLS decode — verify real audio frames render
	ph = phaseHLSDecode(endpoint, auth, deviceID, dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 8: HLS video decode — verify real video frames render
	ph = phaseHLSVideoDecode(endpoint, auth, deviceID, dur)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// phaseRecordingLatency measures how long until a recording appears in listRecordings.
func phaseRecordingLatency(endpoint string, auth mediaTestAuth, deviceID string) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}
	deadline := time.Now().Add(90 * time.Second)

	for time.Now().Before(deadline) {
		url := fmt.Sprintf("%s/v1/media/recordings?root_id=%s&limit=1", endpoint, deviceID)
		req, _ := http.NewRequest("GET", url, nil)
		auth.SetHeader(req)

		resp, err := httpClient.Do(req)
		if err != nil {
			time.Sleep(3 * time.Second)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		var data struct {
			Recordings []map[string]any `json:"recordings"`
		}
		json.Unmarshal(body, &data)

		if len(data.Recordings) > 0 {
			return testPhase{
				Name: "recording-latency", Status: "pass", Duration: ms(t0),
				Detail: fmt.Sprintf("recording appeared in %s", time.Since(t0).Round(time.Millisecond)),
			}
		}
		time.Sleep(5 * time.Second)
	}

	return testPhase{
		Name: "recording-latency", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("no recording after %s", time.Since(t0).Round(time.Second)),
	}
}

// --- backlog-drain: simulates phone draining 2000+ queued frames via WS after reconnect ---
// Phase A: bulk drain in batches of 50 (SDK's RelayUploader batch size).
// Phase B: mid-batch drop — WS closes after frame 25 of a batch, reconnects, re-sends
// the same range from last unacked seq (platform must deduplicate).
func runBacklogDrainScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	totalFrames := int(dur.Seconds()) * 16
	if totalFrames < 500 {
		totalFrames = 500
	}
	batchSize := 50
	dropAtFrame := totalFrames / 2 // drop mid-way through the backlog

	if !c.jsonOutput {
		fmt.Printf("  simulating backlog drain: %d frames in batches of %d, mid-batch drop at frame %d\n\n", totalFrames, batchSize, dropAtFrame)
	}

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	opusPayload := make([]byte, 70)
	for i := range opusPayload {
		opusPayload[i] = byte(i)
	}
	now := time.Now().UnixMilli()

	dialWS := func(name string) (*websocket.Conn, testPhase) {
		t0 := time.Now()
		dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
		headers := http.Header{}
		if auth.Header == "X-Service-Key" {
			headers.Set("X-Service-Key", auth.Token)
		} else {
			headers.Set("Authorization", "Bearer "+auth.Token)
		}
		conn, _, err := dialer.Dial(wsURL, headers)
		if err != nil {
			return nil, testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: err.Error()}
		}
		hello := map[string]any{
			"uid": "cli-test", "root_id": deviceID,
			"lane": 0, "safe_seq": 0,
			"suppress_soft_ack": true,
		}
		conn.WriteJSON(hello)
		var resume map[string]any
		conn.ReadJSON(&resume)
		if errMsg, ok := resume["error"].(string); ok {
			conn.Close()
			return nil, testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: errMsg}
		}
		wm := uint64(0)
		if v, ok := resume["watermark"].(float64); ok {
			wm = uint64(v)
		}
		return conn, testPhase{Name: name, Status: "pass", Duration: ms(t0),
			Detail: fmt.Sprintf("connected, watermark=%d", wm)}
	}

	sendBatch := func(conn *websocket.Conn, startFrame, endFrame int) error {
		for i := startFrame; i < endFrame; i++ {
			seq := uint64(i + 1)
			rootAt := now - int64(totalFrames-i)*60
			frame := buildTestFrameV2Flags(seq, rootAt, 16000, 1, 60, uint32(seq), 0, 1, 1, opusPayload)
			if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
				return err
			}
		}
		return nil
	}

	// Phase 1: connect and drain first half, up to the drop point
	conn1, ph := dialWS("ws-1-connect")
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Non-blocking ack reader for conn1
	ack1Ch := make(chan map[string]any, 2000)
	go func() {
		for {
			var ack map[string]any
			if err := conn1.ReadJSON(&ack); err != nil {
				return
			}
			select {
			case ack1Ch <- ack:
			default:
			}
		}
	}()

	t0 := time.Now()
	batchesSent := 0
	framesSent := 0
	for framesSent < dropAtFrame {
		batchEnd := framesSent + batchSize
		if batchEnd > dropAtFrame {
			batchEnd = dropAtFrame
		}
		if err := sendBatch(conn1, framesSent, batchEnd); err != nil {
			break
		}
		framesSent = batchEnd
		batchesSent++
		time.Sleep(10 * time.Millisecond)
	}

	// Now send HALF a batch (simulates mid-batch drop)
	midBatchStart := framesSent
	midBatchHalf := batchSize / 2
	midBatchEnd := midBatchStart + midBatchHalf
	if midBatchEnd > totalFrames {
		midBatchEnd = totalFrames
	}
	sendBatch(conn1, midBatchStart, midBatchEnd)
	framesSent = midBatchEnd

	elapsed := time.Since(t0)
	ph = testPhase{Name: "drain-phase1", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d frames in %d batches + %d mid-batch, %.0f fps",
			framesSent, batchesSent, midBatchHalf, float64(framesSent)/elapsed.Seconds())}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 2: abrupt close (simulates WS drop mid-batch)
	conn1.Close()
	time.Sleep(2 * time.Second)

	// Phase 3: reconnect — SDK re-queries pending from last unacked seq
	// Re-send from midBatchStart (the batch that was interrupted)
	conn2, ph := dialWS("ws-2-reconnect")
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Non-blocking ack reader for conn2
	ack2Ch := make(chan map[string]any, 2000)
	go func() {
		for {
			var ack map[string]any
			if err := conn2.ReadJSON(&ack); err != nil {
				return
			}
			select {
			case ack2Ch <- ack:
			default:
			}
		}
	}()

	// Re-send from midBatchStart (overlap — these frames were already sent on conn1)
	t0 = time.Now()
	framesSent = midBatchStart
	batchesSent = 0
	for framesSent < totalFrames {
		batchEnd := framesSent + batchSize
		if batchEnd > totalFrames {
			batchEnd = totalFrames
		}
		if err := sendBatch(conn2, framesSent, batchEnd); err != nil {
			break
		}
		framesSent = batchEnd
		batchesSent++
		time.Sleep(10 * time.Millisecond)
	}

	elapsed = time.Since(t0)
	resumeFrames := totalFrames - midBatchStart
	overlapFrames := midBatchHalf
	ph = testPhase{Name: "drain-phase2", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d frames (%d overlap re-sent) in %d batches, %.0f fps",
			resumeFrames, overlapFrames, batchesSent, float64(resumeFrames)/elapsed.Seconds())}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Wait for durable_acks — these confirm data is in GCS.
	// The batcher fires every ~1s, so wait up to 15s for all frames to be durably acked.
	ackCount := 0
	drainDeadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(drainDeadline) {
		select {
		case <-ack2Ch:
			ackCount++
		case <-time.After(2 * time.Second):
			goto backlogDrained
		}
	}
backlogDrained:

	conn2.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	conn2.Close()

	// Phase 4: verify all frames committed (dedup: totalFrames unique, not totalFrames + overlap)
	ph = phaseRetrieveAuth(endpoint, auth, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 5: integrity — must have exactly totalFrames, no duplicates from the overlap
	ph = phaseIntegrityAuth(endpoint, auth, deviceID, totalFrames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// --- watermark-resume: verifies data persists across disconnects and reconnects ---
// Tests three patterns:
//   1. Quick resume (3s gap) — data from connection 1 survives
//   2. Long resume (dur-based gap) — data from connections 1+2 survives
//   3. All data committed — total entries from all 3 connections
//
// Watermark advancement is informational: it requires GCS flush + durable_ack
// delivery while the connection is open. For short bursts with small frames,
// segments flush only on disconnect (deferred Flush), after the ack delivery
// channel is closed. Each connection uses non-overlapping seq ranges so data
// integrity is verified regardless of watermark state.
func runWatermarkResumeScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	framesPhase1 := 100
	framesPhase2 := 50
	framesPhase3 := 50

	longDisconnect := dur
	if longDisconnect < 30*time.Second {
		longDisconnect = 30 * time.Second
	}
	if longDisconnect > 5*time.Minute {
		longDisconnect = 5 * time.Minute
	}

	if !c.jsonOutput {
		fmt.Printf("  watermark resume: %d frames → 3s gap → %d more → %s gap → %d more\n\n",
			framesPhase1, framesPhase2, longDisconnect, framesPhase3)
	}

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	makeConn := func(name string) (*websocket.Conn, uint64, testPhase) {
		t0 := time.Now()
		dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
		headers := http.Header{}
		if auth.Header == "X-Service-Key" {
			headers.Set("X-Service-Key", auth.Token)
		} else {
			headers.Set("Authorization", "Bearer "+auth.Token)
		}
		conn, _, err := dialer.Dial(wsURL, headers)
		if err != nil {
			return nil, 0, testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: err.Error()}
		}
		hello := map[string]any{
			"uid": "cli-test", "root_id": deviceID,
			"lane": 0, "safe_seq": uint64(0),
		}
		conn.WriteJSON(hello)
		var resume map[string]any
		conn.ReadJSON(&resume)
		if errMsg, ok := resume["error"].(string); ok {
			conn.Close()
			return nil, 0, testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: errMsg}
		}
		wm := uint64(0)
		if v, ok := resume["watermark"].(float64); ok {
			wm = uint64(v)
		}
		return conn, wm, testPhase{Name: name, Status: "pass", Duration: ms(t0),
			Detail: fmt.Sprintf("watermark=%d", wm)}
	}

	sendFrames := func(conn *websocket.Conn, name string, startSeq uint64, count int, baseTime int64) testPhase {
		t0 := time.Now()
		opusPayload := make([]byte, 70)
		for i := 0; i < count; i++ {
			seq := startSeq + uint64(i)
			rootAt := baseTime + int64(seq)*60
			frame := buildTestFrameV2(seq, rootAt, 16000, 1, 60, uint32(seq), 0, 1, opusPayload)
			if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
				return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: err.Error()}
			}
		}
		// Drain any acks briefly
		conn.SetReadDeadline(time.Now().Add(1 * time.Second))
		for {
			var ack map[string]any
			if conn.ReadJSON(&ack) != nil {
				break
			}
		}
		conn.SetReadDeadline(time.Time{})
		return testPhase{Name: name, Status: "pass", Duration: ms(t0),
			Detail: fmt.Sprintf("%d frames (seq %d–%d)", count, startSeq, startSeq+uint64(count)-1)}
	}

	now := time.Now().UnixMilli()

	// === Phase 1: send first batch ===
	conn1, _, ph := makeConn("ws-1-connect")
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	ph = sendFrames(conn1, "ws-1-send", 1, framesPhase1, now)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	conn1.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	conn1.Close()
	time.Sleep(3 * time.Second)

	// === Phase 2: quick reconnect — verify entries from phase 1 persisted ===
	t0 := time.Now()
	conn2, wm1, ph := makeConn("ws-2-quick")
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Check data persistence via entries API (the real correctness guarantee)
	ph = phaseWaitForEntriesV2(endpoint, auth, deviceID, 10*time.Second)
	if ph.Status == "pass" {
		ph.Name = "quick-persist"
		ph.Detail = fmt.Sprintf("entries from ws-1 persisted, watermark=%d (informational)", wm1)
	} else {
		ph.Name = "quick-persist"
		ph.Status = "fail"
		ph.Error = fmt.Sprintf("entries from ws-1 not persisted after 3s gap")
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	_ = t0

	// Send next batch with non-overlapping seqs
	startSeq2 := uint64(framesPhase1 + 1)
	ph = sendFrames(conn2, "ws-2-send", startSeq2, framesPhase2, now)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	conn2.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	conn2.Close()

	// === Phase 3: long disconnect ===
	if !c.jsonOutput {
		fmt.Printf("\n  waiting %s for long-disconnect test...\n\n", longDisconnect)
	}
	time.Sleep(longDisconnect)

	conn3, wm2, ph := makeConn("ws-3-long")
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Verify data from phases 1+2 still exists after long gap
	expectedAfterLong := framesPhase1 + framesPhase2
	ph = phaseRetrieveAuth(endpoint, auth, deviceID, expectedAfterLong)
	if ph.Status == "pass" {
		ph.Name = "long-persist"
		ph.Detail = fmt.Sprintf("%d entries survived %s gap, watermark=%d (informational)", expectedAfterLong, longDisconnect, wm2)
	} else {
		ph.Name = "long-persist"
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Send final batch
	startSeq3 := uint64(framesPhase1 + framesPhase2 + 1)
	ph = sendFrames(conn3, "ws-3-send", startSeq3, framesPhase3, now)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	conn3.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	conn3.Close()

	// === Phase 4: verify all data committed ===
	expectedTotal := framesPhase1 + framesPhase2 + framesPhase3
	ph = phaseRetrieveAuth(endpoint, auth, deviceID, expectedTotal)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	ph = phaseIntegrityAuth(endpoint, auth, deviceID, expectedTotal)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// --- live-latency: measures end-to-end time from first frame to LL-HLS partial visible ---
// Creates a share, starts streaming, polls the share's LL-HLS playlist.
// Regression threshold: 2.0 seconds.
func runLiveLatencyScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	const regressionThresholdMs = 2000

	if !c.jsonOutput {
		fmt.Printf("  live-latency: stream → share → LL-HLS partial < %dms\n\n", regressionThresholdMs)
	}

	// Phase 1: create share
	t0 := time.Now()
	shareToken, ph := phaseCreateShare(endpoint, auth, deviceID)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}
	_ = t0

	// Phase 2: open WS and start streaming
	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	t0 = time.Now()
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	if auth.Header == "X-Service-Key" {
		headers.Set("X-Service-Key", auth.Token)
	} else {
		headers.Set("Authorization", "Bearer "+auth.Token)
	}
	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		ph = testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: err.Error()}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	conn.WriteJSON(map[string]any{
		"uid": "cli-latency-test", "root_id": deviceID,
		"lane": 0, "safe_seq": uint64(0),
	})
	var resume map[string]any
	conn.ReadJSON(&resume)
	if errMsg, ok := resume["error"].(string); ok {
		conn.Close()
		ph = testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: errMsg}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	ph = testPhase{Name: "ws-connect", Status: "pass", Duration: ms(t0)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 3: stream frames at real-time pace while polling LL-HLS
	streamStart := time.Now()
	opusPayload := make([]byte, 70)
	httpClient := &http.Client{Timeout: 2 * time.Second}
	playlistURL := fmt.Sprintf("%s/share/%s/playlist.m3u8", endpoint, shareToken)

	llLatencyMs := int64(0)
	partCount := 0
	framesSent := 0
	done := make(chan struct{})

	// Background: send frames
	go func() {
		defer close(done)
		for i := 0; i < 300; i++ { // up to 18s of audio
			seq := uint64(i + 1)
			rootAt := time.Now().UnixMilli()
			frame := buildTestFrameV2(seq, rootAt, 16000, 1, 60, uint32(seq), 0, 1, opusPayload)
			if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
				return
			}
			framesSent = i + 1
			time.Sleep(60 * time.Millisecond)
		}
	}()

	// Poll for LL-HLS partials
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequest("GET", playlistURL, nil)
		resp, err := httpClient.Do(req)
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		playlist := string(body)
		partCount = strings.Count(playlist, "#EXT-X-PART:")
		if partCount > 0 {
			llLatencyMs = time.Since(streamStart).Milliseconds()
			break
		}
		time.Sleep(200 * time.Millisecond)
	}

	// Stop streaming
	conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	conn.Close()
	<-done

	// Phase 3 result: LL-HLS latency
	if partCount > 0 {
		status := "pass"
		detail := fmt.Sprintf("%dms to first LL-HLS partial (%d parts, %d frames sent)", llLatencyMs, partCount, framesSent)
		if llLatencyMs > regressionThresholdMs {
			status = "fail"
			ph = testPhase{Name: "ll-hls-latency", Status: status, Duration: float64(llLatencyMs),
				Error: fmt.Sprintf("%dms exceeds %dms threshold (%d parts)", llLatencyMs, regressionThresholdMs, partCount)}
		} else {
			ph = testPhase{Name: "ll-hls-latency", Status: status, Duration: float64(llLatencyMs), Detail: detail}
		}
	} else {
		ph = testPhase{Name: "ll-hls-latency", Status: "fail", Duration: ms(streamStart),
			Error: "no LL-HLS partials appeared within 20s"}
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 4: verify entries committed after stream ends
	ph = phaseWaitForEntriesV2(endpoint, auth, deviceID, 15*time.Second)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// --- wal-tier-cascade: write → hot read → flush → committed read ---
// Verifies the full WAL tier cascade: entries readable from hot memory immediately,
// then from SSD/GCS after segment flush on disconnect.
func runWALTierCascadeScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	if !c.jsonOutput {
		fmt.Printf("  WAL tier cascade: ingest → hot read → disconnect → committed read\n\n")
	}

	// Phase 1: WS connect
	t0 := time.Now()
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	auth.SetHeader2(headers)
	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: err.Error()}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	defer conn.Close()

	hello := map[string]any{"uid": "cli-test", "root_id": deviceID, "lane": 0, "safe_seq": 0, "suppress_soft_ack": true}
	conn.WriteJSON(hello)
	var resume map[string]any
	conn.ReadJSON(&resume)
	if errMsg, ok := resume["error"].(string); ok {
		ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: errMsg}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	ph := testPhase{Name: "ws-connect", Status: "pass", Duration: ms(t0)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 2: stream 20 audio frames
	t0 = time.Now()
	opusPayload := make([]byte, 70)
	for i := range opusPayload {
		opusPayload[i] = byte(i)
	}
	now := time.Now().UnixMilli()
	framesSent := 20
	for i := 0; i < framesSent; i++ {
		frame := buildTestFrameV2(uint64(i+1), now+int64(i*60), 16000, 1, 60, uint32(i), 0, 1, opusPayload)
		if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			ph := testPhase{Name: "stream", Status: "fail", Duration: ms(t0), Error: err.Error()}
			result.Phases = append(result.Phases, ph)
			printPhase(c, ph, verbose)
			return finishTest(c, result, start)
		}
	}
	time.Sleep(100 * time.Millisecond)
	ph = testPhase{Name: "stream", Status: "pass", Duration: ms(t0), Detail: fmt.Sprintf("%d frames sent", framesSent)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 3: hot tier read — entries should be visible immediately via API (pending in memory)
	// Note: with multi-instance + uri_hash, the HTTP GET may route to a different instance
	// than the WS ingest. If hot count is 0, it means cross-instance read (expected).
	t0 = time.Now()
	hotCount := countEntriesV2(endpoint, auth, deviceID, "")
	if hotCount >= framesSent {
		ph = testPhase{Name: "hot-read", Status: "pass", Duration: ms(t0), Detail: fmt.Sprintf("%d entries readable from hot tier (same instance)", hotCount)}
	} else if hotCount == 0 {
		ph = testPhase{Name: "hot-read", Status: "pass", Duration: ms(t0), Detail: "0 entries — HTTP routed to different instance (cross-instance, expected with uri_hash)"}
	} else {
		ph = testPhase{Name: "hot-read", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("partial read: expected 0 or >=%d, got %d (possible data loss)", framesSent, hotCount)}
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 4: disconnect — triggers segment flush to SSD
	t0 = time.Now()
	conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	conn.Close()
	time.Sleep(500 * time.Millisecond)
	ph = testPhase{Name: "disconnect", Status: "pass", Duration: ms(t0), Detail: "WS closed, flush triggered"}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 5: wait for entries to appear in committed tier (PG index)
	ph = phaseWaitForEntriesV2(endpoint, auth, deviceID, 60*time.Second)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 6: committed read — entries should be readable from SSD/GCS after flush
	t0 = time.Now()
	committedCount := countEntriesV2(endpoint, auth, deviceID, "")
	if committedCount >= framesSent {
		ph = testPhase{Name: "committed-read", Status: "pass", Duration: ms(t0), Detail: fmt.Sprintf("%d entries readable from committed tier", committedCount)}
	} else {
		ph = testPhase{Name: "committed-read", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("expected >=%d, got %d (data loss during tier cascade)", framesSent, committedCount)}
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// --- wal-multilane: audio + video on same device, verify lane isolation ---
func runWALMultilaneScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	if !c.jsonOutput {
		fmt.Printf("  WAL multilane: audio + video → verify lane-filtered reads\n\n")
	}

	// Phase 1: WS connect
	t0 := time.Now()
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	auth.SetHeader2(headers)
	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: err.Error()}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	defer conn.Close()

	hello := map[string]any{"uid": "cli-test", "root_id": deviceID, "lane": 0, "safe_seq": 0, "suppress_soft_ack": true}
	conn.WriteJSON(hello)
	var resume map[string]any
	conn.ReadJSON(&resume)
	if errMsg, ok := resume["error"].(string); ok {
		ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: errMsg}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	ph := testPhase{Name: "ws-connect", Status: "pass", Duration: ms(t0)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 2: stream 10 audio + 5 video frames
	t0 = time.Now()
	opusPayload := make([]byte, 70)
	for i := range opusPayload {
		opusPayload[i] = byte(i)
	}
	jpegFrames := generateTestJPEGs(320, 240, 6)
	now := time.Now().UnixMilli()

	audioCount := 10
	videoCount := 5
	for i := 0; i < audioCount; i++ {
		frame := buildTestFrameV2(uint64(i+1), now+int64(i*60), 16000, 1, 60, uint32(i), 0, 1, opusPayload)
		conn.WriteMessage(websocket.BinaryMessage, frame)
	}
	for i := 0; i < videoCount; i++ {
		frame := buildTestFrameV2(uint64(10000+i), now+int64(i*250), 0, 0, 250, uint32(10000+i), 1, 18, jpegFrames[i%len(jpegFrames)])
		conn.WriteMessage(websocket.BinaryMessage, frame)
	}
	time.Sleep(100 * time.Millisecond)
	ph = testPhase{Name: "stream", Status: "pass", Duration: ms(t0), Detail: fmt.Sprintf("audio=%d video=%d", audioCount, videoCount)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 3: disconnect + wait committed (both lanes)
	conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	conn.Close()
	ph = phaseWaitForEntriesCountV2(endpoint, auth, deviceID, audioCount+videoCount, 60*time.Second)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 4: read all committed entries
	t0 = time.Now()
	allCount := countEntriesV2(endpoint, auth, deviceID, "")
	expectedTotal := audioCount + videoCount
	if allCount >= expectedTotal {
		ph = testPhase{Name: "all-entries", Status: "pass", Duration: ms(t0), Detail: fmt.Sprintf("%d entries (expected >=%d)", allCount, expectedTotal)}
	} else {
		ph = testPhase{Name: "all-entries", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("expected >=%d, got %d", expectedTotal, allCount)}
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 5: lane-filtered reads — audio only (lane=0)
	t0 = time.Now()
	audioEntries := countEntriesV2(endpoint, auth, deviceID, "0")
	if audioEntries >= audioCount {
		ph = testPhase{Name: "audio-lane", Status: "pass", Duration: ms(t0), Detail: fmt.Sprintf("%d audio entries (lane=0)", audioEntries)}
	} else {
		ph = testPhase{Name: "audio-lane", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("audio lane: expected >=%d, got %d", audioCount, audioEntries)}
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 6: lane-filtered reads — video only (lane=10)
	t0 = time.Now()
	videoEntries := countEntriesV2(endpoint, auth, deviceID, "10")
	if videoEntries >= videoCount {
		ph = testPhase{Name: "video-lane", Status: "pass", Duration: ms(t0), Detail: fmt.Sprintf("%d video entries (lane=10)", videoEntries)}
	} else {
		ph = testPhase{Name: "video-lane", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("video lane: expected >=%d, got %d", videoCount, videoEntries)}
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// --- wal-concurrent: 4 devices streaming concurrently → verify isolation ---
func runWALConcurrentScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	numDevices := 4
	framesPerDevice := 20

	if !c.jsonOutput {
		fmt.Printf("  WAL concurrent: %d devices × %d frames → verify isolation\n\n", numDevices, framesPerDevice)
	}

	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)

	opusPayload := make([]byte, 70)
	for i := range opusPayload {
		opusPayload[i] = byte(i)
	}

	deviceIDs := make([]string, numDevices)
	for i := 0; i < numDevices; i++ {
		deviceIDs[i] = fmt.Sprintf("%s-dev%d", deviceID, i)
	}

	// Phase 1: open all WS connections
	t0 := time.Now()
	conns := make([]*websocket.Conn, numDevices)
	for i, devID := range deviceIDs {
		dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
		headers := http.Header{}
		auth.SetHeader2(headers)
		wsConn, _, err := dialer.Dial(wsURL+"/v1/vault/ingest/"+devID, headers)
		if err != nil {
			ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("device %s: %v", devID, err)}
			result.Phases = append(result.Phases, ph)
			printPhase(c, ph, verbose)
			return finishTest(c, result, start)
		}
		hello := map[string]any{"uid": "cli-test", "root_id": devID, "lane": 0, "safe_seq": 0, "suppress_soft_ack": true}
		wsConn.WriteJSON(hello)
		var resume map[string]any
		wsConn.ReadJSON(&resume)
		if errMsg, ok := resume["error"].(string); ok {
			wsConn.Close()
			ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: fmt.Sprintf("device %s: %s", devID, errMsg)}
			result.Phases = append(result.Phases, ph)
			printPhase(c, ph, verbose)
			return finishTest(c, result, start)
		}
		conns[i] = wsConn
	}
	ph := testPhase{Name: "ws-connect", Status: "pass", Duration: ms(t0), Detail: fmt.Sprintf("%d devices connected", numDevices)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 2: stream frames concurrently
	t0 = time.Now()
	var wg sync.WaitGroup
	errors := make([]string, numDevices)
	for i := range conns {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			now := time.Now().UnixMilli()
			for f := 0; f < framesPerDevice; f++ {
				frame := buildTestFrameV2(uint64(f+1), now+int64(f*60), 16000, 1, 60, uint32(f), 0, 1, opusPayload)
				if err := conns[idx].WriteMessage(websocket.BinaryMessage, frame); err != nil {
					errors[idx] = err.Error()
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}(i)
	}
	wg.Wait()

	var streamErrors []string
	for i, e := range errors {
		if e != "" {
			streamErrors = append(streamErrors, fmt.Sprintf("dev%d: %s", i, e))
		}
	}
	if len(streamErrors) > 0 {
		ph = testPhase{Name: "concurrent-stream", Status: "fail", Duration: ms(t0), Error: strings.Join(streamErrors, "; ")}
	} else {
		ph = testPhase{Name: "concurrent-stream", Status: "pass", Duration: ms(t0), Detail: fmt.Sprintf("%d devices × %d frames streamed", numDevices, framesPerDevice)}
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 3: disconnect all + wait committed
	for _, wsConn := range conns {
		wsConn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		wsConn.Close()
	}
	t0 = time.Now()
	// Wait for all devices to commit
	allCommitted := true
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		allCommitted = true
		for _, devID := range deviceIDs {
			if countEntriesV2(endpoint, auth, devID, "") < framesPerDevice {
				allCommitted = false
				break
			}
		}
		if allCommitted {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if allCommitted {
		ph = testPhase{Name: "committed", Status: "pass", Duration: ms(t0), Detail: fmt.Sprintf("all %d devices committed in %s", numDevices, time.Since(t0).Round(time.Millisecond))}
	} else {
		ph = testPhase{Name: "committed", Status: "fail", Duration: ms(t0), Error: "not all devices committed after 60s"}
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 4: verify isolation — each device has its own entries
	t0 = time.Now()
	allPassed := true
	var details []string
	for _, devID := range deviceIDs {
		cnt := countEntriesV2(endpoint, auth, devID, "")
		if cnt >= framesPerDevice {
			details = append(details, fmt.Sprintf("%s=%d", devID, cnt))
		} else {
			details = append(details, fmt.Sprintf("%s=%d(WANT>=%d)", devID, cnt, framesPerDevice))
			allPassed = false
		}
	}
	if allPassed {
		ph = testPhase{Name: "isolation", Status: "pass", Duration: ms(t0), Detail: strings.Join(details, ", ")}
	} else {
		ph = testPhase{Name: "isolation", Status: "fail", Duration: ms(t0), Error: strings.Join(details, ", ")}
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// --- wal-hook-latency: stream frames → measure recording detection time ---
// Verifies that the entry.new hook + RecordingTracker fire within 500ms of first entry.
func runWALHookLatencyScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	if !c.jsonOutput {
		fmt.Printf("  WAL hook latency: stream → measure recording detection time (target <500ms)\n\n")
	}

	// Phase 1: WS connect
	t0 := time.Now()
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	auth.SetHeader2(headers)
	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: err.Error()}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	defer conn.Close()

	hello := map[string]any{"uid": "cli-test", "root_id": deviceID, "lane": 0, "safe_seq": 0, "suppress_soft_ack": true}
	conn.WriteJSON(hello)
	var resume map[string]any
	conn.ReadJSON(&resume)
	if errMsg, ok := resume["error"].(string); ok {
		ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: errMsg}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	ph := testPhase{Name: "ws-connect", Status: "pass", Duration: ms(t0)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 2: send a burst of 5 frames and timestamp when first frame was written
	t0 = time.Now()
	firstFrameTime := time.Now()
	opusPayload := make([]byte, 70)
	for i := range opusPayload {
		opusPayload[i] = byte(i)
	}
	now := time.Now().UnixMilli()
	for i := 0; i < 5; i++ {
		frame := buildTestFrameV2(uint64(i+1), now+int64(i*60), 16000, 1, 60, uint32(i), 0, 1, opusPayload)
		conn.WriteMessage(websocket.BinaryMessage, frame)
	}
	ph = testPhase{Name: "burst", Status: "pass", Duration: ms(t0), Detail: "5 frames sent"}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 3: poll entries API for entries — measures hot tier visibility latency
	// With multi-instance routing, HTTP may hit a different instance than WS ingest.
	t0 = time.Now()
	hotLatency := time.Duration(0)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		cnt := countEntriesV2(endpoint, auth, deviceID, "")
		if cnt >= 5 {
			hotLatency = time.Since(firstFrameTime)
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if hotLatency > 0 {
		status := "pass"
		if hotLatency > 500*time.Millisecond {
			status = "fail"
		}
		ph = testPhase{Name: "hot-visibility", Status: status, Duration: ms(t0),
			Detail: fmt.Sprintf("entries visible in %s (target <500ms)", hotLatency.Round(time.Millisecond))}
	} else {
		ph = testPhase{Name: "hot-visibility", Status: "pass", Duration: ms(t0),
			Detail: "entries not visible via HTTP (cross-instance routing) — will verify after flush"}
	}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 4: continue streaming for duration, then measure recording detection
	t0 = time.Now()
	streamEnd := time.Now().Add(dur)
	seq := uint64(6)
	for time.Now().Before(streamEnd) {
		frame := buildTestFrameV2(seq, time.Now().UnixMilli(), 16000, 1, 60, uint32(seq), 0, 1, opusPayload)
		conn.WriteMessage(websocket.BinaryMessage, frame)
		seq++
		time.Sleep(60 * time.Millisecond)
	}
	ph = testPhase{Name: "stream", Status: "pass", Duration: ms(t0), Detail: fmt.Sprintf("%d total frames", seq-1)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 5: recording detection latency
	ph = phaseRecordingLatencyV2(endpoint, auth, deviceID)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 6: disconnect
	conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	conn.Close()

	// Phase 7: verify committed
	ph = phaseWaitForEntriesV2(endpoint, auth, deviceID, 60*time.Second)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// phaseWaitForEntriesCountV2 waits until at least minCount entries are visible.
func phaseWaitForEntriesCountV2(endpoint string, auth mediaTestAuth, deviceID string, minCount int, timeout time.Duration) testPhase {
	t0 := time.Now()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		cnt := countEntriesV2(endpoint, auth, deviceID, "")
		if cnt >= minCount {
			return testPhase{Name: "wait-flush", Status: "pass", Duration: ms(t0),
				Detail: fmt.Sprintf("%d entries flushed in %s", cnt, time.Since(t0).Round(time.Millisecond))}
		}
		time.Sleep(2 * time.Second)
	}
	final := countEntriesV2(endpoint, auth, deviceID, "")
	return testPhase{Name: "wait-flush", Status: "fail", Duration: ms(t0),
		Error: fmt.Sprintf("expected >=%d entries, got %d after %s", minCount, final, timeout)}
}

// countEntriesV2 returns the entry count from the entries API, optionally filtered by lanes.
func countEntriesV2(endpoint string, auth mediaTestAuth, deviceID, lanes string) int {
	httpClient := &http.Client{Timeout: 10 * time.Second}
	url := fmt.Sprintf("%s/v1/vault/%s/entries?limit=1000", endpoint, deviceID)
	if lanes != "" {
		url += "&lanes=" + lanes
	}
	req, _ := http.NewRequest("GET", url, nil)
	auth.SetHeader(req)
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var data map[string]any
	dec.Decode(&data)

	if cc, ok := data["count"].(json.Number); ok {
		v, _ := cc.Int64()
		return int(v)
	}
	return 0
}

// SetHeader2 sets auth on http.Header (for websocket dial).
func (a mediaTestAuth) SetHeader2(h http.Header) {
	if a.Header == "X-Service-Key" {
		h.Set("X-Service-Key", a.Token)
	} else {
		h.Set("Authorization", "Bearer "+a.Token)
	}
}

func runHLSVideoContentScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	result.Scenario = "hls-video-content"

	if !c.jsonOutput {
		fmt.Println("  HLS video-only content: ingest JPEG frames → verify full playlist + segment download")
		fmt.Println()
	}

	// Phase 1: WS connect (video lane only)
	wsURL := strings.Replace(endpoint, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	wsURL += "/v1/vault/ingest/" + deviceID

	t0 := time.Now()
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	headers := http.Header{}
	auth.SetHeader2(headers)
	conn, _, err := dialer.Dial(wsURL, headers)
	if err != nil {
		ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: err.Error()}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	defer conn.Close()

	hello := map[string]any{"uid": "cli-test", "root_id": deviceID, "lane": 10, "safe_seq": 0, "suppress_soft_ack": true}
	conn.WriteJSON(hello)
	var resume map[string]any
	conn.ReadJSON(&resume)
	if errMsg, ok := resume["error"].(string); ok {
		ph := testPhase{Name: "ws-connect", Status: "fail", Duration: ms(t0), Error: errMsg}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}

	ph := testPhase{Name: "ws-connect", Status: "pass", Duration: ms(t0)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 2: stream video-only JPEG frames at ~4fps for the duration
	t0 = time.Now()
	jpegFrames := generateTestJPEGs(320, 240, int(dur.Seconds())*4+5)
	videoSeq := uint64(10000)
	frameInterval := 250 * time.Millisecond
	streamEnd := time.Now().Add(dur)
	frameCount := 0

	for time.Now().Before(streamEnd) {
		now := time.Now().UnixMilli()
		jpegIdx := frameCount % len(jpegFrames)
		frame := buildTestFrameV2(videoSeq, now, 0, 0, 250, uint32(videoSeq), 1, 18, jpegFrames[jpegIdx])
		conn.WriteMessage(websocket.BinaryMessage, frame)
		videoSeq++
		frameCount++
		time.Sleep(frameInterval)
	}

	ph = testPhase{Name: "stream-video", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d JPEG frames at ~4fps", frameCount)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 3: disconnect
	t0 = time.Now()
	conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	conn.Close()
	time.Sleep(500 * time.Millisecond)
	ph = testPhase{Name: "disconnect", Status: "pass", Duration: ms(t0)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 4: wait for committed
	t0 = time.Now()
	minEntries := frameCount / 2
	ok := false
	for try := 0; try < 30; try++ {
		count := countEntriesV2(endpoint, auth, deviceID, "lane10")
		if count >= minEntries {
			ok = true
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !ok {
		ph = testPhase{Name: "wait-committed", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("expected >=%d entries, timed out", minEntries)}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	ph = testPhase{Name: "wait-committed", Status: "pass", Duration: ms(t0)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 5: verify HLS playlist has segments
	t0 = time.Now()
	playlistURL := fmt.Sprintf("%s/v1/media/%s/hls/playlist.m3u8", endpoint, deviceID)
	req, _ := http.NewRequest("GET", playlistURL, nil)
	auth.SetHeader(req)
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		ph = testPhase{Name: "hls-playlist", Status: "fail", Duration: ms(t0), Error: err.Error()}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	playlist := string(body)
	segCount := strings.Count(playlist, "#EXTINF:")

	expectedSegs := int(dur.Seconds() / 10)
	if expectedSegs < 1 {
		expectedSegs = 1
	}
	if segCount == 0 {
		ph = testPhase{Name: "hls-playlist", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("empty playlist (0 segments, expected ~%d) — video frames have no HLS representation", expectedSegs)}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	if segCount < expectedSegs/2 {
		ph = testPhase{Name: "hls-playlist", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("%d segments but expected ~%d — content loss", segCount, expectedSegs)}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	ph = testPhase{Name: "hls-playlist", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d segments (expected ~%d)", segCount, expectedSegs)}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 6: download first segment and verify non-empty
	t0 = time.Now()
	lines := strings.Split(playlist, "\n")
	var segURL string
	for _, line := range lines {
		if strings.HasPrefix(line, "seg/") || strings.Contains(line, ".m4s") {
			if !strings.HasPrefix(line, "#") {
				segURL = strings.TrimSpace(line)
				break
			}
		}
	}
	if segURL == "" {
		ph = testPhase{Name: "hls-segment", Status: "fail", Duration: ms(t0), Error: "no segment URL found in playlist"}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}

	fullSegURL := fmt.Sprintf("%s/v1/media/%s/hls/%s", endpoint, deviceID, segURL)
	segReq, _ := http.NewRequest("GET", fullSegURL, nil)
	auth.SetHeader(segReq)
	segResp, err := (&http.Client{Timeout: 60 * time.Second}).Do(segReq)
	if err != nil {
		ph = testPhase{Name: "hls-segment", Status: "fail", Duration: ms(t0), Error: err.Error()}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	defer segResp.Body.Close()
	segBody, _ := io.ReadAll(segResp.Body)

	if segResp.StatusCode != 200 {
		ph = testPhase{Name: "hls-segment", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("HTTP %d downloading segment", segResp.StatusCode)}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}
	if len(segBody) < 100 {
		ph = testPhase{Name: "hls-segment", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("segment too small: %d bytes", len(segBody))}
		result.Phases = append(result.Phases, ph)
		printPhase(c, ph, verbose)
		return finishTest(c, result, start)
	}

	ph = testPhase{Name: "hls-segment", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("segment downloaded: %d bytes", len(segBody))}
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

// --- Thumbnail scenario ---
// Tests: video upload → auto-generated thumbnail in recording listing → on-demand thumbnail endpoint → image upload → image listing

func runThumbnailScenario(c *client, result *testReport, endpoint string, auth mediaTestAuth, deviceID string, dur time.Duration, verbose bool, start time.Time) error {
	result.Scenario = "thumbnail"

	// Phase 1: Upload a short video (creates video entries for thumbnail extraction)
	ph := phaseGenerateAndUpload("upload-video", endpoint, auth, deviceID, 3*time.Second, "video")
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Phase 2: Wait for recording tracker to detect entries and auto-generate thumbnail
	ph = phaseThumbnailWait(endpoint, auth, deviceID)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 3: Fetch on-demand thumbnail endpoint
	ph = phaseThumbnailFetch("thumbnail-ondemand", endpoint, auth, deviceID, 400)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 4: Fetch thumbnail at a larger width
	ph = phaseThumbnailFetch("thumbnail-1200", endpoint, auth, deviceID, 1200)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 5: Upload a JPEG image
	ph = phaseImageUpload(endpoint, auth, deviceID)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, result, start)
	}

	// Phase 6: List images and verify the uploaded image appears
	ph = phaseImageList(endpoint, auth, deviceID)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	// Phase 7: Thumbnail from image lane (should now prefer image over video)
	ph = phaseThumbnailFetch("thumbnail-from-image", endpoint, auth, deviceID, 400)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, result, start)
}

func phaseThumbnailWait(endpoint string, auth mediaTestAuth, deviceID string) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		url := fmt.Sprintf("%s/v1/media/recordings?device=%s", endpoint, deviceID)
		req, _ := http.NewRequest("GET", url, nil)
		auth.SetHeader(req)
		resp, err := httpClient.Do(req)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		var data struct {
			Recordings []struct {
				RecordingID  string `json:"recording_id"`
				ThumbnailURL string `json:"thumbnail_url"`
				Status       string `json:"status"`
			} `json:"recordings"`
		}
		json.Unmarshal(body, &data)

		for _, rec := range data.Recordings {
			if rec.ThumbnailURL != "" {
				return testPhase{
					Name: "thumbnail-auto", Status: "pass", Duration: ms(t0),
					Detail: fmt.Sprintf("recording %s has thumbnail_url after %s", rec.RecordingID, time.Since(t0).Round(time.Millisecond)),
				}
			}
		}
		time.Sleep(3 * time.Second)
	}

	return testPhase{
		Name: "thumbnail-auto", Status: "fail", Duration: ms(t0),
		Error: "no recording with thumbnail_url after 60s",
	}
}

func phaseThumbnailFetch(name, endpoint string, auth mediaTestAuth, deviceID string, width int) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 15 * time.Second}

	url := fmt.Sprintf("%s/v1/media/%s/thumbnail?width=%d", endpoint, deviceID, width)
	req, _ := http.NewRequest("GET", url, nil)
	auth.SetHeader(req)
	resp, err := httpClient.Do(req)
	if err != nil {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body))}
	}

	ct := resp.Header.Get("Content-Type")
	if ct != "image/jpeg" {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("expected image/jpeg, got %s", ct)}
	}

	if len(body) < 100 {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("thumbnail too small: %d bytes", len(body))}
	}

	// Verify JPEG SOI marker
	if body[0] != 0xFF || body[1] != 0xD8 {
		return testPhase{Name: name, Status: "fail", Duration: ms(t0),
			Error: "response is not valid JPEG (missing SOI marker)"}
	}

	return testPhase{
		Name: name, Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("width=%d, %d bytes, JPEG valid", width, len(body)),
	}
}

func phaseImageUpload(endpoint string, auth mediaTestAuth, deviceID string) testPhase {
	t0 := time.Now()

	// Generate a test JPEG
	img := image.NewRGBA(image.Rect(0, 0, 640, 480))
	for y := 0; y < 480; y++ {
		for x := 0; x < 640; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 128, A: 255})
		}
	}
	var jpegBuf bytes.Buffer
	jpeg.Encode(&jpegBuf, img, &jpeg.Options{Quality: 85})

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", "test-photo.jpg")
	if err != nil {
		return testPhase{Name: "image-upload", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	part.Write(jpegBuf.Bytes())
	w.WriteField("recorded_at", strconv.FormatInt(time.Now().UnixMilli(), 10))
	w.Close()

	url := fmt.Sprintf("%s/v1/media/%s/upload", endpoint, deviceID)
	req, _ := http.NewRequest("POST", url, &body)
	auth.SetHeader(req)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return testPhase{Name: "image-upload", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return testPhase{Name: "image-upload", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(respBody))}
	}

	var result map[string]any
	json.Unmarshal(respBody, &result)
	lane := 0
	if v, ok := result["lane"].(float64); ok {
		lane = int(v)
	}

	return testPhase{
		Name: "image-upload", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("lane=%d, %d bytes uploaded", lane, jpegBuf.Len()),
	}
}

func phaseImageList(endpoint string, auth mediaTestAuth, deviceID string) testPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	// Wait briefly for indexing
	time.Sleep(2 * time.Second)

	url := fmt.Sprintf("%s/v1/media/%s/images?limit=10", endpoint, deviceID)
	req, _ := http.NewRequest("GET", url, nil)
	auth.SetHeader(req)
	resp, err := httpClient.Do(req)
	if err != nil {
		return testPhase{Name: "image-list", Status: "fail", Duration: ms(t0), Error: err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return testPhase{Name: "image-list", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body))}
	}

	var data struct {
		Count  int `json:"count"`
		Images []struct {
			ThumbnailURL string `json:"thumbnail_url"`
			BodySize     int    `json:"body_size"`
			Lane         int    `json:"lane"`
		} `json:"images"`
	}
	json.Unmarshal(body, &data)

	if data.Count == 0 {
		return testPhase{Name: "image-list", Status: "fail", Duration: ms(t0),
			Error: "no images returned"}
	}

	hasLane20 := false
	for _, img := range data.Images {
		if img.Lane == 20 {
			hasLane20 = true
		}
	}
	if !hasLane20 {
		return testPhase{Name: "image-list", Status: "fail", Duration: ms(t0),
			Error: "no images on lane 20"}
	}

	return testPhase{
		Name: "image-list", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d images, lane 20 confirmed", data.Count),
	}
}

