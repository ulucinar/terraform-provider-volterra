// Command tagprivate excludes generated files that require the private F5XC
// runtime from normal builds while retaining them as generator inputs.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	privateImport   = `"gopkg.volterra.us/`
	privateDBObject = "DBObject"
	buildTag        = "//go:build ignore\n\n"
	legacyTag       = "//go:build f5xc_private\n\n"
)

var legacyTestMarkers = [][]byte{
	[]byte("createTestCustomAPIServer"),
	[]byte("generateResourceName"),
	[]byte("mkDBObjTenant"),
	[]byte("getCreateResponse"),
}

func referencesPrivateTestHarness(path string, content []byte) bool {
	if !strings.HasSuffix(path, "_test.go") {
		return false
	}
	for _, marker := range legacyTestMarkers {
		if bytes.Contains(content, marker) {
			return true
		}
	}
	return false
}

func main() {
	root := flag.String("root", "pbgo", "directory containing generated Go files")
	check := flag.Bool("check", false, "report files that need tagging without modifying them")
	flag.Parse()

	changed, err := tagTree(*root, *check)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *check && changed != 0 {
		fmt.Fprintf(os.Stderr, "%d private-dependent files need the ignore build tag\n", changed)
		os.Exit(1)
	}
	fmt.Printf("private-dependent files tagged: %d\n", changed)
}

func tagTree(root string, check bool) (int, error) {
	changed := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		privateDependent := bytes.Contains(content, []byte(privateImport)) ||
			(strings.HasSuffix(path, ".veswkt.go") && bytes.Contains(content, []byte(privateDBObject))) ||
			referencesPrivateTestHarness(path, content)
		if !privateDependent || bytes.HasPrefix(content, []byte(buildTag)) {
			return nil
		}
		if bytes.HasPrefix(content, []byte(legacyTag)) {
			changed++
			if check {
				return nil
			}
			updated := append([]byte(buildTag), content[len(legacyTag):]...)
			info, err := entry.Info()
			if err != nil {
				return err
			}
			return os.WriteFile(path, updated, info.Mode().Perm())
		}
		if bytes.HasPrefix(content, []byte("//go:build ")) || bytes.HasPrefix(content, []byte("// +build ")) {
			return fmt.Errorf("%s already has an unsupported build constraint", path)
		}
		changed++
		if check {
			return nil
		}
		updated := append([]byte(buildTag), content...)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(path, updated, info.Mode().Perm())
	})
	return changed, err
}
