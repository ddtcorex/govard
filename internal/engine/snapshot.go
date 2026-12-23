package engine

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"govard/internal/conventions"
	"govard/internal/gitguard"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pterm/pterm"
	"gopkg.in/yaml.v3"
)

type SnapshotMetadata struct {
	Name         string    `yaml:"name"`
	CreatedAt    time.Time `yaml:"created_at"`
	Framework    string    `yaml:"framework"`
	Domain       string    `yaml:"domain"`
	ExtraDomains []string  `yaml:"extra_domains,omitempty"`
	DB           bool      `yaml:"db"`
	Media        bool      `yaml:"media"`
	MediaPath    string    `yaml:"media_path,omitempty"`
	SizeBytes    int64     `yaml:"size_bytes"`
}

type snapshotDBCredentials struct {
	Username string
	Password string
	Database string
}

func SnapshotRoot(projectRoot string) string {
	return filepath.Join(projectRoot, ".govard", "snapshots")
}

// EnsureSnapshotRoot creates the local snapshots directory with a self-ignoring
// guard: it holds database dumps, which must never be staged by `git add -A`.
func EnsureSnapshotRoot(projectRoot string) error {
	return gitguard.EnsureDir(SnapshotRoot(projectRoot), conventions.DefaultDirPerm)
}

func CreateSnapshot(projectRoot string, config Config, name string) (string, error) {
	if name == "" {
		name = time.Now().Format("20060102-150405")
	}

	root := SnapshotRoot(projectRoot)
	snapshotDir := filepath.Join(root, name)
	if _, err := os.Stat(snapshotDir); err == nil {
		return "", fmt.Errorf("snapshot %s already exists", name)
	}

	if err := EnsureSnapshotRoot(projectRoot); err != nil {
		return "", fmt.Errorf("create snapshot directory: %w", err)
	}
	if err := os.MkdirAll(snapshotDir, conventions.DefaultDirPerm); err != nil {
		return "", fmt.Errorf("create snapshot directory: %w", err)
	}

	meta := SnapshotMetadata{
		Name:         name,
		CreatedAt:    time.Now(),
		Framework:    config.Framework,
		Domain:       config.Domain,
		ExtraDomains: config.ExtraDomains,
		DB:           false,
		Media:        false,
	}

	containerName := fmt.Sprintf("%s-db-1", config.ProjectName)
	credentials := resolveSnapshotDBCredentials(containerName)
	dbPath := filepath.Join(snapshotDir, "db.sql.gz")
	dbFile, err := CreatePrivateDumpFile(dbPath)
	if err == nil {
		gzipWriter := gzip.NewWriter(dbFile)
		pterm.Info.Printf("Creating DB snapshot for %s [User: %s, DB: %s]\n", containerName, credentials.Username, credentials.Database)
		dumpCmd := buildSnapshotDumpCommand(containerName, credentials)
		dumpCmd.Stdout = gzipWriter
		dumpCmd.Stderr = os.Stderr
		if err := dumpCmd.Run(); err == nil {
			_ = gzipWriter.Close()
			meta.DB = true
		} else {
			_ = gzipWriter.Close()
		}
		_ = dbFile.Close()
	}

	mediaSource := ResolveLocalMediaPath(config, projectRoot)
	mediaDest := filepath.Join(snapshotDir, "media")
	if info, err := os.Stat(mediaSource); err == nil && info.IsDir() {
		if err := copyDir(mediaSource, mediaDest); err == nil {
			meta.Media = true
			meta.MediaPath = ResolveLocalMediaSubpath(config)
		}
	}

	payload, err := yaml.Marshal(meta)
	if err == nil {
		_ = os.WriteFile(filepath.Join(snapshotDir, "metadata.yml"), payload, conventions.DefaultFilePerm)
	}

	return snapshotDir, nil
}

func ListSnapshots(projectRoot string) ([]SnapshotMetadata, error) {
	root := SnapshotRoot(projectRoot)
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return []SnapshotMetadata{}, nil
		}
		return nil, fmt.Errorf("read snapshots directory %s: %w", root, err)
	}

	snapshots := make([]SnapshotMetadata, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		snapshotDir := filepath.Join(root, name)
		metaPath := filepath.Join(snapshotDir, "metadata.yml")
		payload, err := os.ReadFile(metaPath)

		var meta SnapshotMetadata
		if err != nil {
			meta = SnapshotMetadata{Name: name}
		} else if err := yaml.Unmarshal(payload, &meta); err != nil {
			meta = SnapshotMetadata{Name: name}
		}

		if meta.Name == "" {
			meta.Name = name
		}

		// Calculate size
		meta.SizeBytes = calculateDirSize(snapshotDir)

		snapshots = append(snapshots, meta)
	}

	sort.Slice(snapshots, func(i, j int) bool {
		return snapshots[i].CreatedAt.After(snapshots[j].CreatedAt)
	})

	return snapshots, nil
}

func calculateDirSize(path string) int64 {
	var size int64
	_ = filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			size += info.Size()
		}
		return nil
	})
	return size
}

func RestoreSnapshot(projectRoot string, config Config, name string, dbOnly bool, mediaOnly bool) error {
	snapshotDir := filepath.Join(SnapshotRoot(projectRoot), name)
	if _, err := os.Stat(snapshotDir); err != nil {
		return fmt.Errorf("snapshot %s not found", name)
	}

	if !mediaOnly {
		dbPathGzip := filepath.Join(snapshotDir, "db.sql.gz")
		dbPathRaw := filepath.Join(snapshotDir, "db.sql")

		var dbReader io.ReadCloser
		var err error

		if _, err = os.Stat(dbPathGzip); err == nil {
			file, err := os.Open(dbPathGzip)
			if err != nil {
				return fmt.Errorf("open gzipped database snapshot %s: %w", name, err)
			}
			gzReader, err := gzip.NewReader(file)
			if err != nil {
				_ = file.Close()
				return fmt.Errorf("create gzip reader for %s: %w", name, err)
			}
			dbReader = struct {
				io.Reader
				io.Closer
			}{gzReader, file}
		} else if _, err = os.Stat(dbPathRaw); err == nil {
			dbReader, err = os.Open(dbPathRaw)
			if err != nil {
				return fmt.Errorf("open raw database snapshot %s: %w", name, err)
			}
		}

		if dbReader != nil {
			defer dbReader.Close()
			containerName := fmt.Sprintf("%s-db-1", config.ProjectName)
			credentials := resolveSnapshotDBCredentials(containerName)
			importCmd := buildSnapshotImportCommand(containerName, credentials)
			importCmd.Stdin = dbReader
			importCmd.Stdout = os.Stdout
			importCmd.Stderr = os.Stderr
			if err := importCmd.Run(); err != nil {
				return fmt.Errorf("restore database from snapshot %s: %w", name, err)
			}
		}
	}

	if !dbOnly {
		mediaSnapshot := filepath.Join(snapshotDir, "media")
		if info, err := os.Stat(mediaSnapshot); err == nil && info.IsDir() {
			targetMedia, err := snapshotMediaTarget(projectRoot, config, snapshotDir)
			if err != nil {
				return fmt.Errorf("restore media from snapshot %s: %w", name, err)
			}
			if err := os.RemoveAll(targetMedia); err != nil {
				return fmt.Errorf("remove existing media directory %s: %w", targetMedia, err)
			}
			if err := copyDir(mediaSnapshot, targetMedia); err != nil {
				return fmt.Errorf("restore media from snapshot %s: %w", name, err)
			}
		} else if archive := filepath.Join(snapshotDir, "media.tar.gz"); regularFile(archive) {
			targetMedia, err := snapshotMediaTarget(projectRoot, config, snapshotDir)
			if err != nil {
				return fmt.Errorf("restore media from snapshot %s: %w", name, err)
			}
			if err := replaceWithArchive(archive, targetMedia); err != nil {
				return fmt.Errorf("restore media from snapshot %s: %w", name, err)
			}
		}
	}

	return nil
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// replaceWithArchive replaces target with the content of a media archive a
// remote made. The archive is unpacked beside target first, so one that cannot
// be read leaves the current media in place.
func replaceWithArchive(archive, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), conventions.DefaultDirPerm); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(filepath.Dir(target), ".govard-restore-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	if err := os.Chmod(staging, conventions.DefaultDirPerm); err != nil {
		return err
	}
	if err := extractMediaArchive(archive, staging); err != nil {
		return fmt.Errorf("unpack %s: %w", archive, err)
	}
	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("remove existing media directory %s: %w", target, err)
	}
	return os.Rename(staging, target)
}

// extractMediaArchive unpacks through os.Root: the archive comes from another
// machine, and no entry may land outside dir.
func extractMediaArchive(archive, dir string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	reader := tar.NewReader(gz)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(filepath.FromSlash(header.Name))
		if name == "." {
			continue
		}
		if err := root.MkdirAll(filepath.Dir(name), conventions.DefaultDirPerm); err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			err = root.MkdirAll(name, conventions.DefaultDirPerm)
		case tar.TypeSymlink:
			err = root.Symlink(header.Linkname, name)
		case tar.TypeLink:
			err = root.Link(filepath.Clean(filepath.FromSlash(header.Linkname)), name)
		case tar.TypeReg:
			err = writeArchiveFile(root, name, header.FileInfo().Mode().Perm(), reader)
		}
		if err != nil {
			return err
		}
	}
}

func writeArchiveFile(root *os.Root, name string, mode os.FileMode, content io.Reader) error {
	out, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, content); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// snapshotMediaTarget is the directory the snapshot's media came from. The
// restore replaces it, so it must never be a different one.
func snapshotMediaTarget(projectRoot string, config Config, snapshotDir string) (string, error) {
	var meta SnapshotMetadata
	payload, err := os.ReadFile(filepath.Join(snapshotDir, "metadata.yml"))
	if err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("read snapshot metadata: %w", err)
	}
	if err := yaml.Unmarshal(payload, &meta); err != nil {
		return "", fmt.Errorf("parse snapshot metadata: %w", err)
	}

	subpath := meta.MediaPath
	if subpath == "" {
		manifest, _ := getFrameworkManifestConfig(config.Framework)
		subpath = manifest.Paths.UnrecordedSnapshotMedia
	}
	if subpath == "" {
		subpath = ResolveFrameworkLocalMediaSubpath(config.Framework)
	}
	subpath = filepath.FromSlash(subpath)
	if !filepath.IsLocal(subpath) || filepath.Clean(subpath) == "." {
		return "", fmt.Errorf("media path %q is not inside the project", subpath)
	}
	return filepath.Join(projectRoot, subpath), nil
}

func copyDir(src string, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return fmt.Errorf("read source directory %s: %w", src, err)
	}
	if err := os.MkdirAll(dst, conventions.DefaultDirPerm); err != nil {
		return fmt.Errorf("create snapshot restore dir: %w", err)
	}

	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("read entry info for %s: %w", srcPath, err)
		}

		if info.IsDir() {
			if err := copyDir(srcPath, dstPath); err != nil {
				return err
			}
			continue
		}

		if err := copyFileWithMode(srcPath, dstPath, info.Mode()); err != nil {
			return err
		}
	}

	return nil
}

func copyFileWithMode(src string, dst string, mode os.FileMode) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open source file %s: %w", src, err)
	}
	defer in.Close()

	if err := os.MkdirAll(filepath.Dir(dst), conventions.DefaultDirPerm); err != nil {
		return fmt.Errorf("create snapshot parent: %w", err)
	}

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("open destination file %s: %w", dst, err)
	}
	defer func() {
		if cerr := out.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()

	_, err = io.Copy(out, in)
	if err != nil {
		return fmt.Errorf("copy %s to %s: %w", src, dst, err)
	}
	return nil
}

func resolveSnapshotDBCredentials(containerName string) snapshotDBCredentials {
	credentials := snapshotDBCredentials{
		Username: "root",
		Password: "root",
	}

	inspectCommand := exec.Command("docker", "inspect", "-f", "{{range .Config.Env}}{{println .}}{{end}}", containerName)
	output, err := inspectCommand.Output()
	if err != nil {
		return credentials
	}

	envMap := parseSnapshotEnvMap(string(output))
	if user := strings.TrimSpace(envMap["MYSQL_USER"]); user != "" {
		credentials.Username = user
	}
	if password := envMap["MYSQL_PASSWORD"]; password != "" {
		credentials.Password = password
	}
	if database := strings.TrimSpace(envMap["MYSQL_DATABASE"]); database != "" {
		credentials.Database = database
	}
	return credentials
}

func buildSnapshotDumpCommand(containerName string, credentials snapshotDBCredentials) *exec.Cmd {
	credentials = normalizeSnapshotDBCredentials(credentials)
	args := []string{"exec", "-i"}
	if strings.TrimSpace(credentials.Password) != "" {
		args = append(args, "-e", "MYSQL_PWD")
	}
	// Use shell detection for mariadb-dump/mysqldump (mariadb:12.3 only has mariadb-dump).
	dbArg := "--all-databases"
	if strings.TrimSpace(credentials.Database) != "" {
		dbArg = credentials.Database
	}
	dumpCmd := fmt.Sprintf("%s; \"$DUMP_BIN\" -u %s %s", conventions.MySQLDumpBinDetect, credentials.Username, dbArg)
	args = append(args, containerName, "sh", "-lc", dumpCmd)
	return withSnapshotPassword(exec.Command("docker", args...), credentials)
}

func buildSnapshotImportCommand(containerName string, credentials snapshotDBCredentials) *exec.Cmd {
	credentials = normalizeSnapshotDBCredentials(credentials)
	args := []string{"exec", "-i"}
	if strings.TrimSpace(credentials.Password) != "" {
		args = append(args, "-e", "MYSQL_PWD")
	}
	dbArg := ""
	if strings.TrimSpace(credentials.Database) != "" {
		dbArg = " " + credentials.Database
	}
	importCmd := fmt.Sprintf("%s; \"$DB_CLI\" -u %s%s", conventions.MySQLClientBinDetect, credentials.Username, dbArg)
	args = append(args, containerName, "sh", "-lc", importCmd)
	return withSnapshotPassword(exec.Command("docker", args...), credentials)
}

// withSnapshotPassword hands the credential to `docker exec -e MYSQL_PWD`
// through the docker CLI's own environment, so it never appears in the argument
// list of the dump or import command.
func withSnapshotPassword(cmd *exec.Cmd, credentials snapshotDBCredentials) *exec.Cmd {
	if strings.TrimSpace(credentials.Password) == "" {
		return cmd
	}
	cmd.Env = append(os.Environ(), "MYSQL_PWD="+credentials.Password)
	return cmd
}

func normalizeSnapshotDBCredentials(credentials snapshotDBCredentials) snapshotDBCredentials {
	result := credentials
	if strings.TrimSpace(result.Username) == "" {
		result.Username = "root"
	}
	return result
}

func parseSnapshotEnvMap(raw string) map[string]string {
	result := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		parts := strings.SplitN(trimmed, "=", 2)
		if len(parts) != 2 {
			continue
		}
		result[strings.TrimSpace(parts[0])] = parts[1]
	}
	return result
}
func DeleteSnapshot(projectRoot string, name string) error {
	snapshotDir := filepath.Join(SnapshotRoot(projectRoot), name)
	if _, err := os.Stat(snapshotDir); err != nil {
		return fmt.Errorf("snapshot %s not found", name)
	}
	return os.RemoveAll(snapshotDir)
}

func ExportSnapshot(projectRoot string, name string, targetPath string) error {
	snapshotDir := filepath.Join(SnapshotRoot(projectRoot), name)
	if _, err := os.Stat(snapshotDir); err != nil {
		return fmt.Errorf("snapshot %s not found", name)
	}

	if targetPath == "" {
		targetPath = fmt.Sprintf("%s.tar.gz", name)
	}

	absTargetPath, err := filepath.Abs(targetPath)
	if err != nil {
		return err
	}

	pterm.Info.Printf("Exporting snapshot %s to %s...\n", name, absTargetPath)

	// Ensure parent directory exists (e.g. /tmp may be quota-limited).
	if err := os.MkdirAll(filepath.Dir(absTargetPath), conventions.DefaultDirPerm); err != nil {
		return fmt.Errorf("create export directory %s: %w", filepath.Dir(absTargetPath), err)
	}

	// The archive carries the database dump, so create it owner-only first.
	// tar truncates and rewrites the existing file in place and keeps its mode,
	// which is what makes this independent of the umask.
	archive, err := CreatePrivateDumpFile(absTargetPath)
	if err != nil {
		return fmt.Errorf("create export file %s: %w", absTargetPath, err)
	}
	if err := archive.Close(); err != nil {
		return fmt.Errorf("create export file %s: %w", absTargetPath, err)
	}

	// Create a tar.gz of the snapshot directory
	cmd := exec.Command("tar", "-czf", absTargetPath, "-C", filepath.Dir(snapshotDir), name)
	if output, err := cmd.CombinedOutput(); err != nil {
		outStr := string(output)
		// Surface disk quota/space hints for common failures.
		hint := ""
		if strings.Contains(outStr, "Disk quota exceeded") || strings.Contains(outStr, "No space left on device") {
			hint = fmt.Sprintf(" (disk quota/space exhausted for %s; try exporting to %s or freeing space: df -h %s)", absTargetPath, filepath.Join(projectRoot, ".govard", "snapshots"), filepath.Dir(absTargetPath))
		}
		return fmt.Errorf("tar failed%s: %w\n%s", hint, err, outStr)
	}

	return nil
}

// privateDumpChmod and privateDumpWarnings are seams for the tests: a chmod
// failure on a regular file cannot be produced portably (root, or a filesystem
// that honours the call).
var (
	privateDumpChmod              = func(file *os.File, mode os.FileMode) error { return file.Chmod(mode) }
	privateDumpWarnings io.Writer = os.Stderr
)

// CreatePrivateDumpFile creates (or truncates) a file that only its owner can
// read. A database dump, or an archive containing one, is created 0600 instead
// of with the umask-dependent default of os.Create, and a pre-existing regular
// file that is broader than that is tightened before anything is written to it.
//
// Only a regular file has a mode worth restricting: /dev/null, a FIFO or a
// device is left alone. When chmod fails on a regular file the filesystem cannot
// enforce modes anyway (vfat, NTFS, drvfs, some NFS/SMB), so the dump proceeds
// and a warning names the path instead of failing the command.
func CreatePrivateDumpFile(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	if info.Mode().IsRegular() && info.Mode().Perm()&0o077 != 0 {
		if err := privateDumpChmod(file, 0o600); err != nil {
			fmt.Fprintf(privateDumpWarnings, "warning: permissions of %s could not be restricted to its owner (%v); the dump proceeds with the existing mode\n", path, err)
		}
	}
	return file, nil
}
