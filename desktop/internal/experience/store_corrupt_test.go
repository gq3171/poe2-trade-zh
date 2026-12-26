package experience

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadBacksUpCorruptedJSON(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)
	p := st.PathFor("Conquerors of Wraeclast")
	corruptPayload := []byte("{broken json!!!")
	if err := os.WriteFile(p, corruptPayload, 0o600); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}

	exp, err := st.Load("Conquerors of Wraeclast")
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if exp == nil || len(exp.MarketLessons) != 0 {
		t.Fatalf("expected fresh empty experience, got %+v", exp)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	foundBackup := false
	for _, e := range entries {
		if strings.Contains(e.Name(), ".corrupt-") && strings.HasSuffix(e.Name(), ".json") {
			data, _ := os.ReadFile(filepath.Join(dir, e.Name()))
			if string(data) == string(corruptPayload) {
				foundBackup = true
			}
		}
	}
	if !foundBackup {
		t.Fatalf("expected timestamped .corrupt-*.json backup preserving original bytes, entries=%v", entries)
	}
}
