package main

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type emailConfig struct {
	IMAPServer string `json:"imap_server"`
	IMAPPort   int    `json:"imap_port"`
	User       string `json:"user"`
	Password   string `json:"password"`
	Folder     string `json:"folder"`
	ThreadID   string `json:"thread_id"`
}

func emailConfigPath() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "anandfactory", "email.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "anandfactory", "email.json")
}

func loadEmailConfigs() map[string]*emailConfig {
	data, err := os.ReadFile(emailConfigPath())
	if err != nil {
		return map[string]*emailConfig{}
	}
	var configs map[string]*emailConfig
	if json.Unmarshal(data, &configs) != nil {
		return map[string]*emailConfig{}
	}
	return configs
}

func saveEmailConfigs(configs map[string]*emailConfig) error {
	path := emailConfigPath()
	os.MkdirAll(filepath.Dir(path), 0700)
	data, err := json.MarshalIndent(configs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func cmdRevPatchEmailConfig(args []string) error {
	patchID, err := needArg(args, 0, "patch ID")
	if err != nil {
		return fmt.Errorf("usage: patches email-config <patch_id> --imap-server <host> --imap-port <port> --user <email> --password <pass> --thread-id <msg-id> [--folder INBOX]")
	}

	server := flagVal(os.Args, "--imap-server")
	portStr := flagVal(os.Args, "--imap-port")
	user := flagVal(os.Args, "--user")
	password := flagVal(os.Args, "--password")
	threadID := flagVal(os.Args, "--thread-id")
	folder := flagVal(os.Args, "--folder")

	if server == "" || user == "" || password == "" {
		return fmt.Errorf("required: --imap-server, --user, --password")
	}

	port := 993
	if portStr != "" {
		port, err = strconv.Atoi(portStr)
		if err != nil {
			return fmt.Errorf("invalid port: %s", portStr)
		}
	}
	if folder == "" {
		folder = "INBOX"
	}

	configs := loadEmailConfigs()
	configs[patchID] = &emailConfig{
		IMAPServer: server,
		IMAPPort:   port,
		User:       user,
		Password:   password,
		Folder:     folder,
		ThreadID:   threadID,
	}
	if err := saveEmailConfigs(configs); err != nil {
		return fmt.Errorf("save config: %v", err)
	}
	fmt.Printf("Email config saved for patch %s\n", patchID)
	fmt.Printf("  IMAP: %s:%d (user: %s)\n", server, port, user)
	fmt.Printf("  Folder: %s\n", folder)
	if threadID != "" {
		fmt.Printf("  Thread-ID: %s\n", threadID)
	}
	fmt.Printf("Config: %s\n", emailConfigPath())
	return nil
}

type imapClient struct {
	conn   net.Conn
	reader *bufio.Reader
	tag    int
}

func dialIMAP(server string, port int) (*imapClient, error) {
	addr := fmt.Sprintf("%s:%d", server, port)
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp", addr, &tls.Config{
		ServerName: server,
	})
	if err != nil {
		return nil, fmt.Errorf("connect %s: %v", addr, err)
	}
	ic := &imapClient{conn: conn, reader: bufio.NewReader(conn)}
	if _, err := ic.readLine(); err != nil {
		conn.Close()
		return nil, err
	}
	return ic, nil
}

func (ic *imapClient) cmd(format string, args ...any) ([]string, error) {
	ic.tag++
	tag := fmt.Sprintf("A%04d", ic.tag)
	line := fmt.Sprintf("%s %s\r\n", tag, fmt.Sprintf(format, args...))
	if _, err := ic.conn.Write([]byte(line)); err != nil {
		return nil, err
	}
	var lines []string
	for {
		resp, err := ic.readLine()
		if err != nil {
			return lines, err
		}
		if strings.HasPrefix(resp, tag+" ") {
			if strings.HasPrefix(resp, tag+" OK") {
				return lines, nil
			}
			return lines, fmt.Errorf("IMAP error: %s", resp)
		}
		lines = append(lines, resp)
	}
}

func (ic *imapClient) readLine() (string, error) {
	line, err := ic.reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (ic *imapClient) readLiteral(size int) (string, error) {
	buf := make([]byte, size)
	_, err := io.ReadFull(ic.reader, buf)
	if err != nil {
		return "", err
	}
	ic.reader.ReadString('\n')
	return string(buf), nil
}

func (ic *imapClient) login(user, password string) error {
	_, err := ic.cmd("LOGIN %s %s", imapQuote(user), imapQuote(password))
	return err
}

func (ic *imapClient) selectFolder(folder string) error {
	_, err := ic.cmd("SELECT %s", imapQuote(folder))
	return err
}

func (ic *imapClient) searchHeader(headerName, value string) ([]int, error) {
	lines, err := ic.cmd("SEARCH HEADER %s %s", headerName, imapQuote(value))
	if err != nil {
		return nil, err
	}
	var uids []int
	for _, line := range lines {
		if strings.HasPrefix(line, "* SEARCH") {
			parts := strings.Fields(line)
			for _, p := range parts[2:] {
				if n, err := strconv.Atoi(p); err == nil {
					uids = append(uids, n)
				}
			}
		}
	}
	return uids, nil
}

type fetchedEmail struct {
	MessageID string
	From      string
	Subject   string
	Date      string
	Body      string
}

func (ic *imapClient) fetchMessages(seqNums []int) ([]fetchedEmail, error) {
	if len(seqNums) == 0 {
		return nil, nil
	}
	seqSet := intJoin(seqNums, ",")
	ic.tag++
	tag := fmt.Sprintf("A%04d", ic.tag)
	cmd := fmt.Sprintf("%s FETCH %s (BODY[HEADER.FIELDS (FROM SUBJECT DATE MESSAGE-ID)] BODY[TEXT])\r\n", tag, seqSet)
	if _, err := ic.conn.Write([]byte(cmd)); err != nil {
		return nil, err
	}

	var emails []fetchedEmail
	var current fetchedEmail
	inHeader := false
	inBody := false

	for {
		line, err := ic.reader.ReadString('\n')
		if err != nil {
			return emails, err
		}
		line = strings.TrimRight(line, "\r\n")

		if strings.HasPrefix(line, tag+" ") {
			if current.MessageID != "" || current.Body != "" {
				emails = append(emails, current)
			}
			if strings.HasPrefix(line, tag+" OK") {
				return emails, nil
			}
			return emails, fmt.Errorf("IMAP fetch error: %s", line)
		}

		if strings.HasPrefix(line, "* ") && strings.Contains(line, "FETCH") {
			if current.MessageID != "" || current.Body != "" {
				emails = append(emails, current)
			}
			current = fetchedEmail{}
			inHeader = false
			inBody = false
		}

		if strings.Contains(line, "BODY[HEADER.FIELDS") && strings.HasSuffix(line, "}") {
			sizeStr := line[strings.LastIndex(line, "{")+1 : len(line)-1]
			size, _ := strconv.Atoi(sizeStr)
			if size > 0 {
				headerData, err := ic.readLiteral(size)
				if err != nil {
					return emails, err
				}
				parseHeaders(&current, headerData)
			}
			inHeader = true
			inBody = false
			continue
		}

		if strings.Contains(line, "BODY[TEXT]") && strings.HasSuffix(line, "}") {
			sizeStr := line[strings.LastIndex(line, "{")+1 : len(line)-1]
			size, _ := strconv.Atoi(sizeStr)
			if size > 0 {
				bodyData, err := ic.readLiteral(size)
				if err != nil {
					return emails, err
				}
				current.Body = decodeBody(bodyData)
			}
			inHeader = false
			inBody = true
			continue
		}

		_ = inHeader
		_ = inBody
	}
}

func parseHeaders(email *fetchedEmail, data string) {
	lines := strings.Split(data, "\n")
	var currentHeader, currentValue string
	flush := func() {
		v := strings.TrimSpace(currentValue)
		switch strings.ToLower(currentHeader) {
		case "from":
			email.From = v
		case "subject":
			email.Subject = v
		case "date":
			email.Date = v
		case "message-id":
			email.MessageID = v
		}
	}
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			flush()
			break
		}
		if line[0] == ' ' || line[0] == '\t' {
			currentValue += " " + strings.TrimSpace(line)
			continue
		}
		if currentHeader != "" {
			flush()
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			currentHeader = strings.TrimSpace(parts[0])
			currentValue = strings.TrimSpace(parts[1])
		}
	}
	if currentHeader != "" {
		flush()
	}
}

func decodeBody(body string) string {
	body = strings.TrimSpace(body)
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(body, "\r\n", ""))
	if err == nil && len(decoded) > 0 {
		return string(decoded)
	}
	lines := strings.Split(body, "\n")
	isQP := false
	for _, l := range lines {
		if strings.HasSuffix(strings.TrimRight(l, "\r"), "=") {
			isQP = true
			break
		}
	}
	if isQP {
		return decodeQuotedPrintable(body)
	}
	return body
}

func decodeQuotedPrintable(s string) string {
	var out strings.Builder
	lines := strings.Split(s, "\n")
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		softBreak := strings.HasSuffix(line, "=")
		if softBreak {
			line = line[:len(line)-1]
		}
		for i := 0; i < len(line); i++ {
			if line[i] == '=' && i+2 < len(line) {
				hi := unhex(line[i+1])
				lo := unhex(line[i+2])
				if hi >= 0 && lo >= 0 {
					out.WriteByte(byte(hi<<4 | lo))
					i += 2
					continue
				}
			}
			out.WriteByte(line[i])
		}
		if !softBreak {
			out.WriteByte('\n')
		}
	}
	return strings.TrimSpace(out.String())
}

func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'A' && c <= 'F':
		return int(c - 'A' + 10)
	case c >= 'a' && c <= 'f':
		return int(c - 'a' + 10)
	}
	return -1
}

func (ic *imapClient) close() {
	ic.cmd("LOGOUT")
	ic.conn.Close()
}

func imapQuote(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	return "\"" + s + "\""
}

func intJoin(nums []int, sep string) string {
	s := make([]string, len(nums))
	for i, n := range nums {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, sep)
}

func imapSyncPatch(c *client, patchID string, cfg *emailConfig) error {
	threadID := cfg.ThreadID
	if threadID == "" {
		data, err := c.get("/patches/" + patchID)
		if err != nil {
			return fmt.Errorf("get patch: %v", err)
		}
		var resp map[string]any
		if json.Unmarshal(data, &resp) == nil {
			if patch, ok := resp["patch"].(map[string]any); ok {
				if tid, ok := patch["email_thread_id"].(string); ok {
					threadID = tid
				}
			}
		}
		if threadID == "" {
			return fmt.Errorf("no thread ID configured — set via --thread-id or PATCH the patch's email_thread_id")
		}
	}

	fmt.Fprintf(os.Stderr, "Connecting to %s:%d...\n", cfg.IMAPServer, cfg.IMAPPort)
	ic, err := dialIMAP(cfg.IMAPServer, cfg.IMAPPort)
	if err != nil {
		return err
	}
	defer ic.close()

	if err := ic.login(cfg.User, cfg.Password); err != nil {
		return fmt.Errorf("login failed: %v", err)
	}
	fmt.Fprintf(os.Stderr, "Logged in as %s\n", cfg.User)

	if err := ic.selectFolder(cfg.Folder); err != nil {
		return fmt.Errorf("select %s: %v", cfg.Folder, err)
	}

	cleanID := strings.Trim(threadID, "<>")

	var allSeqs []int
	for _, header := range []string{"Message-ID", "In-Reply-To", "References"} {
		seqs, err := ic.searchHeader(header, cleanID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "search %s: %v (skipping)\n", header, err)
			continue
		}
		allSeqs = append(allSeqs, seqs...)
	}

	seen := map[int]bool{}
	var unique []int
	for _, s := range allSeqs {
		if !seen[s] {
			seen[s] = true
			unique = append(unique, s)
		}
	}

	if len(unique) == 0 {
		fmt.Fprintf(os.Stderr, "No emails found for thread %s\n", threadID)
		return nil
	}
	fmt.Fprintf(os.Stderr, "Found %d email(s) in thread\n", len(unique))

	emails, err := ic.fetchMessages(unique)
	if err != nil {
		return fmt.Errorf("fetch messages: %v", err)
	}

	type syncNote struct {
		Author    string `json:"author"`
		Body      string `json:"body"`
		MessageID string `json:"message_id"`
	}
	var notes []syncNote
	for _, e := range emails {
		if e.MessageID == "" {
			continue
		}
		author := e.From
		if author == "" {
			author = "unknown"
		}
		body := strings.TrimSpace(e.Body)
		if body == "" {
			body = "(empty)"
		}
		notes = append(notes, syncNote{
			Author:    extractEmailAddr(author),
			Body:      body,
			MessageID: e.MessageID,
		})
	}

	if len(notes) == 0 {
		fmt.Fprintf(os.Stderr, "No notes to sync\n")
		return nil
	}

	result, err := c.post("/patches/"+patchID+"/sync", map[string]any{"notes": notes})
	if err != nil {
		return fmt.Errorf("sync: %v", err)
	}
	c.printResult(result)
	return nil
}

func extractEmailAddr(from string) string {
	if idx := strings.Index(from, "<"); idx >= 0 {
		end := strings.Index(from[idx:], ">")
		if end > 0 {
			return from[idx : idx+end+1]
		}
	}
	return from
}
