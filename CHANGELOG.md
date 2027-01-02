# Changelog

## Unreleased

### Added

- `freedns external add`, `list` and `remove` use FreeDNS for domains registered at other companies.
- `freedns external list` shows TXT records for pending requests and distinguishes request expiry from zone removal.

## v0.31.0

### Added

- `storage bucket retry-provision` retries a failed bucket creation and reports whether provisioning started.
- `email domain delete` deletes a sending domain.
- `email message list` shows the recipient and the reason of a failure, and `--recipient` searches by address.
- `email domain get` shows the return-path record and how long to keep the previous DKIM record.

### Changed

- `email message get` shows a table with each delivery attempt. Its JSON and YAML have new fields, so update scripts that read them.
- `email send` shows each recipient's result before reporting an error if it cannot confirm the whole send.

### Removed

- `email domain inbound`, `email service dedicated-ip` and `email inbound-route create`, `update` and `delete`. The API no longer offers them.

### Fixed

- `storage bucket delete` no longer reports an error for a bucket that was never created.
- `email message get` rejects a reply for a different message.
- Mail server replies with control characters stay on one line in message tables.

## v0.30.0

### Added

- `support ticket create` and `support ticket reply` send a file with `--attach`.

### Fixed

- `billing funds log` no longer fails on accounts that had a card refund.

## v0.29.0

### Added

- `static revisions` shows whether a hosting service keeps earlier versions of its sites and the space they use. `static revisions on` and `off` change it, and `off` asks before it deletes them.
- `static releases` shows the space of each earlier version and marks incomplete ones. `-o json` and `-o yaml` add `stored_bytes` and `incomplete`.
- `static activate` lists the files of an incomplete version and asks before it goes live. Scripts accept it with `--accept-incomplete`; `--force` does not.

### Changed

- `static deploy` no longer says that one rollback is kept.

## v0.28.0

### Fixed

- `-o yaml` shows the values of optional fields instead of `{}`, and names fields as `-o json` does. Update scripts that read the old YAML names.
- `-o json` prints an empty list as `[]` instead of `null`.
- `-o yaml` keeps text that starts with a tab or a line break.

## v0.27.0

### Changed

- `compute server power`, `dedicated server power`, `kubernetes cluster create` and `kubernetes pool create` now ask before they run. Add `--force` in scripts.

## v0.26.2

### Fixed

- `domain create` waits for a slow registration to finish instead of giving up while it may still go through.
- Custom API URLs work with or without a trailing slash.

## v0.26.1

### Fixed

- `domain create` no longer reports a paid registration as unconfirmed when the API answers with the full domain name.

## v0.26.0

### Added

- `compute server monitoring` shows and sets email alerts and their CPU, memory and traffic thresholds, and lists past alerts.
- `compute server update`, `set-password`, `power-status` and `traffic` change the project, SSH key and password, and show power state and monthly traffic.
- `compute server create` can set an SSH key, firewall, extra volume and high availability. Snapshots take a description and can include memory.
- `compute generation`, `package by-generation` and `package get` show hardware generations and their packages.
- `compute volume update` renames, moves or grows a volume, and `volume list --server` shows the volumes of one server.
- `compute firewall rename`, `firewall rule get` and `firewall rule update` change rule sets in place, and `network update` sets a private network gateway.
- Gateway port forwards can keep the client address with `--preserve-client-ip`.
- `account company` gets, creates, updates and deletes companies, `account profile update` changes your details, and `account dashboard` shows an overview.
- `account ssh-key get` and `rename` work on one key, and `account api-token create --scope read_only` makes a read-only token.
- `billing invoice pdf` downloads an invoice, and `billing funds notification-settings` sets the low-balance warning.
- `billing service change-billing-cycle` and `change-company` change how often a service is billed and who is invoiced.
- `support ticket attachment` downloads a file from a ticket, and `support ticket create` takes a priority and a service.
- `storage bucket protect` turns destroy protection for a bucket on or off.
- `freedns record create` can add CNAME, MX, TXT, SRV and CAA records, and `freedns record update` replaces a record.
- `domain contacts` replaces a domain contact with a saved registrant, and `domain registrant update` changes one.
- `domain tld get` and `domain tld catalog` show prices and rules, and `domain list --status-group` filters by status.
- `static` manages a site: its settings, extra names, old releases, CI tokens and removal.
- `hosting service usage` and `hosting service upgrade-options` show resource usage and larger plans.
- `kubernetes node reboot` restarts a node after draining it, and `node operation` lists, cancels and retries node work.
- `kubernetes cluster encryption` turns WireGuard encryption on or off and shows which workloads need a restart.
- `kubernetes cluster upgrade-lb` and `lb-reimage` upgrade or replace the load balancer after showing the plan.
- `kubernetes cluster create` takes features, dual stack and a hardware generation, and `pool removal` shows how a pool removal is going.
- `email` manages email services, sending domains, credentials, inbound routes, sandbox addresses and suppressions, and shows messages and statistics.
- `email send` sends a message with attachments. It needs an email API key in `PIDGINHOST_EMAIL_API_KEY`.
- `compute server modify-generation` permanently moves a server to dedicated vCPUs and restarts it only if it was running.
- `hosting service list --type` includes static services and shows their hosting status and any reason for a pause separately from billing.
- `freedns domain deactivate` warns when you need to set the domain's nameservers.

### Fixed

- Hosting commands report missing results or a mismatched service instead of displaying incomplete details.
- `domain create`, `renew` and `transfer` now say so when the server does not confirm the action, so you can check before retrying.
- `account api-token create` reports an error when the new token could not be printed.
- `billing service list` and `billing service get` no longer fail on accounts that have services.
- `domain renew` no longer reports an error after a successful, paid renewal.
- `domain transfer` no longer reports an error after an accepted transfer.
- `domain create` works again. It now needs `--registrant-id` with a saved registrant and `--nameservers`.
- `kubernetes cluster toggle-vm-access` works again, and `--enabled` sets the state instead of flipping it.
- The `kubernetes http-route` help and guide no longer promise automatic certificates. HTTPS needs your own certificate.

## v0.25.1

- Show hosting status and the reason for a pause separately from billing and publication in `static services` and `static sites`.

## v0.25.0

### Added

- `phctl static deploy dist` now uploads only changed files by default. Use `--full` to send every file. Compatible panels can accept archives up to 1,100 MiB.
- Create websites with `phctl static add DOMAIN`. Account commands now infer the subscription when there is only one active subscription or a unique matching site. Explicit `--service` IDs still work.
- Skip identical directory publishes when a complete inventory confirms a match. Keep the existing release ID and rollback even when the note changes.

### Changed

- The local static publishing test now runs from the panel checkout.

## v0.24.0

### Added

- Publish static sites, check deployment status and restore earlier releases with a site token or hosting account. Use `--force` for unattended publishing.

## v0.23.0

### Added

- phctl can keep several accounts. `auth login --context NAME` adds a connection, `context list`, `use` and `delete` manage them, and `--context NAME` or `PHCTL_CONTEXT` picks one. With one account nothing changes, including the config file.
- With several connections saved, confirmation prompts and `auth status` show the account, and a login does not replace a connection with a different account unless you add `-f`.

## v0.22.0

### Added

- `compute gateway` creates, renames, deletes and re-enrolls gateways, shows their status and operations, and attaches private networks, asking before a change that cuts servers off.
- `compute gateway firewall-rule` lists, adds, changes, reorders and deletes a gateway's firewall rules.
- `compute gateway port-forward` lists, adds, changes and deletes the public ports a gateway forwards to a host on a private network.
- `compute gateway listener`, `route`, `pool` and `backend` set up a gateway's load balancer: public ports, host and path routes, and the servers behind them with their health.
- `compute network route-status` shows each server's default route on a private network, and `compute network apply-route` applies the route and reboots the servers you name.
- `compute server rename` renames a server. The name takes effect at its next reboot.

### Changed

- `freedns domain activate` no longer needs `--ip`. Leave it out to start with an empty zone.

## v0.21.0

### Added

- `compute volume create` adds a volume to a server after you confirm the charge, and `compute volume products` lists the volume types you can pick.

## v0.20.3

### Security

- The TLS, HTTP and certificate security fixes from v0.20.2 now reach `phctl update` and the install script.

## v0.20.2

### Security

- Release binaries include Go's latest TLS, HTTP and certificate security fixes.

## v0.20.1

### Fixed

- `kubernetes node delete` no longer fails on every call. Give the node's name with `--confirm-hostname` and add `--accept-local-data-loss`.
- `kubernetes pool delete` can remove a pool that still has nodes. Add `--accept-local-data-loss`.

## v0.20.0

### Fixed

- `domain check` reports whether the domain is available, taken or not supported, instead of failing on every call.
- `storage bucket list` and `storage bucket get` no longer fail for large buckets.
- `freedns record list` no longer fails on zones with records that have no address, such as TXT records.

### Added

- Server, volume, bucket and private network listings and details include pricing and billing cycles in JSON output when available.
- Dedicated server listings and details include billing information and hardware in JSON output when available.
- `billing invoice get -o json` includes the invoice type and, where it applies, its amounts in your local currency.

## v0.19.0

### Fixed

- Commands that read SDK response fields now reject empty or null responses with an error instead of panicking or returning successful null output, including paginated lists.
- `billing invoice get` preserves service details and the other invoice fields from the API. Decimal amounts retain their exact text in tables and remain strings in JSON.
- IP and volume detach commands and private-network add/remove-server commands fail when the API reports that the operation did not happen.
- FreeDNS record commands require `--source`, matching the API, instead of accepting its omission and failing later in the SDK.
- **`dedicated server list` and `dedicated server get` work at all.** The API sends `ips` as a list of address objects and `server_status` as an object, but the commands decoded both as strings, so every call failed. They now use the generated model: the table shows the addresses comma-separated and the provider's status text, and `-o json` keeps the full address objects.
- **`compute server snapshot list` and `compute server boot-isos` work at all.** Both routes answer a plain JSON array, and the commands expected a paginated envelope, so every call failed to decode.
- **`compute server snapshot create` no longer reports an error after queuing the snapshot.** The answer was decoded as a snapshot list, which it is not. The command now checks that the API queued the snapshot and fails if it did not; under `-o json` it prints the API's answer.
- **`compute volume attach` no longer reports an error after attaching.** The answer was decoded as the request body. The command now checks the `attached` flag it reports, fails if it is false, and prints the answer under `-o json`.
- **`kubernetes node delete` no longer claims the node is gone.** The API starts a safe removal (cordon, drain, detach) and answers with the operation it queued. The command now reports the operation ID and status, and prints the operation under `-o json`.

### Changed

- **Requires `sdk-go` v0.14.0.** Request bodies have their own models without the fields the server assigns, so create and update commands no longer send placeholder values such as `"id": 0` or empty strings for read-only fields. This covers firewall rule sets and rules, private networks, SSH keys, public interface settings, API tokens, load balancer firewall rules, port forwards and Gateway routes.
- **`compute network create --slug` is deprecated.** The server assigns the slug and never applied the value passed. The flag is still accepted, prints a deprecation warning, and is no longer required.
- **`account api-token list` and `create` no longer patch the API's answer.** Personal tokens omit `account` and `membership_status` while multi-user IAM is off, and the SDK now treats them as optional. Under `-o json` the two fields are left out when the API does not send them, instead of being printed as null.
- **A Kubernetes node without an address shows `<none>`** in `kubernetes pool get`, `node get` and `node list`.

## v0.18.0

### Added

- **`phctl kubernetes lb-firewall`**: `list`, `get`, `create`, `update`, `delete` for the firewall in front of a cluster's load balancer. `update` is a PATCH that sends only the flags you actually pass, so it cannot blank a field you did not mention, and it refuses an empty change rather than making a round trip the API would answer `200` to. Each field it did send is read back out of the response, so a rule the API reports unchanged fails instead of being announced as updated. `--direction` and `--action` are validated against the schema's enums before the request, because a typo would otherwise reach a live load balancer as a rejected write.
- **`phctl kubernetes cluster update`**: rename a cluster, set delete protection, or replace its feature set. Changing features confirms first — features the new set omits are uninstalled and their workloads restart. Every setting is read back out of the response: the route answers `200` regardless of whether it applied anything, so a rename or a protection change that did not take now fails instead of reporting success.

  Removing *every* feature is rejected up front rather than attempted. `PatchedClusterDetail.features` is generated with `omitempty`, so an empty list is dropped from the request body and the server would keep the current features while answering `200`. A repeated feature is rejected too: the server stores a set, so the response would come back one element shorter than the request and read as an unapplied change.
- **`phctl kubernetes cluster upgrade-feature`**: upgrade a cluster feature (cert-manager and friends) to the latest version compatible with the cluster's Kubernetes release, with `--retry` for a failed install. It confirms first because the feature's workloads restart, and it checks the reported status rather than the HTTP code — the route answers `200` with a non-`OK` status when it declines the work.
- **`phctl kubernetes cluster toggle-vm-access`** and **`cluster eligible-vms`**: turn cloud VM access to the cluster's private network on or off, and list the VMs that could then be connected. The toggle flips the current setting rather than setting it, so it confirms first and reports the state the cluster ended up in; running it twice returns to where you started.
- **`phctl kubernetes cluster kubeconfig --regenerate`**: issue a fresh kubeconfig. It confirms first, because every copy of the previous one stops working. The command also now rejects an empty or whitespace-only response instead of writing out a file that looks like a kubeconfig but configures nothing — including through `--merge`.
- **`phctl kubernetes pool get`** and **`pool resize`**: pool details with its nodes, and a node-count change. `resize` confirms because growing a pool provisions billable VMs and shrinking one destroys them, and it requires `--size` — the API treats a body without `new_size` as a no-op and still answers `200`. The work is asynchronous, so the command reports the size the pool still has rather than claiming the new one.
- **`phctl kubernetes node get`** and **`node rrd`**: a single node's details, and its recorded metric series. `rrd` renders every field the API sends, disk I/O included, and prints the numbers as digits — JSON numbers decode to `float64`, which `%v` would have shown as `1.7555e+09` for a Unix timestamp.
- **`phctl kubernetes {http,tcp,udp}-route get`** and **`update`**: route details, and a partial update. `update` is a PATCH that sends only the flags you pass, so an omitted field keeps its current value, and it reads each one back out of the response. It deliberately builds the body from the zero value rather than `NewPatched*Route()`: that constructor seeds the schema defaults for `backend_namespace`, `path_prefix` and `enable_tls`, which a PATCH would then send as though the caller had asked for them.
- **`--backend-namespace` on `{http,tcp,udp}-route create` and `update`**: the backend service's namespace could not be set from the CLI, so a backend outside `default` was unreachable.
- **`phctl kubernetes port-forward`**: `list`, `get`, `create`, `update`, `delete`. A port forward publishes an address inside the cluster on the load balancer's public IP; `phctl kubernetes lb-firewall` governs what may reach it. `update` is a PATCH that sends only what you pass and confirms the change landed, `--protocol` is validated against the schema enum before the request, and `delete` confirms because traffic reaching the service through it stops.
- **`phctl kubernetes node metrics`**: current CPU, memory, disk and network counters for a node.
- **`phctl kubernetes node rrd --timeframe`**: select the window (`hour`, `day`, `week`, `month`, `year`). An unknown value is rejected rather than passed on, because the API silently falls back to `hour` instead of erroring.

### Fixed

- **`{http,tcp,udp}-route list` works at all.** These endpoints paginate, but the commands decoded a bare JSON array, so every call failed against the real API. The schema did not describe the response, and the commands had only structural tests, so nothing caught it. They now page through `cmdutil.FetchAll` against the generated `Paginated*List` models.
- **`{http,tcp,udp}-route create` no longer panics on an empty response body.** A `201` with no body decodes to a nil route, which the success message then dereferenced.

### Changed

- **Requires `sdk-go` v0.13.0.** Every gap this section previously listed was an API schema defect, now fixed in `phclient` and regenerated:

  - **Port forwards are reachable.** All six routes had no request body and no response schema, so the SDK generated `POST`/`PUT` methods that send nothing and no model to decode into. `ClusterBackendMixin.cluster` read `self.kwargs["cluster_id"]`, which drf-spectacular cannot supply, and the `KeyError` made it abandon the whole viewset. The three Gateway route viewsets lost their `GET` schemas the same way.
  - **`node metrics` can be decoded.** `NodeMetricsResponse` declared its byte counters as bare `IntegerField`, which generates as `int32`; a node with 2 GiB of RAM reports one past that. They are `int64` now, and `disk`/`maxdisk` are documented — the endpoint always returned them.
  - **`ClusterDetail` carries the types it sends.** `dual_stack` and `talos_upgrade_available` are booleans, `storage_quota_gb` and `last_pool_used_bytes` integers, `price_per_hour` a number. All five were declared as strings, which made the whole cluster object undecodable — so `cluster update` could not have worked against a real cluster.
  - **The RRD `timeframe` parameter is declared**, so a window other than the default is reachable.

  The regeneration also removed the `...Retrieve2` operations, which existed only because the list and detail reads collided on one operation id while the schema was incomplete. The reads are now `...List` and `...Retrieve`.

## v0.17.0

### Added

- **`compute server` operations**: `usage`, `activity`, `boot-isos`, `rescue enter` / `rescue exit`, `retry-provision`, and `public-interface get` / `set` / `delete`. `rescue enter` and `rescue exit` reboot the server, so they confirm first; `public-interface delete` costs the server its public connectivity, so it does too.

  `rescue enter`, `rescue exit` and `retry-provision` answer `200` with `{"queued": false}` or `{"retry": false}` when they decline the work, so each checks the flag rather than the status code. `boot-isos` is scoped to a server rather than listed globally because compatibility depends on that server's disk and RAM, and it pages through `cmdutil.FetchAll`; its `min_ram` is a decimal the API sends as a string, rendered as one.

  `public-interface set` is a POST that the SDK calls `Create`, but it updates firewall settings on an interface that already exists — the addresses and interface name are read-only server-side. Only `--firewall`, `--policy-in` and `--policy-out` are writable, an unknown policy is rejected before the request rather than silently ignored, and calling it with no flags is an error rather than a no-op round trip.
- **`compute ipv6 reverse-dns`**: the IPv4 equivalent already existed; IPv6 PTR records could only be read or set from the panel.
- **`phctl storage bucket`**: object storage had no CLI surface at all. `list`, `get`, `create`, `delete`, `resize`, `visibility`, and `credentials reveal` / `credentials rotate`. It is a top-level group rather than `compute bucket` because `compute volume` is block storage attached to a server and the two are easy to confuse.

  `create` and `resize` confirm first because they change what the account is billed; creating a public bucket also warns that uploaded objects will be internet-readable. `delete` confirms because it takes the objects with it; `visibility --public` confirms because it exposes every object to the internet, while `--private` only removes access and does not. `resize` and `visibility` check the bucket actually came back changed — the routes answer `200` with the current state, so trusting the status code alone would report a resize that never happened. Asking for the value a bucket already has is a no-op that succeeds, so a script can converge on a desired state without reading it first.

  `credentials reveal` prints an access key and secret, so it asks before doing so unless `-f` is passed. Both credential commands wrap failures with a redacting error wrapper that also removes SDK errors from the unwrap chain and distrusts response reason phrases. Those routes answer `200` with the secret in the body, and a body that fails to decode would otherwise put live credentials into an error string — and, for `rotate`, the *new* secret, after the old pair is already dead. A failed rotation tells the operator to reveal the current pair instead of retrying the non-idempotent operation.

  `storage product list` is deliberately absent: `StorageProduct.price` is a decimal, and pricing endpoints still go through `internal/client`'s `Raw*` types.
- **`compute server detach-ipv6`**: `attach-ipv6` has existed for a while and `detach-ipv4` was already there, but an IPv6 could only be attached, never removed, from the CLI.
- **`compute server resize --package <id|slug>`**: change a server's package. Downgrades are only accepted between packages with the same disk size, and the server restarts, so it confirms first unless `-f` is passed.

### Fixed

- **`billing deposit create` no longer mangles the amount it reports.** The API sends decimals as JSON strings, and `sdk-go` mapped them to `float64` up to v0.11.0 — so the command failed to decode the response *after* the deposit was created. On v0.12.2 the field is a string, and the `%.2f` it was rendered with printed `%!f(string=12)`: the `.2` precision silently truncated `125.00` to two characters. It renders as sent now.
- **API errors now keep the response body across every command.** 85 call sites in `account`, `billing`, `dedicated`, `domain`, `freedns`, `hosting`, `kubernetes` and `support` wrapped the SDK error with `fmt.Errorf`, which discards the body — the only part that says what was actually wrong. A rejected ticket used to report `creating ticket: 400 Bad Request`; it now reports `creating ticket: 400 Bad Request: department=This field is required.` `compute` had already been converted; the rest had not. A contract test in `cmd/apierror_contract_test.go` keeps it that way.
- **`-f/--force` is now resolved the same way `-o/--output` is.** It was read through `Flags().GetBool`, which only sees a root's persistent flags after Cobra merges them during `Execute`, so it returned `false` for any command driven directly through `RunE`.

## v0.16.0

### Added

- **`compute server create --public-ip`**: attach an IPv4 you already own (by ID or address) at create time, instead of only being able to allocate a new one. Mutually exclusive with `--new-ipv4`.
- **`compute server create --new-ipv6` / `--public-ipv6`**: the IPv6 counterparts — allocate a new address, or attach one you already own. Mutually exclusive with each other.
- **`compute server attach-ipv4 --reboot` and `attach-ipv6 --reboot`**: restart the server as part of the attach so the guest OS picks the address up.

### Changed

- **Requires `sdk-go` v0.11.0.** The API split the server attach routes into distinct request and response components, so `AttachIPv4`/`AttachIPv6` became `AttachIPv4Request`/`AttachIPv6Request`, and six enum components were renamed off content-derived names (for example `StatusA57Enum` → `ResourceStatusEnum`).
- **`support ticket get` renders the message thread.** The API used to return the conversation as one preformatted blob; it is now a list, so each message is printed with its author, date, and attachment name.

### Fixed

- **`compute server attach-ipv4` / `attach-ipv6` no longer report an unreachable server as done.** A public address is written to the machine config and the guest OS only reads it while booting, so on a running server the address was inert: `IPv4 x attached to server N.` described a machine that answered neither ping nor SSH on it. The command now reports whether a restart is still owed and points at `--reboot` or `compute server power N --action reboot`, and says so when the restart was already issued. A stopped server is never rebooted just to pick the address up.
- **`compute server attach-ipv6` checks the result.** It discarded the response entirely and always claimed success; it now fails when the backend reports the address was not attached, matching `attach-ipv4`.

- **`-o json` / `-o yaml` now work on commands that return a resource.** `compute server create` printed `Server created (ID: 123)` through `cmd.Printf` and ignored the global `--output` flag entirely, so `-o json` silently produced prose; roughly 35 other commands across compute, kubernetes, domain, billing, account, support, freedns, hosting and dedicated had the same bug. All of them now render through `internal/output`.

  The rule is now explicit: anything reporting a resource returned by the API goes through `output.Print` / `output.Result`; side-effect acknowledgements (`delete`, `power`, snapshot queueing), interactive prompts, and progress narration keep plain text. An AST guard in `cmd/` fails the build if a command prints API response fields with `cmd.Print*` again.
- **`auth status` honours `--output`** and never emits the raw API token — machine-readable output carries the same masked form the table view shows.
- **`cmdutil.OutputFormat` no longer panics** with a nil dereference when a command is exercised outside the root command tree (as `RunE`-level unit tests do).
- **API error messages are stable between runs.** Multi-field validation errors were flattened by ranging a Go map, so the same `400` rendered its fields in a different order each time; they are now sorted. This covers the newer `attach-ipv4` / `attach-ipv6` `400` bodies, e.g. `ipv4=This field is required.`

## v0.15.0

### Added

- **`phctl domain glue` (alias `personal-dns`)**: manage glue / personal-DNS records — child nameserver hosts registered at the registry. `list <domain>`, `set <domain> --name ns1 --ip <ip> [--ip2 <ip>]`, and `delete <domain> --name ns1`. Register a nameserver host (e.g. `ns1.example.ro`) before delegating another domain's nameservers to it. Requires the corresponding `/api/domain/domain/{domain}/dns/` endpoint on the backend.

## v0.14.3

### Fixed

- **`domain list` and `domain get` no longer crash** with `json: cannot unmarshal bool into Go struct field RawDomain.idna of type string`. The API's `idna` field is a boolean flag, not a string; the struct now decodes it as `bool` and exposes the punycode FQDN via the separate `idna_name` field (shown as "IDNA Name:" in `domain get`).

## v0.14.2

### Fixed

- **`compute server get` Floating IPs table**: header column `ID` was indented two spaces while data rows were flush-left, throwing tabwriter alignment off for the entire section. Header now matches the row layout.
- **`compute server create --no-public-ipv4-ack` help text**: previously described the flag as "no public network" gated on four specific flags; reworded to make clear it acknowledges no public IPv4 or IPv6, matching the actual backend `no_network_acknowledged` semantics.

### Changed

- **Internal refactor**: extracted the inline table-rendering closures in `compute floating-ip list`, `compute package list`, and `compute server get` into named functions (`printFloatingIPv{4,6}ListTable`, `printPackageListTable`, `printServerDetailsTable`) so they can be exercised directly from tests. No behavior change.
- **Test coverage**: added regression tests covering package `GENERATIONS` column rendering, floating-IP `REVERSE_DNS` column rendering, `compute server get` Floating IPs section, and `compute server create --no-public-ipv4-ack` sending `no_network_acknowledged=true` without allocating `new_ipv4`.

## v0.14.1

### Added

- **`compute server create --no-public-ipv4-ack`**: explicitly acknowledge the VM will have no public IPv4 or IPv6, satisfying the backend `no_network_acknowledged` guard when no public network is requested on packages that would otherwise reject the create.

## v0.14.0

### Added

- **`compute package list` `GENERATIONS` column**: shows the hardware-generation slugs each SKU is enabled on (comma-joined). Lets you pick a `--generation` value without first calling `compute generation list`.
- **`compute floating-ip list` `REVERSE_DNS` column**: PTR record visible in the listing instead of one rdns retrieve per row.
- **`compute server get` Floating IPs section**: prints every floating IPv4/IPv6 the VM is currently authorized to claim (id, version, address, label, reverse_dns) below the regular details. Empty section hidden when the VM has no authorizations.

### Changed

- **Dependency updates**: sdk-go v0.10.1 → v0.10.2 (`ServerProduct.AvailableGenerations`, `FloatingIPv{4,6}.ReverseDns`, `ServerDetail.FloatingIps []FloatingIPSummary`).

## v0.13.1

### Added

- **`compute server create --private-network <id|slug>`** plus optional **`--private-address <ipv4>`** to attach a VM to a private network at provision time (auto-assigns an IP if address is omitted). Avoids the post-create `compute network add-server` round-trip when bootstrapping a fleet that needs intra-cluster traffic on a 10.x SDN — Galera gcomm, MySQL replication, app→DB without using public IPs.

## v0.13.0

### Added

- **`compute floating-ip reverse-dns <id>` (alias `rdns`)** reads the current PTR record for a floating IP. Pass `--hostname <fqdn>` to set it. Combine with `--ipv6` to target a floating IPv6. Backed by the new `/cloud/floating-ipv{4,6}/{id}/rdns/` endpoints — until now, floating IPs had no API path for rDNS because the regular `ipv4`/`ipv6` viewsets explicitly excluded floating-backed IPs.

### Changed

- **Dependency updates**: sdk-go v0.9.0 → v0.10.1 (new `CloudFloatingIpv4Rdns{Retrieve,Create}` and `CloudFloatingIpv6Rdns{Retrieve,Create}` methods; restored typing on `CloudFloatingIpv{4,6}AuthorizationsList` after a brief v0.10.0 regression that named it `Retrieve` and typed the response as a single floating IP).

## v0.12.2

### Fixed

- **`cmdutil.APIError` now actually extracts SDK response bodies**. v0.12.1 declared the target as `var apiErr GenericOpenAPIError` (value), but the SDK returns the error as `*GenericOpenAPIError`, so `errors.As` never matched and the body branch was unreachable — the release was effectively a no-op for SDK errors. Target is now `*GenericOpenAPIError`, and an httptest-backed integration test pins the behaviour so this can't silently regress.
- **`compute floating-ip authorize`/`unauthorize` errors** also surface the backend body now (previously missed because their `fmt.Errorf` used `%d, %d, %w` not the `: %w` pattern the bulk-rewrite matched).

## v0.12.1

### Changed

- **`compute` commands now surface the backend error body** on 4xx/5xx responses. The previous wrapping dropped the JSON payload, leaving cryptic messages like `attaching IPv4: 400 Bad Request` with no clue why. The new `cmdutil.APIError` helper extracts the body and flattens the validation errors (e.g. `attaching IPv4: 400 Bad Request: ipv4=Invalid pk "1"`). Wrapped errors still chain so `errors.As(err, &pidginhost.GenericOpenAPIError{})` keeps working.

## v0.12.0

### Added

- **`compute server detach-ipv4 <id>`**: detach an IPv4 from a VM. Without `--ipv4`, the primary NIC's IPv4 is detached. Pass `--ipv4 <id|slug>` to target a specific attached address (required when the server has more than one IPv4 after the backend's multi-NIC support landed).
- **Both `compute server attach-ipv4` and `detach-ipv4` now read the backend's typed response** (`Attached`/`Detached` boolean) and fail loudly when the backend says the operation was a no-op — closes the "phctl can't tell success from no-op" gap from v0.11.0.

### Changed

- **`compute server attach-ipv4` help text rewritten**: the "one IPv4 per server" caveat no longer applies — the backend now creates a new secondary NIC on the second and subsequent attaches.
- **Dependency updates**: sdk-go v0.8.0 → v0.9.0 (typed `AttachIPv4Response`/`DetachIPv4Response` models, `Ipv4()` builder on `ApiCloudServersDetachIpv4CreateRequest` for the new `?ipv4=` query param).

## v0.11.0

### Added

- **`compute server create --generation <slug>`**: pick a hardware generation at provision time (e.g. `compute-optimized`). Omit to use the backend's default generation. SDK already shipped `ServerAdd.Generation` in v0.8.0; this exposes it on the CLI.

### Documented

- **`compute server attach-ipv4` 1-IPv4-per-server limit**: the backend caps attachments at one IPv4 per server via this endpoint, and a second call returns success but is a no-op. phctl cannot currently distinguish the two cases — the backend's success and "already attached" responses use the same OpenAPI schema (`inline_serializer("AttachIPv4", ...)`) which collides with the request body type, so the SDK deserialises both into an empty `AttachIPv4{}`. The `Long:` help on the command now warns about the limit and points at `compute floating-ip authorize` for multi-IP-per-VM scenarios.

## v0.10.2

### Fixed

- **`compute ipv4 reverse-dns`** now validates `--hostname ""` before initialising the API client, so the error surfaces even when the config or auth env is missing. Includes a regression test.

## v0.10.1

### Fixed

- **`compute package list` traffic column now labelled `TRAFFIC_GB`** to match the actual unit (included traffic is stored in GB, not unitless or TB as the column previously implied).
- **`compute ipv4 reverse-dns --hostname ""`** now rejects an empty FQDN client-side with a clear error instead of round-tripping to the API and surfacing the validator's 400.

## v0.10.0

### Added

- **`compute package list` shows full specs and accepts a generation filter**. The table gains `CPUS`, `MEMORY_GB`, `DISK_GB`, `TRAFFIC` columns sourced from the package config (no more probing an existing server to learn what a SKU contains). `--generation <slug>` narrows the list to packages allowed on that hardware generation; the backend hides free-tier-only packages on generations not flagged free-tier eligible.
- **`compute ipv4 reverse-dns <id>` (alias `rdns`)** reads the current PTR record for an IPv4 address. Pass `--hostname <fqdn>` to set it via `POST /cloud/ipv4/<id>/rdns/`.

### Changed

- **Dependency updates**: sdk-go v0.7.0 → v0.8.0 (typed `ServerProduct.Cpus/Memory/DiskSize/Traffic` fields and the `ApiCloudServerPackagesListRequest.Generation()` builder).

## v0.9.1

### Changed

- **Floating-IP commands switch to typed sdk-go v0.7.0 methods**. `compute floating-ip {list,create,delete,authorize,unauthorize,authorizations}` now uses the generated `CloudFloatingIpv4*`/`CloudFloatingIpv6*` API surface and model types instead of the raw HTTP helpers in `internal/client`. Behaviour, flags, and output are unchanged; pagination on `list` and `authorizations` now flows through `cmdutil.FetchAll` like the rest of the compute commands.
- **Dependency updates**: sdk-go v0.6.0 → v0.7.0 (adds floating-IP API surface).

## v0.9.0

### Added

- **`compute floating-ip` commands**: `list`, `create`, `delete`, `authorize`, `unauthorize`, `authorizations` for managing floating IPs that can be authorized on multiple servers simultaneously (multi-VM HA via keepalived/VRRP inside the guest). Use `--ipv6` to target IPv6 floating addresses; otherwise the IPv4 endpoints are hit.

### Changed

- **Floating-IP commands use raw HTTP via the `internal/client` helpers** instead of generated SDK methods, so phctl ships floating-IP support without waiting for an sdk-go release. New helpers `RawGet`, `RawPost`, `RawDelete`, `RawFetchAll` cover the basic CRUD + paginated-list shape.

## v0.8.0

### Added

- **`server create --user-data` and `--user-data-file`**: pass a cloud-init startup script (bash with shebang or `#cloud-config` YAML) at provision time. Linux images only. Use `--user-data-file -` to read from stdin. Capped at 64 KiB to match the API.

### Changed

- **Dependency updates**: sdk-go v0.5.0 -> v0.6.0 (adds `ServerAdd.UserData` field).

## v0.7.0

### Security

- **Self-update integrity verification**: `phctl update` now downloads the release's `checksums.txt` asset and verifies the SHA-256 of the downloaded binary before applying it. Releases without `checksums.txt` are rejected so a tampered or partial download cannot replace the running binary
- **`auth set` no longer takes the token as a positional argument** (BREAKING): the token is read from stdin (`echo "$TOKEN" | phctl auth set`) so it cannot leak via `ps`, `/proc/<pid>/cmdline`, or shell history

### Added

- **Atomic writes for `config.yaml` and merged kubeconfig**: both files are now written via temp-file + rename via the new `cmdutil.WriteAtomic` helper, so a crash or a concurrent save can't leave a half-written file at the destination

### Changed

- **Go version**: bumped minimum from 1.25 to 1.26; CI images updated accordingly
- **Dependency updates**: sdk-go v0.4.1 → v0.5.0, x/sys v0.42.0 → v0.43.0, x/term v0.41.0 → v0.42.0
- **GitHub API requests**: `phctl update` now sends a `phctl/<version>` `User-Agent` header on both the release-metadata and asset-download calls

### Fixed

- **`update` claimed "Already up to date" for development builds**: when `version` is unparseable (empty, "dev", commit SHA, etc.), the command now prints "Running a development build" and refuses to overwrite the binary
- **`auth login` aborted on a single transient 5xx**: the poll now treats 5xx as retryable up to the existing 3-error budget; 4xx still fails fast
- **Unbounded pagination loops**: `cmdutil.FetchAll` and `internal/client.RawFetchAll` now error out after 10000 pages instead of looping forever if the API never signals the last page

## v0.6.2

### Fixed

- **Silent API failures**: updated sdk-go from v0.4.0 to v0.4.1 — removes `DisallowUnknownFields` from all model deserialization, fixing silent failures when the API returns new fields

## v0.6.1

### Fixed

- **`server list` / `server get` crash**: updated sdk-go from v0.3.0 to v0.4.0 to include the `Server.generation` field now returned by the API

## v0.6.0

### Added

- **`--wait` / `--wait-timeout` for async Kubernetes operations**: `cluster create`, `cluster upgrade-kube`, `cluster upgrade-talos`, and `pool create` now support `--wait` to block until the cluster reaches active state, with a configurable `--wait-timeout` (default 10m). Ideal for CI/CD pipelines
- **`--merge` flag for kubeconfig**: `cluster kubeconfig --merge` upserts cluster, context, and user entries into the existing kubeconfig file (`~/.kube/config` or `$KUBECONFIG`), sets the new context as current, and preserves all existing top-level fields including extensions
- **Decimal type**: replaced raw `json.Number` fields with a purpose-built `Decimal` type that accepts both JSON strings and numbers on unmarshal, emits bare JSON numbers on marshal, and preserves exact precision in YAML output (e.g. `42.50` stays `42.50`)
- **Kubernetes deployment guide**: `docs/kubernetes-guide.md` with end-to-end walkthrough covering cluster creation, kubeconfig, app deployment, HTTP/TCP/UDP routes, resource pools, VM connectivity, upgrades, teardown, and a CI/CD script example

### Fixed

- **Inconsistent ID validation**: `cluster delete`, `pool delete`, `node delete`, and all route delete commands now validate numeric IDs client-side before making API calls, matching the pattern already used by list and create commands
- **Opaque API error messages**: `RawGet` now reads up to 512 bytes of the HTTP error response body, surfacing server error details instead of just the status code
- **Missing route test coverage**: added tests for `http-route`, `tcp-route`, and `udp-route` subcommand registration and flag presence

### Changed

- **golangci-lint**: CI updated from v2.9.0 to v2.11.4

## v0.5.0

### Added

- **One-line installer**: `curl -fsSL .../install.sh | sh` for quick setup on Linux and macOS, with OS/arch auto-detection and `VERSION`/`INSTALL_DIR` overrides

### Changed

- **Dependency updates**: cobra v1.8.1 → v1.10.2, pflag v1.0.5 → v1.0.10, go-md2man v2.0.4 → v2.0.7, x/sys v0.41.0 → v0.42.0, x/term v0.40.0 → v0.41.0
- **Go version**: bumped minimum from 1.24 to 1.25; CI images updated accordingly

## v0.4.1

### Fixed

- **RawGet auth header**: raw HTTP endpoints (billing, domains, dedicated, hosting, kubernetes) were sending `Bearer` instead of `Token` authorization, causing 403 errors despite valid credentials
- **Decimal field deserialization**: API fields like `balance`, `price`, and `amount` now accept both quoted strings and bare numbers, preventing unmarshalling errors

## v0.4.0

### Improved

- **Graceful cancellation**: Ctrl+C (SIGINT/SIGTERM) now cleanly cancels in-flight API requests instead of leaving orphaned connections
- **Browser login reliability**: polling now fails fast after 3 consecutive errors and reports HTTP error details instead of looping silently for 10 minutes
- **Error reporting**: configuration file corruption and update-check write failures are now surfaced instead of silently ignored

### Changed

- **CI pipeline**: test runs now produce JUnit XML reports, enforce a minimum coverage threshold, and run E2E tests automatically when `PIDGINHOST_API_TOKEN` is configured

## v0.3.1

### Fixed

- **Self-update asset matching**: updater now looks for the published hyphenated release binaries, so `phctl update` can download real artifacts again
- **Automatic update checks**: notices now run in the background and only consume the 24-hour throttle window after a successful release lookup
- **Windows self-update handling**: `phctl update` now returns a clear unsupported error instead of attempting an in-place executable replacement
- **Flag-only command validation**: all CLI commands now reject unexpected positional arguments consistently instead of silently accepting extras
- **Support ticket routing**: restored `phctl ticket ...` as a working root command without breaking `phctl support ticket ...`
- **Output format validation**: invalid `--output` values now fail fast instead of silently falling back to table output
- **Browser login timeout**: CLI session creation now uses a bounded HTTP client, preventing indefinite hangs before polling starts

## v0.3.0

### Added

- `phctl update` command for self-updating the CLI
- Automatic update availability checks after command execution
- Release asset downloads from the latest published `phctl` release

## v0.2.4

### Fixed

- **RawGet auth guard**: added missing empty-token check (matching SDK client behavior)
- **Grouping commands accept stray args**: added `Args: cobra.NoArgs` to all 37 parent commands so typos like `phctl compute foo` return an error instead of silently showing help
- **FreeDNS E2E test**: corrected command path from `freedns list` to `freedns domain list`

## v0.2.3

### Fixed

- CI: changelog extraction for release notes (awk range pattern fix)

## v0.2.2

### Changed

- Upgraded SDK to `github.com/pidginhost/sdk-go` v0.3.0
  - Datetime fields changed from `time.Time` to `string` (API uses naive datetimes)
  - Server `cpus`/`memory`/`disk_size` changed from `string` to `int32`
  - `CloudServersRetrieve` now returns `*ServerDetail` directly

### Fixed

- **Decimal field deserialization**: API returns decimal strings (`"123.45"`) but SDK types them as `float64`. Added raw HTTP bypass (`RawGet`/`RawFetchAll`) for all affected endpoints:
  - Account: profile (funds)
  - Billing: funds balance, deposits, invoices, services, subscriptions
  - Domain: list, get, TLD list
  - Dedicated: server list, get
  - Hosting: service list, get
  - Kubernetes: cluster list, get
- **Billing funds balance**: API returns single object, not array — bypassed SDK array expectation
- **Route/token constructors**: updated for SDK v0.3.0 signature changes

### Added

- E2E test suite (`e2e/e2e_test.go`) covering all read-only list endpoints (30 tests)
- `RawGet` and `RawFetchAll` helpers in `internal/client` for bypassing SDK type mismatches
- Changelog-driven release notes for both GitLab and GitHub releases

## v0.2.1

### Fixed

- Auth login: poll response field name (`token_key` instead of `token`)

### Added

- GitHub sync CI stage and manual GitHub release workflow

## v0.2.0

### Added

**Browser-based login**
- `auth login` — opens browser for approval, polls for token
- `auth login --token <token>` — direct token for CI/CD pipelines

**Billing** (`billing` / `bill`)
- Funds: balance, activity log
- Deposits: list, get, create
- Invoices: list, get, pay with funds
- Services: list, get, cancel, toggle auto-pay
- Subscriptions: list, get

**Dedicated servers** (`dedicated` / `ded`)
- Server management: list, get, power control, OS reinstall, reverse DNS

**FreeDNS** (`freedns` / `fdns`)
- Domain management: list, activate, deactivate
- DNS records: list, create, delete

**Web hosting** (`hosting` / `host`)
- Hosting services: list, get, change cPanel password

**Support tickets** (`support` / `ticket`)
- Departments: list
- Tickets: list, get, create, reply, close, reopen

**Account extras**
- API token management: list, create, delete
- Email history: list

**Domain extras**
- `domain cancel` — cancel a domain
- `domain transfer` — transfer with auth code
- `domain nameservers` — update nameservers

### Changed

- Upgraded SDK to `github.com/pidginhost/sdk-go` v0.2.0

### Fixed

- Firewall rule direction enum type

## v0.1.0

Initial release of `phctl`, the PidginHost CLI.

### Features

**Authentication**
- `auth init` — interactive API token setup
- `auth set` — set token directly
- `auth status` — show current auth status
- Config file at `~/.config/phctl/config.yaml`
- Environment variable overrides (`PIDGINHOST_API_TOKEN`, `PIDGINHOST_API_URL`)

**Compute**
- Server management: list, get, create, delete, power actions, console access
- Server snapshots: list, create, delete, rollback
- IP attachment: attach/detach IPv4 and IPv6 to servers
- Volume management: list, get, delete, attach, detach
- Firewall management: list, get, create, delete
- Firewall rules: list, create, delete
- IPv4 addresses: list, create, delete, detach
- IPv6 addresses: list, create, delete, detach
- Private networks: list, get, create, delete, add/remove servers
- Server packages: list
- OS images: list

**Domains**
- Domain management: list, get, create (register), check availability, renew
- TLD listing
- Registrant management: list, get, create, delete

**Kubernetes**
- Cluster management: list, get, create, delete
- Cluster operations: kubeconfig, upgrade Kubernetes version, upgrade Talos version
- VM connectivity: connect, disconnect, list connected VMs
- Cluster types listing
- Resource pool management: list, create, delete
- Node management: list, delete
- HTTP/TCP/UDP route management: list, create, delete

**Account**
- Profile viewing
- SSH key management: list, create, delete
- Company listing

**Output & UX**
- Multiple output formats: table (default), JSON, YAML
- Confirmation prompts on destructive operations (skip with `--force`)
- Command aliases for common operations

**CI/CD**
- GitLab CI pipeline for multi-platform builds (linux/darwin/windows, amd64/arm64)
- Automated release creation with binary artifacts
