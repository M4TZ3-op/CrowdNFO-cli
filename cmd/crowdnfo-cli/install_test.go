package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInstallScriptSelfTest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh requires a Linux/POSIX bash environment")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not available")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(bash, script, "--self-test").CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh --self-test failed: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "self-test: ok") {
		t.Fatalf("install.sh self-test did not report success:\n%s", output)
	}
}
