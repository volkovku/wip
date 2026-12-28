// Package libre runs the embedded LibreTranslate engine without a network service.
package libre

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Translate sends only prose to a short-lived interpreter. The server owns
// both the process and its private directory until Wait returns.
func Translate(ctx context.Context, target string, text []string) ([]string, error) {
	if target != "en" && target != "ru" {
		return nil, errors.New("unsupported language")
	}
	if len(text) == 0 {
		return nil, nil
	}
	dir, err := os.MkdirTemp("", "wip-translate-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := unpack(ctx, dir); err != nil {
		return nil, err
	}
	worker, err := resources.ReadFile("assets/translate.py")
	if err != nil {
		return nil, err
	}
	input, err := json.Marshal(text)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "python/bin/python3.12"),
		"-I", "-B", "-S", "-X", "utf8", "-c", string(worker), target)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "LD_LIBRARY_PATH=" + filepath.Join(dir, "lib"),
		"ARGOS_PACKAGES_DIR=" + filepath.Join(dir, "models"), "ARGOS_CHUNK_TYPE=MINISBD",
		"OPENBLAS_NUM_THREADS=1", "OMP_NUM_THREADS=2"}
	cmd.Stdin = bytes.NewReader(input)
	var output limitedOutput
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	var translated []string
	if !utf8.Valid(output.data) || json.Unmarshal(output.data, &translated) != nil || len(translated) != len(text) {
		return nil, errors.New("incomplete local translation")
	}
	for _, s := range translated {
		if strings.TrimSpace(s) == "" {
			return nil, errors.New("empty local translation")
		}
	}
	return translated, nil
}

type limitedOutput struct{ data []byte }

func (out *limitedOutput) Write(p []byte) (int, error) {
	if len(out.data)+len(p) > 16<<20 {
		return 0, errors.New("local response too large")
	}
	out.data = append(out.data, p...)
	return len(p), nil
}

type reader struct {
	ctx context.Context
	io.Reader
}

func (r reader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(b)
}

func unpack(ctx context.Context, dir string) error {
	f, err := resources.Open("assets/runtime.tar.gz")
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(reader{ctx, f})
	if err != nil {
		return err
	}
	defer gz.Close()
	files := tar.NewReader(gz)
	for {
		h, err := files.Next()
		if err == io.EOF {
			// Validate the gzip trailer before executing any extracted bytes.
			_, err = io.Copy(io.Discard, gz)
			return err
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg || !filepath.IsLocal(h.Name) {
			return errors.New("unexpected runtime entry")
		}
		path := filepath.Join(dir, h.Name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		perm := os.FileMode(0600)
		if h.Name == "python/bin/python3.12" {
			perm = 0700
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, files)
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
}
