package debuglog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitAndWriteLogs(t *testing.T) {
	dir := t.TempDir()
	sess, err := Init(dir, "testapp")
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer sess.Close()

	Info("boot", "hello %d", 42)
	Debug("scan", "detail %s", "abc")
	Locate("region 0x1000 size 0x2000")
	HTTP("GET /events from 127.0.0.1")
	Snapshot("poll", map[string]any{"round": 3, "ok": true})

	sess.Close()

	checkContains := func(name, substr string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !strings.Contains(string(b), substr) {
			t.Errorf("%s missing %q; got:\n%s", name, substr, string(b))
		}
	}

	checkContains("latest.log", "[INFO] [boot] hello 42")
	checkContains("latest.log", "[DEBUG] [scan] detail abc")
	checkContains("latest-locate.log", "region 0x1000 size 0x2000")
	checkContains("latest-http.log", "GET /events from 127.0.0.1")
	checkContains("latest-snapshots.jsonl", `"round":3`)
}

func TestHexDump(t *testing.T) {
	dump := HexDump(0x1000, []byte("Wizard101!\x00\x01\x02\x03\x04\x05"))
	if !strings.Contains(dump, "0x000000001000 (+0x000):") || !strings.Contains(dump, "|Wizard101!......|") {
		t.Fatalf("unexpected hexdump:\n%s", dump)
	}
}
