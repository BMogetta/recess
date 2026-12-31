// Package gif searches GIPHY for the chat GIF picker. The API key stays in
// chat-service: the browser only talks to our endpoint and loads the media
// from GIPHY's CDN.
package gif

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

// DefaultBaseURL is GIPHY's REST API.
const DefaultBaseURL = "https://api.giphy.com"

// Rating is the content rating every request asks for. GIPHY's "pg" returns
// G and PG content only.
const Rating = "pg"

// PageSize is the number of GIFs per page. Offsets are multiples of it, so
// the cache holds a bounded set of pages per query.
const PageSize = 24

// MaxOffset is the last page offset served. Each page costs one call of the
// app-wide hourly budget, so players get a few pages, not the catalogue.
const MaxOffset = 4 * PageSize

// maxTitle caps a GIF title in runes; it is alt text, not content.
const maxTitle = 140

// maxBody caps how much of an upstream response is read.
const maxBody = 2 << 20

// Gif is one GIF as the picker shows it and a message stores it. The URLs
// are GIPHY's, unmodified (GIPHY's terms forbid altering them).
type Gif struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	StillURL string `json:"still_url"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// Page is one page of search or trending results. NextOffset is nil on the
// last page served.
type Page struct {
	Items      []Gif `json:"items"`
	NextOffset *int  `json:"next_offset,omitempty"`
}

// ErrUpstreamLimited means GIPHY refused the call for its own rate limit.
var ErrUpstreamLimited = errors.New("giphy rate limited")

// ErrUpstream means GIPHY answered with an error or an unreadable body.
var ErrUpstream = errors.New("giphy request failed")

// idPattern is a GIPHY id. Ids from GIPHY that do not match are dropped, and
// a message may only reference an id that matches.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)

// ValidID reports whether id has the shape of a GIPHY id.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// mediaHost is the set of GIPHY media CDN hosts the Content Security Policy
// allows (infra/traefik/config/security.yml). A GIF served from any other
// host is dropped, so the page never asks the browser for an origin the CSP
// blocks.
var mediaHost = regexp.MustCompile(`^(media[0-4]?|i)\.giphy\.com$`)

// client calls GIPHY's search and trending endpoints.
type client struct {
	http    *http.Client
	baseURL string
	apiKey  string
}

func newClient(baseURL, apiKey string) *client {
	return &client{
		http:    &http.Client{Timeout: 5 * time.Second},
		baseURL: baseURL,
		apiKey:  apiKey,
	}
}

type giphyImage struct {
	URL    string `json:"url"`
	Webp   string `json:"webp"`
	Width  string `json:"width"`
	Height string `json:"height"`
}

type giphyResponse struct {
	Data []struct {
		ID     string `json:"id"`
		Title  string `json:"title"`
		Images struct {
			FixedWidth      giphyImage `json:"fixed_width"`
			FixedWidthStill giphyImage `json:"fixed_width_still"`
		} `json:"images"`
	} `json:"data"`
	Pagination struct {
		TotalCount int `json:"total_count"`
		Count      int `json:"count"`
		Offset     int `json:"offset"`
	} `json:"pagination"`
}

// fetch calls /v1/gifs/search (q set) or /v1/gifs/trending (q empty).
// Errors never carry the request URL, which holds the API key, nor the
// response body.
func (c *client) fetch(ctx context.Context, q, lang string, offset int) (Page, error) {
	params := url.Values{}
	params.Set("api_key", c.apiKey)
	params.Set("limit", strconv.Itoa(PageSize))
	params.Set("offset", strconv.Itoa(offset))
	params.Set("rating", Rating)
	endpoint := "/v1/gifs/trending"
	if q != "" {
		endpoint = "/v1/gifs/search"
		params.Set("q", q)
		if lang != "" {
			params.Set("lang", lang)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return Page{}, fmt.Errorf("%w: build request", ErrUpstream)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// *url.Error repeats the URL, and with it the key: keep only the cause.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return Page{}, fmt.Errorf("%w: %w", ErrUpstream, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		_ = resp.Body.Close()
	}()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return Page{}, ErrUpstreamLimited
	case resp.StatusCode != http.StatusOK:
		return Page{}, fmt.Errorf("%w: status %d", ErrUpstream, resp.StatusCode)
	}
	var body giphyResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body); err != nil {
		return Page{}, fmt.Errorf("%w: decode response", ErrUpstream)
	}
	page := Page{Items: make([]Gif, 0, len(body.Data))}
	for _, d := range body.Data {
		g, ok := toGif(d.ID, d.Title, d.Images.FixedWidth, d.Images.FixedWidthStill)
		if ok {
			page.Items = append(page.Items, g)
		}
	}
	// The next page starts one PageSize after the requested offset, not
	// after GIPHY's count: a short page would otherwise give an offset off
	// the page grid, which Search rejects.
	next := offset + PageSize
	if body.Pagination.Count > 0 && next < body.Pagination.TotalCount && next <= MaxOffset {
		page.NextOffset = &next
	}
	return page, nil
}

// toGif keeps a result only when it has a usable id, an animated and a still
// rendition on an allowed media host, and a size.
func toGif(id, title string, anim, still giphyImage) (Gif, bool) {
	if !ValidID(id) {
		return Gif{}, false
	}
	animURL := anim.Webp
	if animURL == "" {
		animURL = anim.URL
	}
	if !allowedMediaURL(animURL) || !allowedMediaURL(still.URL) {
		return Gif{}, false
	}
	w, errW := strconv.Atoi(anim.Width)
	h, errH := strconv.Atoi(anim.Height)
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return Gif{}, false
	}
	if r := []rune(title); len(r) > maxTitle {
		title = string(r[:maxTitle])
	}
	return Gif{ID: id, Title: title, URL: animURL, StillURL: still.URL, Width: w, Height: h}, true
}

// allowedMediaURL reports whether raw is an https URL on a GIPHY media host.
func allowedMediaURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	return mediaHost.MatchString(u.Hostname())
}
