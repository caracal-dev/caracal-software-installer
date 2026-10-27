package downloadindex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadExpandsVersionPlaceholderInURL(t *testing.T) {
	indexPath := writeTestIndex(t, strings.Join([]string{
		"id,name,version,url,project_website",
		"audacity,Audacity,4.0.1,https://example.test/download/Audacity-{version}/audacity-linux-{version}-x86_64.AppImage,https://example.test/site",
	}, "\n"))

	lookup, err := Load(indexPath)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	entry, ok := lookup["audacity"]
	if !ok {
		t.Fatalf("audacity entry missing from lookup")
	}

	want := "https://example.test/download/Audacity-4.0.1/audacity-linux-4.0.1-x86_64.AppImage"
	if entry["url"] != want {
		t.Fatalf("unexpected url %q; want %q", entry["url"], want)
	}
	if entry["version"] != "4.0.1" {
		t.Fatalf("unexpected version %q", entry["version"])
	}
}

func TestGetReturnsFieldValue(t *testing.T) {
	indexPath := writeTestIndex(t, strings.Join([]string{
		"id,name,url,repo_url,project_website",
		"reaper,REAPER,https://example.test/reaper,,https://example.test/site",
	}, "\n"))

	value, err := Get(indexPath, "reaper", "url", false)
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if value != "https://example.test/reaper" {
		t.Fatalf("unexpected value %q", value)
	}
}

func TestValidateAcceptsRepoURLWithoutArchiveURL(t *testing.T) {
	indexPath := writeTestIndex(t, strings.Join([]string{
		"id,name,url,repo_url",
		"loopino,Loopino,,https://example.test/repo.git",
	}, "\n"))

	count, err := Validate(indexPath)
	if err != nil {
		t.Fatalf("Validate returned error: %v", err)
	}
	if count != 1 {
		t.Fatalf("unexpected entry count %d", count)
	}
}

func TestValidateRejectsDuplicateIDs(t *testing.T) {
	indexPath := writeTestIndex(t, strings.Join([]string{
		"id,name,url,repo_url",
		"reaper,REAPER,https://example.test/reaper,",
		"reaper,REAPER mirror,https://example.test/reaper-2,",
	}, "\n"))

	_, err := Validate(indexPath)
	if err == nil || !strings.Contains(err.Error(), "duplicate ids") {
		t.Fatalf("expected duplicate id error, got %v", err)
	}
}

func TestValidateAcceptsVariableLengthRows(t *testing.T) {
	indexPath := writeTestIndex(t, strings.Join([]string{
		"id,name,url,repo_url,category",
		"reaper,REAPER,https://example.test/reaper",
		"loopino,Loopino,,https://example.test/repo.git,Synth",
	}, "\n"))

	count, err := Validate(indexPath)
	if err != nil {
		t.Fatalf("Validate returned error: %v", err)
	}
	if count != 2 {
		t.Fatalf("unexpected entry count %d", count)
	}
}

func TestInstallURLCandidatesUseDownloadURLForOpenSourceEntries(t *testing.T) {
	candidates := installURLCandidates(Entry{
		"url":             "https://example.test/download",
		"repo_url":        "https://example.test/repo",
		"project_website": "https://example.test/download",
		"open_source":     "true",
	})

	if len(candidates) != 1 {
		t.Fatalf("unexpected candidate count %d: %#v", len(candidates), candidates)
	}

	if candidates[0].Field != "url" || candidates[0].URL != "https://example.test/download" {
		t.Fatalf("unexpected candidate: %#v", candidates[0])
	}
}

func TestInstallURLCandidatesUseProjectWebsiteForProprietaryEntries(t *testing.T) {
	candidates := installURLCandidates(Entry{
		"url":             "https://example.test/download",
		"project_website": "https://example.test/product",
		"open_source":     "false",
	})

	if len(candidates) != 1 {
		t.Fatalf("unexpected candidate count %d: %#v", len(candidates), candidates)
	}

	if candidates[0].Field != "project_website" || candidates[0].URL != "https://example.test/product" {
		t.Fatalf("unexpected candidate: %#v", candidates[0])
	}
}

func TestInstallURLCandidatesFallbackToRepoURLWhenNoDownloadURLExists(t *testing.T) {
	candidates := installURLCandidates(Entry{
		"repo_url":    "https://example.test/repo",
		"open_source": "true",
	})

	if len(candidates) != 1 {
		t.Fatalf("unexpected candidate count %d: %#v", len(candidates), candidates)
	}

	if candidates[0].Field != "repo_url" || candidates[0].URL != "https://example.test/repo" {
		t.Fatalf("unexpected candidate: %#v", candidates[0])
	}
}

func writeTestIndex(t *testing.T, contents string) string {
	t.Helper()

	dir := t.TempDir()
	indexPath := filepath.Join(dir, "download-index.csv")
	if err := os.WriteFile(indexPath, []byte(contents), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}
	return indexPath
}
