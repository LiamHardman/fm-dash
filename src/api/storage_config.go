package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// ConfigStorage handles simple named config files that need to be shared across replicas.
// These are stored alongside datasets in whatever backend is configured.
type ConfigStorage interface {
	StoreConfig(name string, data []byte) error
	RetrieveConfig(name string) ([]byte, error)
	DeleteConfig(name string) error
	// ListConfig returns the base names of the files directly in dir, none if it doesn't exist.
	ListConfig(dir string) ([]string, error)
}

var configStorage ConfigStorage

// InitConfigStorage creates the appropriate config storage backend using the same
// environment variables as the main dataset storage.
func InitConfigStorage() {
	s3Endpoint := os.Getenv("S3_ENDPOINT")
	accessKey := os.Getenv("S3_ACCESS_KEY")
	secretKey := os.Getenv("S3_SECRET_KEY")

	if s3Endpoint != "" && accessKey != "" && secretKey != "" {
		useSSL := strings.ToLower(os.Getenv("S3_USE_SSL")) == "true"
		bucketName := os.Getenv("S3_BUCKET_NAME")
		if bucketName == "" {
			bucketName = "v2fmdash"
		}
		cs, err := newS3ConfigStorage(s3Endpoint, accessKey, secretKey, bucketName, useSSL)
		if err == nil {
			configStorage = cs
			LogInfo("Config storage initialized: S3 (bucket=%s)", bucketName)
			return
		}
		LogWarn("Failed to initialize S3 config storage, falling back to local: %v", err)
	}

	datasetDir := os.Getenv("DATASETS_DIR")
	if datasetDir == "" {
		datasetDir = "./datasets"
	}
	configStorage = &localConfigStorage{dir: datasetDir}
	LogInfo("Config storage initialized: local (dir=%s)", datasetDir)
}

var errInvalidConfigName = errors.New("invalid config name")

// validateConfigName accepts only names in their simplest form, below the storage root: no
// "..", empty or absolute parts. Names contain dataset IDs and other text from requests, so
// anything else could reach another document or, on disk, another file.
func validateConfigName(name string) error {
	if name == "." || !filepath.IsLocal(name) || path.Clean(name) != name {
		return fmt.Errorf("%w: %q", errInvalidConfigName, name)
	}
	return nil
}

// ---- local backend ----

type localConfigStorage struct {
	dir   string
	mutex sync.RWMutex
}

// configPath returns the file name is stored in, refusing names that would leave s.dir.
func (s *localConfigStorage) configPath(name string) (string, error) {
	// filepath.IsLocal rejects absolute names and those that climb out of the directory.
	if !filepath.IsLocal(name) {
		return "", fmt.Errorf("%w: %q", errInvalidConfigName, name)
	}
	if err := validateConfigName(name); err != nil {
		return "", err
	}
	return filepath.Join(s.dir, name), nil
}

func (s *localConfigStorage) StoreConfig(name string, data []byte) error {
	path, err := s.configPath(name)
	if err != nil {
		return err
	}
	// name may contain a "/" (e.g. the "wishlists/" key prefix), placing the file in
	// a subdirectory of s.dir that hasn't been created yet.
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return atomicConfigWrite(path, data)
}

func (s *localConfigStorage) RetrieveConfig(name string) ([]byte, error) {
	path, err := s.configPath(name)
	if err != nil {
		return nil, err
	}
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return os.ReadFile(path)
}

func (s *localConfigStorage) DeleteConfig(name string) error {
	path, err := s.configPath(name)
	if err != nil {
		return err
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	err = os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *localConfigStorage) ListConfig(dir string) ([]string, error) {
	path, err := s.configPath(dir)
	if err != nil {
		return nil, err
	}
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	entries, err := os.ReadDir(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

// ---- S3 backend ----

type s3ConfigStorage struct {
	client     *minio.Client
	bucketName string
}

func newS3ConfigStorage(endpoint, accessKey, secretKey, bucketName string, useSSL bool) (*s3ConfigStorage, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
	})
	if err != nil {
		return nil, err
	}
	return &s3ConfigStorage{client: client, bucketName: bucketName}, nil
}

func (s *s3ConfigStorage) StoreConfig(name string, data []byte) error {
	if err := validateConfigName(name); err != nil {
		return err
	}
	ctx := context.Background()
	_, err := s.client.PutObject(ctx, s.bucketName, name, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: "application/json"})
	return err
}

func (s *s3ConfigStorage) RetrieveConfig(name string) ([]byte, error) {
	if err := validateConfigName(name); err != nil {
		return nil, err
	}
	ctx := context.Background()
	obj, err := s.client.GetObject(ctx, s.bucketName, name, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := obj.Close(); closeErr != nil {
			LogWarn("Config storage: failed to close S3 object: %v", closeErr)
		}
	}()
	data, err := io.ReadAll(obj)
	if minio.ToErrorResponse(err).Code == "NoSuchKey" {
		return nil, os.ErrNotExist
	}
	return data, err
}

func (s *s3ConfigStorage) DeleteConfig(name string) error {
	if err := validateConfigName(name); err != nil {
		return err
	}
	ctx := context.Background()
	return s.client.RemoveObject(ctx, s.bucketName, name, minio.RemoveObjectOptions{})
}

func (s *s3ConfigStorage) ListConfig(dir string) ([]string, error) {
	if err := validateConfigName(dir); err != nil {
		return nil, err
	}
	// Cancelling stops the listing's goroutine when an error ends the loop early.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	prefix := dir + "/"
	var names []string
	for object := range s.client.ListObjects(ctx, s.bucketName, minio.ListObjectsOptions{Prefix: prefix}) {
		if object.Err != nil {
			return nil, object.Err
		}
		// Not recursive, so a subdirectory comes as one name with a slash at its end.
		if name := strings.TrimPrefix(object.Key, prefix); name != "" && !strings.HasSuffix(name, "/") {
			names = append(names, name)
		}
	}
	return names, nil
}
