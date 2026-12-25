package main

import (
	"context"
	"emberlane.local/windows/internal/updatebundle"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func assetFixture(tag string) publicRelease {
	var r publicRelease
	r.Tag = tag
	r.Assets = testedRelease(updateRepository, tag).Assets
	name := updateAssetName(tag)
	raw, _ := json.Marshal(map[string]string{"name": name, "state": "uploaded", "browser_download_url": "https://github.com/" + updateRepository + "/releases/download/" + tag + "/" + name, "digest": "sha256:" + updatebundle.Sum([]byte("zip"))})
	var asset = r.Assets[0]
	_ = json.Unmarshal(raw, &asset)
	asset.Size = 100
	r.Assets = append(r.Assets, asset)
	return r
}
func TestOnlyAuthenticatedReleaseAsset(t *testing.T) {
	r := assetFixture("v1.0.2")
	v, ok := verifiedBinaryAsset(r, r.Tag)
	if !ok || v.Size != 100 {
		t.Fatal(v)
	}
	for _, bad := range []string{"foreign", "digest", "duplicate", "prerelease", "length", "tag"} {
		m := assetFixture("v1.0.2")
		switch bad {
		case "foreign":
			m.Assets[1].URL = strings.Replace(m.Assets[1].URL, "tsokxenD", "foreign", 1)
		case "digest":
			m.Assets[1].Digest = "invalid"
		case "duplicate":
			m.Assets = append(m.Assets, m.Assets[1])
		case "prerelease":
			m.Pre = true
		case "length":
			m.Assets[1].Size = updatebundle.MaxArchive + 1
		case "tag":
			m.Tag = "v1.0.3"
		}
		if _, ok = verifiedBinaryAsset(m, "v1.0.2"); ok {
			t.Fatal("accepted", bad)
		}
	}
	for _, u := range []string{"http://release-assets.githubusercontent.com/x", "https://release-assets.githubusercontent.com.evil.test/x", "https://foo@release-assets.githubusercontent.com/x", "https://github.com/any/download", "https://release-assets.githubusercontent.com:443/x"} {
		uri, _ := url.Parse(u)
		if updateRedirect(&http.Request{URL: uri}, []*http.Request{{}}) == nil {
			t.Fatal(u)
		}
	}
	uri, _ := url.Parse("https://release-assets.githubusercontent.com/blob?token=fixture")
	if updateRedirect(&http.Request{URL: uri}, []*http.Request{{}}) != nil {
		t.Fatal("expected GitHub asset CDN")
	}
	c := newReleaseChecker(t.TempDir(), updateRepository, "1.0.1a", func(context.Context, string) (publicRelease, error) { return r, nil }, nil)
	defer c.close()
	c.start(true)
	c.wg.Wait()
	if v := c.view(); !v.Installable || v.State != "available" || v.Latest != "1.0.2" {
		t.Fatal(v)
	}
}
