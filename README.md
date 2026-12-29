# Dynamic DNS Daemon
No other dynamic DNS clients worked for me... so I wrote my own.

`ddd` periodically discovers this machine's public IPv4/IPv6 address and keeps a list of `A`/`AAAA`
records up to date at any of 89 DNS providers (plus a log-only `stub` provider for testing), using [libdns](https://github.com/libdns/libdns).

## Usage

```sh
cp config.example.yaml /etc/ddd/config.yaml   # edit it
ddd -check                                    # validate the config
ddd                                           # run the daemon
```

| flag / command | |
|---|---|
| `-config FILE` | config path (default `$DDD_CONFIG`, else `/etc/ddd/config.yaml`) |
| `-once` | update every record once and exit (non-zero if any failed) |
| `-check` | validate the config and exit |
| `ddd providers` | list provider names |
| `ddd providers NAME` | list the config keys a provider accepts |

Docker: `docker run -v ./config.yaml:/etc/ddd/config.yaml ghcr.io/argonaut0/ddd`

## Configuration

See [config.example.yaml](config.example.yaml). In short:

```yaml
endpoints:                    # named provider accounts
  cf:
    provider: cloudflare      # see `ddd providers`
    zone: example.com         # default zone for records using this endpoint
    # api_token is a secret, so it is not written here, see "Secrets" below

records:                      # every record is configured independently
  - name: home                # relative to the zone, "@" = apex
    endpoint: cf
    type: A                   # A | AAAA
    ttl: 5m                   # optional
    discovery:
      method: web             # web | interface
      url: https://icanhazip.com
```

Top level options: `interval` (default `2m`), `force_update_after` (`30m`; re-push even if unchanged),
`ttl` (`5m`), `log_level` (`info`).

- `${VAR}` in string values is replaced from the environment (an unset variable is an error).
- Unknown keys are errors, so typos don't silently do nothing.
- Provider config keys are the fields of the libdns provider; case, `_` and `-` are ignored
  (`api_token` = `APIToken` = `api-token`). Durations may be written as `30s`.
- Records with identical `discovery` share one lookup per cycle; use YAML anchors (`&x` / `*x`) to avoid repeating it.
- A record is only pushed when its address changed (or `force_update_after` elapsed). Failures are retried next cycle.

### Secrets

Credentials never go in the config file: a setting that looks like a secret (name contains
`key`, `token`, `secret`, `pass`, `credential`, `auth`, `tsig`, ... and doesn't end in `name`, `id`, `url`, ...)
written as a literal makes `ddd` refuse to start. Provide it in one of these ways:

| how | example |
|---|---|
| environment, by convention (just omit it from the YAML) | `DDD_CF_API_TOKEN=...` for endpoint `cf`, key `api_token` |
| key file, by convention | `DDD_CF_API_TOKEN_FILE=/run/secrets/cf_token` |
| explicit env reference | `api_token: ${CLOUDFLARE_API_TOKEN}` |
| explicit file reference | `api_token: {file: /run/secrets/cf_token}` |

The convention is `DDD_<ENDPOINT>_<KEY>`, uppercased with other characters turned into `_`
(endpoint `home-dns`, key `key_name` -> `DDD_HOME_DNS_KEY_NAME`). Anything set in the YAML wins over the
environment, and setting both `X` and `X_FILE` is an error. Files have trailing newlines stripped.
`ddd providers NAME` shows every key, its environment variable and whether it counts as a secret.
Non-secret settings (zone, region, server, ...) may be written in the YAML or set the same way.

### Discovery methods

| method | options | |
|---|---|---|
| `web` | `url`, `timeout` (10s) | GET the URL, expect the address as plain text. The connection is forced to IPv4 or IPv6 to match the record type, so one dual-stack URL works for both. |
| `interface` | `name` | first public address of the right family on the interface (private, link-local and CGNAT addresses are skipped) |

## Supported providers

`alidns` `all-inkl` `arvancloud` `autodns` `azure` `binarylane` `bluecat` `bunny` `cloudflare` `cloudns`
`connbyte` `conoha` `desec` `digitalocean` `dinahosting` `directadmin` `dnsexit` `dnsimple` `dnsmadeeasy`
`dnsupdate` `domainchief` `domainnameshop` `dreamhost` `duckdns` `dynu` `dynv6` `easydns` `edgeone` `enum`
`gandi` `gcore` `glesys` `godaddy` `googleclouddns` `he` `hetzner` `hosterby` `httpnet` `huaweicloud`
`infomaniak` `inwx` `ionos` `liara` `linode` `loopia` `luadns` `mailinabox` `metaname` `mijnhost` `mittwald`
`muumuu` `mythicbeasts` `namecheap` `namedotcom` `nameocean` `namesilo` `neoserv` `netcup` `netlify` `netnod`
`nfsn` `njalla` `noderings` `oraclecloud` `ovh` `parspack` `porkbun` `powerdns` `pph` `regery` `regfish`
`rfc2136` `route53` `scaleway` `selectel` `servercow` `simplydotcom` `spaceship` `tecnocratica`
`tencentcloud` `thelittlehost` `timeweb` `transip` `unifi` `vercel` `volcengine` `vultr` `wedos` `westcn`


Run `ddd providers NAME` to see a provider's config keys. Providers are used as-is from
`github.com/libdns/*`; consult each provider's README for credential setup and permissions.

### Not supported

| provider | why |
|---|---|
| acmedns, acmeproxy, dode, ednsde, nanelo | ACME challenge / TXT only, can't set A/AAAA records |
| civo | repository archived |
| websupport, cert-manager | applications, not importable provider packages |
| ddnss, dnspod, exoscale, hexonet, hosttech, katapult, leaseweb, nicrudns, openstack-designate, totaluptime | still use the pre-v1 libdns API (incompatible); revisit when they migrate |

Several providers (e.g. `unifi`, `bluecat`, `mailinabox`, `dnsupdate`, `rfc2136`) manage self-hosted DNS.

## Developing

### Adding a provider

1. Add a line to [pkg/providers/providers.list](pkg/providers/providers.list)
   (`name`, or `name module/path` for `/v2` modules).
2. `go get <module>@latest && go generate ./... && go mod tidy`

That's it: configuration, validation and `ddd providers` work by reflection over the provider's struct.
A provider needs a `Provider` type implementing `libdns.RecordSetter`.

### Adding a discovery method

Register a method with an options struct in `pkg/discovery` (see `web.go`).

### Notes

- The binary includes all providers (~75 MB).
- `github.com/vultr/govultr/v3` is pinned to v3.20.0 because `libdns/vultr/v2` doesn't build with newer releases.
  `go get -u` will undo this.
- `libdns/libdns` resolves to a v1.2.0 alpha because `libdns/liara` requires it.
