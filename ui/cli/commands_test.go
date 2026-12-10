// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
)

// TestRotateKeyCmd_HelpText verifies rotate-key command help text is present
func TestRotateKeyCmd_HelpText(t *testing.T) {
	cmd := newTestApp(t)
	rotateCmd := findSubcommand(cmd, "rotate-key")
	if rotateCmd == nil {
		t.Fatalf("rotate-key command not found")
		return
	}

	if rotateCmd.Usage == "" {
		t.Fatalf("rotate-key command missing short help")
	}
	if rotateCmd.Description == "" {
		t.Fatalf("rotate-key command missing long help")
	}
	if !strings.Contains(rotateCmd.Description, "key") {
		t.Fatalf("rotate-key help should mention key, got: %s", rotateCmd.Description)
	}
}

// TestAuditCmd_HelpText verifies audit command help text is present
func TestAuditCmd_HelpText(t *testing.T) {
	cmd := newTestApp(t)
	auditCmd := findSubcommand(cmd, "audit")
	if auditCmd == nil {
		t.Fatalf("audit command not found")
		return
	}

	if auditCmd.Usage == "" {
		t.Fatalf("audit command missing short help")
	}
	if !strings.Contains(auditCmd.Description, "drift") {
		t.Fatalf("audit help should mention drift, got: %s", auditCmd.Description)
	}
}

// TestDeployCmd_HelpText verifies deploy command help text is present
func TestDeployCmd_HelpText(t *testing.T) {
	cmd := newTestApp(t)
	deployCmd := findSubcommand(cmd, "deploy")
	if deployCmd == nil {
		t.Fatalf("deploy command not found")
		return
	}

	if deployCmd.Usage == "" {
		t.Fatalf("deploy command missing short help")
	}
	if !strings.Contains(deployCmd.Description, "authorized_keys") {
		t.Fatalf("deploy help should mention authorized_keys, got: %s", deployCmd.Description)
	}
}

// TestImportCmd_HelpText verifies import command help text is present
func TestImportCmd_HelpText(t *testing.T) {
	cmd := newTestApp(t)
	importCmd := findSubcommand(cmd, "import")
	if importCmd == nil {
		t.Fatalf("import command not found")
		return
	}

	if importCmd.Usage == "" {
		t.Fatalf("import command missing short help")
	}
	if !strings.Contains(importCmd.Description, "import") || !strings.Contains(importCmd.Description, "keys") {
		t.Fatalf("import help should mention importing keys, got: %s", importCmd.Description)
	}
}

// TestBackupCmd_HelpText verifies backup command help text is present
func TestBackupCmd_HelpText(t *testing.T) {
	cmd := newTestApp(t)
	backupCmd := findSubcommand(cmd, "backup")
	if backupCmd == nil {
		t.Fatalf("backup command not found")
		return
	}

	if backupCmd.Usage == "" {
		t.Fatalf("backup command missing short help")
	}
	if !strings.Contains(backupCmd.Description, "backup") || !strings.Contains(backupCmd.Description, "database") {
		t.Fatalf("backup help should mention database backup, got: %s", backupCmd.Description)
	}
}

// TestRestoreCmd_HelpText verifies restore command help text is present
func TestRestoreCmd_HelpText(t *testing.T) {
	cmd := newTestApp(t)
	restoreCmd := findSubcommand(cmd, "restore")
	if restoreCmd == nil {
		t.Fatalf("restore command not found")
		return
	}

	if restoreCmd.Usage == "" {
		t.Fatalf("restore command missing short help")
	}
	if !strings.Contains(restoreCmd.Description, "restore") {
		t.Fatalf("restore help should mention restore, got: %s", restoreCmd.Description)
	}
}

// TestDecommissionCmd_HelpText verifies decommission command help text is present
func TestDecommissionCmd_HelpText(t *testing.T) {
	cmd := newTestApp(t)
	decommCmd := findSubcommand(cmd, "decommission")
	if decommCmd == nil {
		t.Fatalf("decommission command not found")
		return
	}

	if decommCmd.Usage == "" {
		t.Fatalf("decommission command missing short help")
	}
	if !strings.Contains(decommCmd.Description, "SSH access") {
		t.Fatalf("decommission help should mention SSH access, got: %s", decommCmd.Description)
	}
}

// TestMigrateCmd_HelpText verifies migrate command help text is present
func TestMigrateCmd_HelpText(t *testing.T) {
	cmd := newTestApp(t)
	migrateCmd := findSubcommand(cmd, "migrate")
	if migrateCmd == nil {
		t.Fatalf("migrate command not found")
		return
	}

	if migrateCmd.Usage == "" {
		t.Fatalf("migrate command missing short help")
	}
	if !strings.Contains(migrateCmd.Description, "migrate") {
		t.Fatalf("migrate help should mention migrate, got: %s", migrateCmd.Description)
	}
}

// TestExportSSHConfigCmd_HelpText verifies export-ssh-client-config command help text is present
func TestExportSSHConfigCmd_HelpText(t *testing.T) {
	cmd := newTestApp(t)
	exportCmd := findSubcommand(cmd, "export-ssh-client-config")
	if exportCmd == nil {
		t.Fatalf("export-ssh-client-config command not found")
		return
	}

	if exportCmd.Usage == "" {
		t.Fatalf("export-ssh-client-config command missing short help")
	}
	if !strings.Contains(exportCmd.Description, "SSH") || !strings.Contains(exportCmd.Description, "config") {
		t.Fatalf("export-ssh-client-config help should mention SSH config, got: %s", exportCmd.Description)
	}
}

// TestDebugCmd_HelpText verifies debug command help text is present
func TestDebugCmd_HelpText(t *testing.T) {
	cmd := newTestApp(t)
	debugCmd := findSubcommand(cmd, "debug")
	if debugCmd == nil {
		t.Fatalf("debug command not found")
		return
	}

	if debugCmd.Usage == "" {
		t.Fatalf("debug command missing short help")
	}
	if !strings.Contains(debugCmd.Usage, "debug") || !strings.Contains(debugCmd.Usage, "config") {
		t.Fatalf("debug help should mention debug/config, got: %s", debugCmd.Usage)
	}
}

// TestTransferCmd_HelpText verifies transfer command help text is present
func TestTransferCmd_HelpText(t *testing.T) {
	cmd := newTestApp(t)
	transferCmd := findSubcommand(cmd, "transfer")
	if transferCmd == nil {
		t.Fatalf("transfer command not found")
		return
	}

	if transferCmd.Usage == "" {
		t.Fatalf("transfer command missing short help")
	}
	if !strings.Contains(transferCmd.Description, "transfer") {
		t.Fatalf("transfer help should mention transfer, got: %s", transferCmd.Description)
	}
}

// TestRestoreCmd_FullFlag verifies restore command has --full flag
func TestRestoreCmd_FullFlag(t *testing.T) {
	cmd := newTestApp(t)
	restoreCmd := findSubcommand(cmd, "restore")
	if restoreCmd == nil {
		t.Fatalf("restore command not found")
		return
	}

	if !hasFlag(restoreCmd, "full") {
		t.Fatalf("restore command should have --full flag")
	}
}

// TestRootCmd_Flags verifies the root flags and the defaults of the settings
func TestRootCmd_Flags(t *testing.T) {
	cmd := newTestApp(t)
	if !hasFlag(cmd, "verbose", "v", "config", "referrer", "language", "database.type", "database.dsn") {
		t.Fatalf("root command lacks flags: %v", cmd.Flags)
	}
	for name, want := range map[string]string{"language": "en", "database.type": "sqlite", "database.dsn": "./keymaster.db"} {
		i := slices.IndexFunc(cmd.Flags, func(f cli.Flag) bool { return f.Names()[0] == name })
		if got := cmd.Flags[i].(*cli.StringFlag).Value; got != want {
			t.Errorf("--%s defaults to %q, want %q", name, got, want)
		}
	}
}

func TestStartupDoesNotOpenDatabase(t *testing.T) {
	for _, path := range [][]string{{"debug"}, {"version"}, {"config", "show"}, {"config", "path"}} {
		t.Run(strings.Join(path, " "), func(t *testing.T) {
			dbPath := filepath.Join(t.TempDir(), "test.db")
			t.Setenv("KEYMASTER_DATABASE_DSN", dbPath)
			if out, err := run(t, newTestApp(t), "", path...); err != nil {
				t.Fatalf("%v: %v\n%s", path, err, out)
			}
			if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
				t.Fatalf("expected no database at %s, stat err: %v", dbPath, err)
			}
		})
	}
}

// TestResolveBuildVersion_ExplicitValues verifies version resolution with explicit values
func TestResolveBuildVersion_ExplicitValues(t *testing.T) {
	// Test with explicit version set
	oldV := version
	oldC := gitCommit
	oldD := buildDate
	version = "v1.2.3"
	gitCommit = "abc123"
	buildDate = "2026-01-01T00:00:00Z"
	defer func() {
		version = oldV
		gitCommit = oldC
		buildDate = oldD
	}()

	v, c, d := resolveBuildVersion(nil)
	if v != "v1.2.3" {
		t.Fatalf("expected version v1.2.3, got %s", v)
	}
	if c != "abc123" {
		t.Fatalf("expected commit abc123, got %s", c)
	}
	if d != "2026-01-01T00:00:00Z" {
		t.Fatalf("expected buildDate 2026-01-01T00:00:00Z, got %s", d)
	}
}

// TestResolveBuildVersion_DevFallback verifies fallback to "dev" values
func TestResolveBuildVersion_DevFallback(t *testing.T) {
	oldV := version
	oldC := gitCommit
	oldD := buildDate
	version = "dev"
	gitCommit = "dev"
	buildDate = ""
	defer func() {
		version = oldV
		gitCommit = oldC
		buildDate = oldD
	}()

	v, c, d := resolveBuildVersion(nil)
	if v != "dev" {
		t.Fatalf("expected version dev, got %s", v)
	}
	if c != "dev" {
		t.Fatalf("expected commit dev, got %s", c)
	}
	if d != "" {
		t.Fatalf("expected empty buildDate, got %s", d)
	}
}

// TestVersionCmd_Output verifies version command produces output
func TestVersionCmd_Output(t *testing.T) {
	oldV, oldC, oldD := version, gitCommit, buildDate
	t.Cleanup(func() { version, gitCommit, buildDate = oldV, oldC, oldD })
	version, gitCommit, buildDate = "v2.0.0", "deadbeef", "2026-02-01T12:00:00Z"

	for _, args := range [][]string{{"version"}, {"-V"}, {"--version"}} {
		out, err := run(t, newTestApp(t), "", args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		for _, want := range []string{"v2.0.0", "deadbeef", "2026-02-01"} {
			if !strings.Contains(out, want) {
				t.Fatalf("%v: output lacks %q: %s", args, want, out)
			}
		}
	}
}
