package helpers

import (
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/rajatnai49/mentat/vault"
)

var reFile = regexp.MustCompile(`\[\[(.*?)\]\]`)
var reTag = regexp.MustCompile(`[#@]([^\s#@]+)`)

func DailyFileParser(pathOfFile string) (*vault.NoteTask, error) {
	data, err := os.ReadFile(pathOfFile)
	if err != nil {
		return nil, err
	}

	info, err := os.Stat(pathOfFile)
	if err != nil {
		return nil, err
	}

	nt := vault.NoteTask{
		Date:     info.ModTime().UTC(),
		FilePath: pathOfFile,
	}

	fileLines := strings.Split(string(data), "\n")
	var current *vault.Task
	var desc []string

	flush := func() {
		if current == nil {
			return
		}
		current.Description = strings.Join(desc, "\n")
		nt.Tasks = append(nt.Tasks, *current)
		current = nil
		desc = nil
	}

	for idx, line := range fileLines {
		if strings.HasPrefix(line, "- [") {
			flush()

			splits := strings.SplitN(line, "]", 2)
			if len(splits) < 2 {
				continue
			}

			t := vault.Task{
				Type:       vault.Daily,
				Done:       strings.Contains(line, "[x]") || strings.Contains(line, "[X]"),
				LineNumber: idx,
				RawLine:    line,
			}

			addTagsFiles(strings.TrimSpace(splits[1]), &t)
			t.Title = cleanLine(strings.TrimSpace(splits[1]))
			current = &t
			continue
		}

		if current != nil {
			addTagsFiles(line, current)
			if clean := cleanLine(line); clean != "" {
				desc = append(desc, line)
			}
		}
	}
	flush()

	return &nt, nil
}

func DailyFilePath(vaultPath string) string {
	t := time.Now()
	filename := t.Format("20060102")

	path := vaultPath + "/" + filename + ".md"

	return path
}

func addTagsFiles(l string, t *vault.Task) {
	for _, m := range reTag.FindAllStringSubmatch(l, -1) {
		t.Tags = append(t.Tags, m[1])
	}
	for _, m := range reFile.FindAllStringSubmatch(l, -1) {
		t.LinkedNotes = append(t.LinkedNotes, m[1])
	}
}

func cleanLine(line string) string {
	clean := line

	clean = reFile.ReplaceAllString(clean, "")
	clean = reTag.ReplaceAllString(clean, "")
	clean = strings.TrimSpace(clean)

	return clean
}
