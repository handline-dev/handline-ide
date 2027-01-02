package accountsrv

import (
	"errors"
	"net/url"
	"sort"
	"strings"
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

// AppKey is the Mac app's account key, and whose account it is.
type AppKey struct {
	Server   string
	Key      string
	Email    string
	Provider string
}

// LoadAppKey is home's app key; false when it has none, or is signing out of it.
func LoadAppKey(home string) (AppKey, bool) {
	r := read(home, appKeyName)
	if !r.usable() || Check(r.Server) != nil {
		return AppKey{}, false
	}
	return AppKey{Server: r.Server, Key: r.Key, Email: r.Email, Provider: r.Provider}, true
}

// SaveAppKey keeps the key of a finished app sign-in; refused while a sign-out is owed, or the account is suspended.
func SaveAppKey(home string, key AppKey) error {
	_, err := step(home, appKeyName, redeemed, nil, func(r *record) {
		r.Kept = Kept{Server: key.Server, Key: key.Key, Email: key.Email, Provider: key.Provider}
	})
	return err
}

// KeepAppAccount keeps whose account key is, as a good answer of the server names it.
func KeepAppAccount(home, key string, account Account) error {
	_, err := step(home, appKeyName, accepted, func(r record) bool { return r.Key == key }, func(r *record) {
		r.Email, r.Provider = account.Email, KnownProvider(account.Provider)
	})
	return err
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
	return out.AppAccount, AppKey{Server: c.Base, Key: out.Key, Email: out.Account.Email, Provider: KnownProvider(out.Account.Provider)}, nil
}

// Handoff is what an invite page's one-time code stands for, read without spending it.
type Handoff struct {
	Email    string `json:"email"`
	Provider string `json:"provider"`
	Role     string `json:"role"`
	Inviter  string `json:"inviter,omitempty"`
}

// LookHandoff reads who a handoff code signs in. The code is not spent.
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
		err = errors.New("account server: incomplete team grant")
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
