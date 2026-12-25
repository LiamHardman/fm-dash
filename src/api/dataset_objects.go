package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	apperrors "api/errors"

	"github.com/minio/minio-go/v7"
	"go.opentelemetry.io/otel/attribute"
)

// datasetObjectFormat says how a stored Dataset object is encoded.
type datasetObjectFormat int

const (
	datasetFormatCompact        datasetObjectFormat = iota // .cpb.gz
	datasetFormatLegacyProtobuf                            // .pb.gz
	datasetFormatLegacyJSON                                // .json
	datasetFormatLegacyJSONGzip                            // .json.gz
	datasetFormatInline                                    // a store holding players in memory
)

// datasetObjectStore is a backend that streams Dataset objects.
type datasetObjectStore interface {
	// putDatasetObject stores datasets/<id>.cpb.gz with the bytes write produces. It may call
	// write only once: a retry is the caller's, which re-encodes.
	putDatasetObject(ctx context.Context, id string, write func(io.Writer) error) error
	// openDatasetObject opens the Dataset's object: the compact one, else a legacy one.
	openDatasetObject(ctx context.Context, id string) (io.ReadCloser, datasetObjectFormat, error)
}

// datasetObjectsOf returns s's Dataset object store. Backends that cannot stream (the in-memory
// store and test stores) hold each object as one blob through Store and Retrieve.
func datasetObjectsOf(s StorageInterface) datasetObjectStore {
	switch v := s.(type) {
	case datasetObjectStore:
		return v
	case *ProtobufStorage:
		return datasetObjectsOf(v.backend)
	case readableJSONStorage:
		return datasetObjectsOf(v.StorageInterface)
	default:
		return blobDatasetObjects{s}
	}
}

// compactDatasetMarker marks a blob holding a .cpb.gz object.
const compactDatasetMarker = "__COMPACT_DATASET__"

type blobDatasetObjects struct{ s StorageInterface }

func (b blobDatasetObjects) putDatasetObject(_ context.Context, id string, write func(io.Writer) error) error {
	var buf bytes.Buffer
	if err := write(&buf); err != nil {
		return err
	}
	return b.s.Store(id, DatasetData{RawBytes: buf.Bytes(), CurrencySymbol: compactDatasetMarker})
}

func (b blobDatasetObjects) openDatasetObject(_ context.Context, id string) (io.ReadCloser, datasetObjectFormat, error) {
	data, err := b.s.Retrieve(id)
	if err != nil {
		return nil, 0, err
	}
	switch {
	case data.CurrencySymbol == compactDatasetMarker:
		return io.NopCloser(bytes.NewReader(data.RawBytes)), datasetFormatCompact, nil
	case len(data.RawBytes) > 0:
		return io.NopCloser(bytes.NewReader(data.RawBytes)), datasetFormatLegacyProtobuf, nil
	default:
		return inlineDataset{data}, datasetFormatInline, nil
	}
}

// legacyProtobufObject is a legacy .pb.gz object whose players were counted.
type legacyProtobufObject struct {
	io.ReadCloser
	count int
}

// inlineDataset is a Dataset a store holds as players.
type inlineDataset struct{ data DatasetData }

func (inlineDataset) Read([]byte) (int, error) { return 0, io.EOF }
func (inlineDataset) Close() error             { return nil }

// ---- local files ----

func (s *LocalFileStorage) putDatasetObject(_ context.Context, id string, write func(io.Writer) error) error {
	if err := validateID(id, 100); err != nil {
		return apperrors.WrapErrInvalidDatasetID(sanitizeForLogging(id), err)
	}
	name, err := validateAndJoinPath(s.datasetDir, id+datasetExtCompact)
	if err != nil {
		return apperrors.WrapErrInvalidFilePathForDataset(sanitizeForLogging(id), err)
	}
	// Written beside the target and renamed into place, so a reader never sees half an object.
	f, err := os.CreateTemp(s.datasetDir, id+".*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create dataset file: %w", err)
	}
	tmp := f.Name()
	err = write(f)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		s.mutex.Lock()
		err = os.Rename(tmp, name)
		s.mutex.Unlock()
	}
	if err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("failed to write dataset file: %w", err)
	}
	return nil
}

func (s *LocalFileStorage) openDatasetObject(_ context.Context, id string) (io.ReadCloser, datasetObjectFormat, error) {
	if err := validateID(id, 100); err != nil {
		return nil, 0, apperrors.WrapErrInvalidDatasetID(sanitizeForLogging(id), err)
	}
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	for _, ext := range datasetFileExtensions {
		name, err := validateAndJoinPath(s.datasetDir, id+ext)
		if err != nil {
			return nil, 0, apperrors.WrapErrInvalidFilePathForDataset(sanitizeForLogging(id), err)
		}
		//nolint:gosec // name is validated by validateAndJoinPath
		f, err := os.Open(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		return f, datasetFormatOfName(name), nil
	}
	return nil, 0, apperrors.WrapErrDatasetNotFound(sanitizeForLogging(id))
}

func (s *HybridStorage) putDatasetObject(ctx context.Context, id string, write func(io.Writer) error) error {
	return datasetObjectsOf(s.local).putDatasetObject(ctx, id, write)
}

func (s *HybridStorage) openDatasetObject(ctx context.Context, id string) (io.ReadCloser, datasetObjectFormat, error) {
	return datasetObjectsOf(s.local).openDatasetObject(ctx, id)
}

// ---- S3 ----

// s3DatasetPartSize is the multipart part size of a streamed upload: the one buffer the upload
// holds. A part per 16 MiB keeps fm27save.fm's 31 MB object at two parts.
const s3DatasetPartSize = 16 << 20

func (s *S3Storage) putDatasetObject(ctx context.Context, id string, write func(io.Writer) error) error {
	if s.client == nil {
		return s.unavailable()
	}
	name := datasetObjectPrefix + id + datasetExtCompact
	pr, pw := io.Pipe()
	written := make(chan error, 1)
	go func() {
		err := write(pw)
		pw.CloseWithError(err)
		written <- err
	}()
	_, err := s.client.PutObject(ctx, s.bucketName, name, pr, -1, minio.PutObjectOptions{
		ContentType: "application/octet-stream",
		PartSize:    s3DatasetPartSize,
	})
	// If the upload stopped early, the writer is blocked on the pipe: unblock it.
	pr.CloseWithError(fmt.Errorf("upload ended: %w", errors.Join(err, io.ErrClosedPipe)))
	if werr := <-written; werr != nil && err == nil {
		err = werr
	}
	if err != nil {
		return fmt.Errorf("failed to store %s: %w", name, err)
	}
	s.setCachedFormat(id, name)
	return nil
}

func (s *S3Storage) openDatasetObject(ctx context.Context, id string) (io.ReadCloser, datasetObjectFormat, error) {
	if s.client == nil {
		return nil, 0, s.unavailable()
	}
	object, name, err := s.getDatasetObject(ctx, id, datasetFileExtensions)
	if err != nil {
		return nil, 0, err
	}
	return object, datasetFormatOfName(name), nil
}

// ---- persist and load ----

// datasetPersistBackoff are the waits between StoreDataset's three attempts.
var datasetPersistBackoff = []time.Duration{2 * time.Second, 8 * time.Second}

// StoreDataset persists ds as datasets/<id>.cpb.gz, streaming it to storage. A failed attempt is
// retried twice, each time re-encoding ds (which is immutable, so every attempt writes the same
// object).
func StoreDataset(ctx context.Context, ds *Dataset) error {
	ctx, span := StartSpan(ctx, "store.dataset")
	defer span.End()
	SetSpanAttributes(ctx,
		attribute.String("dataset.id", ds.ID),
		attribute.Int("dataset.player_count", len(ds.Players)),
	)
	objects := datasetObjectsOf(storage)
	var err error
	for attempt := 0; ; attempt++ {
		start := time.Now()
		var raw int64
		var stored int64
		err = objects.putDatasetObject(ctx, ds.ID, func(w io.Writer) error {
			counted := &countingWriter{w: w}
			n, err := writeDatasetStream(counted, ds)
			raw, stored = n, counted.n
			return err
		})
		if err == nil {
			RecordDBOperation(ctx, "store", "datasets", time.Since(start), 1)
			SetSpanAttributes(ctx, attribute.Int64("dataset.raw_bytes", raw), attribute.Int64("dataset.stored_bytes", stored))
			LogInfo("Stored dataset %s: %d players, %d bytes (%d uncompressed) in %v",
				sanitizeForLogging(ds.ID), len(ds.Players), stored, raw, time.Since(start).Round(time.Millisecond))
			return nil
		}
		if attempt >= len(datasetPersistBackoff) || ctx.Err() != nil {
			break
		}
		LogWarn("Storing dataset %s failed (attempt %d), retrying: %v", sanitizeForLogging(ds.ID), attempt+1, err)
		select {
		case <-time.After(datasetPersistBackoff[attempt]):
		case <-ctx.Done():
		}
	}
	RecordError(ctx, err, "Failed to store dataset")
	return err
}

// OpenDataset loads a Dataset from storage, streaming it, and returns it published but not
// cached. Its rating fields are recomputed only if they were computed under other rating
// settings than the current ones (always, for a legacy object).
func OpenDataset(ctx context.Context, id string) (*Dataset, error) {
	ctx, span := StartSpan(ctx, "store.open_dataset")
	defer span.End()
	SetSpanAttributes(ctx, attribute.String("dataset.id", id))
	start := time.Now()
	objects := datasetObjectsOf(storage)
	r, format, err := objects.openDatasetObject(ctx, id)
	if err != nil {
		RecordError(ctx, err, "Failed to open dataset")
		return nil, err
	}
	if format == datasetFormatLegacyProtobuf {
		// A legacy object has no player count: count its players in a first pass, then read it
		// again into an exactly sized slice.
		count, cerr := countLegacyProtobufPlayers(r)
		_ = r.Close()
		if cerr != nil {
			return nil, fmt.Errorf("dataset %s: %w", sanitizeForLogging(id), cerr)
		}
		if r, format, err = objects.openDatasetObject(ctx, id); err != nil {
			return nil, err
		}
		if format == datasetFormatLegacyProtobuf {
			r = legacyProtobufObject{ReadCloser: r, count: count}
		}
	}
	defer func() { _ = r.Close() }()
	var sp storedPlayers
	switch format {
	case datasetFormatCompact:
		sp, err = readDatasetStream(r)
	case datasetFormatLegacyProtobuf:
		sp, err = readLegacyProtobuf(r, r.(legacyProtobufObject).count)
	case datasetFormatLegacyJSON:
		sp, err = readLegacyJSON(r)
	case datasetFormatLegacyJSONGzip:
		sp, err = readLegacyJSONGzip(r)
	case datasetFormatInline:
		d := r.(inlineDataset).data
		sp = storedPlayers{players: make([]Player, len(d.Players)), currency: d.CurrencySymbol}
		copy(sp.players, d.Players)
	}
	if err != nil {
		err = fmt.Errorf("dataset %s: %w", sanitizeForLogging(id), err)
		RecordError(ctx, err, "Failed to read dataset")
		return nil, err
	}
	roleSet := roleSetOfStored(id, sp.roleSet)
	version := sp.ratingsVersion
	if version == "" || roleSet != sp.roleSet || version != currentRatingsVersion() {
		version = prepareRetrievedPlayers(sp.players, roleSet)
	}
	SetSpanAttributes(ctx,
		attribute.Int("dataset.player_count", len(sp.players)),
		attribute.Bool("dataset.legacy", format != datasetFormatCompact),
	)
	LogInfo("Opened dataset %s: %d players in %v", sanitizeForLogging(id), len(sp.players), time.Since(start).Round(time.Millisecond))
	return publishDataset(id, sp.players, sp.currency, roleSet, version), nil
}

// ---- readiness ----

// readinessChecker is a backend that can tell whether it is reachable.
type readinessChecker interface {
	ready(ctx context.Context) error
}

// readyHandler serves GET /api/ready: 200 when storage is reachable, 503 otherwise. With S3
// configured there is no in-memory fallback, so an unreachable S3 means the API is not ready.
// It also answers 503 once the server is shutting down.
func readyHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	err := storageReady(r.Context())
	if shuttingDown.Load() {
		err = errors.New("the server is shutting down")
	}
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable", "error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ready"})
}

// storageReady reports whether the configured storage is reachable.
func storageReady(ctx context.Context) error {
	s := storage
	for {
		switch v := s.(type) {
		case *ProtobufStorage:
			s = v.backend
			continue
		case readableJSONStorage:
			s = v.StorageInterface
			continue
		case readinessChecker:
			return v.ready(ctx)
		}
		if s == nil {
			return errors.New("storage is not initialised")
		}
		return nil
	}
}

func (s *LocalFileStorage) ready(context.Context) error {
	info, err := os.Stat(s.datasetDir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", filepath.Clean(s.datasetDir))
	}
	return nil
}

func (s *HybridStorage) ready(ctx context.Context) error {
	if c, ok := s.local.(readinessChecker); ok {
		return c.ready(ctx)
	}
	return nil
}
