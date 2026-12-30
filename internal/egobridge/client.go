package egobridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type ClientConfig struct{ BaseURL, Token string }
type Client struct {
	base  *url.URL
	token string
	http  *http.Client
}
type RemoteSession struct {
	ID     string
	Socket *websocket.Conn
	client *Client
	once   sync.Once
}

func NewClient(cfg ClientConfig) (*Client, error) {
	base, err := BaseURL(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	if len(cfg.Token) < 32 {
		return nil, errors.New("Ego bridge pairing token must contain at least 32 characters")
	}
	return &Client{base: base, token: cfg.Token, http: &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base.String()+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	return c.http.Do(req)
}

func (c *Client) Start(ctx context.Context, request LaunchRequest) (*RemoteSession, error) {
	response, err := c.request(ctx, "POST", "/v1/sessions", request)
	if err != nil {
		return nil, errors.New("Ego Windows bridge is unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("Ego Windows bridge refused session (HTTP %d); check bridge health and its local log", response.StatusCode)
	}
	var result struct {
		ID string `json:"id"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&result); err != nil || !idPattern.MatchString(result.ID) {
		return nil, errors.New("invalid Ego bridge session response")
	}
	session := &RemoteSession{ID: result.ID, client: c}
	headers := http.Header{"Authorization": []string{"Bearer " + c.token}}
	dialer := websocket.Dialer{Proxy: nil, HandshakeTimeout: 20 * time.Second, ReadBufferSize: 64 << 10, WriteBufferSize: 64 << 10}
	session.Socket, _, err = dialer.DialContext(ctx, websocketURL(c.base, "/v1/sessions/"+result.ID+"/cdp"), headers)
	if err != nil {
		session.Close()
		return nil, errors.New("Ego bridge CDP connection failed")
	}
	session.Socket.SetReadLimit(32 << 20)
	return session, nil
}

func (s *RemoteSession) Close() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		if s.Socket != nil {
			_ = s.Socket.Close()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		response, err := s.client.request(ctx, "DELETE", "/v1/sessions/"+s.ID, nil)
		if err == nil {
			response.Body.Close()
		}
	})
}
