// Package photostore keeps photos as files, one folder per user.
package photostore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
)

const (
	extension  = ".jpg"
	tempPrefix = ".tmp-"
	// minFreeBytes is kept free for the database, which may share the disk and stops when it is full.
	minFreeBytes = 1 << 30
)

var ErrDiskFull = errors.New("not enough free disk space for photos")

// Store reads and writes photo files. Paths are made only of ids from the server.
type Store struct {
	dir string
}

// File is a stored photo that the cleanup found.
type File struct {
	UserID  uuid.UUID
	PhotoID uuid.UUID
	ModTime time.Time
}

// Open checks that photos can be written to dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create photo folder: %w", err)
	}
	probe, err := os.CreateTemp(dir, tempPrefix)
	if err != nil {
		return nil, fmt.Errorf("write to photo folder: %w", err)
	}
	_ = probe.Close()
	if err := os.Remove(probe.Name()); err != nil {
		return nil, fmt.Errorf("write to photo folder: %w", err)
	}
	return &Store{dir: dir}, nil
}

func (s *Store) userDir(userID uuid.UUID) string {
	return filepath.Join(s.dir, userID.String())
}

func (s *Store) path(userID, photoID uuid.UUID) string {
	return filepath.Join(s.userDir(userID), photoID.String()+extension)
}

// Save writes a photo under a temporary name first, so a half-written one is never served.
func (s *Store) Save(userID, photoID uuid.UUID, data []byte) error {
	var disk syscall.Statfs_t
	if err := syscall.Statfs(s.dir, &disk); err != nil {
		return fmt.Errorf("check free disk space: %w", err)
	}
	if disk.Bavail*uint64(disk.Bsize) < minFreeBytes {
		return ErrDiskFull
	}

	if err := os.MkdirAll(s.userDir(userID), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.userDir(userID), tempPrefix)
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // does nothing once the file is renamed
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path(userID, photoID))
}

// Read returns a photo, or fs.ErrNotExist when its file is missing.
func (s *Store) Read(userID, photoID uuid.UUID) ([]byte, error) {
	return os.ReadFile(s.path(userID, photoID))
}

// Delete removes a photo. A missing file is not an error.
func (s *Store) Delete(userID, photoID uuid.UUID) error {
	if err := os.Remove(s.path(userID, photoID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// DeleteUser removes all photos of a user.
func (s *Store) DeleteUser(userID uuid.UUID) error {
	return os.RemoveAll(s.userDir(userID))
}

// List returns every stored photo. It also removes temporary files from before cutoff, which a
// stopped server can leave behind.
func (s *Store) List(cutoff time.Time) ([]File, error) {
	var files []File
	err := filepath.WalkDir(s.dir, func(path string, entry fs.DirEntry, err error) error {
		// A file or folder can disappear while the walk is under way.
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), tempPrefix) {
			if info.ModTime().Before(cutoff) {
				_ = os.Remove(path)
			}
			return nil
		}
		userID, userErr := uuid.Parse(filepath.Base(filepath.Dir(path)))
		photoID, photoErr := uuid.Parse(strings.TrimSuffix(entry.Name(), extension))
		if userErr == nil && photoErr == nil {
			files = append(files, File{UserID: userID, PhotoID: photoID, ModTime: info.ModTime()})
		}
		return nil
	})
	return files, err
}
