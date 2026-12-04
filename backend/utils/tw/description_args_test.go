package tw

import (
	"ccsync_backend/models"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Descriptions that Taskwarrior would read as a tag or an attribute if they
// were not passed after "--".
var attributeLikeDescriptions = []string{"+urgent", "project:home", "due:tomorrow"}

// installOfflineTask puts a wrapper around the real `task` first on PATH. The
// wrapper turns `task sync` into a no-op, so no sync server is needed, and
// after an `add` it writes `task export` to a file. It returns that file's
// path. The test is skipped when Taskwarrior is not installed.
func installOfflineTask(t *testing.T) string {
	t.Helper()
	realTask, err := exec.LookPath("task")
	if err != nil {
		t.Skip("Taskwarrior (task) is not installed")
	}
	binDir := t.TempDir()
	exportFile := filepath.Join(t.TempDir(), "export.json")

	script := `#!/bin/sh
for arg in "$@"; do
	if [ "$arg" = "sync" ]; then exit 0; fi
done
"$REAL_TASK" "$@"
code=$?
for arg in "$@"; do
	if [ "$arg" = "add" ]; then
		"$REAL_TASK" rc.verbose=nothing rc.json.array=on export > "$TASK_EXPORT_FILE"
	fi
done
exit $code
`
	if err := os.WriteFile(filepath.Join(binDir, "task"), []byte(script), 0o755); err != nil {
		t.Fatalf("writing task wrapper: %v", err)
	}
	t.Setenv("REAL_TASK", realTask)
	t.Setenv("TASK_EXPORT_FILE", exportFile)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return exportFile
}

func TestAddTaskToTaskwarrior_KeepsAttributeLikeDescriptions(t *testing.T) {
	for _, description := range attributeLikeDescriptions {
		t.Run(description, func(t *testing.T) {
			exportFile := installOfflineTask(t)

			req := models.AddTaskRequestBody{
				Email:            "user@example.com",
				EncryptionSecret: "secret",
				UUID:             "client-uuid",
				Description:      description,
				Project:          "Work",
				Tags:             []string{"real"},
			}
			if err := AddTaskToTaskwarrior(req, ""); err != nil {
				t.Fatalf("AddTaskToTaskwarrior failed: %v", err)
			}

			data, err := os.ReadFile(exportFile)
			if err != nil {
				t.Fatalf("reading export: %v", err)
			}
			var tasks []struct {
				Description string   `json:"description"`
				Project     string   `json:"project"`
				Tags        []string `json:"tags"`
			}
			if err := json.Unmarshal(data, &tasks); err != nil {
				t.Fatalf("parsing export: %v\n%s", err, data)
			}
			if len(tasks) != 1 {
				t.Fatalf("expected 1 task, got %d", len(tasks))
			}
			got := tasks[0]
			if got.Description != description {
				t.Errorf("description = %q, want %q", got.Description, description)
			}
			if got.Project != "Work" {
				t.Errorf("project = %q, want %q", got.Project, "Work")
			}
			if len(got.Tags) != 1 || got.Tags[0] != "real" {
				t.Errorf("tags = %v, want [real]", got.Tags)
			}
		})
	}
}

// installArgRecordingTask puts a fake `task` first on PATH that records each
// invocation's arguments, one invocation per line, arguments separated by a
// unit separator. It returns the log file's path.
func installArgRecordingTask(t *testing.T) string {
	t.Helper()
	binDir := t.TempDir()
	logFile := filepath.Join(t.TempDir(), "task-args.log")
	script := `#!/bin/sh
printf '%s\037' "$@" >> "$TASK_ARGS_LOG"
echo >> "$TASK_ARGS_LOG"
exit 0
`
	if err := os.WriteFile(filepath.Join(binDir, "task"), []byte(script), 0o755); err != nil {
		t.Fatalf("writing fake task: %v", err)
	}
	t.Setenv("TASK_ARGS_LOG", logFile)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logFile
}

func TestEditTaskInTaskwarrior_PassesDescriptionAfterSeparator(t *testing.T) {
	for _, description := range attributeLikeDescriptions {
		t.Run(description, func(t *testing.T) {
			logFile := installArgRecordingTask(t)

			err := EditTaskInTaskwarrior(
				"client-uuid", "task-uuid", "user@example.com", "secret",
				description, "Work", "", "", "", "", "", "",
				[]string{"real"}, nil, nil,
			)
			if err != nil {
				t.Fatalf("EditTaskInTaskwarrior failed: %v", err)
			}

			data, err := os.ReadFile(logFile)
			if err != nil {
				t.Fatalf("reading fake task log: %v", err)
			}
			var modifyArgs []string
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				args := strings.Split(strings.TrimSuffix(line, "\x1f"), "\x1f")
				if len(args) > 1 && args[1] == "modify" {
					modifyArgs = args
				}
			}
			if modifyArgs == nil {
				t.Fatalf("no modify call recorded:\n%s", data)
			}
			n := len(modifyArgs)
			if n < 2 || modifyArgs[n-2] != "--" || modifyArgs[n-1] != description {
				t.Fatalf("modify args = %q, want them to end with [-- %q]", modifyArgs, description)
			}
		})
	}
}
