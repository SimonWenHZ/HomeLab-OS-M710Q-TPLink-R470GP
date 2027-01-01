# HomeLab OS

A self-hosted console for a home gateway running OpenWrt. See what every device is doing, control it, and change the network without locking yourself out. One Go program and one web page, no external database, no cloud account.

[中文](README.md) | English

**[Live demo](https://homelab-os.yizhe.me)**: all data is made up. Click anything, a reload resets it.

![Overview on a laptop and a phone, with fictional data](docs/images/overview-en.png)

## What it does

- **Network**: live rates per port and device, latency, Wi-Fi, topology, floor plan, and a timeline of what happened
- **Device controls**: pause, rate limits, weekly schedules and daily quotas, enforced by nftables on the gateway
- **Proxy**: Mihomo groups, node tests, traffic by device and country, optional automatic exit switching
- **Speed tests**: internet, LAN and proxy, with history
- **Storage and containers**: disk health, files, Samba, Docker
- **Safe changes**: every network change is backed up first. A separate guard process rolls it back unless you confirm, and `:4443` stays open as a rescue page

It works on phones and desktops, in English and Chinese, light and dark.

## Before you install

**It is not promised to work perfectly in your environment.** It was written around the devices in my home and has only been fully verified on them. Other hardware or networks will probably need changes. When something breaks, have your AI assistant read the code, find the cause and adapt it. That is the recommended way to use this project.

### The hardware I use

| Role | Device | What it does |
| --- | --- | --- |
| Gateway | Lenovo ThinkCentre M93p, i5-4590T, 4 GB RAM, 120 GB Samsung SSD, two gigabit ports (I217-LM + I210), iStoreOS | PPPoE, routing, DHCP, DNS, proxy, storage. The console runs here too |
| AC controller | One TP-Link TL-R470GP-AC 4.0, stock firmware, in the utility box | Manages the EasyMesh panel APs and serves the station table plus per-AP radio data |
| Wireless APs | Six TP-Link TL-XAP3000GI-PoE EasyMesh panel APs, stock firmware | All on wired backhaul under the AC, Wi-Fi only |

```text
Modem ── Gateway (WAN=eth0 / LAN=eth1) ══ cable ══ TL-R470GP-AC (utility box)
                                                      ║ PoE cable
                        six panel APs: kitchen / laundry / closet / guest bath / master bath / study
             └──────── read-only HTTP ────────┘
```

WAN is PPPoE on `eth0` (`pppoe-wan`); LAN is `br-lan` on `eth1`. The system sits on the SSD overlay and the data volume is `/mnt/sata1-4` on the same disk.

### How the gateway gets Wi-Fi data

Rates, traffic, limits and proxying happen on the gateway and don't involve the APs. But only the controller and the APs know which band a device uses, how strong its signal is and which AP it hangs off. Mine is a gateway plus one TP-Link TL-R470GP-AC plus six EasyMesh panel APs, all on wired backhaul, no wireless backhaul.

The gateway does not flash the APs, does not unlock SSH and does not need `openssh-client`. It talks to the AC's web UI from its own process: logs in once with `httpUsername` / `httpPassword` from `apNodes` in `site.json`, keeps reusing that session, and reads the station and radio tables read-only. It never logs out, because logging out would invalidate the session the next poll depends on. Each row gives the station's MAC, IP, hostname, SSID, 2.4G or 5G, signal in dBm, wired or wireless, and the mesh node it is attached to.

- **An R470GP-AC is not a consumer EasyMesh router.** Its enterprise firmware exposes data behind `host_management` / `apmng_wserv` / `apmng_rf`, so use `provider: "tplinkr"`. `provider: "tplink"` is the consumer `online_host` page on TL-XDR units; the two paths are separate.
- **Only the controller is queried.** Names, addresses and stations of the panel APs all come from the AC's own tables; the satellites need no password of their own.
- **Read-only.** One login plus a few table reads. No AC or AP setting is touched. One poll has a 12-second budget: the controller is a router first, so a slow reply is abandoned instead of piling polls on top of it.
- **A wrong password gets locked out.** The firmware penalizes repeated failures, so the code stops trying for five minutes after a rejection instead of deepening the lockout.
- **Missing values stay empty.** The AC's station table carries no trustworthy negotiated rate, SNR or PHY rate, so those fields are left blank rather than filled with estimates.
- **Change the address or password in `apNodes` in `site.json`**, no rebuild needed.
- **Other brands need another provider.** `apNodes[].provider` has three paths today: `"tplinkr"` for the R-series AC above, `"tplink"` for the consumer EasyMesh web UI, and empty for OpenWrt `iwinfo` over SSH with `trafficd` (the Xiaomi firmware path). See [`agent/collect_wireless_tplinkr.go`](agent/collect_wireless_tplinkr.go), [`agent/collect_wireless_tplink.go`](agent/collect_wireless_tplink.go) and [`agent/collect_wireless.go`](agent/collect_wireless.go).
- **Without Wi-Fi data everything else still works.** Rates, traffic, limits and proxying are unaffected; you only miss band, signal and roaming.

### Requirements

| | |
| --- | --- |
| Architecture | x86-64 only. The chassis pictures show the M93p above: power button, two USB 3.0 ports (numbered 1 and 2) and the audio sockets on the front; one DisplayPort, one VGA port and three USB 3.0 ports (numbered 3, 4 and 5) on the back, plus two RJ45 jacks |
| System | OpenWrt with fw4 (nftables) and cgroup v2, and `curl` installed |
| Network | WAN is PPPoE on `eth0` (`pppoe-wan`), LAN is `br-lan` (`eth1`) |
| Time zone | Daily totals and schedules use UTC+8 |
| HTTPS | The included Caddy setup needs a domain on Cloudflare |
| Optional | Docker, Mihomo (Nikki), Home Assistant, a TP-Link EasyMesh AC or panel AP you can log in to |

Pages of missing optional parts stay empty. The rest works as usual.

## Let an AI install it

Paste this into a coding agent that can run commands on your computer:

```text
Install HomeLab OS on my router: https://github.com/SimonWenHZ/HomeLab-OS-M93P-TPLink-R470GP

1. Download the project and read README.en.md, docs/INSTALL.en.md, SECURITY.md and agent/SITE_CONFIG.md.
2. Ask me for the router's address and connect over SSH. Look, but change nothing yet: find out the model, CPU architecture, system version, network ports, WAN and LAN, disks, Docker, proxy and wireless APs / AC. If the wireless side is a TP-Link AC controller, use provider "tplinkr"; if it is a consumer EasyMesh router, use "tplink". Ask for the web UI password and put it in `apNodes` in site.json. The login is read-only and changes no AP setting; without the password, skip Wi-Fi data.
3. Compare that with the verified setup in the README. Tell me what works as is, what needs adapting, what won't work, and what you plan to change. If my router isn't a good fit, say so. Wait for my approval.
4. Back up the router's configuration to my computer first. Then write site.json to match my real network and deploy with the project's own script. Don't format any disk, and don't touch my existing WAN, firewall or proxy settings.
5. When a password or token is needed, tell me how to enter it in my own terminal. Don't ask me to paste it into the chat.
6. After installing, check every module: network, device controls, proxy, speed tests, storage, containers and the rescue page. Compare what the pages show with the router's real state. When something is wrong, read the code, find the cause, make it work and check again. The project does not promise to fit my environment, adapting it is your job. Ask me before any test that could cut the connection or affect other devices.
7. Finish with a table showing whether each module works, lacks hardware or a service, or was not verified. Don't call anything working if you didn't test it. Then tell me how to open the console, update it and uninstall it.
```

To do it yourself, see the [install steps](docs/INSTALL.en.md).

The console runs as root. Keep it on your LAN or a trusted VPN, never on the public internet. See [SECURITY.md](SECURITY.md).

## Contributing

`pnpm install && pnpm dev` starts the web page, `pnpm test` runs the tests. [CONTRIBUTING.md](CONTRIBUTING.md) explains the structure and the rules.

## License

[MITNC-1.0](LICENSE) (MIT + NO CLAUDE). Copyright (c) 2026 HomeLab OS contributors. The terms are close to MIT: you may use, change, share and sell it, as long as you keep the full license text. Anthropic and its affiliates are granted no rights. You may still use tools such as Claude to install and change this project for yourself. This is a source-available license, not an OSI-approved open source license.

Includes [Liquid Glass UI](vendor/liquid-glass) (MIT) and map data from Natural Earth (public domain). Product names and logos belong to their owners and are only used to identify them. This project is not affiliated with any of them.
