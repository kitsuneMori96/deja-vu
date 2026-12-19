package sources

import (
	"os"
	"path/filepath"
	"testing"
)

func writeQoderTitleTranscript(t *testing.T, root, sessionID string) string {
	t.Helper()
	project := filepath.Join(root, "projects", "-workspace-app")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(project, sessionID+".jsonl")
	line := `{"type":"user","sessionId":"` + sessionID + `","cwd":"/workspace/app","timestamp":"2026-01-02T03:04:05Z","uuid":"m1","isSidechain":false,"message":{"role":"user","content":[{"type":"text","text":"first line"}]}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseQoderFileUsesAppDatabaseTitle(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("DEJA_QODER_ROOT", filepath.Join(root, "qoder"))
	db := filepath.Join(root, "main.sqlite")
	t.Setenv("DEJA_QODER_DB", db)
	execSQLite(t, db, `CREATE TABLE chat_sessions (session_id TEXT PRIMARY KEY, title TEXT NOT NULL);
INSERT INTO chat_sessions (session_id, title) VALUES ('qo-titled', '琉璃汉化'), ('qo-blank', '   ');`)

	titled := writeQoderTitleTranscript(t, filepath.Join(root, "qoder"), "qo-titled")
	untitled := writeQoderTitleTranscript(t, filepath.Join(root, "qoder"), "qo-untitled")

	ss, err := ParseQoderFile(titled)
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 1 || ss[0].Title != "琉璃汉化" {
		t.Fatalf("titled session = %#v, want title 琉璃汉化", ss)
	}
	got, err := ParseQoderFile(untitled)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "" {
		t.Fatalf("untitled session = %#v, want no title", got)
	}

	all := LoadQoder()
	byID := sessionByID(all)
	if byID["qo-titled"].Title != "琉璃汉化" {
		t.Fatalf("LoadQoder title = %q, want 琉璃汉化", byID["qo-titled"].Title)
	}

	execSQLite(t, db, `UPDATE chat_sessions SET title = '接手翻译工作' WHERE session_id = 'qo-titled';`)
	ss, err = ParseQoderFile(titled)
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 1 || ss[0].Title != "接手翻译工作" {
		t.Fatalf("renamed session title = %q, want 接手翻译工作", ss[0].Title)
	}
}

func TestQoderTitlesAbsentDatabaseIsHarmless(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("DEJA_QODER_ROOT", filepath.Join(root, "qoder"))
	t.Setenv("DEJA_QODER_DB", filepath.Join(root, "missing.sqlite"))
	path := writeQoderTitleTranscript(t, filepath.Join(root, "qoder"), "qo-no-db")
	ss, err := ParseQoderFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 1 || ss[0].Title != "" {
		t.Fatalf("session without a title database = %#v", ss)
	}
	if _, err := os.Stat(filepath.Join(root, "missing.sqlite")); !os.IsNotExist(err) {
		t.Fatalf("title lookup created the missing database: %v", err)
	}
}
