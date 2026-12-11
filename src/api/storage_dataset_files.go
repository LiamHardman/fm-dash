package main

import (
	"encoding/json"
	"io"
	"strings"
)

const (
	datasetObjectPrefix = "datasets/"
	datasetExtCompact   = ".cpb.gz" // the current format (dataset_stream.go)
	datasetExtProtobuf  = ".pb.gz"
	datasetExtJSONGzip  = ".json.gz"
	datasetExtJSON      = ".json"
)

// datasetFileExtensions in probe order. .cpb.gz comes before .pb.gz, which is also its suffix.
var datasetFileExtensions = []string{
	datasetExtCompact,
	datasetExtProtobuf,
	datasetExtJSONGzip,
	datasetExtJSON,
}

func datasetIDFromStorageName(name string) (string, bool) {
	id := strings.TrimPrefix(name, datasetObjectPrefix)
	for _, ext := range datasetFileExtensions {
		if strings.HasSuffix(id, ext) {
			return strings.TrimSuffix(id, ext), true
		}
	}
	return "", false
}

func datasetFormatFromStorageName(name string) string {
	switch {
	case strings.HasSuffix(name, datasetExtCompact):
		return "compact_gzip"
	case strings.HasSuffix(name, datasetExtProtobuf):
		return "protobuf_gzip"
	case strings.HasSuffix(name, datasetExtJSONGzip):
		return "json_gzip"
	case strings.HasSuffix(name, datasetExtJSON):
		return "json"
	default:
		return "unknown"
	}
}

func appendDatasetIDOnce(ids []string, seen map[string]struct{}, id string) []string {
	if _, exists := seen[id]; exists {
		return ids
	}
	seen[id] = struct{}{}
	return append(ids, id)
}

func datasetFormatOfName(name string) datasetObjectFormat {
	switch {
	case strings.HasSuffix(name, datasetExtCompact):
		return datasetFormatCompact
	case strings.HasSuffix(name, datasetExtProtobuf):
		return datasetFormatLegacyProtobuf
	case strings.HasSuffix(name, datasetExtJSONGzip):
		return datasetFormatLegacyJSONGzip
	default:
		return datasetFormatLegacyJSON
	}
}

// legacyDatasetExtensions are the objects the generic Store and Retrieve read and write (small
// blobs, and Datasets written before the compact format).
var legacyDatasetExtensions = []string{datasetExtProtobuf, datasetExtJSON, datasetExtJSONGzip}

// readGenericObject reads a generic object (see legacyDatasetExtensions) named name from r. A
// .pb.gz object is returned as its bytes, for ProtobufStorage to decode.
func readGenericObject(r io.Reader, name string) (DatasetData, error) {
	var data DatasetData
	switch {
	case strings.HasSuffix(name, datasetExtProtobuf):
		b, err := io.ReadAll(r)
		if err != nil {
			return DatasetData{}, err
		}
		data.RawBytes = b
		return data, nil
	case strings.HasSuffix(name, datasetExtJSONGzip):
		gz, release, err := openGzip(r)
		if err != nil {
			return DatasetData{}, err
		}
		defer release()
		r = gz
	}
	if err := json.NewDecoder(r).Decode(&data); err != nil {
		return DatasetData{}, err
	}
	return data, nil
}
