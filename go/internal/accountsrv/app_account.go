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

// CommitAuthor is the name and email a commit is made as.
type CommitAuthor struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// GitHubLogin is the GitHub account a GitHub sign-in of the account came from.
type GitHubLogin struct {
	ID    string `json:"id"`
	Login string `json:"login"`
}

// AppAccount is the public part of a Mac app sign-in.
type AppAccount struct {
	Account struct {
		ID string `json:"id"`
		Account
		Name string `json:"name,omitempty"`
		// GitHub is the GitHub account of a GitHub sign-in, nil for another sign-in.
		GitHub *GitHubLogin `json:"github"`
		// Author is the commit author the person typed, nil for none; DefaultAuthor is what commits carry without one.
		Author        *CommitAuthor `json:"author"`
		DefaultAuthor CommitAuthor  `json:"default_author"`
	} `json:"account"`
	Clusters []AppCluster `json:"clusters"`
	// Joined is the team an invite ticket carried through the sign-in accepted; "" when none did.
	Joined string `json:"joined,omitempty"`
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

func (c *Client) finishApp(body map[string]any) (AppAccount, AppKey, error) {
	var out struct {
		AppAccount
		Key string `json:"account_key"`
	}
	if err := c.call("POST", "/v1/signin/token", "", body, &out); err != nil {
		return AppAccount{}, AppKey{}, err
	}
	if out.Key == "" || !out.valid() {
		return AppAccount{}, AppKey{}, errors.New("account server: incomplete app sign-in")
	}
	out.preferMemberships()
	return out.AppAccount, AppKey{Server: c.Base, Key: out.Key}, nil
}

// Handoff is what an invite page's one-time code stands for, read without spending it.
type Handoff struct {
	Email    string `json:"email"`
	Provider string `json:"provider"`
	Team     string `json:"team"`
	Role     string `json:"role"`
	Inviter  string `json:"inviter,omitempty"`
}

// LookHandoff reads who a handoff code signs in and for which team. The code is not spent.
func (c *Client) LookHandoff(code, cluster string) (Handoff, error) {
	var out Handoff
	if err := c.call("POST", "/v1/signin/handoff/look", "", map[string]any{"code": code, "cluster": cluster}, &out); err != nil {
		return Handoff{}, err
	}
	if out.Email == "" {
		return Handoff{}, errors.New("account server: incomplete handoff")
	}
	return out, nil
}

// FinishAppHandoff spends a handoff code from the invite page for the app sign-in, as FinishAppSignIn does for a loopback code.
func (c *Client) FinishAppHandoff(code, cluster string) (AppAccount, AppKey, error) {
	return c.finishApp(map[string]any{"app": true, "handoff": code, "cluster": cluster})
}

func (c *Client) FinishAppSignIn(code, verifier string) (AppAccount, AppKey, error) {
	return c.finishApp(map[string]any{"code": code, "code_verifier": verifier, "app": true})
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

// CommitAuthor is the author commits of the account carry: the typed one, else the default its sign-in gives; false when the server
// named neither.
func (a AppAccount) CommitAuthor() (CommitAuthor, bool) {
	if a.Account.Author != nil && a.Account.Author.Email != "" {
		return *a.Account.Author, true
	}
	return a.Account.DefaultAuthor, a.Account.DefaultAuthor.Email != ""
}

// SetAuthor keeps author as the account's typed commit author, on every device of the person.
func (c *Client) SetAuthor(key string, author CommitAuthor) (AppAccount, error) {
	var out AppAccount
	return out, c.call("PUT", "/v1/account/author", key, author, &out)
}

// ClearAuthor drops the account's typed commit author, so commits carry the default again.
func (c *Client) ClearAuthor(key string) (AppAccount, error) {
	var out AppAccount
	return out, c.call("DELETE", "/v1/account/author", key, nil, &out)
}
