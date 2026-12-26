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
   as the cron jobs expect), the `dashboards/`, `grafana/` and the `Makefile` to `~/$(HOST_DIR)` on the device.
   Afterwards it creates or updates the database on the device with `migrate_database`.
   The installed files are only replaced after all of them have arrived, so if the connection is lost, just run it again.
   Without `make`, do the same manually: run `make build`, copy the `build/*_linux_arm5` files to a `build/` folder
   on the device and rename them, and copy `dashboards/`, `grafana/` and the `Makefile` next to it.
2. Copy the token files (`.grafana_token`, `.github_token`, `.dropbox_token`) next to the `build/` folder on the device.
   They are not part of the repository, see [Tokens](../README.md#tokens) for how to create them.
3. If the data of an existing installation should be kept, copy its `plugin.db` into the folder, replacing the
   empty one. The next step updates it to the latest version.
4. Run `make deploy-install` (or `make install-configure` in the folder on the device).
   This adds these cron jobs (`make configure-cron`) and creates or updates the database:
   - 03:00: `load_grafana` and `load_github`
   - 04:00: `backup_database`

   The commands run in that folder, so the database, logs and token files are all found at their defaults.
5. Verify: run `./build/load_grafana` once by hand, then check `crontab -l` and the log files
   (or the crawler dashboard, see [Dashboards](#dashboards)).
   Running `make configure-cron` twice does not duplicate the entries.
   When moving to a new device, remove the cron jobs from the old one (`crontab -e`) so that only one device writes
   the backup and data.

### Updates

Run `make deploy` again. It also updates the database, the dashboards and the Grafana configuration, unless the dashboards
were imported by hand (see [Dashboards](#dashboards)). Grafana only restarts if its configuration changed
or it is not running.

## Dashboards

`dashboards/` contains the Grafana dashboards for the collected data:

- `weekly_dashboard.json`: a short summary for the phone: last run of the crawler, latest plugin versions, and the downloads by
  plugin version and installs by Grafana version of the past 7 days.
- `overview_dashboard.json`: totals, downloads by release on grafana.com and GitHub, and installs by Grafana version.
- `over_time_dashboard.json`: downloads, growth of the active installs, and the shares of the plugin and Grafana versions
  over time. The bars are weeks, months, quarters or years, depending on the time range.
- `crawler_dashboard.json`: results, durations, errors and log lines of the crawler commands.

They are tested with Grafana 12.4. Days are in UTC, and the downloads found by a nightly crawl count for the day before.

They need the [SQLite plugin](https://grafana.com/grafana/plugins/frser-sqlite-datasource/) and a data source of it named
**`PluginDB`** (the dashboards select that name by default, another one can be picked at the top, except in the weekly summary).
There are two ways to set them up:

- **Grafana runs on the same device as the crawler**: run `make configure-grafana` once in `~/$(HOST_DIR)` on the device,
  after the first `make deploy`. It needs `sudo` and restarts Grafana. It applies the [settings](#settings) and adds the
  data source and the [alert](#alert-for-failed-runs). From then on Grafana loads the dashboards from the folder
  `dashboards/`, which every `make deploy` updates. Changes appear within about a minute. The `grafana` user needs
  [access to the folder](#access-to-the-database).
- **Grafana runs somewhere else**: add the data source by hand and point it to the database. Then import the JSON files
  (Dashboards > New > Import), also after every change.

About `make configure-grafana`:

- It copies the files from `grafana/` to `/etc/grafana/provisioning/` and `/etc/systemd/system/grafana-server.service.d/`,
  all named `plugin-data-crawler`. It does not change `grafana.ini`. `make deploy` runs it again if these files
  changed or Grafana is not running, and fails if Grafana does not start. This needs `sudo` without a password. Otherwise the
  deployment only prints a reminder to run it by hand.
- When the file in `/etc/grafana/provisioning/dashboards/` is deleted, Grafana removes the dashboards at its next start.
- The data source points to the `plugin.db` in the folder and cannot be changed in Grafana. An existing data source named
  `PluginDB` is replaced, including its settings. As its UID changes to `PluginDB`, own dashboards and alerts that use the old
  UID have to be changed to the new one.
- Dashboards that were imported by hand before are replaced, including changes that were made in Grafana. Export them
  first if they should be kept.
- The dashboards cannot be saved in Grafana anymore. To change one, save a copy in Grafana, edit it there and put its
  exported JSON (not the variant for sharing externally) into `dashboards/`, with the `uid` and `title` of the original.
- If a dashboard does not change, check `journalctl -u grafana-server`. Grafana keeps the old version of a dashboard if
  it cannot read the file.

## Alert for failed runs

`grafana/provisioning/alerting/plugin-data-crawler.json` is a Grafana alert rule that also serves as a test for the alerting
of the SQLite plugin. It fires for every command with a failed run in the past 24 hours, including runs that were aborted (still `running` after an hour).
Grafana checks it every hour, and it goes back to normal by itself when the failure is older than a day.

`make configure-grafana` adds it together with the [dashboards](#dashboards).

The alert is then listed under Alerting > Alert rules. It is sent to [Telegram](#telegram), if that is set up.

To see the alert fire, make a run fail on purpose, e.g. with a token file that does not exist. This does not load any data.
It can take up to an hour until Grafana notices it:

```sh
GITHUB_TOKEN=./missing ./build/load_github
```

Grafana keeps the rule when its file is deleted. To remove it, replace the content of
`/etc/grafana/provisioning/alerting/plugin-data-crawler.json` with this, restart Grafana and delete the file afterwards:

```json
{
  "apiVersion": 1,
  "deleteRules": [{ "orgId": 1, "uid": "crawler-failed-runs" }],
  "deleteContactPoints": [{ "orgId": 1, "uid": "crawler-telegram" }]
}
```

### Telegram

The alert sends a message when a command failed, repeats it once a day while it keeps failing, and sends another one when there
was no failure for a day. Without the following setup Grafana only shows the alert.

1. In Telegram, open a chat with [@BotFather](https://t.me/BotFather), send `/newbot` and follow the questions. It answers
   with the token of the new bot, e.g. `123456789:AAE...`. Everybody with the token can control the bot.
2. Open the chat with the new bot (BotFather links it) and send it any message, as bots cannot start a chat.
3. Open `https://api.telegram.org/bot<TOKEN>/getUpdates` in the browser. Replace `<TOKEN>` including the brackets, but keep
   the `bot` in front of it, e.g. `https://api.telegram.org/bot123456789:AAE.../getUpdates`. The chat ID is the `id` after
   `"chat"`, e.g. `987654321` in `"chat":{"id":987654321,"first_name":...}`.
   - `"result":[]`: the bot has no message yet. Send it another one and reload the page.
   - `"error_code":404`: the address is wrong, e.g. `bot` is missing.
   - `"error_code":401`: the token is wrong.
4. To check both values, open `https://api.telegram.org/bot<TOKEN>/sendMessage?chat_id=<CHAT_ID>&text=test`. The bot sends
   you the message "test".
5. Add the values as secrets `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID` for the
   [deployment with GitHub Actions](#deploying-with-github-actions) and deploy.

   Without GitHub Actions, create a file `.telegram_token` next to the `Makefile` before running `make deploy`:

   ```sh
   TELEGRAM_BOT_TOKEN=<TOKEN>
   TELEGRAM_CHAT_ID=<CHAT_ID>
   ```

The deployment copies the values to `.telegram_token` on the device and to the configuration of Grafana. Removing the secrets
does not remove them there. To stop the messages, delete `.telegram_token` on the device and deploy again.

## Deploying with GitHub Actions

The workflow `.github/workflows/deploy.yml` runs `make deploy` for the `main` branch. It only runs when it is started by
hand: Actions > Deploy > Run workflow. It does not run the tests, so check that they passed on `main`.

It updates an existing installation, so do the [first deployment](#deployment) by hand. This includes
`make configure-grafana`, as Grafana otherwise does not load the [dashboards](#dashboards).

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
   | `TELEGRAM_BOT_TOKEN` | Optional, for the alerts in [Telegram](#telegram)                                 |
   | `TELEGRAM_CHAT_ID`   | Optional, for the alerts in [Telegram](#telegram)                                 |

## Wi-Fi crashes

**Issue**: the software inside the Wi-Fi chip of a Raspberry Pi can crash (`Firmware has halted or crashed` in the kernel
log). Linux then removes the network device `wlan0` and may fail to start the chip again. The device keeps running, but
stays offline until it is restarted.

**Fixes**, to run on the device:

1. Restart the device when `wlan0` is gone:

   ```sh
   echo '*/10 * * * * root [ -e /sys/class/net/wlan0 ] || [ $(cut -d. -f1 /proc/uptime) -lt 3600 ] || { logger -t wifi-watchdog "wlan0 is gone, rebooting"; /sbin/reboot; }' | sudo tee /etc/cron.d/wifi-watchdog
   ```

   It checks for the network device and not for a connection, so that an outage of the router does not restart the device.
   It does nothing in the first hour after a start, to avoid restarting all the time if the chip does not come back.
   `sudo journalctl -t wifi-watchdog` shows whether it restarted the device.
2. Turn off Wi-Fi power saving, as it is a common source of problems with these chips (needs NetworkManager and a restart):

   ```sh
   sudo nmcli connection modify "$(nmcli -g GENERAL.CONNECTION device show wlan0)" 802-11-wireless.powersave 2
   ```

## Running Grafana on a Raspberry Pi Zero 2

The crawler itself needs little memory (`load_grafana` peaks at about 16 MB), but Grafana is a tight fit for the
512 MB of a Raspberry Pi Zero 2. The version and the settings below keep its memory usage low.

### Version

Grafana 12.4 is recommended: of the versions still receiving patches in December 2026, it needed the least memory.
Memory in MB while running the queries of two dashboards that were since merged into the overview dashboard:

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

`sudo systemctl enable grafana-server` starts Grafana on every boot. `make configure-grafana` applies the settings below and
starts it now.

Grafana's apt repository is not needed for this. If it is configured, `apt upgrade` updates to the newest version, i.e.
13 or later. Without it there are no automatic updates, so install new 12.4 patch releases the same way.

### Settings

`make configure-grafana` applies the settings in `grafana/grafana-server.conf`, together with the
[data source and dashboards](#dashboards). They are environment variables of the Grafana service, which take precedence over
`/etc/grafana/grafana.ini`. Other settings, e.g. the domain or the mail server, still belong in `grafana.ini`.

Only for Grafana 13, also add this to the section `[plugins]` in `grafana.ini`:

```ini
disable_plugins = cloudwatch,elasticsearch,grafana-azure-monitor-datasource,grafana-postgresql-datasource,grafana-pyroscope-datasource,influxdb,jaeger,loki,mssql,mysql,opentsdb,prometheus,stackdriver,tempo,zipkin
```

| Setting                    | Why                                                                                                                                                                                                                      |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `preinstall_disabled`      | Grafana otherwise downloads and loads extra apps (e.g. for exploring logs, traces and profiles) that the dashboards do not use.                                                                                              |
| `disable_plugins`          | Grafana 13.4 starts 15 bundled data sources as separate processes, even when they are unused. This is the most important setting for 13.4. Remove a data source from the list if you use it.                                |
| `unified_alerting.enabled` | Needed for the [alert](#alert-for-failed-runs). It was off when the table above was measured, but turning it on made no measurable difference with 12.4.18.                                                              |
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
chmod 600 ~/<HOST_DIR>/.*_token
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
