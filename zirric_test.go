package hangapi_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"

	"code.knabel.dev/zirric-lang/zirric/pkg/orchestra"
	"github.com/go-git/go-billy/v5/memfs"
	"github.com/go-git/go-billy/v5/osfs"
)

// runZirricTests is set in the subprocess TestZirricTests starts.
const runZirricTests = "HANG_RUN_ZIRRIC_TESTS"

func TestMain(m *testing.M) {
	if os.Getenv(runZirricTests) == "1" {
		// As `zirric test`, with the Zirric hang is built with: the test
		// runner exits on its own when a test fails.
		wd, err := os.Getwd()
		if err == nil {
			var o *orchestra.Orchestra
			o, err = orchestra.New(orchestra.Config{ProjectFS: osfs.New(wd), RegistryFS: memfs.New(), PackageName: "hang"})
			if err == nil {
				err = o.RunSource(context.Background(), "test.zirr", orchestra.DefaultTestProgram)
			}
		}
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// The API's Zirric tests (_t) pass with the Zirric hang runs configs
// with, which a `zirric` installed on the machine may not be.
func TestZirricTests(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), runZirricTests+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the Zirric tests fail: %v\n%s", err, out)
	}
}
