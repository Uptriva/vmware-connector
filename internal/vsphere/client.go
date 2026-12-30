package vsphere

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Client struct {
	base     string
	username string
	password string
	client   *http.Client

	mu      sync.Mutex
	session string
}

func NewClient(baseURL, username, password string, insecureSkipVerify bool, timeout time.Duration) *Client {
	transport := &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 8 * time.Second}).DialContext,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: timeout,
		MaxIdleConns:          8,
		IdleConnTimeout:       30 * time.Second,
	}
	if insecureSkipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return &Client{
		base:     strings.TrimRight(baseURL, "/") + "/api",
		username: username,
		password: password,
		client:   &http.Client{Transport: transport, Timeout: timeout},
	}
}

func (c *Client) authenticate() (string, error) {
	req, err := http.NewRequest("POST", c.base+"/session", bytes.NewReader([]byte{}))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(c.username, c.password)
	res, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8192))
	if err != nil {
		return "", err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if msg == "" {
			msg = res.Status
		}
		return "", fmt.Errorf("vsphere session auth: %s", msg)
	}
	var token string
	if err := json.Unmarshal(body, &token); err == nil && token != "" {
		return token, nil
	}
	token = strings.Trim(strings.TrimSpace(string(body)), "\"")
	if token == "" {
		return "", fmt.Errorf("vsphere session auth returned empty token")
	}
	return token, nil
}

func (c *Client) getWithSession(session, path string, out any) (int, error) {
	req, err := http.NewRequest("GET", c.base+path, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("vmware-api-session-id", session)
	res, err := c.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return res.StatusCode, err
	}
	if res.StatusCode == 401 {
		return res.StatusCode, fmt.Errorf("session expired")
	}
	if res.StatusCode >= 300 {
		return res.StatusCode, fmt.Errorf("vsphere api %s returned %d: %s", path, res.StatusCode, strings.TrimSpace(string(body[:min(len(body), 200)])))
	}
	return res.StatusCode, json.Unmarshal(body, out)
}

func (c *Client) list(path string) ([]map[string]any, error) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == "" {
		fresh, err := c.authenticate()
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		c.session = fresh
		c.mu.Unlock()
		session = fresh
	}
	var out []map[string]any
	status, err := c.getWithSession(session, path, &out)
	if err == nil {
		return out, nil
	}
	if status != 401 {
		return nil, err
	}
	fresh, authErr := c.authenticate()
	if authErr != nil {
		return nil, err
	}
	c.mu.Lock()
	c.session = fresh
	c.mu.Unlock()
	if _, err := c.getWithSession(fresh, path, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) Hosts() ([]map[string]any, error) {
	return c.list("/vcenter/host")
}

func (c *Client) VMs() ([]map[string]any, error) {
	return c.list("/vcenter/vm")
}

func (c *Client) Datastores() ([]map[string]any, error) {
	return c.list("/vcenter/datastore")
}

func Str(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func Float(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
