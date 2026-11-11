package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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

func imapSyncPatch(c *client, patchID string, cfg *emailConfig) error {
	data, err := c.post("/patches/"+patchID+"/sync", map[string]any{
		"imap_server": cfg.IMAPServer,
		"imap_port":   cfg.IMAPPort,
		"user":        cfg.User,
		"password":    cfg.Password,
		"folder":      cfg.Folder,
		"thread_id":   cfg.ThreadID,
	})
	if err != nil {
		return err
	}
	c.printResult(data)
	return nil
}
