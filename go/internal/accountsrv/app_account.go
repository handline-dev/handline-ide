package accountsrv

import (
	"encoding/json"
	"errors"
	"net/url"
	"sort"
	"strings"

	"github.com/handline/handline/go/kit/protected"
)

type AppCluster struct {
	ID     string  `json:"id"`
	Owner  bool    `json:"owner"`
	Person *string `json:"person"`
}

// AppAccount is the public part of a Mac app sign-in.
type AppAccount struct {
	Account struct {
		ID string `json:"id"`
		Account
		Name string `json:"name,omitempty"`
	} `json:"account"`
	Clusters []AppCluster `json:"clusters"`
}

// ProfileName fits a provider's profile name into the cluster's single-line display name.
func ProfileName(name string) string {
	parts := strings.FieldsFunc(name, func(char rune) bool { return char == '\r' || char == '\n' || char == '\t' })
	letters := []rune(strings.TrimSpace(strings.Join(parts, " ")))
	return strings.TrimSpace(string(letters[:min(len(letters), 64)]))
}

const appKeyName = "app-account"

type AppKey struct {
	Server string `json:"server"`
	Key    string `json:"key"`
}

func LoadAppKey(home string) (AppKey, bool) {
	raw, ok := protected.New(home).Get(NS, appKeyName)
	var kept AppKey
	if !ok || json.Unmarshal([]byte(raw), &kept) != nil || kept.Key == "" || Check(kept.Server) != nil {
		return AppKey{}, false
	}
	return kept, true
}

func SaveAppKey(home string, key AppKey) error {
	raw, err := json.Marshal(key)
	if err != nil {
		return err
	}
	return protected.New(home).Put(NS, appKeyName, string(raw))
}

func ForgetAppKey(home string) error {
	return protected.New(home).Delete(NS, appKeyName)
}

func (c *Client) FinishAppSignIn(code, verifier string) (AppAccount, AppKey, error) {
	var out struct {
		AppAccount
		Key string `json:"account_key"`
	}
	body := map[string]any{"code": code, "code_verifier": verifier, "app": true}
	if err := c.call("POST", "/v1/signin/token", "", body, &out); err != nil {
		return AppAccount{}, AppKey{}, err
	}
	if out.Key == "" || !out.valid() {
		return AppAccount{}, AppKey{}, errors.New("account server: incomplete app sign-in")
	}
	out.preferMemberships()
	return out.AppAccount, AppKey{Server: c.Base, Key: out.Key}, nil
}

func (c *Client) AppAccount(key string) (AppAccount, error) {
	var out AppAccount
	err := c.call("GET", "/v1/account", key, nil, &out)
	if err == nil && !out.valid() {
		err = errors.New("account server: incomplete account")
	}
	out.preferMemberships()
	return out, err
}

func (a AppAccount) preferMemberships() {
	sort.SliceStable(a.Clusters, func(left, right int) bool {
		return !a.Clusters[left].Owner && a.Clusters[right].Owner
	})
}

func (a AppAccount) valid() bool {
	return a.Account.ID != "" && a.Account.Email != "" && a.Clusters != nil
}

func (c *Client) RevokeAppKey(key string) error {
	err := c.call("DELETE", "/v1/account/key", key, nil, nil)
	if Is(err, "unauthorized") {
		return nil
	}
	return err
}

func (c *Client) RegisterAppDevice(key, cluster, kind, publicKey string) (Grant, error) {
	var out Grant
	err := c.call("POST", "/v1/clusters/"+url.PathEscape(cluster)+"/devices", key,
		map[string]any{"kind": kind, "enc_pub": publicKey}, &out)
	if err == nil && (out.Cluster != cluster || out.Device.ID == "" || out.Device.Key == "" || out.Device.Owner) {
		err = errors.New("account server: incomplete cluster grant")
	}
	return out, err
}
