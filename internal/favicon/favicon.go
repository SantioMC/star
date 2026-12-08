package favicon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const MaxSize = 512 * 1024
const fetchTimeout = 8 * time.Second

var allowedTypes = []string{"image/x-icon", "image/png", "image/jpeg", "image/webp"}

var errTooLarge = errors.New("response is larger than the icon size limit")

func DetectType(data []byte) (string, bool) {
	contentType := http.DetectContentType(data)
	return contentType, slices.Contains(allowedTypes, contentType)
}

// Fetch tries the site's /favicon.ico and then each of the page's <link rel="icon"> tags; any redirect,
// error status, oversized body or disallowed format counts as having no favicon.
func Fetch(ctx context.Context, client *http.Client, pageURL string) ([]byte, string, bool) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	page, err := url.Parse(pageURL)
	if err != nil {
		return nil, "", false
	}

	root := &url.URL{Scheme: page.Scheme, Host: page.Host, Path: "/favicon.ico"}
	if data, contentType, ok := fetchIcon(ctx, client, root.String()); ok {
		return data, contentType, true
	}

	body, err := get(ctx, client, page.String())
	if err != nil {
		return nil, "", false
	}

	for _, href := range iconHrefs(body) {
		resolved, err := page.Parse(href)
		if err != nil || (resolved.Scheme != "http" && resolved.Scheme != "https") {
			continue
		}

		if data, contentType, ok := fetchIcon(ctx, client, resolved.String()); ok {
			return data, contentType, true
		}
	}

	return nil, "", false
}

func fetchIcon(ctx context.Context, client *http.Client, iconURL string) ([]byte, string, bool) {
	data, err := get(ctx, client, iconURL)
	if err != nil || len(data) == 0 {
		return nil, "", false
	}

	contentType, ok := DetectType(data)
	return data, contentType, ok
}

func get(ctx context.Context, client *http.Client, target string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}

	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, fmt.Errorf("unexpected status %d", response.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, MaxSize+1))
	if err != nil {
		return nil, err
	}

	if len(data) > MaxSize {
		return nil, errTooLarge
	}

	return data, nil
}

func iconHrefs(document []byte) []string {
	tokenizer := html.NewTokenizer(bytes.NewReader(document))
	hrefs := []string{}

	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return hrefs
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokenizer.Token()
			if token.Data != "link" {
				continue
			}

			rel, href := "", ""
			for _, attribute := range token.Attr {
				switch attribute.Key {
				case "rel":
					rel = strings.ToLower(attribute.Val)
				case "href":
					href = strings.TrimSpace(attribute.Val)
				}
			}

			if href != "" && slices.Contains(strings.Fields(rel), "icon") {
				hrefs = append(hrefs, href)
			}
		}
	}
}
