package config

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-git/go-billy/v5/memfs"
	"github.com/zirric-lang/zirric/pkg/hostfs"
	"github.com/zirric-lang/zirric/pkg/orchestra"

	"github.com/hang-editor/hang/internal/lsp"
)

// zirricTestsIn is set in the subprocess that runs a project's Zirric
// tests, as `zirric test` does, since the test runner exits when done.
const zirricTestsIn = "HANG_CONFIG_ZIRRIC_TESTS_IN"

func TestMain(m *testing.M) {
	if dir := os.Getenv(zirricTestsIn); dir != "" {
		o, err := orchestra.New(orchestra.Config{ProjectFS: hostfs.New(dir), RegistryFS: memfs.New(), PackageName: "user.config"})
		if err == nil {
			err = o.RunSource(context.Background(), "test.zirr", orchestra.DefaultTestProgram)
		}
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// A config made with InitLocal loads in hang, and Zirric's tools find the
// hang API it lists in the folder WriteAPI wrote, without fetching it.
func TestALocalConfigFindsTheAPIOnDisk(t *testing.T) {
	root := t.TempDir()
	api, dir := filepath.Join(root, "api"), filepath.Join(root, "config")
	if err := WriteAPI(api); err != nil {
		t.Fatal(err)
	}
	if err := InitLocal(dir, api); err != nil {
		t.Fatal(err)
	}
	if err := InitLocal(dir, api); err == nil {
		t.Error("InitLocal should not overwrite a config")
	}
	cavefile, _ := os.ReadFile(filepath.Join(dir, "Cavefile"))
	if want := `@cave.Git("file://` + filepath.ToSlash(api) + `")`; !strings.Contains(string(cavefile), want) || strings.Contains(string(cavefile), "@cave.Version") {
		t.Errorf("the Cavefile lists the API as %s only:\n%s", want, cavefile)
	}

	h, cfg, err := Load(dir, Options{RegistryFS: memfs.New(), Servers: lsp.Defaults()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	if cfg.Options["scrolloff"] != "3" {
		t.Errorf("the starter config's options: %+v", cfg.Options)
	}

	test := `mod user.config._t

import tests
import tests.assert
import hang
import user.config

// Compiling it is the point: the config and the API it imports.
@tests.Test()
fn testTheConfigRuns() -> Result {
	const configure = config.configure
	return assert.equal(hang.normal, hang.normal)
}
`
	if err := os.MkdirAll(filepath.Join(dir, "_t"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "_t", "config_t.zirr"), []byte(test), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), zirricTestsIn+"="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "ok 1 user.config._t.testTheConfigRuns") {
		t.Fatalf("Zirric's tests of the config: %v\n%s", err, out)
	}
}
