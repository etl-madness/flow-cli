package main

import (
	"bytes"
	"flag"
	"os"
	"strings"
	"testing"
)

func captureCryptoStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stdout
	os.Stdout = w
	t.Cleanup(func() {
		os.Stdout = prev
	})

	fn()
	_ = w.Close()
	os.Stdout = prev

	var buf bytes.Buffer
	if _, err := buf.ReadFrom(r); err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	return buf.String()
}

func TestCryptoCLIHelpVariants(t *testing.T) {
	variants := [][]string{
		{"-h"},
		{"-help"},
		{"--help"},
		{"-?"},
		{"-action", "help"},
		{"help"},
		{"/?"},
	}

	expectedSections := []string{
		"Usage:",
		"Actions (-action):",
		"General & I/O Options:",
		"Symmetric Encryption & Decryption Options:",
		"Digital Signing Options (-action sign):",
		"Signature Verification Options (-action verify):",
		"Keypair & Certificate Generation Options (-action gen-keypair):",
		"Environment Variables & Key Precedence:",
		"Examples:",
		"-key-file",
		"-private-key",
		"-public-key",
		"FLOW_SECURE_KEY",
	}

	for _, args := range variants {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			out := captureCryptoStdout(t, func() {
				runCryptoCLI(t, args...)
			})
			for _, want := range expectedSections {
				if !strings.Contains(out, want) {
					t.Errorf("help output for %v missing %q:\n%s", args, want, out)
				}
			}
		})
	}
}

func TestCryptoCLIVersionAndInvalidFlagUsage(t *testing.T) {
	for _, flagArg := range []string{"-version", "-v"} {
		out := captureCryptoStdout(t, func() {
			runCryptoCLI(t, flagArg)
		})
		if !strings.Contains(out, currentProductMetadata.Title) || !strings.Contains(out, currentProductMetadata.Version) {
			t.Fatalf("unexpected version output for %s: %q", flagArg, out)
		}
	}

	// Verify flag.Usage invokes structured printUsage on unknown flag when ContinueOnError is used
	oldFlags, oldArgs := flag.CommandLine, os.Args
	t.Cleanup(func() { flag.CommandLine, os.Args = oldFlags, oldArgs })

	var errBuf bytes.Buffer
	fs := flag.NewFlagSet("crypto-tool", flag.ContinueOnError)
	fs.SetOutput(&errBuf)
	flag.CommandLine = fs
	os.Args = []string{"crypto-tool", "-definitely-not-a-valid-flag"}

	main()

	if !strings.Contains(errBuf.String(), "Usage:") || !strings.Contains(errBuf.String(), "Actions (-action):") {
		t.Fatalf("expected structured usage output on invalid flag, got:\n%s", errBuf.String())
	}
}
