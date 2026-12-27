package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client calls the stable API with an access token: a settings token for projects, environments, tenant levels and
// roles.
type Client struct {
	base  string
	token string
	agent string
	http  *http.Client
}

// NewClient is the API at base (https://flags.example.com), with the token sent as a bearer token and the provider's
// version as the user agent.
func NewClient(base, token, version string) *Client {
	return &Client{base: strings.TrimRight(base, "/") + "/api/v1", token: token, agent: "terraform-provider-companyflags/" + version,
		http: &http.Client{Timeout: 60 * time.Second}}
}

// APIError is the API's answer to what it refused: { error, code }.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("%s (%d %s)", e.Message, e.Status, e.Code) }

// IsNotFound says whether err is the API's 404: the thing isn't there (any more).
func IsNotFound(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

// PendingError is a change that waits for review: the environment needs approvals, so the API filed a request.
type PendingError struct{ Requests []int64 }

func (e *PendingError) Error() string {
	ids := make([]string, len(e.Requests))
	for i, r := range e.Requests {
		ids[i] = fmt.Sprint(r)
	}
	return fmt.Sprintf("the change waits for review (request %s): approve it in CompanyFlags, then apply again", strings.Join(ids, ", "))
}

// PathOf joins the parts of an address, each escaped.
func PathOf(parts ...string) string {
	escaped := make([]string, len(parts))
	for i, p := range parts {
		escaped[i] = url.PathEscape(p)
	}
	return "/" + strings.Join(escaped, "/")
}

// InProject is a path in a project: /projects/<project>/<parts…>, each escaped.
func InProject(project string, parts ...string) string {
	return PathOf(append([]string{"projects", project}, parts...)...)
}

// Do sends body as JSON (nil: none) and decodes the answer into out (nil: ignored). A 202 is a PendingError; any
// answer of 400 and above an APIError.
func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.agent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		if json.Unmarshal(raw, &e) != nil || e.Error == "" {
			e.Error = strings.TrimSpace(string(raw))
		}
		return &APIError{Status: res.StatusCode, Code: e.Code, Message: e.Error}
	}
	if res.StatusCode == http.StatusAccepted {
		var p struct {
			Request  *int64  `json:"request"`
			Requests []int64 `json:"requests"`
		}
		_ = json.Unmarshal(raw, &p)
		if p.Request != nil {
			p.Requests = append(p.Requests, *p.Request)
		}
		return &PendingError{Requests: p.Requests}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}
