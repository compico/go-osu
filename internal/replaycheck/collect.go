package replaycheck

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Collect puts everything that is needed to look at a replay somewhere else
// into the folder dir/<name of the replay>: the .osr, the .osg, the .osu and
// check.txt with the full report. It returns the folder.
//
// The replay may be one that cannot be checked at all, such as one whose .osg
// cannot be read: then check.txt has the error in place of the report, and the
// files are still collected, which is what is needed to look at it.
func Collect(o Options, dir string, diffs []string) (string, error) {
	name := strings.TrimSuffix(filepath.Base(o.Replay), filepath.Ext(o.Replay))
	out := filepath.Join(dir, name)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", err
	}
	for _, src := range []string{o.Replay, o.OSG, o.Map} {
		if src == "" {
			continue
		}
		if err := copyFile(src, filepath.Join(out, filepath.Base(src))); err != nil {
			return "", err
		}
	}

	f, err := os.Create(filepath.Join(out, "check.txt"))
	if err != nil {
		return "", err
	}
	defer f.Close()
	fmt.Fprintf(f, "replay %s\nmap    %s\n", o.Replay, o.Map)
	if o.OSG != "" {
		fmt.Fprintf(f, "osg    %s\n", o.OSG)
	}
	for _, d := range diffs {
		fmt.Fprintf(f, "DIFF %s\n", d)
	}
	fmt.Fprintln(f)
	o.Verbose = true
	if err := Run(o, f); err != nil {
		fmt.Fprintf(f, "\nERROR: %v\n", err)
	}
	return out, f.Close()
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Zip writes the files under dir into the archive zipPath, with paths relative
// to dir.
func Zip(dir, zipPath string) error {
	f, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		w, err := zw.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(w, in)
		return err
	})
	if err != nil {
		f.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
