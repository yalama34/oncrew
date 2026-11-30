package dockerpreview

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/yalama34/orchestrator/internal/preview"
)

type Client struct {
	origin string
	http   *http.Client
}

func NewClient(origin string) (*Client, error) {
	if _, err := preview.ParseOrigin(origin); err != nil {
		return nil, err
	}
	return &Client{origin: origin, http: &http.Client{
		Timeout:       12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c *Client) Request(ctx context.Context, method string, runID, id uuid.UUID, port int, bundle []byte) (int, []byte, error) {
	url := c.origin + "/runs/" + runID.String() + "/sessions"
	if method == http.MethodPost {
		url += "?port=" + strconv.Itoa(port)
	} else {
		url += "/" + id.String()
	}
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(bundle))
	if err != nil {
		return 0, nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	return resp.StatusCode, body, err
}
