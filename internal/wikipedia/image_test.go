package wikipedia

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const photo = "https://upload.wikimedia.org/wikipedia/commons/a/a4/Singer%20%281%29.jpg?utm_source=x"

func imageFrom(t *testing.T, original, metadata string) (Image, string) {
	t.Helper()
	var requested string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = r.URL.Query().Get("titles")
		w.Write([]byte(`{"query":{"pages":[{"imageinfo":[{"thumburl":"https://thumb/1280px-a.jpg?utm_source=x","descriptionurl":"https://commons/File:A","extmetadata":` + metadata + `}]}]}}`))
	}))
	defer srv.Close()
	got, err := New("", "", srv.URL, "").Image(t.Context(), original)
	if err != nil {
		t.Fatal(err)
	}
	return got, requested
}

func TestImageHasItsCredit(t *testing.T) {
	got, requested := imageFrom(t, photo, `{"Artist":{"value":"<style>.a{}</style><a href=\"https://x\">Ana &amp;\n Bo</a>"},"LicenseShortName":{"value":"CC BY 4.0"},"LicenseUrl":{"value":"https://cc/by"},"AttributionRequired":{"value":"true"}}`)
	want := Image{URL: "https://thumb/1280px-a.jpg", Author: "Ana & Bo", License: "CC BY 4.0", LicenseURL: "https://cc/by", PageURL: "https://commons/File:A"}
	if got != want || requested != "File:Singer (1).jpg" {
		t.Fatalf("got=%+v requested=%q", got, requested)
	}
}

func TestImagePrefersTheRequestedAttribution(t *testing.T) {
	got, _ := imageFrom(t, photo, `{"Artist":{"value":"Ana"},"Attribution":{"value":"Ana / Agency"},"LicenseShortName":{"value":"CC BY 4.0"}}`)
	if got.Author != "Ana / Agency" {
		t.Fatalf("got=%+v", got)
	}
}

func TestImageThatCannotBeCreditedIsLeftOut(t *testing.T) {
	for _, metadata := range []string{`{}`, `{"Artist":{"value":"Ana"}}`, `{"LicenseShortName":{"value":"CC BY 4.0"},"AttributionRequired":{"value":"true"}}`} {
		if got, _ := imageFrom(t, photo, metadata); got != (Image{}) {
			t.Errorf("%s gave %+v", metadata, got)
		}
	}
	if got, _ := imageFrom(t, photo, `{"LicenseShortName":{"value":"Public domain"},"AttributionRequired":{"value":"false"}}`); got.License != "Public domain" {
		t.Errorf("public domain image = %+v", got)
	}
}

func TestOnlyCommonsImagesAreLookedUp(t *testing.T) {
	for address, want := range map[string]string{
		"https://thumb.wikimedia.org/wikipedia/commons/thumb/a/a1/Band.jpg/3840px-Band.jpg?utm_source=x": "Band.jpg",
		"https://upload.wikimedia.org/wikipedia/commons/a/a4/Band.jpg":                                   "Band.jpg",
		"https://upload.wikimedia.org/wikipedia/en/a/a4/Nonfree.jpg":                                     "",
		"": "",
	} {
		if got := commonsFile(address); got != want {
			t.Errorf("commonsFile(%q) = %q, want %q", address, got, want)
		}
	}
}
