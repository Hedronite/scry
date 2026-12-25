// Command mkarchive writes a deterministic .tar.gz: the same inputs and the
// same Go toolchain give the same bytes on every machine.
//
// It exists because tar(1) differs between macOS and Linux, and a release must
// be reproducible from either. Stdlib only.
//
//	mkarchive -out FILE -dir NAME -mtime UNIX [-exec NAME]... NAME=SRC...
//
// Every entry lands under the top directory NAME/. Entries are sorted by name,
// carry uid/gid 0 and empty user and group names, the fixed mtime, mode 0644 (or
// 0755 for names given with -exec), and the gzip header has no file name and no
// timestamp.
package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

type archiveEntry struct {
	name string
	src  string
}

type archiveSpec struct {
	out     string
	dir     string
	mtime   time.Time
	exec    map[string]bool
	entries []archiveEntry
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "mkarchive: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	spec, err := parseArgs(args)
	if err != nil {
		return err
	}
	return writeArchive(spec)
}

func parseArgs(args []string) (archiveSpec, error) {
	fs := flag.NewFlagSet("mkarchive", flag.ContinueOnError)
	var (
		out   = fs.String("out", "", "archive file to write")
		dir   = fs.String("dir", "", "top-level directory inside the archive")
		mtime = fs.Int64("mtime", -1, "modification time of every entry, Unix seconds")
		execs multi
	)
	fs.Var(&execs, "exec", "entry name that gets mode 0755 (repeatable)")
	if err := fs.Parse(args); err != nil {
		return archiveSpec{}, err
	}
	if *out == "" || *dir == "" || *mtime < 0 || fs.NArg() == 0 {
		return archiveSpec{}, errors.New("usage: mkarchive -out FILE -dir NAME -mtime UNIX [-exec NAME] NAME=SRC (one or more entries)")
	}
	if !validArchiveDir(*dir) {
		return archiveSpec{}, fmt.Errorf("-dir must be a single path element")
	}
	entries, err := parseEntries(fs.Args())
	if err != nil {
		return archiveSpec{}, err
	}
	isExec := make(map[string]bool, len(execs))
	for _, e := range execs {
		isExec[e] = true
	}
	return archiveSpec{
		out:     *out,
		dir:     *dir,
		mtime:   time.Unix(*mtime, 0).UTC(),
		exec:    isExec,
		entries: entries,
	}, nil
}

func validArchiveDir(dir string) bool {
	return !strings.ContainsAny(dir, "/\\") && dir != "." && dir != ".."
}

func parseEntries(args []string) ([]archiveEntry, error) {
	entries := make([]archiveEntry, 0, len(args))
	seen := make(map[string]bool, len(args))
	for _, a := range args {
		name, src, ok := strings.Cut(a, "=")
		if !ok || name == "" || src == "" || path.Base(name) != name || name == "." || name == ".." {
			return nil, fmt.Errorf("bad entry %q: want NAME=SRC with a plain NAME", a)
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate entry %q", name)
		}
		seen[name] = true
		entries = append(entries, archiveEntry{name: name, src: src})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	return entries, nil
}

func writeArchive(spec archiveSpec) error {
	f, err := createArchiveFile(spec.out)
	if err != nil {
		return err
	}
	gz, err := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err != nil {
		return closeArchiveFile(f, err)
	}
	// gzip.Header zero value: no Name, no Comment, ModTime zero, OS unknown.
	tw := tar.NewWriter(gz)
	if err := writeArchiveEntries(tw, spec); err != nil {
		return closeArchiveFile(f, err)
	}
	if err := tw.Close(); err != nil {
		return closeArchiveFile(f, err)
	}
	if err := gz.Close(); err != nil {
		return closeArchiveFile(f, err)
	}
	return f.Close()
}

func writeArchiveEntries(tw *tar.Writer, spec archiveSpec) error {
	if err := tw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeDir, Name: spec.dir + "/", Mode: 0o755, ModTime: spec.mtime, Format: tar.FormatUSTAR,
	}); err != nil {
		return err
	}
	for _, e := range spec.entries {
		if err := addFile(tw, spec.dir+"/"+e.name, e.src, spec.mtime, spec.exec[e.name]); err != nil {
			return err
		}
	}
	return nil
}

func createArchiveFile(path string) (*os.File, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	f, createErr := root.Create(filepath.Base(path))
	closeErr := root.Close()
	if createErr != nil || closeErr != nil {
		return nil, errors.Join(createErr, closeErr)
	}
	return f, nil
}

func closeArchiveFile(f *os.File, cause error) error {
	return errors.Join(cause, f.Close())
}

func openArchiveSource(path string) (*os.File, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	in, openErr := root.Open(filepath.Base(path))
	closeErr := root.Close()
	if openErr != nil || closeErr != nil {
		return nil, errors.Join(openErr, closeErr)
	}
	return in, nil
}

func addFile(tw *tar.Writer, name, src string, when time.Time, exec bool) (err error) {
	in, err := openArchiveSource(src)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, in.Close())
	}()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}
	mode := int64(0o644)
	if exec {
		mode = 0o755
	}
	if err := tw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeReg, Name: name, Size: st.Size(), Mode: mode,
		Uid: 0, Gid: 0, Uname: "", Gname: "", ModTime: when, Format: tar.FormatUSTAR,
	}); err != nil {
		return err
	}
	_, err = io.Copy(tw, in)
	return err
}
