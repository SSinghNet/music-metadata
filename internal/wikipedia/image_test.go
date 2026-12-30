package wikipedia

import (
	"fmt"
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

func TestPlainTextKeepsWhatAReaderSees(t *testing.T) {
	for markup, want := range map[string]string{
		`Unknown author<span style="display: none;">Unknown author</span>`: "Unknown author",
		`<span style="DISPLAY:none">a <b>b</b></span>Ana`:                  "Ana",
		`Ana<br>Bo`:                          "Ana Bo",
		`<ul><li>Ana</li><li>Bo</li></ul>`:   "Ana Bo",
		`<p>Ana</p><p>Bo</p>`:                "Ana Bo",
		`<a href="x">An</a>a &lt;3 &amp; Bo`: "Ana <3 & Bo",
		``:                                   "",
	} {
		if got := plainText(markup); got != want {
			t.Errorf("plainText(%q) = %q, want %q", markup, got, want)
		}
	}
}

func TestImageReportsErrorsInSuccessfulResponses(t *testing.T) {
	for body, fails := range map[string]bool{
		`{"error":{"code":"ratelimited"}}`: true, `{"query":{}}`: true, `{"query":{"pages":[{"missing":true}]}}`: false,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(body)) }))
		got, err := New("", "", srv.URL, "").Image(t.Context(), photo)
		srv.Close()
		if (err != nil) != fails || got != (Image{}) {
			t.Errorf("%s gave %+v, %v", body, got, err)
		}
	}
}

func TestHugeOriginalIsReplacedByAScaledCopy(t *testing.T) {
	for name, c := range map[string]struct {
		size, width int
		want        string
		requests    int
	}{
		"huge original":          {36 << 20, 1071, "https://upload/960px-a.png", 2},
		"small original":         {5 << 20, 1071, "https://upload/a.png", 1},
		"huge but already small": {36 << 20, 900, "https://upload/a.png", 1},
		"huge and scaled":        {36 << 20, 4000, "https://upload/1280px-a.png", 1},
	} {
		t.Run(name, func(t *testing.T) {
			requests := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				var width int
				fmt.Sscan(r.URL.Query().Get("iiurlwidth"), &width)
				thumb := "https://upload/a.png"
				if width < c.width {
					thumb = fmt.Sprintf("https://upload/%dpx-a.png", width)
				}
				fmt.Fprintf(w, `{"query":{"pages":[{"imageinfo":[{"size":%d,"width":%d,"url":"https://upload/a.png?utm_content=original","thumburl":"%s?utm_content=thumbnail","extmetadata":{"Artist":{"value":"Ana"},"LicenseShortName":{"value":"CC0"}}}]}]}}`, c.size, c.width, thumb)
			}))
			defer srv.Close()
			got, err := New("", "", srv.URL, "").Image(t.Context(), photo)
			if err != nil || got.URL != c.want || got.Author != "Ana" || requests != c.requests {
				t.Errorf("got %+v, %v after %d requests", got, err, requests)
			}
		})
	}
}
