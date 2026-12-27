// Package supervisor asks Home Assistant's Supervisor for the address under
// which FamilyCloud is reachable in the home network.
package supervisor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	Token string
	Base  string
	http  http.Client
}

func New(token string) *Client {
	return &Client{Token: token, Base: "http://supervisor", http: http.Client{Timeout: 5 * time.Second}}
}

func (c *Client) get(path string, into any) error {
	req, err := http.NewRequest(http.MethodGet, c.Base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("supervisor: status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(&struct {
		Data any `json:"data"`
	}{into})
}

// BaseURL returns e.g. "http://192.168.178.20:8090", or "" if unknown.
func (c *Client) BaseURL() string {
	if c.Token == "" {
		return ""
	}
	var net struct {
		Interfaces []struct {
			Primary bool `json:"primary"`
			Enabled bool `json:"enabled"`
			IPv4    struct {
				Address []string `json:"address"`
			} `json:"ipv4"`
		} `json:"interfaces"`
	}
	if err := c.get("/network/info", &net); err != nil {
		return ""
	}
	port := 8090
	var self struct {
		Network map[string]*int `json:"network"`
	}
	if c.get("/addons/self/info", &self) == nil && self.Network["8090/tcp"] != nil {
		port = *self.Network["8090/tcp"]
	}
	for _, primary := range []bool{true, false} {
		for _, i := range net.Interfaces {
			if i.Primary == primary && len(i.IPv4.Address) > 0 {
				ip, _, _ := strings.Cut(i.IPv4.Address[0], "/")
				return fmt.Sprintf("http://%s:%d", ip, port)
			}
		}
	}
	return ""
}
