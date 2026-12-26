package hlclient

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/kit/joined"
)

var (
	appClusterID         = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	legacyEngineID       = regexp.MustCompile(`^[0-9a-f]{8}$`)
	ErrNoAppTeam         = errors.New("no team on this account")
	ErrApprovalRequired  = errors.New("this device needs approval")
	ErrJoinAccountServer = errors.New("the main computer cannot reach the account server")
)

// OpenAppTeam opens one of the signed-in account's teams, using its existing grant on retries.
// The returned id names the engine (empty when this Mac already runs the team in its own home).
func OpenAppTeam(ctx context.Context, home string, key accountsrv.AppKey, id string, device Joining, useOwnHome bool, show func(AppApproval) error) (string, error) {
	client := accountsrv.New(key.Server)
	account, err := client.AppAccount(key.Key)
	if err != nil {
		return "", err
	}
	clusterID := id
	if clusterID == "" && len(account.Clusters) != 0 {
		clusterID = account.Clusters[0].ID
	}
	index := slices.IndexFunc(account.Clusters, func(cluster accountsrv.AppCluster) bool { return cluster.ID == clusterID })
	if !appClusterID.MatchString(clusterID) || index < 0 {
		return "", ErrNoAppTeam
	}
	if runningAppTeam(home) && appTeamGrantOf(home, key.Server, clusterID, account) {
		return "", nil
	}
	engines := home + "-clusters"
	fullEngine := filepath.Join(engines, clusterID)
	if runningAppTeam(fullEngine) {
		if !appTeamGrantOf(fullEngine, key.Server, clusterID, account) {
			return "", ErrNoAppTeam
		}
		return clusterID, nil
	}
	engine := AppEngineHome(home, clusterID)
	if runningAppTeam(engine) {
		if !appTeamGrantOf(engine, key.Server, clusterID, account) {
			return "", ErrNoAppTeam
		}
		return filepath.Base(engine), nil
	}
	if existing := legacyAppEngine(engines, key.Server, clusterID, account); existing != "" {
		return existing, nil
	}
	cluster := account.Clusters[index]
	if cluster.Owner && useOwnHome {
		if _, kept := accountsrv.Load(home); !kept || appTeamGrantOf(home, key.Server, clusterID, account) {
			return "", joinAppTeam(ctx, client, key, home, cluster, device, account, show)
		}
	}
	err = joinAppTeam(ctx, client, key, engine, cluster, device, account, show)
	return filepath.Base(engine), err
}

// AppEngineHome is where the engine of an account team lives. Its name is the first 8 characters of the cluster id, as a link join's
// engine is named: the runner's socket sits inside the home, and a unix socket path holds about 100 characters.
func AppEngineHome(home, clusterID string) string {
	return filepath.Join(home+"-clusters", clusterID[:8])
}

func runningAppTeam(home string) bool {
	if _, ok := joined.Of(home); ok {
		return true
	}
	grant, _ := accountsrv.Load(home)
	own, leading := joined.OwnOf(home)
	// The local board has a device too. A promoted Mac uses the device the team gave it.
	return leading && (grant.Own || grant.AppDeviceID != "" && own.Device == grant.AppDeviceID)
}

func appTeamGrantOf(home, server, cluster string, account accountsrv.AppAccount) bool {
	kept, ok := accountsrv.Load(home)
	if !ok || kept.Cluster != cluster || kept.Server != server {
		return false
	}
	if kept.AppAccountID != "" {
		return kept.AppAccountID == account.Account.ID
	}
	return strings.EqualFold(kept.Email, account.Account.Email)
}

// Find memberships joined before engine homes were named after the account server's cluster id.
func legacyAppEngine(engines, server, cluster string, account accountsrv.AppAccount) string {
	entries, _ := os.ReadDir(engines)
	for _, entry := range entries {
		if !entry.IsDir() || !legacyEngineID.MatchString(entry.Name()) {
			continue
		}
		home := filepath.Join(engines, entry.Name())
		if runningAppTeam(home) && appTeamGrantOf(home, server, cluster, account) {
			return entry.Name()
		}
	}
	return ""
}

func joinAppTeam(ctx context.Context, client *accountsrv.Client, key accountsrv.AppKey, home string, cluster accountsrv.AppCluster, device Joining, account accountsrv.AppAccount, show func(AppApproval) error) error {
	if appTeamGrantOf(home, key.Server, cluster.ID, account) {
		kept, _ := accountsrv.Load(home)
		if !kept.Owner {
			err := finishAppTeam(ctx, home, kept, cluster, device, account.Account.Name, show)
			if !retryAppRegistration(err, cluster.Owner) {
				return err
			}
		}
	}
	err := registerAndJoinAppTeam(ctx, client, key, home, cluster, device, account, show)
	if cluster.Owner && retryAppRegistration(err, ownerApproval) {
		return registerAndJoinAppTeam(ctx, client, key, home, cluster, device, account, show)
	}
	return err
}

func registerAndJoinAppTeam(ctx context.Context, client *accountsrv.Client, key accountsrv.AppKey, home string, cluster accountsrv.AppCluster, device Joining, account accountsrv.AppAccount, show func(AppApproval) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	static, err := accountsrv.StaticKey(home)
	if err != nil {
		return err
	}
	// The server's registration is idempotent on account, cluster and public key, including after a lost response.
	grant, err := client.RegisterAppDevice(key.Key, cluster.ID, kindAt(device.Kind), relay.EncodeKey(static.Public))
	if err != nil {
		return err
	}
	person := ""
	if cluster.Person != nil {
		person = *cluster.Person
	}
	if grant.Device.Person != person {
		return ErrNoAppTeam
	}
	k := accountsrv.Kept{Server: key.Server, Cluster: cluster.ID, Device: grant.Device.ID, Key: grant.Device.Key, Email: account.Account.Email,
		Provider: accountsrv.KnownProvider(grant.Account.Provider), AppAccountID: account.Account.ID}
	if err := accountsrv.Save(home, k); err != nil {
		return err
	}
	return finishAppTeam(ctx, home, k, cluster, device, account.Account.Name, show)
}

func finishAppTeam(ctx context.Context, home string, key accountsrv.Kept, cluster accountsrv.AppCluster, device Joining, name string, show func(AppApproval) error) error {
	needsOwnerApproval := cluster.Person == nil || *cluster.Person == ""
	if needsOwnerApproval && show == nil {
		return ErrApprovalRequired
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	node, err := joined.NodeID(home, nil)
	if err != nil {
		return err
	}
	device.Node = node
	if needsOwnerApproval {
		return approveOwnerAppTeam(ctx, home, key, device, show)
	}
	device.Name = accountsrv.ProfileName(name)
	if device.Name == "" {
		device.Name = appName(key.Email)
	}
	_, _, err = joinWith(ctx, home, key, device, show)
	return err
}

func appName(email string) string {
	local, _, _ := strings.Cut(email, "@")
	words := strings.FieldsFunc(local, func(ch rune) bool { return strings.ContainsRune("._-", ch) || unicode.IsSpace(ch) })
	for index, word := range words {
		letters := []rune(word)
		letters[0] = unicode.ToUpper(letters[0])
		words[index] = string(letters)
	}
	name := []rune(strings.Join(words, " "))
	if len(name) == 0 {
		return "Person"
	}
	return strings.TrimSpace(string(name[:min(len(name), 64)]))
}
