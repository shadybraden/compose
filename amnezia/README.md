# Amnezia self-hosted servers (Docker Compose)

Server-side containers for the AmneziaVPN protocols, built from the same Dockerfiles and start scripts that the AmneziaVPN client uses (`client/server_scripts/` in [amnezia-client](https://github.com/amnezia-vpn/amnezia-client)). Nothing is generated for you. You create the keys and configs under `/data/config_storage/amnezia`, so you control everything.

## What's included

| Protocol (docs) | Service | Container | Host port | Notes |
|---|---|---|---|---|
| AmneziaWG | `awg` | `amnezia-awg` | `55424/udp` | amneziawg-go (userspace) |
| OpenVPN | `openvpn` | `amnezia-openvpn` | `1194/udp` | easy-rsa PKI, change to `tcp` in `compose.yaml` if needed |
| XRay Reality | `xray` | `amnezia-xray` | `8443/tcp` | VLESS + Reality, Xray v26 |
| IKEv2 | `ipsec` | `amnezia-ipsec` | `500/udp`, `4500/udp` | Upstream image, see caveats |
| OpenVPN over Cloak, Shadowsocks | not included | | | No server container in current amnezia-client, see caveats |

## Before you start

- **Kernel:** AmneziaWG runs in userspace (`/dev/net/tun`), so it doesn't need a kernel module.
- **Ports:** open the host firewall and router for the ports above. The Amnezia client uses the same defaults.
- **Conflicts:** Traefik usually binds `443`, which is why XRay defaults to `8443`.
- **Privileges:** `awg`, `openvpn`, and `xray` use only the capabilities they need (`NET_ADMIN`, plus `SYS_MODULE` for AmneziaWG). `ipsec` runs `privileged` because the upstream image needs it. The upstream Amnezia scripts also run privileged. Drop caps only after you test.

## Install

```sh
cd /compose/amnezia
sudo mkdir -p /data/config_storage/amnezia/{awg,openvpn,xray}
docker compose build
docker compose up -d
```

The containers start without configs. `start.sh` brings the tunnel up only when the config file exists, so nothing listens until you finish the steps below. Restart a container after changing its config (`docker compose restart awg`). `start.sh` runs once per container start.

## AmneziaWG

Generate the server keys and a PSK inside the container:

```sh
docker exec amnezia-awg sh -c 'k=$(awg genkey); echo "private: $k"; echo "public: $(echo "$k" | awg pubkey)"; echo "psk: $(awg genpsk)"'
```

Write `/data/config_storage/amnezia/awg/awg0.conf`. The obfuscation parameters (`Jc`, `Jmin`, `Jmax`, `S1`–`S4`, `H1`–`H4`, `HeaderProtectionKey`, and the rest) must match the client exactly. The values below are the defaults that AmneziaVPN 5.x uses. Change `HeaderProtectionKey` (generate it with `awg genkey`) and `Jc` (4–6) per server.

```ini
[Interface]
PrivateKey = <SERVER_PRIVATE_KEY>
Address = 10.8.2.1/24
ListenPort = 55424
Jc = 5
Jmin = 10
Jmax = 50
S1 = 12
S2 = 12
S3 = 12
S4 = 12
H1 = 1
H2 = 2
H3 = 3
H4 = 4
HeaderProtectionKey = <RANDOM_KEY>
ContentPaddingAddition = 10-100
RekeyAfterTime = 100-120
RekeyTimeout = 3-7
RejectAfterTime = 150-180
KeepaliveTimeout = 5-15
MaxHandshakeAttempts = 15-20
RandomTrailers = on
DisableCookies = on

[Peer]
PublicKey = <CLIENT_PUBLIC_KEY>
PresharedKey = <PSK>
AllowedIPs = 10.8.2.2/32
```

The client config uses the same `[Interface]` parameters plus the client's own `PrivateKey`. It also needs `I1` (the special junk, copied from `client/core/utils/constants/protocolConstants.h`, `defaultSpecialJunk1`), `Address = 10.8.2.2/32`, `DNS = 1.1.1.1`, and this `[Peer]`:

```ini
[Peer]
PublicKey = <SERVER_PUBLIC_KEY>
PresharedKey = <PSK>
AllowedIPs = 0.0.0.0/0, ::/0
Endpoint = <SERVER_ADDRESS>:55424
PersistentKeepalive = 25
```

Give each client its own IP (`10.8.2.3`, …) and its own `[Peer]` block on the server. Restart the container after editing.

## OpenVPN

Build the PKI inside the container. These are the same easy-rsa steps that the upstream `openvpn/run_container.sh` runs, with `EASYRSA_BATCH=1` set in the image so nothing prompts:

```sh
docker exec amnezia-openvpn sh -c '
set -e
cd /opt/amnezia/openvpn
mkdir -p clients
easyrsa init-pki
easyrsa gen-dh
easyrsa build-ca nopass
easyrsa gen-req AmneziaReq nopass
easyrsa sign-req server AmneziaReq
easyrsa gen-crl
openvpn --genkey --secret ta.key
easyrsa build-client-full client1 nopass
cp pki/dh.pem pki/ca.crt pki/issued/AmneziaReq.crt pki/private/AmneziaReq.key pki/crl.pem .
cp pki/issued/client1.crt pki/private/client1.key clients/
'
```

Write `/data/config_storage/amnezia/openvpn/server.conf`. `start.sh` only starts OpenVPN when `ca.crt` exists:

```ini
port 1194
proto udp
dev tun
ca /opt/amnezia/openvpn/ca.crt
cert /opt/amnezia/openvpn/AmneziaReq.crt
key /opt/amnezia/openvpn/AmneziaReq.key
dh /opt/amnezia/openvpn/dh.pem
server 10.8.0.0 255.255.255.0
ifconfig-pool-persist ipp.txt
duplicate-cn
keepalive 10 120
cipher AES-256-GCM
data-ciphers AES-256-GCM
auth SHA256
user nobody
group nobody
persist-key
persist-tun
crl-verify /opt/amnezia/openvpn/crl.pem
status openvpn-status.log
verb 1
tls-server
tls-version-min 1.2
tls-auth /opt/amnezia/openvpn/ta.key 0
```

Client `.ovpn`: the Amnezia template (`openvpn/` in the upstream repo, `template.ovpn`) with `remote <SERVER_ADDRESS> 1194`, `proto udp`, `cipher AES-256-GCM`, `auth SHA256`, and the inline `<ca>`, `<cert>`, `<key>` (from `clients/client1.*` and `ca.crt`), and `<tls-auth>` (from `ta.key`). Then `docker compose restart openvpn`.

Note: the `ifconfig eth0:0` line in `openvpn/start.sh` comes from upstream. It fails on the image because `ifconfig` isn't installed, and the script keeps going.

## XRay (VLESS + Reality)

Generate the UUID, X25519 keypair, and short ID:

```sh
docker exec amnezia-xray xray uuid
docker exec amnezia-xray xray x25519     # prints Private key and Public key
openssl rand -hex 8                       # shortId
```

`/data/config_storage/amnezia/xray/server.json`. Set `dest` and `serverNames` to a real TLS 1.3 site (the Amnezia defaults are in `protocolConstants.h`):

```json
{
  "log": { "loglevel": "error" },
  "inbounds": [{
    "port": 8443,
    "protocol": "vless",
    "settings": {
      "clients": [{ "id": "<UUID>", "flow": "xtls-rprx-vision" }],
      "decryption": "none"
    },
    "streamSettings": {
      "network": "raw",
      "security": "reality",
      "realitySettings": {
        "dest": "www.microsoft.com:443",
        "serverNames": ["www.microsoft.com"],
        "privateKey": "<X25519_PRIVATE_KEY>",
        "shortIds": ["<SHORT_ID>"]
      }
    }
  }],
  "outbounds": [{ "protocol": "freedom" }]
}
```

Client link:

```
vless://<UUID>@<SERVER_ADDRESS>:8443?type=tcp&security=reality&sni=www.microsoft.com&fp=chrome&pbk=<X25519_PUBLIC_KEY>&sid=<SHORT_ID>&flow=xtls-rprx-vision&encryption=none#amnezia-xray
```

`start.sh` allows the XRay port through the container's INPUT chain (it reads `XRAY_SERVER_PORT` from `compose.yaml`). Restart after editing.

## IKEv2 (`ipsec`)

The compose service runs `amneziavpn/ipsec-server:latest` as-is. The client repo only has a thin Dockerfile for it (`client/server_scripts/ipsec/`), so the certificates and config come from the image itself. I couldn't inspect that image here. After `docker compose up -d ipsec`, check where it writes its CA and client certificates (`docker exec amnezia-ipsec ls -R /etc/ipsec.d /etc/swanctl 2>/dev/null`), then add a bind mount for that path so the certificates survive a recreate. Until then, treat IKEv2 as untested.

## Caveats

- **OpenVPN over Cloak and standalone Shadowsocks are not included.** The current amnezia-client still has enum values and UI labels for them, but no server scripts or installers, so there's nothing to copy. Upstream Cloak and Shadowsocks projects would need their own containers and configs. I can add them if you want.
- **"Shadowsocks" in the client maps to `SSXray`.** Its server side is the same VLESS + Reality inbound generator as XRay (`core/models/protocols/xrayProtocolConfig.cpp`), so it isn't a separate server here.
- **The AmneziaVPN app won't manage these containers.** It expects `amnezia-*` containers it installed over SSH, so it won't list them as managed servers. Clients connect with plain configs: AmneziaWG `.conf`, OpenVPN `.ovpn`, and the VLESS link. Test each config with the matching client app. AmneziaWG 3.1 parameters are the ones the current client writes.
- **Sysctl tuning is skipped.** The upstream Dockerfiles append TCP tuning to `/etc/sysctl.conf`, which does nothing inside a container. Tune the host instead.
- **Pinned tags and Renovate.** Renovate's Dockerfile manager tracks the `FROM` lines (`amneziavpn/amneziawg-go:3.1.20261116`, `alpine:3.21.10`). The compose `ipsec` image is pinned by digest, because upstream publishes only `latest` (last pushed 2021). Renovate updates that digest when `latest` changes. The Xray version is an `ARG` in `xray/Dockerfile`, and a `# renovate: datasource=github-releases depName=XTLS/Xray-core` comment above it lets the custom regex in `renovate.json` pick it up. Don't quote the `ARG` value, or the regex captures the quotes. Renovate won't move `alpine` from 3.21 to 3.22 on its own, since that's a major update, but the default config proposes it.
- **Not run.** Docker isn't installed on the machine where this was written. Build and bring the stack up on the Komodo host first, then test each protocol.
