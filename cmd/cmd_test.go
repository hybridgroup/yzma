package cmd

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/hybridgroup/yzma/pkg/download"
	"github.com/urfave/cli/v2"
)

func runCLICommand(t *testing.T, command *cli.Command, args ...string) (string, error) {
	t.Helper()

	oldExiter := cli.OsExiter
	cli.OsExiter = func(int) {}
	defer func() {
		cli.OsExiter = oldExiter
	}()

	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() {
		os.Stdout = oldStdout
	}()

	var buf bytes.Buffer
	done := make(chan error, 1)
	go func() {
		_, copyErr := io.Copy(&buf, r)
		done <- copyErr
	}()

	app := &cli.App{
		Name:     "yzma",
		Commands: []*cli.Command{command},
	}
	runErr := app.Run(append([]string{"yzma", command.Name}, args...))

	_ = w.Close()
	if copyErr := <-done; copyErr != nil {
		t.Fatal(copyErr)
	}
	_ = r.Close()

	return buf.String(), runErr
}

func writeSyntheticInstall(t *testing.T, libPath, fileBody string) {
	t.Helper()

	const tag = "b10785"
	const fileName = "libllama.so"
	const assetURL = "https://github.com/ggml-org/llama.cpp/releases/download/b10785/llama-b10785-bin-ubuntu-x64.tar.gz"

	if err := os.WriteFile(filepath.Join(libPath, fileName), []byte(fileBody), 0644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(fileBody))
	fileDigest := hex.EncodeToString(sum[:])

	manifestDoc := map[string]any{
		"version":      1,
		"tag":          tag,
		"upstream_tag": tag,
		"sources": map[string]any{
			"ggml-org/llama.cpp": map[string]any{
				"tag": tag,
				"assets": map[string]any{
					"llama-b10785-bin-ubuntu-x64.tar.gz": map[string]any{
						"sha256": "aaaa",
						"files": map[string]string{
							fileName: fileDigest,
						},
					},
				},
			},
		},
	}
	manifestBytes, err := json.Marshal(manifestDoc)
	if err != nil {
		t.Fatal(err)
	}
	manifestSum := sha256.Sum256(manifestBytes)

	record := download.InstallRecord{
		Tag:            tag,
		Arch:           "amd64",
		OS:             "linux",
		Processor:      "cpu",
		ManifestSHA256: hex.EncodeToString(manifestSum[:]),
		Assets:         []download.Asset{{URL: assetURL, SHA256: "aaaa"}},
	}
	if err := download.WriteInstallRecord(libPath, record); err != nil {
		t.Fatal(err)
	}
	if err := download.WriteInstallManifest(libPath, manifestBytes); err != nil {
		t.Fatal(err)
	}
}

func TestInstallCmdValidation(t *testing.T) {
	t.Setenv("YZMA_LIB", "")

	if _, err := runCLICommand(t, InstallCmd); err == nil {
		t.Fatal("expected error when lib flag and YZMA_LIB are missing")
	}

	existingDir := t.TempDir()
	libFile := filepath.Join(existingDir, download.LibraryName("linux"))
	if err := os.WriteFile(libFile, []byte("present"), 0644); err != nil {
		t.Fatal(err)
	}
	out, err := runCLICommand(t, InstallCmd, "--lib", existingDir, "--os", "linux")
	if err != nil {
		t.Fatalf("unexpected error for existing install: %v", err)
	}
	if !bytes.Contains([]byte(out), []byte("llama.cpp already installed")) {
		t.Fatalf("unexpected output for existing install: %q", out)
	}

	upgradeDir := t.TempDir()
	if _, err := runCLICommand(t, InstallCmd, "--lib", upgradeDir, "--upgrade", "--version", "b10785@not-a-digest"); !errors.Is(err, download.ErrInvalidDigest) {
		t.Fatalf("expected ErrInvalidDigest, got %v", err)
	}

	if _, err := runCLICommand(t, InstallCmd, "--lib", upgradeDir, "--upgrade", "--os", "wasm", "--verify", "bogus"); err == nil || !strings.Contains(err.Error(), "unknown verify policy") {
		t.Fatalf("expected unknown verify policy error, got %v", err)
	}
}

func TestVerifyCmdJSONStrictAndFailures(t *testing.T) {
	t.Setenv("YZMA_LIB", "")

	if _, err := runCLICommand(t, VerifyCmd); err == nil {
		t.Fatal("expected error when lib flag and YZMA_LIB are missing")
	}

	emptyDir := t.TempDir()
	if _, err := runCLICommand(t, VerifyCmd, "--lib", emptyDir); !errors.Is(err, download.ErrNoInstallRecord) {
		t.Fatalf("expected ErrNoInstallRecord, got %v", err)
	}

	libDir := t.TempDir()
	writeSyntheticInstall(t, libDir, "the library")

	out, err := runCLICommand(t, VerifyCmd, "--lib", libDir, "--json")
	if err != nil {
		t.Fatalf("expected clean verify to succeed, got %v", err)
	}
	var report struct {
		Tag        string `json:"tag"`
		LibPath    string `json:"lib_path"`
		Verified   int    `json:"verified"`
		Changed    int    `json:"changed"`
		Missing    int    `json:"missing"`
		Unexpected int    `json:"unexpected"`
		Files      []struct {
			Name  string `json:"name"`
			State string `json:"state"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("failed to parse JSON report %q: %v", out, err)
	}
	if report.Verified != 1 || report.Changed != 0 || report.Missing != 0 || len(report.Files) != 1 || report.Files[0].State != "verified" {
		t.Fatalf("unexpected verify report: %+v", report)
	}

	if err := os.WriteFile(filepath.Join(libDir, "extra.txt"), []byte("extra"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLICommand(t, VerifyCmd, "--lib", libDir); err != nil {
		t.Fatalf("unexpected failure with extra file when not strict: %v", err)
	}
	if _, err := runCLICommand(t, VerifyCmd, "--lib", libDir, "--strict"); err == nil {
		t.Fatal("expected non-zero exit with --strict and unexpected file")
	} else if exitErr, ok := err.(cli.ExitCoder); !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("expected exit code 1, got %T (%v)", err, err)
	}

	if err := os.WriteFile(filepath.Join(libDir, "libllama.so"), []byte("corrupted"), 0644); err != nil {
		t.Fatal(err)
	}
	textOut, err := runCLICommand(t, VerifyCmd, "--lib", libDir)
	if err == nil {
		t.Fatal("expected non-zero exit for changed library file")
	}
	if exitErr, ok := err.(cli.ExitCoder); !ok || exitErr.ExitCode() != 1 {
		t.Fatalf("expected exit code 1, got %T (%v)", err, err)
	}
	if !regexp.MustCompile(`changed\s+libllama\.so`).MatchString(textOut) {
		t.Fatalf("expected changed file line in output, got %q", textOut)
	}
}

func TestSystemCmdMissingLib(t *testing.T) {
	t.Setenv("YZMA_LIB", "")

	if _, err := runCLICommand(t, SystemCmd); err == nil {
		t.Fatal("expected error when lib flag and YZMA_LIB are missing")
	}
}
