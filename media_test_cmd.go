package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"strings"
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
	DeviceID string           `json:"device_id"`
	Endpoint string           `json:"endpoint"`
	Phases   []mediaTestPhase `json:"phases"`
	Passed   int              `json:"passed"`
	Failed   int              `json:"failed"`
	Total    int              `json:"total"`
	Duration float64          `json:"total_duration_ms"`
	Links    map[string]string `json:"links,omitempty"`
}

func cmdSvcMediaTest(c *client, args []string) error {
	var session, deviceSerial, programID string
	frames := 10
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
		case "--verbose", "-v":
			verbose = true
		}
	}

	if session == "" && deviceSerial == "" && programID == "" {
		return fmt.Errorf("usage: services media test --session <token>\n       services media test --device-serial <serial> [--program-id <id>] [--frames N] [--verbose]")
	}

	if frames < 1 || frames > 1000 {
		return fmt.Errorf("--frames must be 1-1000")
	}

	deviceID := fmt.Sprintf("test-%d", time.Now().Unix())
	start := time.Now()
	result := mediaTestReport{DeviceID: deviceID}

	if !c.jsonOutput {
		fmt.Printf("\nservices media test (%d frames)\n\n", frames)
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

	ph = phaseRecord(mediaEndpoint, sessToken, deviceID, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)
	if ph.Status == "fail" {
		return finishTest(c, &result, start)
	}

	ph = phaseRetrieve(mediaEndpoint, sessToken, deviceID, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	ph = phaseStatus(mediaEndpoint, sessToken, deviceID, frames)
	result.Phases = append(result.Phases, ph)
	printPhase(c, ph, verbose)

	return finishTest(c, &result, start)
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

func phaseRecord(endpoint, token, deviceID string, frames int) mediaTestPhase {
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
			Name: "record", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("ws connect: %v", err),
		}
	}
	defer conn.Close()

	hello := map[string]any{
		"uid":      "cli-test",
		"root_id":  deviceID,
		"channel":  0,
		"safe_seq": 0,
	}
	if err := conn.WriteJSON(hello); err != nil {
		return mediaTestPhase{
			Name: "record", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("hello: %v", err),
		}
	}

	var resume map[string]any
	if err := conn.ReadJSON(&resume); err != nil {
		return mediaTestPhase{
			Name: "record", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("resume: %v", err),
		}
	}

	if errMsg, ok := resume["error"].(string); ok {
		return mediaTestPhase{
			Name: "record", Status: "fail", Duration: ms(t0),
			Error: fmt.Sprintf("server: %s", errMsg),
		}
	}

	now := time.Now().UnixMilli()
	audioData := make([]byte, 640)
	for i := range audioData {
		audioData[i] = byte(i % 256)
	}

	acked := 0
	for seq := uint64(1); seq <= uint64(frames); seq++ {
		frame := buildTestFrame(seq, now+int64(seq*20), 16000, 1, 20, uint32(seq), audioData)
		if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
			return mediaTestPhase{
				Name: "record", Status: "fail", Duration: ms(t0),
				Error: fmt.Sprintf("write frame %d: %v", seq, err),
			}
		}

		var ack map[string]any
		if err := conn.ReadJSON(&ack); err != nil {
			return mediaTestPhase{
				Name: "record", Status: "fail", Duration: ms(t0),
				Error: fmt.Sprintf("read ack %d: %v", seq, err),
			}
		}

		ackType, _ := ack["type"].(string)
		if ackType != "soft_ack" {
			return mediaTestPhase{
				Name: "record", Status: "fail", Duration: ms(t0),
				Error: fmt.Sprintf("frame %d: expected soft_ack, got %s", seq, ackType),
			}
		}
		acked++
	}

	conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))

	return mediaTestPhase{
		Name: "record", Status: "pass", Duration: ms(t0),
		Detail: fmt.Sprintf("%d/%d acked", acked, frames),
	}
}

// phaseRetrieve polls the media engine entries API until all frames are stored.
func phaseRetrieve(endpoint, token, deviceID string, expectedFrames int) mediaTestPhase {
	t0 := time.Now()
	httpClient := &http.Client{Timeout: 10 * time.Second}

	deadline := time.Now().Add(90 * time.Second)
	interval := 3 * time.Second
	attempt := 0
	var entryCount int

	for time.Now().Before(deadline) {
		attempt++
		url := fmt.Sprintf("%s/media/%s/entries?limit=1000", endpoint, deviceID)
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

// phaseStatus checks the device status shows the correct watermark.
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
		result.Links = map[string]string{
			"portal":   fmt.Sprintf("%s/#services/media/%s", c.sdk.BaseURL(), result.DeviceID),
			"status":   fmt.Sprintf("%s/status/%s", result.Endpoint, result.DeviceID),
			"entries":  fmt.Sprintf("%s/media/%s/entries?limit=100", result.Endpoint, result.DeviceID),
			"segments": fmt.Sprintf("%s/media/%s/segments", result.Endpoint, result.DeviceID),
			"hls":      fmt.Sprintf("%s/media/%s/hls/playlist.m3u8", result.Endpoint, result.DeviceID),
		}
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
	if c.jsonOutput {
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
