# Host setup

How to set up the crawler and Grafana on the device that runs them, e.g. a Raspberry Pi.
The commands and their configuration are described in the [README](../README.md).

## Deployment

### Prerequisites on the target device

- `make` and `cron` installed (on Raspberry Pi OS: `sudo apt install make`).
- SSH access.
  The `make ssh` and `deploy*` targets need the environment variables `HOST_IP`, `HOST_USER` and `HOST_DIR`
  (the target folder relative to the home folder), e.g. set in a `.envrc` (direnv) or on the command line.
- The device's timezone is set as intended (`timedatectl`), as the cron times are in local time.

### Steps

1. Run `make deploy`.
   It builds the executables for the Raspberry Pi Zero and copies them (renamed without the `_linux_arm5` suffix,
   as the cron jobs expect), the `Makefile` and `.env` to `~/$(HOST_DIR)` on the device.
   Afterwards it creates or updates the database on the device with `migrate_database`.
   Without `make`, do the same manually: run `make build`, copy the `build/*_linux_arm5` files to a `build/` folder
   on the device and rename them, and copy the `Makefile` and `.env` next to it.
2. Copy the token files (`.github_token`, `.dropbox_token`) next to the `build/` folder on the device.
   They are not part of the repository.
3. If the data of an existing installation should be kept, copy its `plugin.db` into the folder, replacing the
   empty one. The next step updates it to the latest version.
4. Run `make deploy-install` (or `make install-configure` in the folder on the device).
   This adds these cron jobs (`make configure-cron`) and creates or updates the database:
   - 03:00: `load_grafana` and `load_github`
   - 04:00: `backup_database`

   The commands run in that folder, so the database, logs and token files are all found at their defaults.
5. Verify: run `./build/load_grafana` once by hand, then check `crontab -l` and the log files.
   Running `make configure-cron` twice does not duplicate the entries.
   When moving to a new device, remove the cron jobs from the old one (`crontab -e`) so that only one device writes
   the backup and data.

### Updates

Run `make deploy` again. It also updates the database. If the dashboards changed, import them again afterwards
(see [Dashboards](#dashboards)).

## Dashboards

`dashboards/` contains the Grafana dashboards for the collected data:

- `overview_dashboard.json`: totals, trends, release comparison, GitHub traffic and the age of the latest data.
- `grafana_dashboard.json`: cumulative and daily Grafana downloads for each version.
- `github_dashboard.json`: repository views and daily downloads for each GitHub release.

They are tested with Grafana 8.5, 11.6 and 12.0. Days are in UTC, and the downloads found by a nightly crawl
count for the day before.

To use them, add a data source of the
[SQLite plugin](https://grafana.com/grafana/plugins/frser-sqlite-datasource/) named **`PluginDB`** that
points to the database (the dashboards select that name by default, another one can be picked at the top),
then import the JSON files in Grafana (Dashboards > New > Import).

Alternatively, import all of them from the command line on the device that runs Grafana. This asks for the password of
the Grafana user `admin` (change `-u admin` if yours has another name) once per dashboard and overwrites dashboards that
were imported before:

```sh
for d in overview grafana github; do (echo '{"overwrite":true,"dashboard":'; curl -s https://raw.githubusercontent.com/fr-ser/grafana-plugin-data-crawler/main/dashboards/${d}_dashboard.json; echo '}') | curl -s -u admin -H 'Content-Type: application/json' -d @- http://localhost:3000/api/dashboards/db; echo; done
```

## Deploying with GitHub Actions

The workflow `.github/workflows/deploy.yml` runs `make deploy` for the `main` branch. It only runs when it is started by
hand: Actions > Deploy > Run workflow. It does not run the tests, so check that they passed on `main`.

It updates an existing installation, so do the [first deployment](#deployment) by hand. The dashboards still have to be
imported into Grafana by hand when they change.

1. **Access**: SSH on the device has to be reachable from the internet. As anybody can then try to log in, only allow
   keys: set `PasswordAuthentication no` in `/etc/ssh/sshd_config`, after checking that the login with your own key works.
2. **SSH key**: create a key that is only used for this, on your computer:

   ```sh
   ssh-keygen -t ed25519 -N '' -C github-deploy -f github-deploy
   ```

   Add the content of `github-deploy.pub` as a line to `~/.ssh/authorized_keys` on the device, with `restrict ` in front
   of it. This turns off everything that the deployment does not need, e.g. port forwarding.
3. **GitHub**: create the environment `raspberry-pi` (Settings > Environments), limit its deployment branches to `main`
   and add these secrets to it:

   | Secret            | Value                                                                                |
   | ----------------- | ------------------------------------------------------------------------------------ |
   | `SSH_PRIVATE_KEY` | Content of the file `github-deploy`. Delete the file afterwards                      |
   | `SSH_KNOWN_HOSTS` | Output of `ssh-keyscan -t ed25519 -p <port> <HOST_IP>`                               |
   | `SSH_PORT`        | Public SSH port. Only needed if it is not 22                                         |
   | `HOST_IP`         | Public address or host name of the device                                            |
   | `HOST_USER`       | User on the device                                                                   |
   | `HOST_DIR`        | Folder of the installation, relative to the home folder                              |

## Recovering from Wi-Fi crashes

The software inside the Wi-Fi chip of a Raspberry Pi can crash. Linux then removes the network device `wlan0`, so there
is nothing left to reconnect with. The device keeps running, but it stays offline until it is restarted.

This happened once in about 21 months on a Raspberry Pi Zero 2 W, on 2026-12-23, 3 seconds after a deployment started
to copy a file. Linux tried to start the chip again, which failed, and the device was offline for two days until it was
power cycled. The cause of the crash is not known. The kernel log showed:

```text
brcmf_fw_crashed: Firmware has halted or crashed
mmc1: card 0001 removed
mmc1: error -22 whilst initialising SDIO card
```

### Restart when the Wi-Fi device is gone

Run on the device:

```sh
echo '*/10 * * * * root [ -e /sys/class/net/wlan0 ] || [ $(cut -d. -f1 /proc/uptime) -lt 3600 ] || { logger -t wifi-watchdog "wlan0 is gone, rebooting"; /sbin/reboot; }' | sudo tee /etc/cron.d/wifi-watchdog
```

- It checks every 10 minutes whether `wlan0` still exists. It does not check the connection, so an outage of the router
  or the internet does not restart the device.
- It does nothing in the first hour after a start. If the Wi-Fi device stays missing, the device restarts about once per
  hour instead of all the time, which leaves time to log in with a keyboard and screen.
- A restart does not cut the power like unplugging does, so it may not always bring the chip back. This has not been
  tested with a real crash.
- Do not use it on a device without Wi-Fi, as it would restart every hour.

To see whether it restarted the device, run `sudo journalctl -t wifi-watchdog`.

### Turn off Wi-Fi power saving (optional)

Power saving is a common source of problems with these chips. It is not known whether it played a part in the crash
above. On a system that uses NetworkManager, run this and restart the device:

```sh
sudo nmcli connection modify "$(nmcli -g GENERAL.CONNECTION device show wlan0)" 802-11-wireless.powersave 2
```

### Finding the cause of an outage

- `load_grafana.log` and `load_github.log`: entries for the time of the outage mean that the device was running.
  `lookup ... on [::1]:53: ... connection refused` means that it had no network configuration.
- `sudo journalctl --list-boots`: shows when the device was running. If only the current start is listed, the older logs
  were not kept.
- `sudo journalctl _TRANSPORT=kernel | grep 'Firmware has halted'`: lists all crashes of the Wi-Fi chip in the logs.

If a deployment is interrupted, run it again, as it can leave a half-copied command behind.

## Running Grafana on a Raspberry Pi Zero 2

The crawler itself needs little memory (`load_grafana` peaks at about 16 MB), but Grafana is a tight fit for the
512 MB of a Raspberry Pi Zero 2. The version and the settings below keep its memory usage low.

### Version

Grafana 12.4 is recommended: of the versions still receiving patches in December 2026, it needed the least memory.
Memory in MB while running the queries of the Grafana and GitHub dashboards (measured before the overview dashboard
was added):

| Version | Default settings | Settings below |
| ------- | ---------------- | -------------- |
| 10.4.19 | 73               | 61             |
| 11.6.16 | 109              | 82             |
| 12.4.18 | 142              | 118            |
| 13.0.16 | 182              | 142            |
| 13.4.1  | 264              | 140            |

This is the memory that cannot be reclaimed. Grafana's program files take another 120-210 MB, which Linux can drop
and read again from the (slow) SD card. The numbers were measured on an x86 machine with a generated database,
not on a Raspberry Pi, so treat them as a comparison rather than exact values.

Back up `grafana.db` before changing the version, as Grafana does not support downgrading an existing database.

### Installation

Install the wanted version from its `.deb` file (use `armhf` instead of `arm64` on a 32-bit system, see
`dpkg --print-architecture`), then the SQLite plugin:

```sh
wget https://dl.grafana.com/oss/release/grafana_12.4.18_arm64.deb
sudo apt install ./grafana_12.4.18_arm64.deb
sudo grafana-cli plugins install frser-sqlite-datasource
```

After applying the settings below, `sudo systemctl enable --now grafana-server` starts Grafana now and on every boot.

Grafana's apt repository is not needed for this. If it is configured, `apt upgrade` updates to the newest version, i.e.
13 or later. Without it there are no automatic updates, so install new 12.4 patch releases the same way.

### Settings

In `/etc/grafana/grafana.ini` (merge them into the sections that already exist):

```ini
[plugins]
preinstall_disabled = true
# only needed for Grafana 13
disable_plugins = cloudwatch,elasticsearch,grafana-azure-monitor-datasource,grafana-postgresql-datasource,grafana-pyroscope-datasource,influxdb,jaeger,loki,mssql,mysql,opentsdb,prometheus,stackdriver,tempo,zipkin

[unified_alerting]
enabled = false

[live]
max_connections = 0

[server]
enable_gzip = true
```

Run `sudo systemctl edit grafana-server` and add:

```ini
[Service]
Environment=GOGC=50 GOMEMLIMIT=150MiB
ProtectHome=read-only
```

Then restart Grafana with `sudo systemctl restart grafana-server`.

| Setting                    | Why                                                                                                                                                                                                                      |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `preinstall_disabled`      | Grafana otherwise downloads and loads extra apps (e.g. for exploring logs, traces and profiles) that the dashboards do not use.                                                                                              |
| `disable_plugins`          | Grafana 13.4 starts 15 bundled data sources as separate processes, even when they are unused. This is the most important setting for 13.4. Remove a data source from the list if you use it.                                |
| `unified_alerting.enabled` | Stops the alerting engine from running in the background. Leave this out if you use Grafana alerts.                                                                                                                      |
| `live.max_connections`     | Turns off Grafana Live (streaming updates to the browser). The data changes once a day, so it is not needed.                                                                                                             |
| `GOGC=50`                  | Makes the Go garbage collector run more often (default: 100), trading some CPU time for less memory.                                                                                                                     |
| `GOMEMLIMIT=150MiB`        | Makes the garbage collector work harder when a Go process gets close to this size. It is a soft limit: Grafana is not stopped when it needs more. It applies to Grafana and to each plugin process separately.             |
| `server.enable_gzip`       | Not about memory: compresses the files sent to the browser, which are uncompressed by default. The first visit of the overview dashboard loads 3.5 MB instead of 11.8 MB. It costs a little CPU time.                       |
| `ProtectHome=read-only`    | Not about memory: the Grafana service cannot access `/home` by default, but `make deploy` puts the database there. This allows reading it, see [Access to the database](#access-to-the-database).                           |

The memory settings were measured together, so the effect of each one is not known, except for `disable_plugins`, which made
the biggest difference on 13.4.

### Access to the database

Besides `ProtectHome=read-only`, the `grafana` user needs permission to reach the database when it is in a home folder,
as home folders can be closed to other users. With the crawler in `~/$(HOST_DIR)`, run on the device:

```sh
chmod o+x ~
chmod 600 ~/<HOST_DIR>/.github_token ~/<HOST_DIR>/.dropbox_token
```

The first command lets other users pass through the home folder without listing its content. They can then open files
in it that are readable for everyone, so the second one restricts the token files to their owner.

To check the access, run `sudo -u grafana wc -c ~/<HOST_DIR>/plugin.db`. It prints the size of the database, or
`Permission denied` if the access is still missing.

### Security

If Grafana can be reached from the internet:

- Prefer a VPN (e.g. WireGuard or Tailscale) over a public port if only a few people need access.
- Otherwise use HTTPS, a long unique password and a user name other than `admin`. Grafana blocks a user for a few minutes
  after 5 failed logins, even with the correct password, so anybody can lock out a user whose name they know.
- Install patch releases soon, as there are no automatic updates.
- Sign-up and anonymous access are off by default. Keep it that way.

`fail2ban` is useful for SSH but not for Grafana: Grafana logs the address from the `X-Forwarded-For` header, which
anybody can fake unless a reverse proxy overwrites it.

### Checking the memory

To check the memory on the device, run `free -m` and `vmstat 1 10` while a dashboard is open. Values in the `si` and
`so` columns that stay above 0 mean that the device is swapping and is short on memory.

For comparison: a Raspberry Pi Zero 2 W with Grafana 12.4.18 and these settings had 165 MB available (`free -m`) with
the overview dashboard open, and only swapped in briefly while the page loaded.
