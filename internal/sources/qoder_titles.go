package sources

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/vshulcz/deja-vu/internal/model"
)

// Qoder's desktop app keeps the session names a reader chose or the app
// generated in chat_sessions of its own SQLite database, separate from the
// JSONL transcripts under ~/.qoder/projects. The transcripts carry no title,
// so without this a Qoder session was named after its first line instead of
// the name shown in the app.
var qoderTitleApps = []string{"com.qodercn.app.stable", "com.qoder.app.stable"}

const qoderTitlesQuery = `select json_object('id',session_id,'title',title) from chat_sessions where title is not null and title <> ''`

type qoderTitleSnapshot struct {
	stamp  string
	titles map[string]string
}

var qoderTitlesMemo struct {
	sync.Mutex
	snap qoderTitleSnapshot
}

func qoderTitleDBs() []string {
	if p := strings.TrimSpace(os.Getenv("DEJA_QODER_DB")); p != "" {
		if qoderDBExists(p) {
			return []string{p}
		}
		return nil
	}
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return nil
	}
	var out []string
	for _, app := range qoderTitleApps {
		p := filepath.Join(base, app, "main.sqlite")
		if qoderDBExists(p) {
			out = append(out, p)
		}
	}
	return out
}

func qoderDBExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir() && fi.Size() > 0
}

func qoderTitleStamp(dbs []string) string {
	var b strings.Builder
	for _, db := range dbs {
		fi, err := os.Stat(db)
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "%s\x00%d\x00%d\n", db, fi.ModTime().UnixNano(), fi.Size())
	}
	return b.String()
}

// qoderSessionTitles returns session id -> app title, cached by the databases'
// paths and mtimes so parsing one transcript per session does not spawn
// sqlite3 once per file.
func qoderSessionTitles() map[string]string {
	dbs := qoderTitleDBs()
	stamp := qoderTitleStamp(dbs)
	qoderTitlesMemo.Lock()
	defer qoderTitlesMemo.Unlock()
	if qoderTitlesMemo.snap.stamp == stamp && (stamp != "" || qoderTitlesMemo.snap.titles != nil) {
		return qoderTitlesMemo.snap.titles
	}
	titles := map[string]string{}
	for _, db := range dbs {
		for id, title := range qoderReadTitles(db) {
			if _, exists := titles[id]; !exists {
				titles[id] = title
			}
		}
	}
	qoderTitlesMemo.snap = qoderTitleSnapshot{stamp: stamp, titles: titles}
	return titles
}

func qoderReadTitles(db string) map[string]string {
	out, err := sqliteOutput(db, qoderTitlesQuery)
	if err != nil || len(out) == 0 {
		return nil
	}
	rows, err := sqliteObjects[struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}](out)
	if err != nil {
		return nil
	}
	titles := make(map[string]string, len(rows))
	for _, r := range rows {
		id := strings.TrimSpace(r.ID)
		title := strings.TrimSpace(r.Title)
		if id == "" || title == "" {
			continue
		}
		titles[id] = title
	}
	return titles
}

func applyQoderTitles(sessions []model.Session) {
	if len(sessions) == 0 {
		return
	}
	titles := qoderSessionTitles()
	if len(titles) == 0 {
		return
	}
	for i := range sessions {
		// The desktop app database carries the name shown in the app and wins
		// over an ai-title or custom-title record inside the transcript.
		if title := titles[sessions[i].ID]; title != "" {
			sessions[i].Title = title
		}
	}
}
