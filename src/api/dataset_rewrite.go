package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	apperrors "api/errors"

	"github.com/minio/minio-go/v7"
)

// demoDatasetID is the Dataset that "Try the demo" opens: a save imported once on the public
// server. A server that doesn't have it shows the built-in example export (public/demo.html).
// Everyone shares it, so its Managed club can't be changed (managed_team.go). To replace the
// demo, import another save there and put its Dataset ID here.
const demoDatasetID = "46eb8678-9443-4176-a148-908e786fa748"

// retentionExemptDatasets never expire: runCleanup skips them. Retention is what retires the
// legacy Dataset formats, so these are the Datasets rewriteDatasetsCompact rewrites once.
var retentionExemptDatasets = []string{demoDatasetID, "demo", "1e0c8dcd-f6b8-4874-a72e-a2a3bdf20038"}

// cliRewriteExemptDatasets runs `storage rewrite-exempt`. It opens the server's storage from the
// same environment the API reads (S3_*, or DATASETS_DIR), with the same rating configuration, so
// a legacy object's ratings are recomputed as the server would. Run it in the API pod
// (`kubectl exec deploy/<api> -c v2fmdash-container -- ./v2fmdash-server storage rewrite-exempt`,
// from the image's /app, where its public/ configuration is).
func cliRewriteExemptDatasets(ctx context.Context) (any, error) {
	InitStore()
	configInitOnce.Do(initializeConfigAsync)
	results := rewriteDatasetsCompact(ctx, retentionExemptDatasets)
	data := map[string]any{"datasets": results}
	for _, r := range results {
		if r.Outcome == "failed" {
			return data, cliFail(1, "rewriting dataset %s failed: %s", r.ID, r.Error)
		}
	}
	return data, nil
}

// datasetRewrite is the outcome of rewriting one Dataset.
type datasetRewrite struct {
	ID string `json:"id"`
	// Outcome is "rewritten", "already-compact" (only legacy leftovers, if any, were removed),
	// "absent" or "failed".
	Outcome string `json:"outcome"`
	From    string `json:"from,omitempty"` // the legacy format read
	Players int    `json:"players,omitempty"`
	Error   string `json:"error,omitempty"`
}

// rewriteDatasetsCompact rewrites each Dataset in storage that is held in a legacy format
// (.pb.gz, .json.gz, .json) as a compact .cpb.gz object, checks that the new object reads back
// with the same players, then deletes the legacy objects. A Dataset already compact is left as
// it is, so running it again is harmless. One Dataset's failure does not stop the others.
func rewriteDatasetsCompact(ctx context.Context, ids []string) []datasetRewrite {
	out := make([]datasetRewrite, 0, len(ids))
	for _, id := range ids {
		r := rewriteDatasetCompact(ctx, id)
		if r.Outcome == "failed" {
			LogWarn("Rewriting dataset %s failed: %s", sanitizeForLogging(id), r.Error)
		} else {
			LogInfo("Rewriting dataset %s: %s", sanitizeForLogging(id), r.Outcome)
		}
		out = append(out, r)
	}
	return out
}

func rewriteDatasetCompact(ctx context.Context, id string) datasetRewrite {
	r := datasetRewrite{ID: id}
	fail := func(err error) datasetRewrite {
		r.Outcome, r.Error = "failed", err.Error()
		return r
	}
	object, format, err := datasetObjectsOf(storage).openDatasetObject(ctx, id)
	if err != nil {
		if datasetMissing(err) {
			r.Outcome = "absent"
			return r
		}
		return fail(err)
	}
	_ = object.Close()
	if format == datasetFormatCompact {
		r.Outcome = "already-compact"
		if err := removeLegacyDatasetObjects(ctx, storage, id); err != nil {
			return fail(err)
		}
		return r
	}
	r.From = datasetFormatName(format)

	ds, err := OpenDataset(ctx, id) // streams the legacy object
	if err != nil {
		return fail(err)
	}
	r.Players = len(ds.Players)
	if err := StoreDataset(ctx, ds); err != nil {
		return fail(err)
	}
	if err := checkCompactCopy(ctx, ds); err != nil {
		return fail(fmt.Errorf("the legacy object is kept: %w", err))
	}
	if err := removeLegacyDatasetObjects(ctx, storage, id); err != nil {
		return fail(err)
	}
	r.Outcome = "rewritten"
	return r
}

// checkCompactCopy reads ds back from storage and checks that it is now the compact object, with
// the same currency and the same players in the same order.
func checkCompactCopy(ctx context.Context, ds *Dataset) error {
	object, format, err := datasetObjectsOf(storage).openDatasetObject(ctx, ds.ID)
	if err != nil {
		return err
	}
	_ = object.Close()
	if format != datasetFormatCompact {
		return fmt.Errorf("reading back found %s, not the compact object", datasetFormatName(format))
	}
	back, err := OpenDataset(ctx, ds.ID)
	if err != nil {
		return err
	}
	if back.Currency != ds.Currency || len(back.Players) != len(ds.Players) {
		return fmt.Errorf("read back %d players in %q, wrote %d in %q", len(back.Players), back.Currency, len(ds.Players), ds.Currency)
	}
	for i := range ds.Players {
		if back.Players[i].UID != ds.Players[i].UID || back.Players[i].Name != ds.Players[i].Name {
			return fmt.Errorf("player %d reads back as %d, wrote %d", i, back.Players[i].UID, ds.Players[i].UID)
		}
	}
	return nil
}

// removeLegacyDatasetObjects deletes the legacy-format objects of a Dataset, never its compact
// one. Removing a missing object is not an error.
func removeLegacyDatasetObjects(ctx context.Context, s StorageInterface, id string) error {
	legacy := []string{datasetExtProtobuf, datasetExtJSONGzip, datasetExtJSON}
	switch v := s.(type) {
	case *ProtobufStorage:
		return removeLegacyDatasetObjects(ctx, v.backend, id)
	case readableJSONStorage:
		return removeLegacyDatasetObjects(ctx, v.StorageInterface, id)
	case *HybridStorage:
		return removeLegacyDatasetObjects(ctx, v.local, id)
	case *S3Storage:
		if v.client == nil {
			return v.unavailable()
		}
		var errs []error
		for _, ext := range legacy {
			name := datasetObjectPrefix + id + ext
			if err := v.client.RemoveObject(ctx, v.bucketName, name, minio.RemoveObjectOptions{}); err != nil {
				errs = append(errs, fmt.Errorf("delete %s: %w", name, err))
			}
		}
		v.clearCachedFormat(id)
		return errors.Join(errs...)
	case *LocalFileStorage:
		if err := validateID(id, 100); err != nil {
			return apperrors.WrapErrInvalidDatasetID(sanitizeForLogging(id), err)
		}
		v.mutex.Lock()
		defer v.mutex.Unlock()
		var errs []error
		for _, ext := range legacy {
			name, err := validateAndJoinPath(v.datasetDir, id+ext)
			if err != nil {
				return apperrors.WrapErrInvalidFilePathForDataset(sanitizeForLogging(id), err)
			}
			if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("delete %s: %w", filepath.Base(name), err))
			}
		}
		return errors.Join(errs...)
	default:
		// A blob store holds one object per Dataset, which StoreDataset replaced.
		return nil
	}
}

func datasetFormatName(f datasetObjectFormat) string {
	switch f {
	case datasetFormatCompact:
		return "compact (.cpb.gz)"
	case datasetFormatLegacyProtobuf:
		return "protobuf (.pb.gz)"
	case datasetFormatLegacyJSON:
		return "json (.json)"
	case datasetFormatLegacyJSONGzip:
		return "json (.json.gz)"
	default:
		return "in-memory"
	}
}
