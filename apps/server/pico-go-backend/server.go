package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	listenAddr    = "0.0.0.0:8085"
	buildsRoot    = "/srv/builds"
	artifactsRoot = "/srv/artifacts"
	sdkPath       = "/opt/pico/pico-sdk"
	maxUploadSize = 64 << 20 // 64 MiB
)

func sanitizeName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := b.String()
	if res == "" || res == "." || res == ".." {
		return "pico_project"
	}
	return res
}

func extractTarGz(r io.Reader, dest string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("gzip reader: %w", err)
	}
	defer gz.Close()

	cleanDest := filepath.Clean(dest) + string(os.PathSeparator)
	tr := tar.NewReader(gz)

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("tar next: %w", err)
		}

		target := filepath.Join(dest, filepath.Clean(hdr.Name))
		cleanTarget := filepath.Clean(target)
		if cleanTarget != filepath.Clean(dest) && !strings.HasPrefix(cleanTarget, cleanDest) {
			return fmt.Errorf("illegal archive path: %s", hdr.Name)
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(cleanTarget, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(cleanTarget), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(cleanTarget, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0o777|0o644)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		}
	}
	return nil
}

func findFirstUF2(root string) (string, error) {
	var found string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if found == "" && !d.IsDir() && strings.EqualFold(filepath.Ext(d.Name()), ".uf2") {
			found = path
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("no .uf2 artifact generated")
	}
	return found, nil
}

func buildHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed; use POST /build/<project_name>", http.StatusMethodNotAllowed)
		return
	}

	trimmed := strings.Trim(r.URL.Path, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 || parts[0] != "build" || parts[1] == "" {
		http.Error(w, "Not found; use POST /build/<project_name>", http.StatusNotFound)
		return
	}

	projectName := sanitizeName(parts[1])
	body, err := io.ReadAll(io.LimitReader(r.Body, maxUploadSize+1))
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	if len(body) == 0 {
		http.Error(w, "Empty payload", http.StatusBadRequest)
		return
	}
	if len(body) > maxUploadSize {
		http.Error(w, "Payload exceeds 64 MiB limit", http.StatusRequestEntityTooLarge)
		return
	}

	srcDir := filepath.Join(buildsRoot, projectName, "src")
	buildDir := filepath.Join(buildsRoot, projectName, "build")
	outDir := filepath.Join(artifactsRoot, projectName)
	logPath := filepath.Join(outDir, "build.log")

	for _, p := range []string{srcDir, buildDir, outDir} {
		if err := os.RemoveAll(p); err != nil {
			http.Error(w, fmt.Sprintf("Failed to clean %s: %v", p, err), http.StatusInternalServerError)
			return
		}
		if err := os.MkdirAll(p, 0o755); err != nil {
			http.Error(w, fmt.Sprintf("Failed to create %s: %v", p, err), http.StatusInternalServerError)
			return
		}
	}

	if err := extractTarGz(bytes.NewReader(body), srcDir); err != nil {
		http.Error(w, fmt.Sprintf("Archive extraction failed: %v", err), http.StatusBadRequest)
		return
	}

	script := fmt.Sprintf(
		"cmake -S %q -B %q -G Ninja -DPICO_BOARD=pico && ninja -C %q",
		srcDir, buildDir, buildDir,
	)
	cmd := exec.Command("bash", "-lc", script)
	cmd.Env = append(os.Environ(), "PICO_SDK_PATH="+sdkPath)

	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined
	runErr := cmd.Run()

	_ = os.WriteFile(logPath, combined.Bytes(), 0o644)

	if runErr != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(combined.Bytes())
		return
	}

	uf2Src, err := findFirstUF2(buildDir)
	if err != nil {
		msg := []byte("Build succeeded, but no .uf2 artifact found.\n")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write(msg)
		return
	}

	uf2Data, err := os.ReadFile(uf2Src)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to read .uf2: %v", err), http.StatusInternalServerError)
		return
	}

	uf2Name := filepath.Base(uf2Src)
	_ = os.WriteFile(filepath.Join(outDir, uf2Name), uf2Data, 0o644)

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Artifact-Name", uf2Name)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(uf2Data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(uf2Data)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/build/", buildHandler)

	srv := &http.Server{
		Addr:    listenAddr,
		Handler: mux,
	}
	log.Printf("Pico Go Build Backend listening on %s", listenAddr)
	log.Fatal(srv.ListenAndServe())
}
