package media

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var mediaTestHelperExe string

func TestMain(m *testing.M) {
	helperExe, cleanup, err := buildMediaTestHelper()
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper de test media:", err)
		os.Exit(1)
	}
	mediaTestHelperExe = helperExe
	code := m.Run()
	cleanup()
	os.Exit(code)
}

func testHelperExe(t *testing.T) string {
	t.Helper()
	if mediaTestHelperExe == "" {
		t.Fatal("helper de test media non construit")
	}
	return mediaTestHelperExe
}

// buildMediaTestHelper compile une fois la petite commande stdlib utilisee
// comme faux ffmpeg/relai-audio. Sans instrumentation race ni runtime Pion,
// son demarrage est environ 20 a 50 fois plus rapide que celui du binaire de
// test lui-meme, surtout sous -race.
func buildMediaTestHelper() (string, func(), error) {
	dir, err := os.MkdirTemp("", "relai-media-helper-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	exe := filepath.Join(dir, "media-test-helper.exe")
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		cleanup()
		return "", nil, err
	}
	cmd := exec.Command("go", "build", "-o", exe, "./internal/testhelper/media") //nolint:gosec // commande de test locale avec arguments maitrises
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("go build helper media: %w\n%s", err, out)
	}
	return exe, cleanup, nil
}
