//go:build !windows

package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestValidateNoSymlink exercises the symlink guard added for BSOD-284.
// Real directories must pass in both modes; symlinks must be refused
// without --follow-symlinks and accepted with it; and non-existent paths
// must not be masked (deferred to procDir's os.Stat error handling).
func TestValidateNoSymlink(t *testing.T) {
	realDir := t.TempDir()

	targetDir := t.TempDir()
	linkParent := t.TempDir()
	linkPath := filepath.Join(linkParent, "link-to-target")
	if err := os.Symlink(targetDir, linkPath); err != nil {
		t.Fatalf("os.Symlink: %v", err)
	}

	// Non-existent path: stays a no-op so procDir surfaces the error.
	missingDir := filepath.Join(t.TempDir(), "does-not-exist")

	tests := []struct {
		name           string
		path           string
		followSymlinks bool
		wantErr        bool
		wantInMessage  string
	}{
		{"real dir refused-by-default", realDir, false, false, ""},
		{"real dir with opt-in", realDir, true, false, ""},
		{"symlink refused by default", linkPath, false, true, "symbolic link"},
		{"symlink with trailing slash refused", linkPath + string(os.PathSeparator), false, true, "symbolic link"},
		{"symlink allowed with --follow-symlinks", linkPath, true, false, ""},
		{"missing path returned as nil", missingDir, false, false, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateNoSymlink(tc.path, tc.followSymlinks)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateNoSymlink(%q, %v) error = %v, wantErr = %v",
					tc.path, tc.followSymlinks, err, tc.wantErr)
			}
			if tc.wantInMessage != "" && err != nil && !strings.Contains(err.Error(), tc.wantInMessage) {
				t.Fatalf("validateNoSymlink(%q, %v) error %q should contain %q",
					tc.path, tc.followSymlinks, err.Error(), tc.wantInMessage)
			}
		})
	}
}

// TestMainRejectsSymlinkPath is the integration regression test for
// BSOD-284: a --path that resolves to a symbolic link must not cause
// main() to descend into procDir. The subprocess exits
// exitProcessingError (= 1) when the guard fires; exitSuccess would mean
// the guard let the symlink through. The sentinel file behind the
// symlink must still exist after the subprocess exits, so even a total
// guard failure can only delete disposable test fixtures.
func TestMainRejectsSymlinkPath(t *testing.T) {
	if os.Getenv("BE_CRASHER_SYMLINK") == "1" {
		runCrasherSymlink(t, false)
		return
	}

	// Disposable target: a t.TempDir() containing a sentinel stale file.
	// A symlink at /tmp-style-path points at it. The guard must refuse
	// before procDir can touch the sentinel.
	targetDir := t.TempDir()
	sentinelPath := filepath.Join(targetDir, "must-survive")
	if err := os.WriteFile(sentinelPath, []byte("untouched"), 0o600); err != nil {
		t.Fatalf("seed sentinel: %v", err)
	}
	setAge(sentinelPath, 2)
	linkParent := t.TempDir()
	linkPath := filepath.Join(linkParent, "rmstale-symlink-path")
	if err := os.Symlink(targetDir, linkPath); err != nil {
		t.Fatalf("os.Symlink: %v", err)
	}

	cmd := exec.Command(testBinaryPath, "-test.run=TestMainRejectsSymlinkPath")
	cmd.Env = append(os.Environ(),
		"BE_CRASHER_SYMLINK=1",
		fmt.Sprintf("RMSTALE_TEST_PATH=%s", linkPath),
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected non-zero exit code, got nil. output: %s", out)
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != exitProcessingError {
		t.Fatalf("expected exit code %d, got %v. output: %s", exitProcessingError, err, out)
	}
	if !strings.Contains(string(out), "symbolic link") {
		t.Fatalf("expected 'symbolic link' error message, got %q (err=%v)", out, err)
	}
	if !exists(sentinelPath) {
		t.Fatalf("sentinel behind the symlink was deleted; guard did not fire in time")
	}
}

// TestMainAllowsSymlinkPathWithFlag is the positive control for BSOD-284:
// when the caller opts in with --follow-symlinks, rmstale must descend
// into the symlinked directory and remove the stale sentinel file. This
// proves the override path still works for callers who genuinely need
// the old follow-the-symlink behaviour.
func TestMainAllowsSymlinkPathWithFlag(t *testing.T) {
	if os.Getenv("BE_CRASHER_SYMLINK_ALLOW") == "1" {
		runCrasherSymlink(t, true)
		return
	}

	targetDir := t.TempDir()
	sentinelPath := filepath.Join(targetDir, "stale-sentinel")
	if err := os.WriteFile(sentinelPath, []byte("will be removed"), 0o600); err != nil {
		t.Fatalf("seed sentinel: %v", err)
	}
	setAge(sentinelPath, 2)

	linkParent := t.TempDir()
	linkPath := filepath.Join(linkParent, "rmstale-symlink-allow")
	if err := os.Symlink(targetDir, linkPath); err != nil {
		t.Fatalf("os.Symlink: %v", err)
	}

	cmd := exec.Command(testBinaryPath, "-test.run=TestMainAllowsSymlinkPathWithFlag")
	cmd.Env = append(os.Environ(),
		"BE_CRASHER_SYMLINK_ALLOW=1",
		fmt.Sprintf("RMSTALE_TEST_PATH=%s", linkPath),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("expected exit 0 with --follow-symlinks, got err=%v output=%q", err, out)
	}
	if exists(sentinelPath) {
		t.Fatalf("sentinel behind the symlink was not processed; --follow-symlinks path failed")
	}
}

func TestFollowSymlinkDoesNotBypassProtectedRoot(t *testing.T) {
	if os.Getenv("BE_CRASHER_SYMLINK_ALLOW") == "1" {
		runCrasherSymlink(t, true)
		return
	}

	targetDir := t.TempDir()
	sentinelPath := filepath.Join(targetDir, "stale-sentinel")
	if err := os.WriteFile(sentinelPath, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	setAge(sentinelPath, 2)
	linkPath := filepath.Join(t.TempDir(), "link-to-home")
	if err := os.Symlink(targetDir, linkPath); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(testBinaryPath, "-test.run=TestFollowSymlinkDoesNotBypassProtectedRoot")
	cmd.Env = append(os.Environ(), "HOME="+targetDir, "BE_CRASHER_SYMLINK_ALLOW=1", "RMSTALE_TEST_PATH="+linkPath)
	out, err := cmd.CombinedOutput()
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != exitProcessingError {
		t.Fatalf("expected protected-root rejection (exit %d), got %v: %s", exitProcessingError, err, out)
	}
	if !strings.Contains(string(out), "protected root") || !exists(sentinelPath) {
		t.Fatalf("protected target was not safely rejected: %s", out)
	}
}

func TestFollowSymlinkRejectsCanonicalProtectedRoot(t *testing.T) {
	if os.Getenv("BE_CRASHER_SYMLINK_ALLOW") == "1" {
		runCrasherSymlink(t, true)
		return
	}

	targetDir := t.TempDir()
	sentinelPath := filepath.Join(targetDir, "stale-sentinel")
	if err := os.WriteFile(sentinelPath, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	setAge(sentinelPath, 2)
	homeAlias := filepath.Join(t.TempDir(), "home-alias")
	if err := os.Symlink(targetDir, homeAlias); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(t.TempDir(), "link-to-home-alias")
	if err := os.Symlink(homeAlias, linkPath); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(testBinaryPath, "-test.run=TestFollowSymlinkRejectsCanonicalProtectedRoot")
	cmd.Env = append(os.Environ(), "HOME="+homeAlias, "BE_CRASHER_SYMLINK_ALLOW=1", "RMSTALE_TEST_PATH="+linkPath)
	out, err := cmd.CombinedOutput()
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != exitProcessingError {
		t.Fatalf("expected protected-root rejection (exit %d), got %v: %s", exitProcessingError, err, out)
	}
	if !strings.Contains(string(out), "protected root") || !exists(sentinelPath) {
		t.Fatalf("canonical protected target was not safely rejected: %s", out)
	}
}

func runCrasherSymlink(t *testing.T, follow bool) {
	path := os.Getenv("RMSTALE_TEST_PATH")
	if path == "" {
		t.Fatal("crasher requires RMSTALE_TEST_PATH")
	}

	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	os.Args = []string{"rmstale", "-a", "1", "-p", path, "-y"}
	if follow {
		os.Args = append(os.Args, "--follow-symlinks")
	}
	// skipcq: RVV-A0003 - propagate run's exit code from this test subprocess.
	os.Exit(run())
}
