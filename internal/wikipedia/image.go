package wikipedia

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const imageWidth = 1280

var separating = map[string]bool{"br": true, "p": true, "div": true, "li": true, "ul": true, "ol": true, "td": true, "th": true, "tr": true, "table": true}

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
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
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
	if out.Error.Code != "" || len(out.Query.Pages) == 0 {
		return Image{}, fmt.Errorf("commons returned no page for the image, error code %q", out.Error.Code)
	}
	if len(out.Query.Pages[0].ImageInfo) == 0 {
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
	root, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return ""
	}
	var text strings.Builder
	writeVisible(&text, root)
	return strings.Join(strings.Fields(text.String()), " ")
}

func writeVisible(text *strings.Builder, node *html.Node) {
	if node.Type == html.TextNode {
		text.WriteString(node.Data)
		return
	}
	if isHidden(node) {
		return
	}
	separate := separating[node.Data]
	if separate {
		text.WriteString(" ")
	}
	for child := range node.ChildNodes() {
		writeVisible(text, child)
	}
	if separate {
		text.WriteString(" ")
	}
}

func isHidden(node *html.Node) bool {
	if node.Data == "style" || node.Data == "script" {
		return true
	}
	for _, attribute := range node.Attr {
		style := strings.ToLower(strings.ReplaceAll(attribute.Val, " ", ""))
		if attribute.Key == "style" && strings.Contains(style, "display:none") {
			return true
		}
	}
	return false
}
