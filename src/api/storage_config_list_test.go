package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestListConfig(t *testing.T) {
	const dir = "player-images/ds"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		if r.URL.Query().Has("location") {
			_, _ = w.Write([]byte(`<LocationConstraint xmlns="http://s3.amazonaws.com/doc/2006-03-01/"></LocationConstraint>`))
			return
		}
		// The slash keeps out a Dataset whose ID only starts the same.
		if got := r.URL.Query().Get("prefix"); got != dir+"/" {
			t.Errorf("listed prefix %q", got)
		}
		_, _ = w.Write([]byte(`<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><IsTruncated>false</IsTruncated>` +
			`<Contents><Key>player-images/ds/7.json</Key></Contents><Contents><Key>player-images/ds/7.png</Key></Contents>` +
			`<CommonPrefixes><Prefix>player-images/ds/sub/</Prefix></CommonPrefixes></ListBucketResult>`))
	}))
	defer server.Close()
	s3, err := newS3ConfigStorage(strings.TrimPrefix(server.URL, "http://"), "key", "secret", "bucket", false)
	if err != nil {
		t.Fatal(err)
	}
	local := &localConfigStorage{dir: t.TempDir()}
	for _, name := range []string{dir + "/7.json", dir + "/7.png", dir + "/sub/8.json", dir + "2/9.json"} {
		if err := local.StoreConfig(name, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	for name, storage := range map[string]ConfigStorage{"S3": s3, "local": local} {
		got, err := storage.ListConfig(dir)
		slices.Sort(got)
		if err != nil || !slices.Equal(got, []string{"7.json", "7.png"}) {
			t.Errorf("%s: %v, %v", name, got, err)
		}
		if _, err := storage.ListConfig("../elsewhere"); err == nil {
			t.Errorf("%s listed outside its root", name)
		}
	}
	if got, err := local.ListConfig("player-images/none"); err != nil || len(got) != 0 {
		t.Errorf("a missing directory: %v, %v", got, err)
	}
}
