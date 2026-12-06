package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runFlowCLI(t *testing.T, args ...string) {
	t.Helper()
	oldFlags, oldArgs := flag.CommandLine, os.Args
	t.Cleanup(func() { flag.CommandLine, os.Args = oldFlags, oldArgs })
	flag.CommandLine = flag.NewFlagSet("flow", flag.ContinueOnError)
	os.Args = append([]string{"flow"}, args...)
	main()
}

func TestResolveSecureKeyEnvironmentFallback(t *testing.T) {
	t.Setenv("FLOW_SECURE_KEY", "flow-key")
	t.Setenv("SECURE_KEY", "fallback-key")
	path := filepath.Join(t.TempDir(), "missing-key")
	if got := resolveSecureKeyWithFile("", path); got != "flow-key" {
		t.Fatalf("missing key file fallback = %q, want flow-key", got)
	}
	t.Setenv("FLOW_SECURE_KEY", "")
	if got := resolveSecureKey(""); got != "fallback-key" {
		t.Fatalf("fallback key = %q", got)
	}
}

func TestCLIExecuteEmptyPipelineFormats(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pipeline.xml")
	if err := os.WriteFile(path, []byte("<pipeline><flow/></pipeline>"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FLOW_SECURE_KEY", "")
	t.Setenv("SECURE_KEY", "")
	for _, format := range []string{"json", "jsonpretty", "text", "markdown", "csv", "stream"} {
		t.Run(format, func(t *testing.T) {
			output, err := os.CreateTemp(t.TempDir(), "output")
			if err != nil {
				t.Fatal(err)
			}
			oldStdout := os.Stdout
			os.Stdout = output
			t.Cleanup(func() { os.Stdout = oldStdout; output.Close() })
			runFlowCLI(t, "-file", path, "-format", format, "-vars", "count=3,enabled=true")
			if err := output.Close(); err != nil {
				t.Fatal(err)
			}
			os.Stdout = oldStdout
			data, err := os.ReadFile(output.Name())
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			if !strings.Contains(text, "Pipeline Start Time:") || !strings.Contains(text, "Pipeline End Time:") {
				t.Fatalf("missing execution timestamps in %q", text)
			}
			if format == "markdown" && !strings.Contains(text, "| Script ID | Return Code |") {
				t.Fatalf("missing markdown header in %q", text)
			}
			if format == "stream" && !strings.Contains(text, "utc_runtime,file,config,status") {
				t.Fatalf("missing stream summary in %q", text)
			}
		})
	}
}
