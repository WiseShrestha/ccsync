package tw

import (
	"ccsync_backend/models"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// installFakeTask puts a fake `task` executable first on PATH. It logs every
// invocation's arguments to a file and, for `export`, prints a task that
// already has one annotation. It returns the path of the log file.
func installFakeTask(t *testing.T) string {
	t.Helper()
	binDir := t.TempDir()
	logFile := filepath.Join(t.TempDir(), "task-calls.log")

	script := `#!/bin/sh
echo "$*" >> "$FAKE_TASK_LOG"
for arg in "$@"; do
	if [ "$arg" = "export" ]; then
		echo '[{"uuid":"task-uuid","description":"x","annotations":[{"entry":"20260101T000000Z","description":"old note"}]}]'
	fi
done
exit 0
`
	if err := os.WriteFile(filepath.Join(binDir, "task"), []byte(script), 0o755); err != nil {
		t.Fatalf("writing fake task: %v", err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_TASK_LOG", logFile)
	return logFile
}

func taskCalls(t *testing.T, logFile string) []string {
	t.Helper()
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("reading fake task log: %v", err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func editWithAnnotations(t *testing.T, annotations []models.Annotation) {
	t.Helper()
	err := EditTaskInTaskwarrior(
		"client-uuid", "task-uuid", "user@example.com", "secret",
		"x", "", "", "", "", "", "", "",
		nil, nil, annotations,
	)
	if err != nil {
		t.Fatalf("EditTaskInTaskwarrior failed: %v", err)
	}
}

func TestEditTaskInTaskwarrior_EmptyAnnotationsRemovesExisting(t *testing.T) {
	logFile := installFakeTask(t)

	editWithAnnotations(t, []models.Annotation{})

	calls := taskCalls(t, logFile)
	if !containsCall(calls, "task-uuid denotate old note") {
		t.Fatalf("expected the existing annotation to be denotated, got calls:\n%s", strings.Join(calls, "\n"))
	}
}

func TestEditTaskInTaskwarrior_NilAnnotationsLeavesExisting(t *testing.T) {
	logFile := installFakeTask(t)

	editWithAnnotations(t, nil)

	for _, call := range taskCalls(t, logFile) {
		if strings.Contains(call, "denotate") || strings.Contains(call, "annotate") {
			t.Fatalf("expected annotations to be left alone, got call: %s", call)
		}
	}
}

func TestEditTaskInTaskwarrior_ReplacesAnnotations(t *testing.T) {
	logFile := installFakeTask(t)

	editWithAnnotations(t, []models.Annotation{{Description: "new note"}})

	calls := taskCalls(t, logFile)
	if !containsCall(calls, "task-uuid denotate old note") {
		t.Fatalf("expected the old annotation to be denotated, got calls:\n%s", strings.Join(calls, "\n"))
	}
	if !containsCall(calls, "task-uuid annotate new note") {
		t.Fatalf("expected the new annotation to be added, got calls:\n%s", strings.Join(calls, "\n"))
	}
}

func containsCall(calls []string, want string) bool {
	for _, call := range calls {
		if call == want {
			return true
		}
	}
	return false
}
