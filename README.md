# phctl

Command-line interface for managing [PidginHost](https://pidginhost.com) cloud resources.

## Installation

### Quick install (Linux & macOS)

```bash
curl -fsSL https://raw.githubusercontent.com/pidginhost/phctl/main/scripts/install.sh | sh
```

To install a specific version:

```bash
curl -fsSL https://raw.githubusercontent.com/pidginhost/phctl/main/scripts/install.sh | VERSION=v0.4.1 sh
```

### From binary releases

Download the latest release for your platform from the [Releases](https://github.com/pidginhost/phctl/releases) page.

### From source

```bash
go install github.com/pidginhost/phctl@latest
```

## Authentication

```bash
# Browser-based login (interactive)
phctl auth login

# Direct token (CI/CD pipelines, scripts)
phctl auth login --token <token>

# Or use environment variables (best for CI)
export PIDGINHOST_API_TOKEN=your-token
```

Other auth commands:

```bash
phctl auth init       # interactive token prompt
echo "$TOKEN" | phctl auth set   # read the token from stdin
phctl auth status     # show current auth
```

Config is stored at `~/.config/phctl/config.yaml`. Environment variables take precedence.

### Several accounts

With one account you can skip this section. If you work with several, give each
extra one a name when you log in:

```bash
phctl auth login --context client-x            # add a connection, or renew its token
phctl context list                             # names, accounts and the active one
phctl context use client-x                     # make it the active one
phctl context delete client-x                  # remove it from this machine
phctl compute server list --context default    # use a connection for one command
```

Your first login is called `default`. A new connection does not become active
until you run `context use`, and a login never replaces a connection with one
for a different account unless you add `-f`. Confirmation prompts show the
account they apply to.

phctl uses the first of these that is set:

1. `--context NAME`
2. `PIDGINHOST_API_TOKEN`
3. `PHCTL_CONTEXT`
4. the connection chosen with `phctl context use`
5. `default`

Each extra connection remembers the server it was created on. `--context`
ignores both `PIDGINHOST_API_TOKEN` and `PIDGINHOST_API_URL`, so if `default`
is on another server, set `api_url` in the config file instead of the variable.

Versions before v0.23.0 only know `default`. If one of them saves the config
file, it drops the other connections.

## Usage

```
phctl <resource> <command> [flags]
```

### Global flags

| Flag | Description |
|------|-------------|
| `-o, --output` | Output format: `table` (default), `json`, `yaml` |
| `-f, --force` | Skip confirmation prompts |
| `--context` | Use a saved connection for this command |

`-o json` / `-o yaml` applies to every command that reports a resource — reads
(`list`, `get`) and writes alike, so `compute server create -o json` emits the
created object rather than a sentence. Commands whose only result is a side
effect (`delete`, `power`, snapshot queueing), interactive prompts, and progress
narration stay human-readable; progress goes to stderr, so stdout under
`-o json` is safe to pipe. YAML uses the same field names, values and types
as JSON. If JSON shows a price as `"12.50"`, YAML keeps it as a string.

### Resources

| Command | Alias | Description |
|---------|-------|-------------|
| `phctl auth` | | Authentication |
| `phctl context` | | Saved connections, for several accounts |
| `phctl account` | | Profile, SSH keys, companies, API tokens, email history |
| `phctl compute` | `c` | Servers, volumes, firewalls, IPs, networks, gateways, snapshots |
| `phctl email` | | Email sending: services, domains, credentials, suppressions, messages, send |
| `phctl domain` | `dns` | Domains, TLDs, registrants, nameservers, transfers |
| `phctl kubernetes` | `k8s` | Clusters, pools, nodes, LB firewall, port forwards, HTTP/TCP/UDP routes |
| `phctl storage` | | S3 buckets: quota, visibility, credentials |
| `phctl billing` | `bill` | Funds, deposits, invoices, services, subscriptions |
| `phctl dedicated` | `ded` | Dedicated servers |
| `phctl freedns` | `fdns` | FreeDNS domains and records |
| `phctl hosting` | `host` | Web and static hosting services |
| `phctl static` | | [Publish a static site, inspect releases, keep earlier versions and roll back](docs/static-hosting.md) |
| `phctl support` | | Support tickets and departments |
| `phctl update` | | Self-update to latest version |

### Examples

```bash
# List servers
phctl compute server list

# Create a server
phctl compute server create --image ubuntu-22 --package starter

# Create a server with a brand-new public IPv4, or with one you already own
phctl compute server create --image ubuntu-22 --package starter --new-ipv4
phctl compute server create --image ubuntu-22 --package starter --public-ip 203.0.113.7

# Same for IPv6 (--new-ipv6 allocates, --public-ipv6 attaches one you own)
phctl compute server create --image ubuntu-22 --package starter --new-ipv6

# Attach an IPv4 you own to a running server, restarting it so the guest sees it
phctl compute server attach-ipv4 123 --ipv4 203.0.113.7 --reboot

# Detach addresses again
phctl compute server detach-ipv4 123 --ipv4 203.0.113.7
phctl compute server detach-ipv6 123

# Change a server's package (restarts the server; asks first unless -f)
phctl compute server resize 123 --package cloudv-2

# Choose a dedicated CPU generation. The move is permanent and changes the price.
# A running server restarts once after the move. A stopped server stays stopped.
phctl compute generation list
phctl compute server modify-generation 123 --generation GENERATION_SLUG

# List volume products and choose a slug for PRODUCT_SLUG below
phctl compute volume products

# Create paid storage (asks first; use --force in scripts)
phctl compute volume create --server 123 --size 20 --product PRODUCT_SLUG --alias data

# Get server details as JSON
phctl compute server get 123 -o json

# Machine-readable create
phctl compute server create --image ubuntu-22 --package starter -o json | jq .id

# Manage Kubernetes clusters
phctl k8s cluster list
phctl k8s cluster kubeconfig my-cluster
phctl k8s cluster kubeconfig 42 --regenerate   # invalidates every existing copy

# Cluster settings: rename, delete protection, feature set
phctl k8s cluster update 42 --name prod
phctl k8s cluster update 42 --protected
phctl k8s cluster update 42 --features cert-manager,metrics-server   # replaces the set

# Cluster features and cloud VM access
phctl k8s cluster upgrade-feature 42 --feature cert-manager
phctl k8s cluster toggle-vm-access 42          # flips the setting; run twice to undo
phctl k8s cluster eligible-vms 42              # empty while VM access is off

# Resource pools and their nodes
phctl k8s pool get 42 3
phctl k8s pool resize 42 3 --size 4            # add billable nodes
phctl k8s pool resize 42 3 --size 2 --accept-local-data-loss  # remove nodes and their local data
phctl k8s node get 42 3 11
phctl k8s node metrics 42 3 11
phctl k8s node rrd 42 3 11 --timeframe week

# Load balancer port forwards (lb-firewall governs who may reach them)
phctl k8s port-forward list 42
phctl k8s port-forward create 42 --internal-ip 10.0.0.50 --port 8080 --protocol tcp
phctl k8s port-forward update 42 9 --port 9090   # sends only the flags you pass
phctl k8s port-forward delete 42 9

# Load balancer firewall
phctl k8s lb-firewall list 42
phctl k8s lb-firewall create 42 --direction in --action ACCEPT --protocol tcp --dport 443
phctl k8s lb-firewall update 42 5 --dport 8443 # sends only the flags you pass
phctl k8s lb-firewall delete 42 5

# Load balancer upgrade: shows the plan, asks, then applies it
phctl k8s cluster upgrade-lb 42 --dry-run
phctl k8s cluster upgrade-lb 42

# WireGuard encryption of cluster traffic (workloads must be restarted afterwards)
phctl k8s cluster encryption show 42
phctl k8s cluster encryption enable 42 --acknowledge-workload-restart

# Reboot one node, and follow or retry a blocked drain
phctl k8s node reboot 42 3 11 --accept-local-data-loss
phctl k8s node operation list 42

# Gateway routes
phctl k8s http-route get 42 4
phctl k8s http-route update 42 4 --path-prefix /api   # partial: omitted fields keep their value
phctl k8s tcp-route create 42 --name pg --port 5432 \
  --backend pg-svc --backend-port 5432 --backend-namespace database

# Domain management
phctl domain registrant list                  # the saved contacts to register with
# Omit --years to use the default registration period.
phctl domain create example.ro --years 1 --registrant-id 12 \
  --nameservers ns1.example.com,ns2.example.com
phctl domain check example.ro
phctl domain renew example.ro --years 2 -o json
# If the API does not confirm registration or renewal, check the domain before retrying.
phctl domain get example.ro

# Hosting lists web services by default. Use --type all to include static services.
# Static services show billing and hosting separately, including any reason for a pause.
phctl hosting service list --type all
phctl hosting service list --type static
phctl hosting service get 7

# Server operations
phctl compute server usage 42
phctl compute server activity 42
phctl compute server boot-isos 42            # per-server: compatibility depends on its disk/RAM
phctl compute server rescue enter 42          # default rescue image; --iso <slug> for another
phctl compute server rescue exit 42
phctl compute server retry-provision 42

# A server's public interface (addresses are platform-assigned; firewall is not)
phctl compute server public-interface get 42
phctl compute server public-interface set 42 --firewall web --policy-in DROP
phctl compute server public-interface delete 42

# Email alerts: thresholds are optional, --clear-cpu-percent removes one
phctl compute server monitoring set 42 --enabled --cpu-percent 90
phctl compute server monitoring events 42

# Reverse DNS on a standalone IP
phctl compute ipv6 reverse-dns 9 --hostname host.example.com

# Object storage
phctl storage bucket list
phctl storage bucket create --name assets --quota 50
phctl storage bucket resize 7 --quota 100
phctl storage bucket visibility 7 --public     # asks first; --private needs no prompt
phctl storage bucket retry-provision 7         # retry a failed creation
phctl storage bucket get 7                     # check when the bucket becomes active
phctl storage bucket delete 7

# Bucket credentials -- these grant full read/write access to the bucket.
# reveal asks before printing; rotate kills the current pair immediately.
phctl storage bucket credentials reveal 7
phctl storage bucket credentials rotate 7

# Billing
phctl account company update 7 --zipcode 400002   # only the postal code changes
phctl billing service change-company 42 --personal
phctl billing funds balance
phctl billing funds notification-settings --type fixed --amount 25.50
phctl billing invoice list
phctl billing invoice pdf 42 --file invoice.pdf

# Email. Sending uses a key of the email service, not your account token.
phctl email domain list
# Use --managed-domain for internal zones and --managed-external-domain for external zones.
phctl email domain add --service 5 --name mail.example.com --dns-source freedns_internal --managed-domain 3
phctl email api-credential create --service 5 --label ci   # prints the key once
export PIDGINHOST_EMAIL_API_KEY=your-email-key
# Wait for domain verification before sending.
phctl email send --from news@mail.example.com --to you@example.com --subject "Hello" --text "Hi"
# A partial send prints the results and exits with an error.
# Check each recipient before resending to avoid duplicates.
phctl email message list --service 5 --recipient you@example.com

# FreeDNS for a domain registered elsewhere. Add it once, then check with list.
phctl freedns external add example.com --ip 203.0.113.10
phctl freedns external list
# For contact_support, ask support to finish adding the domain.
# For waiting_for_proof, prove control before the request expires.
# With working DNS, publish the TXT record at your current provider first.
# Otherwise, set only the listed nameservers at your registrar.
# For waiting_for_nameservers, copy your records to FreeDNS before switching.
# FreeDNS removes the zone if the registry still lacks those nameservers at the deadline.
phctl freedns record list --domain example.com --source external
# To cancel the request or delete the zone and its records, use
# phctl freedns external remove example.com

# Support tickets. A ticket or a reply takes one file.
phctl support ticket create --subject "Help" --department 1 --message "Issue..."
phctl support ticket reply 5 --message "The log is attached." --attach server.log

# Delete with confirmation skip
phctl compute server delete 123 -f
```

### Command aliases

- `kubernetes` → `k8s`, `compute` → `c`, `domain` → `dns`
- `billing` → `bill`, `dedicated` → `ded`, `freedns` → `fdns`
- `hosting` → `host`
- `delete` → `rm` or `destroy`

## Building

```bash
go build -o phctl .
```

## License

See [LICENSE](LICENSE) for details.
