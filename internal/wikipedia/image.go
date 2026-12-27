package wikipedia

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const imageWidth = 1280

type Image struct {
	URL        string
	Author     string
	License    string
	LicenseURL string
	PageURL    string
}

func (c *Client) Image(ctx context.Context, originalImage string) (Image, error) {
	file := commonsFile(originalImage)
	if file == "" {
		return Image{}, nil
	}
	type value struct {
		Value string `json:"value"`
	}
	var out struct {
		Query struct {
			Pages []struct {
				ImageInfo []struct {
					ThumbURL       string `json:"thumburl"`
					DescriptionURL string `json:"descriptionurl"`
					Metadata       struct {
						Artist              value `json:"Artist"`
						Attribution         value `json:"Attribution"`
						AttributionRequired value `json:"AttributionRequired"`
						License             value `json:"LicenseShortName"`
						LicenseURL          value `json:"LicenseUrl"`
					} `json:"extmetadata"`
				} `json:"imageinfo"`
			} `json:"pages"`
		} `json:"query"`
	}
	params := url.Values{
		"action":                {"query"},
		"prop":                  {"imageinfo"},
		"titles":                {"File:" + file},
		"iiprop":                {"url|extmetadata"},
		"iiurlwidth":            {strconv.Itoa(imageWidth)},
		"iiextmetadatafilter":   {"Artist|Attribution|AttributionRequired|LicenseShortName|LicenseUrl"},
		"iiextmetadatalanguage": {"en"},
		"format":                {"json"},
		"formatversion":         {"2"},
	}
	if err := c.http.Get(ctx, c.commonsURL+"?"+params.Encode(), &out); err != nil {
		return Image{}, err
	}
	if len(out.Query.Pages) == 0 || len(out.Query.Pages[0].ImageInfo) == 0 {
		return Image{}, nil
	}
	info := out.Query.Pages[0].ImageInfo[0]
	author := plainText(info.Metadata.Attribution.Value)
	if author == "" {
		author = plainText(info.Metadata.Artist.Value)
	}
	image := Image{
		URL: withoutQuery(info.ThumbURL), Author: author, License: plainText(info.Metadata.License.Value),
		LicenseURL: info.Metadata.LicenseURL.Value, PageURL: info.DescriptionURL,
	}
	uncredited := author == "" && info.Metadata.AttributionRequired.Value != "false"
	if image.URL == "" || image.License == "" || uncredited {
		return Image{}, nil
	}
	return image, nil
}

func commonsFile(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	path, ok := strings.CutPrefix(parsed.Path, "/wikipedia/commons/")
	if !ok {
		return ""
	}
	parts := strings.Split(strings.TrimPrefix(path, "thumb/"), "/")
	if len(parts) < 3 {
		return ""
	}
	return parts[2]
}

func withoutQuery(address string) string {
	before, _, _ := strings.Cut(address, "?")
	return before
}

func plainText(markup string) string {
	var text strings.Builder
	tokens := html.NewTokenizer(strings.NewReader(markup))
	hidden := 0
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(text.String()), " ")
		case html.TextToken:
			if hidden == 0 {
				text.WriteString(html.UnescapeString(string(tokens.Raw())))
			}
		case html.StartTagToken:
			if name, _ := tokens.TagName(); string(name) == "style" || string(name) == "script" {
				hidden++
			}
		case html.EndTagToken:
			if name, _ := tokens.TagName(); hidden > 0 && (string(name) == "style" || string(name) == "script") {
				hidden--
			}
		}
	}
}
