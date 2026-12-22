package main

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		args    []string
		name    string
		arg     string
		data    string
		debug   bool
		wantErr bool
	}{
		{args: nil},
		{args: []string{"serve"}, name: "serve"},
		{args: []string{"--data", "d", "--debug", "run"}, name: "run", data: "d", debug: true},
		{args: []string{"run", "--debug"}, name: "run", debug: true},
		{args: []string{"export", "out.yaml"}, name: "export", arg: "out.yaml"},
		{args: []string{"import"}, name: "import"},
		{args: []string{"version"}, name: "version"},
		{args: []string{"bogus"}, wantErr: true},
		{args: []string{"run", "extra"}, wantErr: true},
		{args: []string{"export", "a", "b"}, wantErr: true},
		{args: []string{"--nope"}, wantErr: true},
	}
	for _, c := range cases {
		got, err := parse(c.args, io.Discard)
		if c.wantErr {
			if err == nil {
				t.Errorf("%v: want error", c.args)
			}
			continue
		}
		if err != nil {
			t.Errorf("%v: %v", c.args, err)
			continue
		}
		if got.name != c.name || got.arg != c.arg || got.opts.DataDir != c.data || got.opts.Debug != c.debug || got.opts.Version != version {
			t.Errorf("%v: got %+v", c.args, got)
		}
	}
	if _, err := parse([]string{"bogus"}, io.Discard); !errors.Is(err, errUsage) {
		t.Errorf("unknown command must be a usage error, got %v", err)
	}
}

func TestRunCommands(t *testing.T) {
	data := t.TempDir()
	call := func(stdin string, args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := run(append([]string{"--data", data}, args...), strings.NewReader(stdin), &out, &errOut)
		return code, out.String(), errOut.String()
	}
	if code, out, _ := call("", "version"); code != 0 || !strings.Contains(out, version) {
		t.Errorf("version: %d %q", code, out)
	}
	if code, _, errOut := call("", "bogus"); code != 2 || !strings.Contains(errOut, "Usage:") {
		t.Errorf("bogus: %d %q", code, errOut)
	}
	if code, _, errOut := call("", "open"); code != 1 || !strings.Contains(errOut, "not running") {
		t.Errorf("open: %d %q", code, errOut)
	}
	code, yaml, errOut := call("", "export")
	if code != 0 || yaml == "" {
		t.Fatalf("export: %d %q", code, errOut)
	}
	if code, _, errOut := call(yaml, "import"); code != 0 {
		t.Fatalf("import stdin: %d %q", code, errOut)
	}
	file := filepath.Join(t.TempDir(), "out.yaml")
	if code, _, errOut := call("", "export", file); code != 0 {
		t.Fatalf("export file: %d %q", code, errOut)
	}
	if code, _, errOut := call("", "import", file); code != 0 {
		t.Fatalf("import file: %d %q", code, errOut)
	}
}
